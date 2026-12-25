package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_ws "github.com/Doratou/Backend/internal/domain/websocket"
)

type prefKey struct {
	userID   int64
	platform enum.NotificationPlatform
	event    payload.NotificationEvent
}

type stubPrefRepo struct {
	nextID int64
	rows   map[prefKey]*entity.UserNotificationPreference
}

func newStubPrefRepo() *stubPrefRepo {
	return &stubPrefRepo{
		nextID: 1,
		rows:   make(map[prefKey]*entity.UserNotificationPreference),
	}
}

func (r *stubPrefRepo) Create(_ context.Context, pref *entity.UserNotificationPreference) error {
	k := prefKey{userID: pref.UserID, platform: pref.Platform, event: pref.Event}
	if _, exists := r.rows[k]; exists {
		return exception.ErrNotificationPreferenceAlreadyExists
	}
	pref.ID = r.nextID
	pref.UpdatedAt = time.Now().UTC()
	r.nextID++
	cp := *pref
	r.rows[k] = &cp
	return nil
}

func (r *stubPrefRepo) FindByID(_ context.Context, id int64) (*entity.UserNotificationPreference, error) {
	for _, row := range r.rows {
		if row.ID == id {
			cp := *row
			return &cp, nil
		}
	}
	return nil, exception.ErrNotificationPreferenceNotFound
}

