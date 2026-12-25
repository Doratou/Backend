package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/telegram/formatter"
	"github.com/go-telegram/bot"
)

func int64Ptr(v int64) *int64 { return &v }

func newMockTelegramBot(t *testing.T, fn func(chatID int64) (status int, body string)) *bot.Bot {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			_ = r.ParseForm()
		}
		var chatID int64
		if raw := r.FormValue("chat_id"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &chatID)
		}
		status, body := fn(chatID)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	b, err := bot.New("dummy-bot-token", bot.WithServerURL(srv.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatalf("bot.New() unexpected error: %v", err)
	}
	return b
}

func TestTelegramDispatchService_ValidationAndReject(t *testing.T) {
	ctx := context.Background()
	svc := NewTelegramDeliveryWorkerService(
		newMockTelegramBot(t, func(int64) (int, string) { return 200, `{"ok":true,"result":{}}` }),
		&stubTelegramUserRepo{},
		newStubTelegramDeliveryRepo(),
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	// Invalid payload -> ErrReject
	err := svc.DispatchNotification(ctx, "m1", payload.TelegramNotificationPayload{
		Event:      payload.NotificationEvent("bad.event"),
		TargetType: payload.TargetUsers,
		TargetIDs:  []int64{1},
	})
	if !errors.Is(err, domain_broker.ErrReject) {
		t.Fatalf("expected ErrReject for invalid event, got %v", err)
	}

	// Invalid event JSON data for known event -> ErrReject
	err = svc.DispatchNotification(ctx, "m2", payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventGroupInviteReceived,
		TargetType: payload.TargetUsers,
		TargetIDs:  []int64{1},
		Data:       json.RawMessage(`null`),
	})
	if !errors.Is(err, domain_broker.ErrReject) {
		t.Fatalf("expected ErrReject for empty/null event data, got %v", err)
	}
}

