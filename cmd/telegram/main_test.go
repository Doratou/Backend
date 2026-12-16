package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	tgInfra "github.com/Doratou/Backend/internal/infrastructure/telegram"
)

type stubDelivery struct {
	msg domain_broker.Message
}

func (s stubDelivery) Message() domain_broker.Message { return s.msg }
func (s stubDelivery) RoutingKey() string             { return domain_broker.TelegramRoutingKey }
func (s stubDelivery) Exchange() string               { return domain_broker.NotificationExchange }
func (s stubDelivery) Redelivered() bool              { return false }
func (s stubDelivery) RetryCount() int                { return 0 }
func (s stubDelivery) Urgency() domain_broker.Urgency { return domain_broker.UrgencyStandard }
func (s stubDelivery) Ack(bool) error                 { return nil }
func (s stubDelivery) Nack(bool, bool) error          { return nil }
func (s stubDelivery) Reject(bool) error              { return nil }

type stubDispatchService struct {
	lastMsgID string
	last      payload.TelegramNotificationPayload
	err       error
}

func (s *stubDispatchService) DispatchNotification(_ context.Context, messageID string, p payload.TelegramNotificationPayload) error {
	s.lastMsgID = messageID
	s.last = p
	return s.err
}

func TestBuildTelegramClientConfig(t *testing.T) {
	resolved := bootstrap.ResolvedTelegram{
		BotToken:           "dummy-bot-token",
		UpdateMode:         bootstrap.TelegramUpdateModeWebhook,
		PollTimeout:        45 * time.Second,
		BotWorkers:         6,
		WebhookURL:         "https://bot.example.com/telegram/webhook",
		WebhookListenAddr:  "0.0.0.0:8090",
		WebhookPath:        "/telegram/webhook",
		WebhookSecretToken: "secret-xyz",
		WebhookSetOnStart:  true,
	}

	got := buildTelegramClientConfig(resolved, nil)
	if got.UpdateMode != tgInfra.UpdateModeWebhook || got.Workers != 6 || got.PollTimeout != 45*time.Second || got.WebhookSecretToken != "secret-xyz" || got.Debug {
		t.Fatalf("unexpected mapped config: %+v", got)
	}
}

func TestMakeQueueHandler(t *testing.T) {
	ctx := context.Background()
	stubSvc := &stubDispatchService{}
	h := makeQueueHandler(stubSvc, nil)

	// Invalid JSON returns ErrReject
	err := h(ctx, stubDelivery{msg: domain_broker.Message{ID: "bad-1", Body: []byte(`{bad`)}})
	if !errors.Is(err, domain_broker.ErrReject) {
		t.Fatalf("expected ErrReject for malformed JSON, got %v", err)
	}

	// Valid payload delegates to DispatchNotification with message ID
	err = h(ctx, stubDelivery{msg: domain_broker.Message{
		ID:   "msg-42",
		Body: []byte(`{"event":"token.price_updated","target_type":"broadcast","data":{"new_price_toman":6000}}`),
	}})
	if err != nil {
		t.Fatalf("unexpected error for valid delivery: %v", err)
	}
	if stubSvc.lastMsgID != "msg-42" || stubSvc.last.Event != payload.NotificationEventTokenPriceUpdated || stubSvc.last.TargetType != payload.TargetBroadcast {
		t.Fatalf("unexpected dispatched call: msgID=%q payload=%+v", stubSvc.lastMsgID, stubSvc.last)
	}
}

func TestRunLoopsConsumerErrorKeepsUpdateLoopAlive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	consumerStopped := make(chan struct{})
	updatesAlive := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- runLoops(
			ctx,
			func(loopCtx context.Context) error {
				for {
					select {
					case updatesAlive <- struct{}{}:
					case <-loopCtx.Done():
						return loopCtx.Err()
					}
				}
			},
			func(context.Context) error {
				close(consumerStopped)
				return errors.New("consumer stopped unexpectedly")
			},
			nil,
		)
	}()

	<-consumerStopped

	// Give the consumer goroutine a moment to return and verify runLoops did not exit or cancel updates.
	select {
	case err := <-done:
		t.Fatalf("expected update loop to remain alive after consumer error, got early exit: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	// Update loop must still respond after queue consumer exited with error.
	select {
	case <-updatesAlive:
	case <-time.After(2 * time.Second):
		t.Fatal("expected telegram update loop to keep running after consumer error")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected clean exit on context cancel, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for clean shutdown")
	}
}

func TestRunLoopsUpdateErrorCancelsConsumer(t *testing.T) {
	consumerCanceled := make(chan struct{})
	wantErr := errors.New("webhook bind failed")

	err := runLoops(
		context.Background(),
		func(context.Context) error {
			return wantErr
		},
		func(loopCtx context.Context) error {
			<-loopCtx.Done()
			close(consumerCanceled)
			return loopCtx.Err()
		},
		nil,
	)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped update error %v, got %v", wantErr, err)
	}

	select {
	case <-consumerCanceled:
	default:
		t.Fatal("expected consumer context to be canceled when update loop fails")
	}
}