func (r *stubPrefRepo) FindByUserPlatformEvent(_ context.Context, userID int64, platform enum.NotificationPlatform, ev payload.NotificationEvent) (*entity.UserNotificationPreference, error) {
	row, ok := r.rows[prefKey{userID: userID, platform: platform, event: ev}]
	if !ok {
		return nil, exception.ErrNotificationPreferenceNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *stubPrefRepo) ListByUser(_ context.Context, userID int64, platform *enum.NotificationPlatform) ([]*entity.UserNotificationPreference, error) {
	var out []*entity.UserNotificationPreference
	for _, row := range r.rows {
		if row.UserID != userID {
			continue
		}
		if platform != nil && row.Platform != *platform {
			continue
		}
		cp := *row
		out = append(out, &cp)
	}
	return out, nil
}

func (r *stubPrefRepo) Update(_ context.Context, pref *entity.UserNotificationPreference) error {
	k := prefKey{userID: pref.UserID, platform: pref.Platform, event: pref.Event}
	row, ok := r.rows[k]
	if !ok {
		return exception.ErrNotificationPreferenceNotFound
	}
	row.Enabled = pref.Enabled
	row.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *stubPrefRepo) UpsertBatch(_ context.Context, userID int64, items []domain_repo.NotificationPreferenceUpsert) ([]*entity.UserNotificationPreference, error) {
	out := make([]*entity.UserNotificationPreference, 0, len(items))
	for _, item := range items {
		k := prefKey{userID: userID, platform: item.Platform, event: item.Event}
		row, ok := r.rows[k]
		if !ok {
			row = &entity.UserNotificationPreference{
				BaseEntity: entity.BaseEntity{ID: r.nextID},
				UserID:     userID,
				Platform:   item.Platform,
				Event:      item.Event,
			}
			r.nextID++
			r.rows[k] = row
		}
		row.Enabled = item.Enabled
		row.UpdatedAt = time.Now().UTC()
		cp := *row
		out = append(out, &cp)
	}
	return out, nil
}

func (r *stubPrefRepo) DeleteByUserPlatformEvent(_ context.Context, userID int64, platform enum.NotificationPlatform, ev payload.NotificationEvent) error {
	k := prefKey{userID: userID, platform: platform, event: ev}
	if _, ok := r.rows[k]; !ok {
		return exception.ErrNotificationPreferenceNotFound
	}
	delete(r.rows, k)
	return nil
}

func (r *stubPrefRepo) DeleteByUser(_ context.Context, userID int64, platform *enum.NotificationPlatform) error {
	for k := range r.rows {
		if k.userID != userID {
			continue
		}
		if platform != nil && k.platform != *platform {
			continue
		}
		delete(r.rows, k)
	}
	return nil
}

func (r *stubPrefRepo) FindDisabledUserIDs(_ context.Context, userIDs []int64, platform enum.NotificationPlatform, ev payload.NotificationEvent) (map[int64]bool, error) {
	out := make(map[int64]bool)
	for _, uid := range userIDs {
		if row, ok := r.rows[prefKey{userID: uid, platform: platform, event: ev}]; ok && !row.Enabled {
			out[uid] = true
		}
	}
	return out, nil
}

func boolPtr(v bool) *bool { return &v }

func TestNotificationPreferenceService_FullCRUD(t *testing.T) {
	ctx := context.Background()
	prefRepo := newStubPrefRepo()
	svc := NewNotificationService(nil, nil, nil, nil, NotificationServiceConfig{
		PreferenceRepo: prefRepo,
	})

	// 1. Create override for toggleable (telegram, group.invite_received)
	created, err := svc.CreateNotificationPreference(ctx, 10, dto.CreateNotificationPreferenceRequest{
		Platform: enum.NotificationPlatformTelegram,
		Event:    payload.NotificationEventGroupInviteReceived,
		Enabled:  boolPtr(false),
	})
	if err != nil {
		t.Fatalf("CreateNotificationPreference() unexpected error: %v", err)
	}
	if created.Enabled || created.IsDefault || !created.Toggleable || created.ID == nil {
		t.Fatalf("unexpected created response: %+v", created)
	}

	// Duplicate create must return conflict
	if _, err := svc.CreateNotificationPreference(ctx, 10, dto.CreateNotificationPreferenceRequest{
		Platform: enum.NotificationPlatformTelegram,
		Event:    payload.NotificationEventGroupInviteReceived,
		Enabled:  boolPtr(false),
	}); !errors.Is(err, exception.ErrNotificationPreferenceAlreadyExists) {
		t.Fatalf("duplicate CreateNotificationPreference() = %v, want ErrNotificationPreferenceAlreadyExists", err)
	}

	// 2. Read single (stored override + mandatory default)
	gotSingle, err := svc.GetNotificationPreference(ctx, 10, enum.NotificationPlatformTelegram, payload.NotificationEventGroupInviteReceived)
	if err != nil {
		t.Fatalf("GetNotificationPreference() unexpected error: %v", err)
	}
	if gotSingle.Enabled || gotSingle.IsDefault {
		t.Fatalf("expected stored disabled override, got %+v", gotSingle)
	}

	gotMandatory, err := svc.GetNotificationPreference(ctx, 10, enum.NotificationPlatformTelegram, payload.NotificationEventGroupAnnouncement)
	if err != nil {
		t.Fatalf("GetNotificationPreference(mandatory) unexpected error: %v", err)
	}
	if !gotMandatory.Enabled || !gotMandatory.Mandatory || gotMandatory.Toggleable {
		t.Fatalf("expected mandatory enabled default, got %+v", gotMandatory)
	}

	// 3. List all platforms and filtered single platform
	all, err := svc.GetNotificationPreferences(ctx, 10, nil)
	if err != nil {
		t.Fatalf("GetNotificationPreferences() unexpected error: %v", err)
	}
	if len(all.Platforms) != 2 || len(all.Platforms[0].Events) != 20 || len(all.Platforms[1].Events) != 11 {
		t.Fatalf("unexpected catalog sizes: %+v", all)
	}

	// 4. Update single + Batch update
	updated, err := svc.UpdateNotificationPreference(ctx, 10, enum.NotificationPlatformTelegram, payload.NotificationEventGroupInviteReceived, dto.UpdateNotificationPreferenceRequest{
		Enabled: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("UpdateNotificationPreference() unexpected error: %v", err)
	}
	if !updated.Enabled || updated.IsDefault {
		t.Fatalf("expected updated enabled=true override, got %+v", updated)
	}

	batchResp, err := svc.UpdateNotificationPreferencesBatch(ctx, 10, dto.UpdateNotificationPreferencesBatchRequest{
		Items: []dto.UpdateNotificationPreferencesBatchItem{
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventPollCreated, Enabled: boolPtr(false)},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventPollCreated, Enabled: boolPtr(false)},
		},
	})
	if err != nil {
		t.Fatalf("UpdateNotificationPreferencesBatch() unexpected error: %v", err)
	}
	if len(batchResp.Platforms) != 2 {
		t.Fatalf("expected 2 platforms in batch response, got %d", len(batchResp.Platforms))
	}

	// 5. Delete single restores default, Reset clears platform
	if err := svc.DeleteNotificationPreference(ctx, 10, enum.NotificationPlatformWebSocket, payload.NotificationEventPollCreated); err != nil {
		t.Fatalf("DeleteNotificationPreference() unexpected error: %v", err)
	}
	afterDel, err := svc.GetNotificationPreference(ctx, 10, enum.NotificationPlatformWebSocket, payload.NotificationEventPollCreated)
	if err != nil {
		t.Fatalf("GetNotificationPreference() after delete error: %v", err)
	}
	if !afterDel.Enabled || !afterDel.IsDefault {
		t.Fatalf("expected default enabled=true after delete, got %+v", afterDel)
	}

	tg := enum.NotificationPlatformTelegram
	if err := svc.ResetNotificationPreferences(ctx, 10, &tg); err != nil {
		t.Fatalf("ResetNotificationPreferences(telegram) unexpected error: %v", err)
	}
	afterReset, err := svc.GetNotificationPreference(ctx, 10, enum.NotificationPlatformTelegram, payload.NotificationEventPollCreated)
	if err != nil {
		t.Fatalf("GetNotificationPreference() after reset error: %v", err)
	}
	if !afterReset.Enabled || !afterReset.IsDefault {
		t.Fatalf("expected default enabled=true after reset, got %+v", afterReset)
	}
}

