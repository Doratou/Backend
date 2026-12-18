package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	domainbroker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	smsInfra "github.com/Doratou/Backend/internal/infrastructure/sms"
)

type smsTestRepo struct {
	cache.OTPRepository
	code            string
	ttl             time.Duration
	readErr, ttlErr error
}

func (r *smsTestRepo) GetOTP(context.Context, enum.OTPType, string) (string, error) {
	if r.readErr == nil && r.code == "" {
		return "", exception.ErrOTPNotFound
	}
	return r.code, r.readErr
}
func (r *smsTestRepo) GetOTPTTL(context.Context, enum.OTPType, string) (time.Duration, error) {
	return r.ttl, r.ttlErr
}

type smsTestSender struct {
	calls    int
	err      error
	deadline time.Duration
}

func (s *smsTestSender) Send(ctx context.Context, _ payload.SMSPayload) error {
	s.calls++
	if deadline, ok := ctx.Deadline(); ok {
		s.deadline = time.Until(deadline)
	}
	return s.err
}

type smsTestDelivery struct {
	domainbroker.Delivery
	message domainbroker.Message
}

func (d smsTestDelivery) Message() domainbroker.Message { return d.message }
func smsDelivery() smsTestDelivery {
	data, _ := json.Marshal(payload.SMSPayload{Recipient: "09123456789", TemplateID: "otp_verify", Tokens: map[string]string{"code": "12345"}})
	return smsTestDelivery{message: domainbroker.NewJSONMessage("sms-test", data)}
}

func TestSMSWorkerChecksCurrentCodeAndExpiry(t *testing.T) {
	for _, tt := range []struct {
		name, code      string
		ttl             time.Duration
		readErr, ttlErr error
		send            bool
		fail            bool
	}{
		{"current code", "12345", time.Minute, nil, nil, true, false},
		{"superseded code", "54321", time.Minute, nil, nil, false, false},
		{"consumed or expired", "", 0, exception.ErrOTPNotFound, nil, false, false},
		{"expired before TTL check", "12345", 0, nil, exception.ErrOTPNotFound, false, false},
		{"zero TTL", "12345", 0, nil, nil, false, false},
		{"redis unavailable", "", 0, errors.New("redis down"), nil, false, true},
		{"TTL unavailable", "12345", 0, nil, errors.New("redis down"), false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &smsTestRepo{code: tt.code, ttl: tt.ttl, readErr: tt.readErr, ttlErr: tt.ttlErr}
			sender := &smsTestSender{}
			err := newSMSHandler(sender, repo)(context.Background(), smsDelivery())
			if (err != nil) != tt.fail || (sender.calls > 0) != tt.send {
				t.Fatalf("unexpected send/failure: calls=%d err=%v", sender.calls, err)
			}
			if tt.send && (sender.deadline <= 0 || sender.deadline > tt.ttl) {
				t.Fatal("request was not bounded by the remaining OTP lifetime")
			}
		})
	}
}

func TestSMSWorkerPreservesRetryAndRejectSemantics(t *testing.T) {
	for _, retry := range []bool{false, true} {
		sender := &smsTestSender{err: &smsInfra.DeliveryError{StatusCode: 403, Code: "T05", Retryable: retry}}
		repo := &smsTestRepo{code: "12345", ttl: time.Minute}
		err := newSMSHandler(sender, repo)(context.Background(), smsDelivery())
		if err == nil || errors.Is(err, domainbroker.ErrReject) == retry {
			t.Fatalf("incorrect retry classification: %v", err)
		}
	}
}

func TestSMSWorkerRejectsUnsupportedPayloads(t *testing.T) {
	for _, raw := range []string{`invalid JSON`, `{}`, `{"recipient":"09123456789","template_id":"marketing","tokens":{"code":"12345"}}`} {
		sender := &smsTestSender{}
		err := newSMSHandler(sender, &smsTestRepo{})(context.Background(), smsTestDelivery{message: domainbroker.NewJSONMessage("invalid", []byte(raw))})
		if !errors.Is(err, domainbroker.ErrReject) || sender.calls != 0 {
			t.Fatalf("malformed payload was not rejected: %v", err)
		}
	}
}
