package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type testAdminReportRepo struct {
	domainDB.AdminReportRepository
	nextID             int64
	reports            map[int64]*entity.AdminReport
	users              map[int64]*entity.User
	groups             map[int64]*entity.Group
	lastResolvedAtSeen **time.Time
	lastFilter         domainDB.ReportFilter
}

func newTestAdminReportRepo(users map[int64]*entity.User, groups map[int64]*entity.Group) *testAdminReportRepo {
	return &testAdminReportRepo{
		nextID:  1,
		reports: make(map[int64]*entity.AdminReport),
		users:   users,
		groups:  groups,
	}
}

func (r *testAdminReportRepo) hydrate(src *entity.AdminReport) *entity.AdminReport {
	cp := *src
	if cp.ReporterUserID != nil {
		cp.ReporterUser = r.users[*cp.ReporterUserID]
	}
	if cp.ReportedUserID != nil {
		cp.ReportedUser = r.users[*cp.ReportedUserID]
	}
	if cp.ReportedGroupID != nil {
		cp.ReportedGroup = r.groups[*cp.ReportedGroupID]
	}
	if cp.ReviewedByUserID != nil {
		cp.ReviewedByUser = r.users[*cp.ReviewedByUserID]
	}
	return &cp
}

func (r *testAdminReportRepo) Create(_ context.Context, report *entity.AdminReport) error {
	now := time.Now().UTC()
	report.ID = r.nextID
	r.nextID++
	report.CreatedAt = now
	report.UpdatedAt = now
	cp := *report
	r.reports[report.ID] = &cp
	return nil
}

func (r *testAdminReportRepo) FindByID(_ context.Context, id int64) (*entity.AdminReport, error) {
	rep, ok := r.reports[id]
	if !ok {
		return nil, exception.ErrReportNotFound
	}
	cp := *rep
	return &cp, nil
}

func (r *testAdminReportRepo) FindByIDWithRelations(_ context.Context, id int64) (*entity.AdminReport, error) {
	rep, ok := r.reports[id]
	if !ok {
		return nil, exception.ErrReportNotFound
	}
	return r.hydrate(rep), nil
}

func (r *testAdminReportRepo) FindByReporter(_ context.Context, reporterUserID int64, _, _ int) ([]*entity.AdminReport, int64, error) {
	var out []*entity.AdminReport
	for _, rep := range r.reports {
		if rep.ReporterUserID != nil && *rep.ReporterUserID == reporterUserID {
			out = append(out, r.hydrate(rep))
		}
	}
	return out, int64(len(out)), nil
}

func (r *testAdminReportRepo) FindAll(_ context.Context, filter domainDB.ReportFilter, _, _ int) ([]*entity.AdminReport, int64, error) {
	r.lastFilter = filter
	var out []*entity.AdminReport
	for _, rep := range r.reports {
		out = append(out, r.hydrate(rep))
	}
	return out, int64(len(out)), nil
}

func (r *testAdminReportRepo) Update(_ context.Context, report *entity.AdminReport) error {
	if _, ok := r.reports[report.ID]; !ok {
		return exception.ErrReportNotFound
	}
	cp := *report
	cp.UpdatedAt = time.Now().UTC()
	r.reports[report.ID] = &cp
	return nil
}

func (r *testAdminReportRepo) UpdateReview(_ context.Context, id int64, status enum.ReportStatus, reviewerID int64, response string, resolvedAt *time.Time) error {
	rep, ok := r.reports[id]
	if !ok {
		return exception.ErrReportNotFound
	}
	r.lastResolvedAtSeen = &resolvedAt
	rep.Status = status
	rep.ReviewedByUserID = &reviewerID
	resp := response
	rep.Response = &resp
	rep.ResolvedAt = resolvedAt
	rep.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *testAdminReportRepo) DeleteByID(_ context.Context, id int64) error {
	if _, ok := r.reports[id]; !ok {
		return exception.ErrReportNotFound
	}
	delete(r.reports, id)
	return nil
}

type testReportUserRepo struct {
	domainDB.UserRepository
	users map[int64]*entity.User
}

func (r *testReportUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := r.users[id]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *testReportUserRepo) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := r.users[id]
	return ok, nil
}

type testReportGroupRepo struct {
	domainDB.GroupRepository
	groups map[int64]*entity.Group
}

func (r *testReportGroupRepo) ExistsByID(_ context.Context, id int64) (bool, error) {
	g, ok := r.groups[id]
	return ok && !g.DeletedAt.Valid, nil
}