func TestNotificationPreferenceService_MandatoryUnsupportedAndNilRepo(t *testing.T) {
	ctx := context.Background()
	svcNoRepo := NewNotificationService(nil, nil, nil, nil, NotificationServiceConfig{})
	var appErr *exception.AppError
	if _, err := svcNoRepo.GetNotificationPreferences(ctx, 1, nil); !errors.As(err, &appErr) || appErr.Code != exception.ErrInternal.Code {
		t.Fatalf("expected INTERNAL_SERVER_ERROR when PreferenceRepo is nil, got %v", err)
	}

	svc := NewNotificationService(nil, nil, nil, nil, NotificationServiceConfig{
		PreferenceRepo: newStubPrefRepo(),
	})

	for _, mandatoryEv := range []payload.NotificationEvent{
		payload.NotificationEventSettlementPaid,
		payload.NotificationEventSettlementDebtReminder,
		payload.NotificationEventSettlementReviewReminder,
		payload.NotificationEventGroupAnnouncement,
		payload.NotificationEventTokenPriceUpdated,
		payload.NotificationEventUserAppReviewReminder,
	} {
		if _, err := svc.UpdateNotificationPreference(ctx, 1, enum.NotificationPlatformWebSocket, mandatoryEv, dto.UpdateNotificationPreferenceRequest{
			Enabled: boolPtr(false),
		}); !errors.Is(err, exception.ErrNotificationPreferenceMandatory) {
			t.Fatalf("expected ErrNotificationPreferenceMandatory for %s, got %v", mandatoryEv, err)
		}
	}

	if _, err := svc.UpdateNotificationPreference(ctx, 1, enum.NotificationPlatformTelegram, payload.NotificationEventUserAppReviewReminder, dto.UpdateNotificationPreferenceRequest{
		Enabled: boolPtr(false),
	}); !errors.Is(err, exception.ErrNotificationPreferenceMandatory) {
		t.Fatalf("expected ErrNotificationPreferenceMandatory for telegram user.app_review_reminder, got %v", err)
	}

	if res, err := svc.UpdateNotificationPreference(ctx, 1, enum.NotificationPlatformWebSocket, payload.NotificationEventGroupPremiumExpiring, dto.UpdateNotificationPreferenceRequest{
		Enabled: boolPtr(false),
	}); err != nil || res.Enabled {
		t.Fatalf("expected group.premium_expiring on WEBSOCKET to be toggleable off, got res=%+v err=%v", res, err)
	}
	if _, err := svc.UpdateNotificationPreference(ctx, 1, enum.NotificationPlatformTelegram, payload.NotificationEventGroupPremiumExpiring, dto.UpdateNotificationPreferenceRequest{
		Enabled: boolPtr(false),
	}); !errors.Is(err, exception.ErrNotificationPreferenceUnsupported) {
		t.Fatalf("expected ErrNotificationPreferenceUnsupported for telegram group.premium_expiring, got %v", err)
	}
	for _, plat := range []enum.NotificationPlatform{enum.NotificationPlatformWebSocket, enum.NotificationPlatformTelegram} {
		res, err := svc.UpdateNotificationPreference(ctx, 1, plat, payload.NotificationEventSettlementDongReminder, dto.UpdateNotificationPreferenceRequest{
			Enabled: boolPtr(false),
		})
		if err != nil || res.Enabled {
			t.Fatalf("expected settlement.dong_reminder on %s to be toggleable off, got res=%+v err=%v", plat, res, err)
		}
	}

	if _, err := svc.UpdateNotificationPreference(ctx, 1, enum.NotificationPlatformTelegram, payload.NotificationEventPollClosed, dto.UpdateNotificationPreferenceRequest{
		Enabled: boolPtr(false),
	}); !errors.Is(err, exception.ErrNotificationPreferenceUnsupported) {
		t.Fatalf("expected ErrNotificationPreferenceUnsupported for telegram poll.closed, got %v", err)
	}

	// Atomic batch validation: mandatory item must reject entire batch without partial writes
	if _, err := svc.UpdateNotificationPreferencesBatch(ctx, 1, dto.UpdateNotificationPreferencesBatchRequest{
		Items: []dto.UpdateNotificationPreferencesBatchItem{
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventPollCreated, Enabled: boolPtr(false)},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventSettlementPaid, Enabled: boolPtr(false)},
		},
	}); !errors.Is(err, exception.ErrNotificationPreferenceMandatory) {
		t.Fatalf("expected batch rejection for mandatory event, got %v", err)
	}
	check, err := svc.GetNotificationPreference(ctx, 1, enum.NotificationPlatformWebSocket, payload.NotificationEventPollCreated)
	if err != nil {
		t.Fatalf("GetNotificationPreference() error: %v", err)
	}
	if !check.IsDefault {
		t.Fatalf("expected no partial write on rejected batch, got %+v", check)
	}
}

