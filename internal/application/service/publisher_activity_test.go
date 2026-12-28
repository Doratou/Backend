package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type mockPollRepo struct {
	domainDB.PollRepository
	group     *entity.Group
	member    *entity.GroupMember
	poll      *entity.Poll
	summaries map[int64]domainDB.PollVoteSummary
}

func (m *mockPollRepo) FindGroupByID(_ context.Context, _ int64) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockPollRepo) FindActiveMemberByUserID(_ context.Context, _, _ int64) (*entity.GroupMember, error) {
	return m.member, nil
}

func (m *mockPollRepo) CreateWithOptions(_ context.Context, poll *entity.Poll) error {
	poll.ID = 201
	poll.CreatedAt = time.Now().UTC()
	for i, opt := range poll.Options {
		opt.ID = int64(10 + i)
		opt.PollID = poll.ID
	}
	m.poll = poll
	return nil
}

func (m *mockPollRepo) FindByID(_ context.Context, _, _ int64) (*entity.Poll, error) {
	return m.poll, nil
}

func (m *mockPollRepo) Close(_ context.Context, poll *entity.Poll, _ enum.PollStatus) error {
	now := time.Now().UTC()
	poll.Status = enum.PollStatusInactive
	poll.ClosedAt = &now
	return nil
}

func (m *mockPollRepo) FindVoteSummaries(_ context.Context, _, _ int64, _ []int64) (map[int64]domainDB.PollVoteSummary, error) {
	return m.summaries, nil
}

func (m *mockPollRepo) ReplaceVotes(_ context.Context, pollID, memberID int64, optionIDs []int64) ([]*entity.PollVote, error) {
	votes := make([]*entity.PollVote, 0, len(optionIDs))
	for i, optionID := range optionIDs {
		votes = append(votes, &entity.PollVote{
			BaseEntity: entity.BaseEntity{ID: int64(300 + i)},
			PollID:     pollID,
			MemberID:   memberID,
			OptionID:   optionID,
		})
	}
	return votes, nil
}