func TestTelegramDispatchService_StatelessPreResolvedTargets(t *testing.T) {
	ctx := context.Background()
	var sentChats []int64
	b := newMockTelegramBot(t, func(chatID int64) (int, string) {
		sentChats = append(sentChats, chatID)
		return 200, `{"ok":true,"result":{"message_id":1}}`
	})

	// Notice userRepo is nil: stateless dispatch must succeed without querying PostgreSQL.
	svc := NewTelegramDeliveryWorkerService(
		b,
		nil,
		newStubTelegramDeliveryRepo(),
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	err := svc.DispatchNotification(ctx, "msg-stateless-1", payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventGroupInviteReceived,
		TargetType: payload.TargetUsers,
		Targets:    []payload.TelegramRecipientTarget{{UserID: 40, ChatID: 5591589863}},
		Data:       json.RawMessage(`{"invite_id":1,"group_id":10,"group_name":"Weekend trip","sender_id":"1","sender_name":"Ali"}`),
		Timestamp:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("DispatchNotification(stateless) unexpected error: %v", err)
	}
	if len(sentChats) != 1 || sentChats[0] != 5591589863 {
		t.Fatalf("expected stateless send to chat 5591589863, got %v", sentChats)
	}
}

func TestTelegramDispatchService_IdempotencyAndErrorClassification(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	sentChats := make([]int64, 0)
	failChat200Transient := true

	tgBot := newMockTelegramBot(t, func(chatID int64) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		switch chatID {
		case 100:
			sentChats = append(sentChats, chatID)
			return http.StatusOK, `{"ok":true,"result":{"message_id":1}}`
		case 101:
			// Permanent 403 bot blocked
			return http.StatusForbidden, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
		case 200:
			if failChat200Transient {
				return http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal server error"}`
			}
			sentChats = append(sentChats, chatID)
			return http.StatusOK, `{"ok":true,"result":{"message_id":2}}`
		default:
			return http.StatusOK, `{"ok":true,"result":{"message_id":3}}`
		}
	})

	userRepo := &stubTelegramUserRepo{
		targets: []domainDB.UserTelegramTarget{
			{UserID: 1, TelegramChatID: int64Ptr(100)},
			{UserID: 2, TelegramChatID: nil}, // unlinked -> skipped
			{UserID: 3, TelegramChatID: int64Ptr(101)},
			{UserID: 4, TelegramChatID: int64Ptr(200)},
		},
	}
	deliveryRepo := newStubTelegramDeliveryRepo()
	svc := NewTelegramDeliveryWorkerService(
		tgBot,
		userRepo,
		deliveryRepo,
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	msg := payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventGroupInviteReceived,
		TargetType: payload.TargetUsers,
		TargetIDs:  []int64{1, 2, 3, 4},
		Data:       json.RawMessage(`{"invite_id":1,"group_id":2,"group_name":"Shiraz","sender_name":"Ali"}`),
	}

	// First attempt: user 1 succeeds (marked in Redis), user 2 unlinked skipped,
	// user 3 permanent 403 skipped, user 4 transient 500 triggers retry error.
	err := svc.DispatchNotification(ctx, "msg-123", msg)
	if err == nil || errors.Is(err, domain_broker.ErrReject) {
		t.Fatalf("expected transient error for retry, got %v", err)
	}

	// Retry attempt: user 4 succeeds; user 1 MUST NOT receive a duplicate message.
	mu.Lock()
	failChat200Transient = false
	mu.Unlock()

	if err := svc.DispatchNotification(ctx, "msg-123", msg); err != nil {
		t.Fatalf("retry DispatchNotification() unexpected error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sentChats) != 2 || sentChats[0] != 100 || sentChats[1] != 200 {
		t.Fatalf("expected exactly one delivery each to chats [100, 200], got %v", sentChats)
	}
}

func TestTelegramDispatchService_RateLimitStopsBatchForRetry(t *testing.T) {
	ctx := context.Background()
	var attempts int

	tgBot := newMockTelegramBot(t, func(chatID int64) (int, string) {
		attempts++
		return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 15","parameters":{"retry_after":15}}`
	})

	userRepo := &stubTelegramUserRepo{
		groupTgt: []domainDB.UserTelegramTarget{
			{UserID: 1, TelegramChatID: int64Ptr(100)},
			{UserID: 2, TelegramChatID: int64Ptr(101)},
		},
	}

	svc := NewTelegramDeliveryWorkerService(
		tgBot,
		userRepo,
		newStubTelegramDeliveryRepo(),
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	err := svc.DispatchNotification(ctx, "msg-rl", payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventPollCreated,
		TargetType: payload.TargetGroups,
		TargetIDs:  []int64{10},
		Data:       json.RawMessage(`{"poll_id":1,"group_id":10,"group_name":"Trip","question":"Lunch?"}`),
	})
	if !errors.Is(err, domain_broker.ErrRetry) {
		t.Fatalf("expected ErrRetry on 429 rate limit, got %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected batch to stop immediately on 429 after 1 attempt, got %d", attempts)
	}
}

func TestTelegramDispatchService_BroadcastPagination(t *testing.T) {
	ctx := context.Background()
	var deliveredChats []int64

	tgBot := newMockTelegramBot(t, func(chatID int64) (int, string) {
		deliveredChats = append(deliveredChats, chatID)
		return http.StatusOK, `{"ok":true,"result":{"message_id":1}}`
	})

	// Page 1 has 500 targets (equal to telegramBroadcastBatchSize) to trigger page 2 fetch.
	page1 := make([]domainDB.UserTelegramTarget, telegramBroadcastBatchSize)
	for i := 0; i < telegramBroadcastBatchSize; i++ {
		uid := int64(i + 1)
		chat := int64(1000 + i)
		page1[i] = domainDB.UserTelegramTarget{UserID: uid, TelegramChatID: &chat}
	}
	page2 := []domainDB.UserTelegramTarget{
		{UserID: 501, TelegramChatID: int64Ptr(2001)},
	}

	userRepo := &stubTelegramUserRepo{
		allPages: [][]domainDB.UserTelegramTarget{page1, page2},
	}

	var formattedCalls int
	mockFormatter := adapter.TelegramNotificationFormatter(&countingFormatter{
		inner: formatter.NewNotificationFormatter(formatter.Options{}),
		count: &formattedCalls,
	})

	svc := NewTelegramDeliveryWorkerService(tgBot, userRepo, newStubTelegramDeliveryRepo(), mockFormatter, time.Hour, nil)
	err := svc.DispatchNotification(ctx, "msg-bc", payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventTokenPriceUpdated,
		TargetType: payload.TargetBroadcast,
		Data:       json.RawMessage(`{"new_price_toman":7000,"old_price_toman":6000}`),
	})
	if err != nil {
		t.Fatalf("DispatchNotification(broadcast) unexpected error: %v", err)
	}
	if userRepo.allCalls != 2 {
		t.Fatalf("expected 2 paginated target queries, got %d", userRepo.allCalls)
	}
	if len(deliveredChats) != 501 {
		t.Fatalf("expected 501 total delivered chats, got %d", len(deliveredChats))
	}
	if formattedCalls != 1 {
		t.Fatalf("expected formatter to be called once per message, got %d", formattedCalls)
	}
}

