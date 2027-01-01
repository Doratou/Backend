package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

func TestAdminGroupManagementIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_ADMIN_GROUPS_TEST_ADMIN_URL")
	ctx := context.Background()
	d := &database.PostgresDatabase{DB: db}
	trx, read := database.NewTrxManager(d), database.NewReadSnapshotTrxManager(d)
	users, groups := pg.NewUserRepository(d), pg.NewGroupRepository(d)
	attachments := pg.NewAttachmentRepository(d)
	expenseRepo, settlementRepo := pg.NewExpenseRepository(d), pg.NewSettlementRepository(d)
	ledger, plans := pg.NewFinancialReportRepository(d), pg.NewGroupPlanRepository(d)
	files := &galleryTestStorage{data: map[string][]byte{}}
	galleryRepo := pg.NewGalleryRepository(d)
	urls := &attachmentService{
		attachmentRepo: attachments, groupRepo: groups, expenseRepo: expenseRepo, settlementRepo: settlementRepo, userRepo: users, storageRepo: files,
		cfg: AttachmentServiceConfig{PublicURLPrefix: "https://gallery.invalid", DefaultPresignedTTL: 15 * time.Minute, GalleryPolicy: NewGalleryAttachmentPolicy(galleryRepo)},
	}
	planService := NewGroupPlanService(plans, groups, users, nil, nil, nil, expenseRepo, ledger, trx, nil)
	groupService := NewGroupService(groups, attachments, urls, planService, nil, nil)
	polls := NewPollService(pg.NewPollRepository(d), users, trx, nil)
	draws := NewLuckyDrawService(pg.NewLuckyDrawRepository(d), users, trx, mockRandomGen{}, nil)
	checklist := NewChecklistService(pg.NewChecklistRepository(d), trx, read, urls, nil)
	expenses := NewExpenseService(expenseRepo, users, trx, urls, nil)
	payments := NewSettlementService(settlementRepo, ledger, users, trx, urls, planService, nil, nil)
	reports := NewFinancialReportService(ledger, users, read, urls, plans, nil)
	gallery := NewGalleryService(galleryRepo, plans, trx, read, files, urls, nil, bootstrap.NewConstant(), nil)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner := entity.User{Name: "Group Owner"}
	person := entity.User{Name: "Group Member"}
	observer := entity.User{Name: "Other Member"}
	admin := entity.User{Name: "Moderator", SystemRole: enum.UserRoleAdmin}
	for _, u := range []*entity.User{&owner, &person, &observer, &admin} {
		must(users.Create(ctx, u))
	}
	avatarKey := "profile/owner.png"
	avatar := entity.Attachment{UploadedByUserID: &owner.ID, Type: enum.AttachmentTypeProfileImage, ObjectKey: &avatarKey, IsPublic: true}
	must(db.Create(&avatar).Error)
	must(db.Model(&owner).Update("avatar_attachment_id", avatar.ID).Error)
	adminUsers := &userService{userRepo: users, attachmentService: urls}
	userView, err := adminUsers.AdminGetUserByID(ctx, admin.ID, owner.ID)
	must(err)
	if userView.AvatarURL == nil || *userView.AvatarURL != "https://gallery.invalid/profile/owner.png?signed=test" ||
		userView.AvatarAttachmentID == nil || *userView.AvatarAttachmentID != avatar.ID {
		t.Fatalf("admin user avatar did not use the public URL and existing attachment ID: %+v", userView)
	}

	g := entity.Group{Title: "Moderation integration group", CreatedByUserID: owner.ID}
	must(groups.CreateWithOwner(ctx, &g))
	member := entity.GroupMember{GroupID: g.ID, UserID: person.ID, Status: enum.GroupMemberStatusActive}
	third := entity.GroupMember{GroupID: g.ID, UserID: observer.ID, Status: enum.GroupMemberStatusActive}
	must(db.Create(&member).Error)
	must(db.Create(&third).Error)
	groupMembers, err := groups.ListActiveMembers(ctx, g.ID)
	must(err)
	var ownerMember int64
	for _, m := range groupMembers {
		if m.UserID == owner.ID {
			ownerMember = m.ID
		}
	}
	if ownerMember == 0 {
		t.Fatal("missing owner member")
	}
	download := func(attachment *entity.Attachment) {
		t.Helper()
		object := []byte("test file")
		files.data[*attachment.ObjectKey] = object
		rc, _, err := urls.DownloadStream(ctx, attachment.ID, &admin.ID, enum.UserRoleAdmin)
		must(err)
		defer rc.Close()
		body, err := io.ReadAll(rc)
		must(err)
		if !bytes.Equal(body, object) {
			t.Fatalf("admin downloaded the wrong object for attachment %d", attachment.ID)
		}
	}
	scope := func(a groupadmin.Action) context.Context { return groupadmin.WithAccess(ctx, admin.ID, g.ID, a) }
	inspect := scope(groupadmin.Read)
	min, max := int64(3), int64(3)
	listScope := groupadmin.WithAccess(ctx, admin.ID, 0, groupadmin.ListGroups)
	list, err := groupService.ListAdminGroups(listScope, admin.ID, dto.AdminGroupListRequest{Search: g.Title, MinMembers: &min, MaxMembers: &max, SortBy: enum.AdminGroupSortMostStorage})
	must(err)
	if list.Pagination.Total != 1 || list.Counts.Active != 1 || len(list.Items) != 1 || list.Items[0].MemberCount != 3 {
		t.Fatalf("bad list: %+v", list)
	}
	detail, err := groupService.AdminGroupDetail(inspect, admin.ID, g.ID)
	must(err)
	if detail.OwnerName != owner.Name || !detail.CanModerateContent {
		t.Fatalf("bad detail: %+v", detail)
	}
	private, err := polls.Create(ctx, owner.ID, g.ID, dto.CreatePollRequest{Question: "Private poll", Visibility: enum.PollVisibilityPrivate, Options: []string{"A", "B"}})
	must(err)
	_, err = polls.Vote(ctx, person.ID, g.ID, private.ID, dto.VotePollRequest{OptionIDs: []int64{private.Options[0].ID}})
	must(err)
	if _, err = polls.Get(ctx, admin.ID, g.ID, private.ID); err == nil {
		t.Fatal("legacy non-member read allowed")
	}
	p, err := polls.Get(inspect, admin.ID, g.ID, private.ID)
	must(err)
	if p.TotalVoters != 1 || len(p.MyOptionIDs) != 0 {
		t.Fatalf("bad admin poll: %+v", p)
	}
	_, err = polls.ListVoters(inspect, admin.ID, g.ID, private.ID, dto.ListPollVotersRequest{})
	expectGalleryCode(t, err, "POLL_PRIVATE")
	_, err = polls.Vote(inspect, admin.ID, g.ID, private.ID, dto.VotePollRequest{OptionIDs: []int64{private.Options[0].ID}})
	expectGalleryCode(t, err, "FORBIDDEN_ROLE")
	_, err = polls.Close(scope(groupadmin.ModeratePoll), admin.ID, g.ID, private.ID)
	must(err)
	must(polls.Delete(scope(groupadmin.ModeratePoll), admin.ID, g.ID, private.ID))
	public, err := polls.Create(ctx, owner.ID, g.ID, dto.CreatePollRequest{Question: "Public poll", Visibility: enum.PollVisibilityPublic, Options: []string{"A", "B"}})
	must(err)
	_, err = polls.Vote(ctx, person.ID, g.ID, public.ID, dto.VotePollRequest{OptionIDs: []int64{public.Options[0].ID}})
	must(err)
	voters, err := polls.ListVoters(inspect, admin.ID, g.ID, public.ID, dto.ListPollVotersRequest{})
	must(err)
	if len(voters.Items) != 1 || voters.Items[0].MemberID != member.ID {
		t.Fatalf("bad public voter listing: %+v", voters)
	}
	drawReq := dto.CreateLuckyDrawRequest{Title: "Draw", DrawType: enum.LuckyDrawTypeEqual, Candidates: []dto.LuckyDrawCandidateInput{{Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"A"`)}, {Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"B"`)}}}
	draw, err := draws.Create(ctx, owner.ID, g.ID, drawReq)
	must(err)
	view, err := draws.Get(inspect, admin.ID, g.ID, draw.ID)
	must(err)
	if view.CanRun || view.CanEdit || view.CanDelete == nil || !*view.CanDelete {
		t.Fatalf("bad draw capabilities: %+v", view)
	}
	_, err = draws.Run(scope(groupadmin.DeleteDraw), admin.ID, g.ID, draw.ID)
	expectGalleryCode(t, err, "FORBIDDEN_ROLE")
	must(draws.Delete(scope(groupadmin.DeleteDraw), admin.ID, g.ID, draw.ID))
	draw, err = draws.Create(ctx, owner.ID, g.ID, drawReq)
	must(err)
	_, err = draws.Run(ctx, owner.ID, g.ID, draw.ID)
	must(err)
	expectGalleryCode(t, draws.Delete(scope(groupadmin.DeleteDraw), admin.ID, g.ID, draw.ID), "DRAW_DELETE_COMPLETED")
	item, err := checklist.CreateItem(ctx, person.ID, g.ID, dto.CreateChecklistItemRequest{Title: "Packing", Type: enum.ChecklistItemTypeGroup})
	must(err)
	_, err = checklist.SetClaim(ctx, person.ID, g.ID, item.ID, true)
	must(err)
	c, err := checklist.Get(inspect, admin.ID, g.ID, dto.GetChecklistRequest{})
	must(err)
	if c.ViewerMemberID != 0 || len(c.Items) != 1 || c.Items[0].CanClaim || c.Items[0].CanRelease || !c.Items[0].CanDelete {
		t.Fatalf("bad checklist: %+v", c)
	}
	must(checklist.DeleteItem(scope(groupadmin.DeleteChecklistItem), admin.ID, g.ID, item.ID))
	exp, err := expenses.Create(ctx, owner.ID, g.ID, dto.SaveExpenseRequest{Title: "Dinner", TotalAmountToman: 90000, SplitType: enum.ExpenseSplitTypeEqual, Shares: []dto.ExpenseShareRequest{{MemberID: ownerMember}, {MemberID: member.ID}}})
	must(err)
	invoiceKey := "expense-invoice.png"
	invoice := entity.Attachment{GroupID: &g.ID, ExpenseID: &exp.ID, UploadedByUserID: &owner.ID, Type: enum.AttachmentTypeExpenseReceipt, ObjectKey: &invoiceKey}
	must(db.Create(&invoice).Error)
	download(&invoice)
	expView, err := expenses.Get(inspect, admin.ID, g.ID, exp.ID)
	must(err)
	if expView.CanEdit || expView.CanDelete || expView.MyShareAmountToman != 0 {
		t.Fatalf("bad expense permissions: %+v", expView)
	}
	receiptKey, mime, filename, size := "receipt/admin-review.png", "image/png", "receipt.png", int64(100)
	receipt := entity.Attachment{GroupID: &g.ID, UploadedByUserID: &person.ID, Type: enum.AttachmentTypeSettlementReceipt, ObjectKey: &receiptKey, MimeType: &mime, OriginalFilename: &filename, FileSizeBytes: &size}
	must(db.Create(&receipt).Error)
	payment, err := payments.Create(ctx, person.ID, g.ID, dto.CreateSettlementRequest{ToMemberID: ownerMember, AmountToman: 20000, AttachmentIDs: []int64{receipt.ID}})
	must(err)
	if _, err := payments.Get(ctx, observer.ID, g.ID, payment.ID); err == nil {
		t.Fatal("pending receipt visible to unrelated ordinary member")
	}
	_, _, err = urls.DownloadStream(ctx, receipt.ID, &observer.ID, enum.UserRoleUser)
	expectGalleryCode(t, err, "ATTACHMENT_FORBIDDEN")
	_, _, err = urls.DownloadStream(ctx, receipt.ID, &observer.ID, enum.UserRoleAdmin)
	expectGalleryCode(t, err, "ATTACHMENT_FORBIDDEN")
	download(&receipt)
	pv, err := payments.Get(inspect, admin.ID, g.ID, payment.ID)
	must(err)
	if pv.CanConfirm || pv.CanReject || pv.CanDelete || len(pv.Attachments) != 1 || pv.Attachments[0].AccessURL == nil {
		t.Fatalf("bad payment view: %+v", pv)
	}
	otherGroup := entity.Group{Title: "Other group", CreatedByUserID: owner.ID}
	must(groups.CreateWithOwner(ctx, &otherGroup))
	wrongScope := groupadmin.WithAccess(ctx, admin.ID, otherGroup.ID, groupadmin.Read)
	inaccessible, err := attachments.FindAccessibleByIDs(wrongScope, admin.ID, []int64{receipt.ID})
	must(err)
	if len(inaccessible) != 0 {
		t.Fatal("cross-group private receipt exposed")
	}
	pl, err := payments.List(inspect, admin.ID, g.ID, dto.ListSettlementsRequest{})
	must(err)
	if pl.GroupCounts == nil || pl.GroupCounts.Pending != 1 || pl.Pagination.Total != 1 {
		t.Fatalf("bad receipt counts: %+v", pl)
	}
	fo, err := reports.Overview(inspect, admin.ID, g.ID)
	must(err)
	if fo.GroupExpensesToman != 90000 || fo.GroupReceiptCounts == nil || fo.GroupReceiptCounts.Pending != 1 || fo.CanRegisterPayments || fo.CanCreateExpenses {
		t.Fatalf("bad overview: %+v", fo)
	}
	graph, err := reports.SettlementGraph(inspect, admin.ID, g.ID)
	must(err)
	if graph.CanRegisterPayments || len(graph.Edges) == 0 {
		t.Fatalf("bad graph: %+v", graph)
	}
	plan, err := planService.Get(inspect, admin.ID, g.ID)
	must(err)
	if plan.CanManage || plan.CanUseHamyar {
		t.Fatalf("bad plan: %+v", plan)
	}
	album, err := gallery.CreateAlbum(ctx, owner.ID, g.ID, dto.CreateGalleryAlbumRequest{Title: "Images"})
	must(err)
	albums, err := gallery.ListAlbums(inspect, admin.ID, g.ID, dto.GalleryListRequest{})
	must(err)
	if albums.CanCreateAlbum || len(albums.Items) != 1 || albums.Items[0].CanEdit || albums.Items[0].CanAddMedia || !albums.Items[0].CanDelete || album.ID != albums.Items[0].ID {
		t.Fatalf("bad gallery: %+v", albums)
	}
	mediaKey := "admin-gallery.png"
	photo := entity.Attachment{GroupID: &g.ID, UploadedByUserID: &person.ID, Type: enum.AttachmentTypeGalleryImage, ObjectKey: &mediaKey, MimeType: &mime, OriginalFilename: &filename, FileSizeBytes: &size}
	must(db.Create(&photo).Error)
	_, _, err = urls.DownloadStream(ctx, photo.ID, &admin.ID, enum.UserRoleAdmin)
	expectGalleryCode(t, err, "GALLERY_FORBIDDEN")
	media := entity.GalleryMedia{GroupID: g.ID, AlbumID: album.ID, AttachmentID: photo.ID, CreatedByMemberID: member.ID, Title: "Photo"}
	must(db.Create(&media).Error)
	download(&photo)
	mediaView, err := gallery.GetMedia(inspect, admin.ID, g.ID, album.ID, media.ID)
	must(err)
	if !mediaView.CanDelete || mediaView.CanEdit || mediaView.DownloadPath != mediaView.AccessURL {
		t.Fatalf("bad gallery media: %+v", mediaView)
	}
	must(gallery.DeleteMedia(scope(groupadmin.DeleteGalleryMedia), admin.ID, g.ID, album.ID, media.ID))
	_, err = gallery.GetMedia(inspect, admin.ID, g.ID, album.ID, media.ID)
	expectGalleryCode(t, err, "GALLERY_MEDIA_NOT_FOUND")
	albumPhotoKey := "admin-album.png"
	albumPhoto := entity.Attachment{GroupID: &g.ID, UploadedByUserID: &person.ID, Type: enum.AttachmentTypeGalleryImage, ObjectKey: &albumPhotoKey, MimeType: &mime, OriginalFilename: &filename, FileSizeBytes: &size}
	must(db.Create(&albumPhoto).Error)
	must(db.Create(&entity.GalleryMedia{GroupID: g.ID, AlbumID: album.ID, AttachmentID: albumPhoto.ID, CreatedByMemberID: member.ID, Title: "Album photo"}).Error)
	beforeDelete, err := plans.Usage(ctx, g.ID)
	must(err)
	expectGalleryCode(t, gallery.DeleteAlbum(inspect, admin.ID, g.ID, album.ID), "FORBIDDEN_ROLE")
	wrongDeleteScope := groupadmin.WithAccess(ctx, admin.ID, otherGroup.ID, groupadmin.DeleteGalleryAlbum)
	expectGalleryCode(t, gallery.DeleteAlbum(wrongDeleteScope, admin.ID, otherGroup.ID, album.ID), "GALLERY_ALBUM_NOT_FOUND")
	must(gallery.DeleteAlbum(scope(groupadmin.DeleteGalleryAlbum), admin.ID, g.ID, album.ID))
	_, err = gallery.GetAlbum(inspect, admin.ID, g.ID, album.ID)
	expectGalleryCode(t, err, "GALLERY_ALBUM_NOT_FOUND")
	_, _, err = urls.DownloadStream(ctx, albumPhoto.ID, &admin.ID, enum.UserRoleAdmin)
	expectGalleryCode(t, err, "ATTACHMENT_NOT_FOUND")
	afterDelete, err := plans.Usage(ctx, g.ID)
	must(err)
	if beforeDelete.StorageUsedBytes-afterDelete.StorageUsedBytes != size {
		t.Fatalf("album deletion released %d bytes, want %d", beforeDelete.StorageUsedBytes-afterDelete.StorageUsedBytes, size)
	}
	durableKeys, err := galleryRepo.PendingDeletions(ctx, 10)
	must(err)
	if !slices.Contains(durableKeys, albumPhotoKey) {
		t.Fatal("album photo was not queued for cleanup")
	}

	archivedAlbum, err := gallery.CreateAlbum(ctx, owner.ID, g.ID, dto.CreateGalleryAlbumRequest{Title: "Keep in archive"})
	must(err)
	var coverBody bytes.Buffer
	multipartWriter := multipart.NewWriter(&coverBody)
	part, err := multipartWriter.CreateFormFile("file", "cover.png")
	must(err)
	must(png.Encode(part, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	must(multipartWriter.Close())
	uploadRequest := httptest.NewRequest("POST", "/", &coverBody)
	uploadRequest.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	must(uploadRequest.ParseMultipartForm(1 << 20))
	defer uploadRequest.MultipartForm.RemoveAll()
	coverUploader := NewAttachmentService(attachments, groups, expenseRepo, settlementRepo, users, trx, files,
		AttachmentServiceConfig{PublicURLPrefix: "https://gallery.invalid", DefaultPresignedTTL: 15 * time.Minute}, bootstrap.NewConstant(), nil)
	uploaded, err := coverUploader.Upload(scope(groupadmin.Cover), admin.ID, uploadRequest.MultipartForm.File["file"][0], dto.UploadAttachmentRequest{GroupID: &g.ID, Type: enum.AttachmentTypeGroupCover})
	must(err)
	_, err = groupService.ChangeCover(scope(groupadmin.Cover), admin.ID, enum.UserRoleAdmin, g.ID, uploaded.ID)
	must(err)
	coverKey := "admin-cover.png"
	cover := entity.Attachment{GroupID: &g.ID, UploadedByUserID: &owner.ID, Type: enum.AttachmentTypeGroupCover, ObjectKey: &coverKey, MimeType: &mime, OriginalFilename: &filename, FileSizeBytes: &size}
	must(db.Create(&cover).Error)
	_, _, err = urls.DownloadStream(ctx, cover.ID, &admin.ID, enum.UserRoleAdmin)
	expectGalleryCode(t, err, "ATTACHMENT_FORBIDDEN")
	must(db.Model(&entity.Group{}).Where("id = ?", g.ID).Update("cover_attachment_id", cover.ID).Error)
	list, err = groupService.ListAdminGroups(listScope, admin.ID, dto.AdminGroupListRequest{Search: g.Title})
	must(err)
	if len(list.Items) != 1 || list.Items[0].CoverURL == nil {
		t.Fatalf("admin list failed to resolve private cover: %+v", list)
	}
	download(&cover)
	renamed := "Renamed trip"
	_, err = groupService.Update(scope(groupadmin.ManageGroup), admin.ID, enum.UserRoleAdmin, g.ID, dto.UpdateGroupRequest{Title: &renamed})
	must(err)
	expectGalleryCode(t, groupService.RemoveMember(scope(groupadmin.ManageGroup), admin.ID, enum.UserRoleAdmin, g.ID, ownerMember), "GROUP_OWNER_CANNOT_BE_REMOVED")
	must(groupService.RemoveMember(scope(groupadmin.ManageGroup), admin.ID, enum.UserRoleAdmin, g.ID, third.ID))
	_, err = groupService.ChangeStatus(scope(groupadmin.ManageGroup), admin.ID, enum.UserRoleAdmin, g.ID, dto.ChangeGroupStatusRequest{Status: enum.GroupStatusClosed})
	must(err)
	expectGalleryCode(t, gallery.DeleteAlbum(scope(groupadmin.DeleteGalleryAlbum), admin.ID, g.ID, archivedAlbum.ID), "GALLERY_FROZEN")
	frozenAlbum, err := gallery.GetAlbum(inspect, admin.ID, g.ID, archivedAlbum.ID)
	must(err)
	if frozenAlbum.CanDelete || !frozenAlbum.IsFrozen {
		t.Fatalf("bad archived album capabilities: %+v", frozenAlbum)
	}
	download(&receipt)
	pv, err = payments.Get(inspect, admin.ID, g.ID, payment.ID)
	must(err)
	if pv.Status != enum.SettlementStatusCanceled {
		t.Fatalf("pending receipt not canceled after archive: %+v", pv)
	}
	_, err = groupService.ChangeStatus(scope(groupadmin.ManageGroup), admin.ID, enum.UserRoleAdmin, g.ID, dto.ChangeGroupStatusRequest{Status: enum.GroupStatusActive})
	expectGalleryCode(t, err, "ADMIN_GROUP_INVALID_TRANSITION")
	otherManage := groupadmin.WithAccess(ctx, admin.ID, otherGroup.ID, groupadmin.ManageGroup)
	emptyResult, err := groupService.ChangeStatus(otherManage, admin.ID, enum.UserRoleAdmin, otherGroup.ID, dto.ChangeGroupStatusRequest{Status: enum.GroupStatusSettling})
	must(err)
	if emptyResult.Status != string(enum.GroupStatusClosed) {
		t.Fatalf("debt-free group did not archive: %+v", emptyResult)
	}
	memberExists, err := groups.IsActiveMember(ctx, g.ID, admin.ID)
	must(err)
	if memberExists {
		t.Fatal("admin was added to the group")
	}
}