func TestPollService_PublishesCreatedAndClosedPostCommit(t *testing.T) {
	ctx := context.Background()
	user := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Nima", Status: enum.UserStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{1: user}}
	repo := &mockPollRepo{
		group:  &entity.Group{BaseEntity: entity.BaseEntity{ID: 9}, Title: "Campus", Status: enum.GroupStatusActive},
		member: &entity.GroupMember{ID: 31, GroupID: 9, UserID: 1, Status: enum.GroupMemberStatusActive, User: user},
	}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewPollService(repo, users, trx, bus)
	subscribeCaptured[event.PollCreated](t, bus, trx, &captured)
	subscribeCaptured[event.PollVoted](t, bus, trx, &captured)
	subscribeCaptured[event.PollClosed](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	req := dto.CreatePollRequest{
		Question:   "Dinner?",
		Visibility: enum.PollVisibilityPublic,
		Options:    []string{"Pizza", "Burger"},
	}
	trx.commitErr = errSimulatedCommit
	if _, err := svc.Create(ctx, 1, 9, req); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("expected 0 events on Create rollback, got %d", len(captured))
	}

	trx.commitErr = nil
	createdRes, err := svc.Create(ctx, 1, 9, req)
	if err != nil {
		t.Fatalf("unexpected Create error: %v", err)
	}
	if createdRes.ID != 201 || len(captured) != 1 {
		t.Fatalf("expected 1 PollCreated event, got res=%+v len=%d", createdRes, len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	pCreated := captured[0].ev.(event.PollCreated)
	if pCreated.PollID != 201 || pCreated.CreatorName != "Nima" || len(pCreated.Options) != 2 {
		t.Fatalf("unexpected PollCreated: %+v", pCreated)
	}

	repo.summaries = map[int64]domainDB.PollVoteSummary{
		201: {
			OptionCounts: map[int64]int64{10: 3, 11: 1},
			TotalVoters:  4,
		},
	}
	if _, err := svc.Vote(ctx, 1, 9, 201, dto.VotePollRequest{OptionIDs: []int64{10}}); err != nil {
		t.Fatalf("unexpected Vote error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 events after Vote, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[1])
	pVoted := captured[1].ev.(event.PollVoted)
	if pVoted.PollID != 201 || pVoted.VoterUserID != 1 || len(pVoted.OptionIDs) != 1 || pVoted.OptionIDs[0] != 10 {
		t.Fatalf("unexpected PollVoted: %+v", pVoted)
	}

	if _, err := svc.Close(ctx, 1, 9, 201); err != nil {
		t.Fatalf("unexpected Close error: %v", err)
	}
	if len(captured) != 3 {
		t.Fatalf("expected 3 events after Close, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[2])
	pClosed := captured[2].ev.(event.PollClosed)
	if pClosed.PollID != 201 || pClosed.TotalVotes != 4 || len(pClosed.WinningOptions) != 1 || pClosed.WinningOptions[0].Text != "Pizza" {
		t.Fatalf("unexpected PollClosed: %+v", pClosed)
	}
}

type mockLuckyDrawRepo struct {
	domainDB.LuckyDrawRepository
	group  *entity.Group
	member *entity.GroupMember
	draw   *entity.LuckyDraw
}

func (m *mockLuckyDrawRepo) FindGroupByID(_ context.Context, _ int64) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockLuckyDrawRepo) FindActiveMemberByUserID(_ context.Context, _, _ int64) (*entity.GroupMember, error) {
	return m.member, nil
}

func (m *mockLuckyDrawRepo) Create(_ context.Context, draw *entity.LuckyDraw) error {
	draw.ID = 301
	draw.CreatedAt = time.Now().UTC()
	m.draw = draw
	return nil
}

func (m *mockLuckyDrawRepo) FindByIDForUpdate(_ context.Context, _, _ int64) (*entity.LuckyDraw, error) {
	return m.draw, nil
}

func (m *mockLuckyDrawRepo) Complete(_ context.Context, draw *entity.LuckyDraw) error {
	now := time.Now().UTC()
	draw.Status = enum.LuckyDrawStatusCompleted
	draw.CompletedAt = &now
	return nil
}

func (m *mockLuckyDrawRepo) FindActiveCandidateUserIDs(_ context.Context, _ int64, userIDs []int64) ([]int64, error) {
	return userIDs, nil
}

type mockRandomGen struct {
	val int64
}

func (m mockRandomGen) Int64n(_ int64) (int64, error) { return m.val, nil }

func TestLuckyDrawService_PublishesCreatedAndCompletedPostCommit(t *testing.T) {
	ctx := context.Background()
	user := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Mina", Status: enum.UserStatusActive}
	users := &pubTestUserRepo{users: map[int64]*entity.User{1: user}}
	repo := &mockLuckyDrawRepo{
		group:  &entity.Group{BaseEntity: entity.BaseEntity{ID: 9}, Title: "Campus", Status: enum.GroupStatusActive},
		member: &entity.GroupMember{ID: 41, GroupID: 9, UserID: 1, Status: enum.GroupMemberStatusActive, User: user},
	}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewLuckyDrawService(repo, users, trx, mockRandomGen{val: 1}, bus)
	subscribeCaptured[event.LuckyDrawCreated](t, bus, trx, &captured)
	subscribeCaptured[event.LuckyDrawCompleted](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	req := dto.CreateLuckyDrawRequest{
		Title:    "Who pays?",
		DrawType: enum.LuckyDrawTypeEqual,
		Candidates: []dto.LuckyDrawCandidateInput{
			{Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"Tea"`)},
			{Type: enum.LuckyDrawCandidateTypeText, Value: json.RawMessage(`"Coffee"`)},
		},
	}
	res, err := svc.Create(ctx, 1, 9, req)
	if err != nil {
		t.Fatalf("unexpected Create error: %v", err)
	}
	if res.ID != 301 || len(captured) != 1 {
		t.Fatalf("expected 1 LuckyDrawCreated event, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[0])
	dCreated := captured[0].ev.(event.LuckyDrawCreated)
	if dCreated.DrawID != 301 || dCreated.CreatorName != "Mina" || len(dCreated.Candidates) != 2 {
		t.Fatalf("unexpected LuckyDrawCreated: %+v", dCreated)
	}

	// Commit failure on Run must not publish.
	trx.commitErr = errSimulatedCommit
	if _, err := svc.Run(ctx, 1, 9, 301); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected no publish on Run rollback, got %d", len(captured))
	}

	// Rollback mutated in-memory status; reset to Draft for clean retry.
	repo.draw.Status = enum.LuckyDrawStatusDraft
	repo.draw.ResultIndex = nil
	repo.draw.CompletedAt = nil
	trx.commitErr = nil

	if _, err := svc.Run(ctx, 1, 9, 301); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected 2 events after Run, got %d", len(captured))
	}
	assertPostCommitEvent(t, captured[1])
	dComp := captured[1].ev.(event.LuckyDrawCompleted)
	if string(dComp.Winner.Value) != `"Coffee"` || dComp.DrawID != 301 {
		t.Fatalf("unexpected LuckyDrawCompleted: %+v", dComp)
	}

	// Re-running an already completed draw does not re-publish.
	if _, err := svc.Run(ctx, 1, 9, 301); err != nil {
		t.Fatalf("unexpected second Run error: %v", err)
	}
	if len(captured) != 2 {
		t.Fatalf("expected idempotent Run not to republish, got %d", len(captured))
	}
}

type mockChecklistRepo struct {
	domainDB.ChecklistRepository
	group  *entity.Group
	member *entity.GroupMember
	item   *entity.ChecklistItem
}

func (m *mockChecklistRepo) FindGroup(_ context.Context, _ int64, _ bool) (*entity.Group, error) {
	return m.group, nil
}

func (m *mockChecklistRepo) FindActiveMember(_ context.Context, _, _ int64, _ bool) (*entity.GroupMember, error) {
	return m.member, nil
}

func (m *mockChecklistRepo) CreateItem(_ context.Context, item *entity.ChecklistItem) error {
	item.ID = 401
	item.UpdatedAt = time.Now().UTC()
	m.item = item
	return nil
}

func (m *mockChecklistRepo) FindItemForUpdate(_ context.Context, _, _ int64) (*entity.ChecklistItem, error) {
	return m.item, nil
}

func (m *mockChecklistRepo) SetAssignee(_ context.Context, item *entity.ChecklistItem, memberID *int64) error {
	item.AssignedToMemberID = memberID
	item.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockChecklistRepo) DeleteItem(_ context.Context, _ *entity.ChecklistItem) error {
	return nil
}

func TestChecklistService_PublishesUpdatedPostCommit(t *testing.T) {
	ctx := context.Background()
	user := &entity.User{BaseEntity: entity.BaseEntity{ID: 1}, Name: "Mina", Status: enum.UserStatusActive}
	repo := &mockChecklistRepo{
		group:  &entity.Group{BaseEntity: entity.BaseEntity{ID: 9}, Title: "Hiking", CreatedByUserID: 1, Status: enum.GroupStatusActive},
		member: &entity.GroupMember{ID: 51, GroupID: 9, UserID: 1, Status: enum.GroupMemberStatusActive, User: user},
	}
	trx := &pubTestTrxManager{}
	bus := newSyncBus()

	var captured []capturedPubEvent
	svc := NewChecklistService(repo, trx, trx, pubTestURLResolver{}, bus)
	subscribeCaptured[event.ChecklistUpdated](t, bus, trx, &captured)
	if err := bus.Validate(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	if _, err := svc.CreateItem(ctx, 1, 9, dto.CreateChecklistItemRequest{Title: "Tent", Type: enum.ChecklistItemTypeGroup}); err != nil {
		t.Fatalf("unexpected CreateItem error: %v", err)
	}
	if _, err := svc.SetClaim(ctx, 1, 9, 401, true); err != nil {
		t.Fatalf("unexpected SetClaim error: %v", err)
	}
	// Duplicate claim (no state change) should not emit another event.
	if _, err := svc.SetClaim(ctx, 1, 9, 401, true); err != nil {
		t.Fatalf("unexpected duplicate SetClaim error: %v", err)
	}
	if err := svc.DeleteItem(ctx, 1, 9, 401); err != nil {
		t.Fatalf("unexpected DeleteItem error: %v", err)
	}

	if len(captured) != 3 {
		t.Fatalf("expected 3 events (created, claimed, deleted), got %d", len(captured))
	}
	actions := []string{
		captured[0].ev.(event.ChecklistUpdated).Action,
		captured[1].ev.(event.ChecklistUpdated).Action,
		captured[2].ev.(event.ChecklistUpdated).Action,
	}
	for i, want := range []string{"created", "claimed", "deleted"} {
		assertPostCommitEvent(t, captured[i])
		if actions[i] != want {
			t.Fatalf("event %d: expected action %q, got %q", i, want, actions[i])
		}
	}

	trx.commitErr = errSimulatedCommit
	if err := svc.DeleteItem(ctx, 1, 9, 401); !errors.Is(err, errSimulatedCommit) {
		t.Fatalf("expected commit error, got %v", err)
	}
	if len(captured) != 3 {
		t.Fatalf("expected 0 extra events on rollback, got %d", len(captured))
	}
}