type stubWSRelay struct {
	msgs []domain_ws.RelayMessage
}

func (s *stubWSRelay) Publish(_ context.Context, msg domain_ws.RelayMessage) error {
	s.msgs = append(s.msgs, msg)
	return nil
}

func TestNotificationService_DispatchFiltersDisabledWebSocketPreferences(t *testing.T) {
	ctx := context.Background()
	prefRepo := newStubPrefRepo()
	// Disable poll.created on WEBSOCKET for user 2; user 3 stays default enabled.
	_, err := prefRepo.UpsertBatch(ctx, 2, []domain_repo.NotificationPreferenceUpsert{
		{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventPollCreated, Enabled: false},
	})
	if err != nil {
		t.Fatalf("seed pref error: %v", err)
	}

	notifRepo := &stubNotifRepo{}
	wsRelay := &stubWSRelay{}
	groupRepo := &stubAnnouncementGroupRepo{
		members: []entity.GroupMember{{UserID: 2}, {UserID: 3}},
	}
	svc := NewNotificationService(notifRepo, groupRepo, nil, wsRelay, NotificationServiceConfig{
		PreferenceRepo: prefRepo,
	})

	// 1. DispatchToGroup: user 2 excluded from BOTH DB and WS; only user 3 receives.
	if err := svc.DispatchToGroup(ctx, 55, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 1}); err != nil {
		t.Fatalf("DispatchToGroup() unexpected error: %v", err)
	}
	if len(notifRepo.batched) != 1 || notifRepo.batched[0].RecipientID != 3 {
		t.Fatalf("expected only user 3 in DB notifications, got %+v", notifRepo.batched)
	}
	if len(wsRelay.msgs) != 1 || len(wsRelay.msgs[0].TargetIDs) != 1 || wsRelay.msgs[0].TargetIDs[0] != 3 {
		t.Fatalf("expected only user 3 in WS relay targets, got %+v", wsRelay.msgs)
	}

	// 2. DispatchToUser for disabled user 2: neither DB nor WS called.
	if err := svc.DispatchToUser(ctx, 2, nil, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{PollID: 2}); err != nil {
		t.Fatalf("DispatchToUser() unexpected error: %v", err)
	}
	if len(notifRepo.batched) != 1 || len(wsRelay.msgs) != 1 {
		t.Fatalf("expected muted user 2 dispatch to be skipped completely")
	}

	// 3. Mandatory event (group.announcement) always delivers to both user 2 and user 3.
	if err := svc.DispatchToGroup(ctx, 55, nil, []int64{2, 3}, payload.NotificationEventGroupAnnouncement, payload.GroupAnnouncementData{GroupID: 55}); err != nil {
		t.Fatalf("DispatchToGroup(mandatory) unexpected error: %v", err)
	}
	if len(notifRepo.batched) != 3 || len(wsRelay.msgs) != 2 || len(wsRelay.msgs[1].TargetIDs) != 2 {
		t.Fatalf("expected mandatory announcement to deliver to all targets, batched=%d ws=%+v", len(notifRepo.batched), wsRelay.msgs)
	}
}