func newAdminReportServiceTestHarness(t *testing.T) (*adminReportService, *testAdminReportRepo) {
	t.Helper()
	users := map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Active Reporter", Status: enum.UserStatusActive},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "Reported User", Status: enum.UserStatusActive},
		3: {BaseEntity: entity.BaseEntity{ID: 3}, Name: "Inactive User", Status: enum.UserStatusInactive},
		9: {BaseEntity: entity.BaseEntity{ID: 9}, Name: "Moderator", Status: enum.UserStatusActive, SystemRole: enum.UserRoleAdmin},
	}
	groups := map[int64]*entity.Group{
		10: {BaseEntity: entity.BaseEntity{ID: 10}, Title: "North Trip", Status: enum.GroupStatusActive},
	}
	reportRepo := newTestAdminReportRepo(users, groups)
	userRepo := &testReportUserRepo{users: users}
	groupRepo := &testReportGroupRepo{groups: groups}
	bus := newSyncBus()
	var captured []capturedPubEvent
	subscribeCaptured[event.AdminReportReviewed](t, bus, nil, &captured)
	svc := NewAdminReportService(reportRepo, userRepo, groupRepo, bus).(*adminReportService)
	return svc, reportRepo
}

func TestAdminReportService_CreateReport_ValidationAndGroupTarget(t *testing.T) {
	ctx := context.Background()
	svc, _ := newAdminReportServiceTestHarness(t)

	missingUser := int64(888)
	missingGroup := int64(999)
	groupID := int64(10)
	userID := int64(2)
	selfID := int64(1)

	if _, err := svc.CreateReport(ctx, 3, dto.CreateReportRequest{
		ReportedUserID: &userID,
		Reason:         enum.ReportReasonSpam,
		Description:    "Valid description text",
	}); !errors.Is(err, exception.ErrUserInactive) {
		t.Fatalf("expected ErrUserInactive, got %v", err)
	}

	if _, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedUserID: &userID,
		Reason:         enum.ReportReasonSpam,
		Description:    "     ",
	}); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for whitespace description, got %v", err)
	}

	if _, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		Reason:      enum.ReportReasonSpam,
		Description: "Valid description text",
	}); !errors.Is(err, exception.ErrReportTargetRequired) {
		t.Fatalf("expected ErrReportTargetRequired, got %v", err)
	}

	if _, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedUserID: &selfID,
		Reason:         enum.ReportReasonHarassment,
		Description:    "Valid description text",
	}); !errors.Is(err, exception.ErrReportSelfForbidden) {
		t.Fatalf("expected ErrReportSelfForbidden, got %v", err)
	}

	if _, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedUserID: &missingUser,
		Reason:         enum.ReportReasonSpam,
		Description:    "User does not exist",
	}); !errors.Is(err, exception.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	if _, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedGroupID: &missingGroup,
		Reason:          enum.ReportReasonFraud,
		Description:     "Group does not exist",
	}); !errors.Is(err, exception.ErrGroupNotFound) {
		t.Fatalf("expected ErrGroupNotFound, got %v", err)
	}

	res, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedUserID:  &userID,
		ReportedGroupID: &groupID,
		Reason:          enum.ReportReasonSpam,
		Description:     "  Group and user spam report  ",
	})
	if err != nil {
		t.Fatalf("unexpected CreateReport error: %v", err)
	}
	if res.Description != "Group and user spam report" {
		t.Fatalf("expected trimmed description, got %q", res.Description)
	}
	if res.ReportedGroup == nil || res.ReportedGroup.ID != 10 || res.ReportedGroup.Title != "North Trip" {
		t.Fatalf("expected ReportedGroup summary, got %+v", res.ReportedGroup)
	}
	if res.ReportedUser == nil || res.ReportedUser.ID != 2 || res.ReporterUser == nil || res.ReporterUser.ID != 1 {
		t.Fatalf("expected preloaded reporter/reported user summaries, got reporter=%+v reported=%+v", res.ReporterUser, res.ReportedUser)
	}
}

