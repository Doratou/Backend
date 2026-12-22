package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
)

func TestAdminReportWorkflowIntegration(t *testing.T) {
	db := localMigratedTestDB(t, "DORATOU_ADMIN_REPORT_TEST_ADMIN_URL")
	ctx := context.Background()
	d := &database.PostgresDatabase{DB: db}
	reportRepo := pg.NewAdminReportRepository(d)
	users, groups, friends := pg.NewUserRepository(d), pg.NewGroupRepository(d), pg.NewFriendshipRepository(d)
	svc := NewAdminReportService(reportRepo, users, groups, friends, nil, nil)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	reporter := entity.User{Name: "Reporter"}
	former := entity.User{Name: "Former member"}
	friend := entity.User{Name: "Accepted friend"}
	other := entity.User{Name: "Unrelated user"}
	a1 := entity.User{Name: "First admin", SystemRole: enum.UserRoleAdmin}
	a2 := entity.User{Name: "Second admin", SystemRole: enum.UserRoleAdmin}
	for _, u := range []*entity.User{&reporter, &former, &friend, &other, &a1, &a2} {
		must(users.Create(ctx, u))
	}
	history := entity.Group{Title: "Archived trip", CreatedByUserID: reporter.ID}
	must(groups.CreateWithOwner(ctx, &history))
	member := entity.GroupMember{GroupID: history.ID, UserID: former.ID, Status: enum.GroupMemberStatusActive}
	must(db.Create(&member).Error)
	must(groups.SetMemberInactiveByID(ctx, history.ID, member.ID))
	must(groups.SetStatus(ctx, history.ID, enum.GroupStatusSettling))
	must(groups.SetStatus(ctx, history.ID, enum.GroupStatusClosed))
	unrelated := entity.Group{Title: "Other trip", CreatedByUserID: other.ID}
	must(groups.CreateWithOwner(ctx, &unrelated))
	must(friends.Create(ctx, &entity.Friendship{
		RequesterUserID: reporter.ID, ReceiverUserID: friend.ID, Status: enum.FriendshipStatusAccepted,
	}))

	targets, err := svc.ListTargetGroups(ctx, reporter.ID, 1, 20)
	must(err)
	if len(targets.Items) != 1 || targets.Items[0].ID != history.ID || targets.Items[0].Status != enum.GroupStatusClosed {
		t.Fatalf("unexpected reportable groups: %+v", targets)
	}
	members, err := svc.ListTargetMembers(ctx, reporter.ID, history.ID, 1, 20)
	must(err)
	if len(members.Items) != 1 || members.Items[0].UserID != former.ID || !members.Items[0].IsFormerMember {
		t.Fatalf("unexpected reportable members: %+v", members)
	}
	_, err = svc.ListTargetMembers(ctx, other.ID, history.ID, 1, 20)
	expectGalleryCode(t, err, "REPORT_TARGET_FORBIDDEN")
	_, err = svc.CreateReport(ctx, reporter.ID, dto.CreateReportRequest{Type: enum.ReportTypeUser, ReportedUserID: &other.ID, Reason: enum.ReportReasonSpam, Description: "Report stranger"})
	expectGalleryCode(t, err, "REPORT_TARGET_FORBIDDEN")
	_, err = svc.CreateReport(ctx, reporter.ID, dto.CreateReportRequest{Type: enum.ReportTypeUser, ReportedUserID: &friend.ID, ReportedGroupID: &history.ID, Reason: enum.ReportReasonSpam, Description: "Friend is outside selected group"})
	expectGalleryCode(t, err, "REPORT_TARGET_FORBIDDEN")
	_, err = svc.CreateReport(ctx, reporter.ID, dto.CreateReportRequest{Type: enum.ReportTypeGroup, ReportedGroupID: &unrelated.ID, Reason: enum.ReportReasonSpam, Description: "Group without membership"})
	expectGalleryCode(t, err, "REPORT_TARGET_FORBIDDEN")

	_, err = svc.CreateReport(ctx, reporter.ID, dto.CreateReportRequest{Type: enum.ReportTypeUser, ReportedUserID: &friend.ID, Reason: enum.ReportReasonSpam, Description: "Accepted friend report"})
	must(err)
	file := testReportScreenshot(t, true)
	groupReport, err := svc.CreateReport(ctx, reporter.ID, dto.CreateReportRequest{Type: enum.ReportTypeGroup, ReportedGroupID: &history.ID, Reason: enum.ReportReasonPrivacyViolation, Description: "Archived group report", Screenshot: file})
	must(err)
	if groupReport.Status != enum.ReportStatusPending || !groupReport.CanEdit || groupReport.Screenshot == nil || groupReport.Screenshot.SizeBytes != file.Size {
		t.Fatalf("unexpected initial report: %+v", groupReport)
	}
	data, err := svc.GetScreenshot(ctx, groupReport.ID, reporter.ID, enum.UserRoleUser)
	must(err)
	if len(data.Content) == 0 || data.MIMEType != "image/png" {
		t.Fatalf("expected private PNG data")
	}
	_, err = svc.GetScreenshot(ctx, groupReport.ID, other.ID, enum.UserRoleUser)
	expectGalleryCode(t, err, "FORBIDDEN_ROLE")
	_, err = svc.GetScreenshot(ctx, groupReport.ID, a1.ID, enum.UserRoleAdmin)
	must(err)
	updated, err := svc.UpdateMyPendingReport(ctx, groupReport.ID, reporter.ID, dto.UpdateReportRequest{RemoveScreenshot: true})
	must(err)
	if updated.Screenshot != nil {
		t.Fatal("screenshot still visible after removal")
	}
	_, err = svc.GetScreenshot(ctx, groupReport.ID, reporter.ID, enum.UserRoleUser)
	expectGalleryCode(t, err, "REPORT_SCREENSHOT_NOT_FOUND")

	req := dto.CreateReportRequest{Type: enum.ReportTypeUser, ReportedUserID: &former.ID, ReportedGroupID: &history.ID, Reason: enum.ReportReasonHarassment, Description: "Report a former member"}
	candidate := make(chan error, 2)
	for range 2 {
		go func() { _, err := svc.CreateReport(ctx, reporter.ID, req); candidate <- err }()
	}
	first, second := <-candidate, <-candidate
	if first == nil {
		first, second = second, first
	}
	must(second)
	expectGalleryCode(t, first, "REPORT_ALREADY_PENDING")
	req.ReportedGroupID = nil
	_, err = svc.CreateReport(ctx, reporter.ID, req)
	expectGalleryCode(t, err, "REPORT_ALREADY_PENDING")

	tech := dto.CreateReportRequest{Type: enum.ReportTypeTechnical, Description: "The expense form does not submit", Screenshot: testReportScreenshot(t, false)}
	_, err = svc.CreateReport(ctx, reporter.ID, tech)
	expectGalleryCode(t, err, "INVALID_FILE_TYPE")
	tech.Screenshot = file
	ticket, err := svc.CreateReport(ctx, reporter.ID, tech)
	must(err)
	tech.Description = "  THE EXPENSE FORM DOES NOT SUBMIT  "
	_, err = svc.CreateReport(ctx, reporter.ID, tech)
	expectGalleryCode(t, err, "REPORT_ALREADY_PENDING")
	tech.Description = "Gallery thumbnails fail to appear"
	_, err = svc.CreateReport(ctx, reporter.ID, tech)
	must(err)
	my, err := svc.ListMyReports(ctx, reporter.ID, 1, 2)
	must(err)
	if len(my.Items) != 2 || my.Total != 5 || my.PendingTotal == nil || *my.PendingTotal != 5 {
		t.Fatalf("unexpected list counts: %+v", my)
	}
	pending, resolved := enum.ReportStatusPending, enum.ReportStatusResolved
	days := 7
	typed := enum.ReportTypeTechnical
	list, err := svc.ListReports(ctx, dto.ReportFilterRequest{Type: &typed, Status: &pending, ID: &ticket.ID, RecentDays: &days, OrderBy: "resolved_at"})
	must(err)
	if len(list.Items) != 1 || list.Items[0].ID != ticket.ID {
		t.Fatalf("unexpected admin filters: %+v", list)
	}
	if err := db.Model(&entity.AdminReport{}).Where("id = ?", ticket.ID).Update("status", "UNKNOWN").Error; err == nil {
		t.Fatal("database accepted an unknown report state")
	}

	confirmed := make(chan error, 2)
	for _, id := range []int64{a1.ID, a2.ID} {
		go func() {
			_, err := svc.ReviewReport(ctx, ticket.ID, id, dto.ReviewReportRequest{Status: resolved, Response: fmt.Sprintf("Resolution by admin %d", id)})
			confirmed <- err
		}()
	}
	first, second = <-confirmed, <-confirmed
	if first == nil {
		first, second = second, first
	}
	must(second)
	expectGalleryCode(t, first, "REPORT_ALREADY_RESOLVED")
	stats, err := svc.GetReportStats(ctx)
	must(err)
	if len(stats.ByStatus) != 2 || stats.ByStatus[pending] != 4 || stats.ByStatus[resolved] != 1 {
		t.Fatalf("unexpected status counts: %+v", stats)
	}
	result, err := svc.GetReportByID(ctx, ticket.ID, reporter.ID, enum.UserRoleUser)
	must(err)
	if result.Status != resolved || result.CanEdit || result.CanDelete || result.ResolvedAt == nil || result.Response == nil {
		t.Fatalf("unexpected resolved ticket: %+v", result)
	}
	_, err = svc.ReviewReport(ctx, ticket.ID, a1.ID, dto.ReviewReportRequest{Status: pending, Response: "Reopen this ticket"})
	expectGalleryCode(t, err, "INVALID_REPORT_STATUS")
	expectGalleryCode(t, svc.CancelMyReport(ctx, ticket.ID, reporter.ID), "REPORT_ALREADY_RESOLVED")
	_, err = svc.UpdateMyPendingReport(ctx, ticket.ID, reporter.ID, dto.UpdateReportRequest{RemoveScreenshot: true})
	expectGalleryCode(t, err, "REPORT_ALREADY_RESOLVED")
	must(svc.HardDeleteReport(ctx, ticket.ID))
	var remaining int64
	must(db.Model(&entity.ReportScreenshot{}).Where("report_id = ?", ticket.ID).Count(&remaining).Error)
	if remaining != 0 {
		t.Fatal("permanently deleted report still has a screenshot")
	}
}

func testReportScreenshot(t *testing.T, valid bool) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("screenshot", "screen.png")
	if err != nil {
		t.Fatal(err)
	}
	if valid {
		err = png.Encode(part, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	} else {
		_, err = part.Write([]byte("not an image"))
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = req.MultipartForm.RemoveAll() })
	return req.MultipartForm.File["screenshot"][0]
}
