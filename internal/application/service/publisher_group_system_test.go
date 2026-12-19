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

type mockAdminReportRepo struct {
	domainDB.AdminReportRepository
	updateErr error
	report    *entity.AdminReport
}

func (m *mockAdminReportRepo) FindByID(_ context.Context, id int64) (*entity.AdminReport, error) {
	if m.report != nil && m.report.ID == id {
		return m.report, nil
	}
	return nil, exception.ErrReportNotFound
}

func (m *mockAdminReportRepo) UpdateReview(_ context.Context, _ int64, status enum.ReportStatus, reviewerID int64, response string, resolvedAt *time.Time) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.report.Status = status
	m.report.ReviewedByUserID = &reviewerID
	m.report.ReviewedByUser = &entity.User{BaseEntity: entity.BaseEntity{ID: reviewerID}, Name: "Mod"}
	m.report.Response = &response
	if resolvedAt != nil && !resolvedAt.IsZero() {
		m.report.ResolvedAt = resolvedAt
	} else {
		m.report.ResolvedAt = nil
	}
	return nil
}

func (m *mockAdminReportRepo) FindByIDWithRelations(_ context.Context, _ int64) (*entity.AdminReport, error) {
	return m.report, nil
}

func TestAdminReportService_ReviewReport_Publishes(t *testing.T) {
	ctx := context.Background()
	reporterID := int64(5)
	repo := &mockAdminReportRepo{
		report: &entity.AdminReport{
			BaseEntity:     entity.BaseEntity{ID: 701},
			ReporterUserID: &reporterID,
			Reason:         enum.ReportReasonSpam,
			Status:         enum.ReportStatusPending,
		},
	}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewAdminReportService(repo, &pubTestUserRepo{}, nil, bus)
	subscribeCaptured[event.AdminReportReviewed](t, bus, nil, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	repo.updateErr = errors.New("db write error")
	if _, err := svc.ReviewReport(ctx, 701, 99, dto.ReviewReportRequest{Status: enum.ReportStatusResolved, Response: "Done"}); err == nil {
		t.Fatal("expected ReviewReport error")
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on error, got %d", len(captured))
	}

	repo.updateErr = nil
	if _, err := svc.ReviewReport(ctx, 701, 99, dto.ReviewReportRequest{Status: enum.ReportStatusResolved, Response: "Fixed"}); err != nil {
		t.Fatalf("unexpected ReviewReport error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 AdminReportReviewed event, got %d", len(captured))
	}
	ev := captured[0].ev.(event.AdminReportReviewed)
	if ev.ReportID != 701 || ev.ReviewerUserID != 99 || ev.ReviewerName != "Mod" || ev.Status != enum.ReportStatusResolved || ev.Response != "Fixed" {
		t.Fatalf("unexpected AdminReportReviewed: %+v", ev)
	}
}

type mockTokenPriceRepo struct {
	domainDB.TokenPriceRepository
	oldPrice int64
	version  int64
	updated  *entity.TokenPrice
}

func (m *mockTokenPriceRepo) UpdatePrice(_ context.Context, newPriceToman int64, expectedVersion *int64) (int64, *entity.TokenPrice, error) {
	if m.version == 0 {
		m.version = 1
	}
	if expectedVersion != nil && m.version != *expectedVersion {
		return 0, nil, exception.ErrTokenPriceConflict
	}
	if m.updated != nil && m.updated.PriceToman == newPriceToman {
		return newPriceToman, m.updated, nil
	}
	old := m.oldPrice
	m.oldPrice = newPriceToman
	m.version++
	m.updated = &entity.TokenPrice{ID: 1, PriceToman: newPriceToman, Version: m.version, UpdatedAt: time.Now().UTC()}
	return old, m.updated, nil
}

func TestTokenPriceService_UpdatePrice_PublishesOnlyWhenChanged(t *testing.T) {
	ctx := context.Background()
	repo := &mockTokenPriceRepo{oldPrice: 10000}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewTokenPriceService(repo, bus)
	subscribeCaptured[event.TokenPriceUpdated](t, bus, nil, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	if _, err := svc.UpdatePrice(ctx, 1, dto.UpdateTokenPriceRequest{PriceToman: 12000}); err != nil {
		t.Fatalf("unexpected UpdatePrice error: %v", err)
	}
	// Unchanged price should emit no second event.
	if _, err := svc.UpdatePrice(ctx, 1, dto.UpdateTokenPriceRequest{PriceToman: 12000}); err != nil {
		t.Fatalf("unexpected second UpdatePrice error: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 TokenPriceUpdated event, got %d", len(captured))
	}
	ev := captured[0].ev.(event.TokenPriceUpdated)
	if ev.OldPriceToman != 10000 || ev.NewPriceToman != 12000 || ev.AdminUserID != 1 {
		t.Fatalf("unexpected TokenPriceUpdated: %+v", ev)
	}
}

func TestTokenPriceService_UpdatePrice_OptimisticConcurrencyConflict(t *testing.T) {
	ctx := context.Background()
	repo := &mockTokenPriceRepo{oldPrice: 10000, version: 1}
	svc := NewTokenPriceService(repo, newSyncBus())

	v1 := int64(1)
	res, err := svc.UpdatePrice(ctx, 1, dto.UpdateTokenPriceRequest{PriceToman: 12000, Version: &v1})
	if err != nil {
		t.Fatalf("expected v1 update to succeed, got: %v", err)
	}
	if res.Version != 2 {
		t.Fatalf("expected Version=2, got %d", res.Version)
	}

	// Second update still using stale v1 must fail with ErrTokenPriceConflict.
	_, err = svc.UpdatePrice(ctx, 1, dto.UpdateTokenPriceRequest{PriceToman: 13000, Version: &v1})
	if !errors.Is(err, exception.ErrTokenPriceConflict) {
		t.Fatalf("expected ErrTokenPriceConflict, got: %v", err)
	}
}

type mockGroupRepo struct {
	domainDB.GroupRepository
	group   *entity.Group
	members []entity.GroupMember
	member  *entity.GroupMember
	kickErr error
}

func (m *mockGroupRepo) FindByID(_ context.Context, _ int64) (*entity.Group, int64, error) {
	return m.group, int64(len(m.members)), nil
}

func (m *mockGroupRepo) FindActiveMemberByID(_ context.Context, _, _ int64) (*entity.GroupMember, error) {
	return m.member, nil
}

func (m *mockGroupRepo) SetMemberInactiveByID(_ context.Context, _, _ int64) error {
	return m.kickErr
}

func (m *mockGroupRepo) SetMemberInactive(_ context.Context, _, _ int64) error {
	return nil
}

func (m *mockGroupRepo) ListActiveMembers(_ context.Context, _ int64) ([]entity.GroupMember, error) {
	return m.members, nil
}

func TestGroupService_KickAndLeave_Publishes(t *testing.T) {
	ctx := context.Background()
	repo := &mockGroupRepo{
		group:  &entity.Group{BaseEntity: entity.BaseEntity{ID: 8}, Title: "Mountain Club", CreatedByUserID: 1, Status: enum.GroupStatusActive},
		member: &entity.GroupMember{ID: 22, GroupID: 8, UserID: 30, Status: enum.GroupMemberStatusActive},
	}
	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewGroupService(repo, nil, pubTestURLResolver{}, nil, nil, bus)
	subscribeCaptured[event.GroupMemberLeft](t, bus, nil, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	if err := svc.RemoveMember(ctx, 1, enum.UserRoleUser, 8, 22); err != nil {
		t.Fatalf("unexpected RemoveMember error: %v", err)
	}
	if err := svc.LeaveGroup(ctx, 20, 8); err != nil {
		t.Fatalf("unexpected LeaveGroup error: %v", err)
	}

	if len(captured) != 2 {
		t.Fatalf("expected 2 GroupMemberLeft events, got %d", len(captured))
	}
	kicked := captured[0].ev.(event.GroupMemberLeft)
	left := captured[1].ev.(event.GroupMemberLeft)
	if kicked.Reason != "kicked" || kicked.ActorUserID != 1 || kicked.TargetUserID != 30 {
		t.Fatalf("unexpected kicked event: %+v", kicked)
	}
	if left.Reason != "left" || left.ActorUserID != 20 || left.TargetUserID != 20 {
		t.Fatalf("unexpected left event: %+v", left)
	}
}

type mockInviteRepo struct {
	domainDB.InviteRepository
	link       *entity.LinkInvite
	directResp *entity.DirectInvite
}

func (m *mockInviteRepo) CreateDirect(_ context.Context, invite *entity.DirectInvite, _ time.Duration) error {
	invite.ID = 801
	invite.CreatedAt = time.Now().UTC()
	return nil
}

func (m *mockInviteRepo) RespondDirect(_ context.Context, _, _ int64, _ bool) (*entity.DirectInvite, error) {
	return m.directResp, nil
}

func (m *mockInviteRepo) FindLinkByTokenHash(_ context.Context, _ string) (*entity.LinkInvite, error) {
	return m.link, nil
}

func (m *mockInviteRepo) JoinGroupWithLink(_ context.Context, _, _ int64) (int64, error) {
	return m.link.GroupID, nil
}

type mockHasher struct{}

func (mockHasher) Hash(pw string) (string, error) { return "hashed:" + pw, nil }
func (mockHasher) Compare(_, _ string) error      { return nil }

func TestInviteService_DirectAndLink_Publishes(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	group := &entity.Group{BaseEntity: entity.BaseEntity{ID: 3}, Title: "Shiraz Trip", CreatedByUserID: 1, Status: enum.GroupStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "Nazanin", Status: enum.UserStatusActive},
	}}
	groups := &mockGroupRepo{
		group: group,
		members: []entity.GroupMember{
			{ID: 10, GroupID: 3, UserID: 2, Status: enum.GroupMemberStatusActive, JoinedAt: now, User: users.users[2]},
		},
	}
	friends := &mockFriendshipRepo{
		byPair: &entity.Friendship{RequesterUserID: 1, ReceiverUserID: 2, Status: enum.FriendshipStatusAccepted},
	}
	invites := &mockInviteRepo{
		link: &entity.LinkInvite{ID: 91, GroupID: 3, PasswordHash: "h"},
		directResp: &entity.DirectInvite{
			ID:          801,
			GroupID:     3,
			Status:      enum.DirectInviteStatusAccepted,
			RespondedAt: &now,
			Group:       group,
			Recipient:   users.users[2],
		},
	}

	bus := newSyncBus()
	var captured []capturedPubEvent
	svc := NewInviteService(groups, invites, friends, users, mockHasher{}, "secret-key", 24*time.Hour, bus)
	subscribeCaptured[event.GroupInviteSent](t, bus, nil, &captured)
	subscribeCaptured[event.GroupMemberJoined](t, bus, nil, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	sendRes, err := svc.SendDirect(ctx, 1, enum.UserRoleUser, dto.CreateDirectInviteRequest{GroupID: 3, UserIDs: []int64{2}})
	if err != nil || len(sendRes) != 1 || !sendRes[0].Success {
		t.Fatalf("unexpected SendDirect result=%+v err=%v", sendRes, err)
	}
	if _, err := svc.RespondToDirect(ctx, 2, 801, string(enum.DirectInviteStatusAccepted)); err != nil {
		t.Fatalf("unexpected RespondToDirect accept error: %v", err)
	}
	// Rejected direct invite must not emit GroupMemberJoined.
	invites.directResp.Status = enum.DirectInviteStatusRejected
	if _, err := svc.RespondToDirect(ctx, 2, 801, string(enum.DirectInviteStatusRejected)); err != nil {
		t.Fatalf("unexpected RespondToDirect reject error: %v", err)
	}
	if _, err := svc.JoinByLink(ctx, 2, "tok-123", "pass"); err != nil {
		t.Fatalf("unexpected JoinByLink error: %v", err)
	}

	if len(captured) != 3 {
		t.Fatalf("expected 3 events (1 invite + 2 joins), got %d", len(captured))
	}
	invEv := captured[0].ev.(event.GroupInviteSent)
	directJoin := captured[1].ev.(event.GroupMemberJoined)
	linkJoin := captured[2].ev.(event.GroupMemberJoined)
	if invEv.InviteID != 801 || invEv.RecipientUserID != 2 {
		t.Fatalf("unexpected GroupInviteSent: %+v", invEv)
	}
	if directJoin.Source != "direct_invite" || directJoin.UserName != "Nazanin" {
		t.Fatalf("unexpected direct GroupMemberJoined: %+v", directJoin)
	}
	if linkJoin.Source != "link_invite" || linkJoin.UserID != 2 {
		t.Fatalf("unexpected link GroupMemberJoined: %+v", linkJoin)
	}
}