type countingFormatter struct {
	inner adapter.TelegramNotificationFormatter
	count *int
}

func (c *countingFormatter) Format(event payload.NotificationEvent, data json.RawMessage) (adapter.TelegramFormattedMessage, error) {
	*c.count++
	return c.inner.Format(event, data)
}

func TestTelegramDispatchService_ConcurrentDuplicatePrevented(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var sentCount int

	tgBot := newMockTelegramBot(t, func(chatID int64) (int, string) {
		time.Sleep(15 * time.Millisecond)
		mu.Lock()
		sentCount++
		mu.Unlock()
		return http.StatusOK, `{"ok":true,"result":{"message_id":10}}`
	})

	userRepo := &stubTelegramUserRepo{
		targets: []domainDB.UserTelegramTarget{
			{UserID: 7, TelegramChatID: int64Ptr(700)},
		},
	}
	deliveryRepo := newStubTelegramDeliveryRepo()
	svc := NewTelegramDeliveryWorkerService(
		tgBot,
		userRepo,
		deliveryRepo,
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	msg := payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventGroupInviteReceived,
		TargetType: payload.TargetUsers,
		TargetIDs:  []int64{7},
		Data:       json.RawMessage(`{"invite_id":1,"group_id":2,"group_name":"Shiraz","sender_name":"Ali"}`),
	}

	const workers = 10
	startGate := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			errs <- svc.DispatchNotification(ctx, "msg-race-1", msg)
		}()
	}
	close(startGate)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("unexpected concurrent dispatch error: %v", err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if sentCount != 1 {
		t.Fatalf("expected atomic SetNX claim to allow exactly 1 send across %d concurrent workers, got %d", workers, sentCount)
	}
}

func TestTelegramDispatchService_RateLimitReleasesClaimForRetryAndRedisFailOpen(t *testing.T) {
	ctx := context.Background()
	var attempts int
	return429 := true

	tgBot := newMockTelegramBot(t, func(chatID int64) (int, string) {
		attempts++
		if return429 {
			return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":5}}`
		}
		return http.StatusOK, `{"ok":true,"result":{"message_id":9}}`
	})

	userRepo := &stubTelegramUserRepo{
		targets: []domainDB.UserTelegramTarget{
			{UserID: 5, TelegramChatID: int64Ptr(500)},
		},
	}
	deliveryRepo := newStubTelegramDeliveryRepo()
	svc := NewTelegramDeliveryWorkerService(
		tgBot,
		userRepo,
		deliveryRepo,
		formatter.NewNotificationFormatter(formatter.Options{}),
		time.Hour,
		nil,
	)

	msg := payload.TelegramNotificationPayload{
		Event:      payload.NotificationEventGroupInviteReceived,
		TargetType: payload.TargetUsers,
		TargetIDs:  []int64{5},
		Data:       json.RawMessage(`{"invite_id":1,"group_id":2,"group_name":"Shiraz","sender_name":"Ali"}`),
	}

	// First attempt hits 429 -> releases claim so retry can proceed.
	err := svc.DispatchNotification(ctx, "msg-rl-retry", msg)
	if !errors.Is(err, domain_broker.ErrRetry) {
		t.Fatalf("expected ErrRetry on 429, got %v", err)
	}

	return429 = false
	if err := svc.DispatchNotification(ctx, "msg-rl-retry", msg); err != nil {
		t.Fatalf("expected retry after released claim to succeed, got %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 total send attempts (initial 429 + retry success), got %d", attempts)
	}

	// Redis error during TryAcquireDelivery must fail open and still attempt send.
	deliveryRepo.checkErr = errors.New("redis connection refused")
	if err := svc.DispatchNotification(ctx, "msg-redis-down", msg); err != nil {
		t.Fatalf("expected fail-open dispatch on Redis outage, got %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected send attempt on Redis outage, got %d", attempts)
	}
}