func TestAdminReportService_UserOperations_ActiveAndStateChecks(t *testing.T) {
	ctx := context.Background()
	svc, _ := newAdminReportServiceTestHarness(t)
	groupID := int64(10)

	created, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedGroupID: &groupID,
		Reason:          enum.ReportReasonOther,
		Description:     "Initial report text",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	if _, err := svc.ListMyReports(ctx, 3, 1, 20); !errors.Is(err, exception.ErrUserInactive) {
		t.Fatalf("expected ErrUserInactive on ListMyReports, got %v", err)
	}
	if _, err := svc.GetReportByID(ctx, created.ID, 3, enum.UserRoleUser); !errors.Is(err, exception.ErrUserInactive) {
		t.Fatalf("expected ErrUserInactive on GetReportByID, got %v", err)
	}
	if err := svc.CancelMyReport(ctx, created.ID, 3); !errors.Is(err, exception.ErrUserInactive) {
		t.Fatalf("expected ErrUserInactive on CancelMyReport, got %v", err)
	}
	if _, err := svc.GetReportByID(ctx, created.ID, 0, enum.UserRoleAdmin); err != nil {
		t.Fatalf("expected admin GetReportByID with id=0 to succeed, got %v", err)
	}
	if _, err := svc.GetReportByID(ctx, created.ID, 2, enum.UserRoleUser); !errors.Is(err, exception.ErrForbiddenRole) {
		t.Fatalf("expected ErrForbiddenRole for non-owner, got %v", err)
	}

	blank := "    "
	if _, err := svc.UpdateMyPendingReport(ctx, created.ID, 1, dto.UpdateReportRequest{Description: &blank}); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for blank description update, got %v", err)
	}

	if _, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusUnderReview,
		Response: "Under review now",
	}); err != nil {
		t.Fatalf("review failed: %v", err)
	}

	newDesc := "Updated too late"
	if _, err := svc.UpdateMyPendingReport(ctx, created.ID, 1, dto.UpdateReportRequest{Description: &newDesc}); !errors.Is(err, exception.ErrReportAlreadyResolved) {
		t.Fatalf("expected ErrReportAlreadyResolved on non-pending update, got %v", err)
	}
	if err := svc.CancelMyReport(ctx, created.ID, 1); !errors.Is(err, exception.ErrReportAlreadyResolved) {
		t.Fatalf("expected ErrReportAlreadyResolved on non-pending cancel, got %v", err)
	}

	cancelable, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedGroupID: &groupID,
		Reason:          enum.ReportReasonSpam,
		Description:     "Pending report to cancel",
	})
	if err != nil {
		t.Fatalf("create cancelable failed: %v", err)
	}
	if err := svc.CancelMyReport(ctx, cancelable.ID, 1); err != nil {
		t.Fatalf("expected pending CancelMyReport to succeed, got %v", err)
	}
}

func TestAdminReportService_ReviewReport_StatusAndResolvedAt(t *testing.T) {
	ctx := context.Background()
	svc, repo := newAdminReportServiceTestHarness(t)
	groupID := int64(10)

	created, err := svc.CreateReport(ctx, 1, dto.CreateReportRequest{
		ReportedGroupID: &groupID,
		Reason:          enum.ReportReasonSpam,
		Description:     "Spam group messages",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	if _, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusPending,
		Response: "Back to pending",
	}); !errors.Is(err, exception.ErrInvalidReportStatus) {
		t.Fatalf("expected ErrInvalidReportStatus for PENDING, got %v", err)
	}

	if _, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusUnderReview,
		Response: " ",
	}); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for blank response, got %v", err)
	}

	if _, err := svc.ReviewReport(ctx, 9999, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusResolved,
		Response: "Missing report",
	}); !errors.Is(err, exception.ErrReportNotFound) {
		t.Fatalf("expected ErrReportNotFound for missing id, got %v", err)
	}

	underReview, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusUnderReview,
		Response: "Investigating",
	})
	if err != nil {
		t.Fatalf("UNDER_REVIEW failed: %v", err)
	}
	if underReview.ResolvedAt != nil {
		t.Fatalf("expected nil ResolvedAt for UNDER_REVIEW, got %v", underReview.ResolvedAt)
	}
	if repo.lastResolvedAtSeen == nil || *repo.lastResolvedAtSeen != nil {
		t.Fatalf("expected UpdateReview to receive nil resolvedAt on UNDER_REVIEW")
	}

	resolved, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusResolved,
		Response: "Action taken",
	})
	if err != nil {
		t.Fatalf("RESOLVED failed: %v", err)
	}
	if resolved.ResolvedAt == nil || resolved.ResolvedAt.IsZero() {
		t.Fatalf("expected non-zero ResolvedAt for RESOLVED, got %v", resolved.ResolvedAt)
	}

	if _, err := svc.ReviewReport(ctx, created.ID, 9, dto.ReviewReportRequest{
		Status:   enum.ReportStatusRejected,
		Response: "Second review",
	}); !errors.Is(err, exception.ErrReportAlreadyResolved) {
		t.Fatalf("expected ErrReportAlreadyResolved on already terminal report, got %v", err)
	}
}
