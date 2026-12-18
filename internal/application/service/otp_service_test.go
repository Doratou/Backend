package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	domainbroker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
)

type otpTestRepo struct {
	cache.OTPRepository
	identifier, code string
	ttl              time.Duration
	verified         bool
	setCalls         int
	setErr           error
}

func (r *otpTestRepo) SetOTP(_ context.Context, _ enum.OTPType, identifier, code string, ttl time.Duration) error {
	r.setCalls++
	r.identifier, r.code, r.ttl = identifier, code, ttl
	return r.setErr
}
func (r *otpTestRepo) GetOTP(_ context.Context, _ enum.OTPType, identifier string) (string, error) {
	if identifier != r.identifier || r.code == "" {
		return "", exception.ErrOTPNotFound
	}
	return r.code, nil
}
func (r *otpTestRepo) DeleteOTP(context.Context, enum.OTPType, string) error { r.code = ""; return nil }
func (r *otpTestRepo) SetVerified(context.Context, enum.OTPType, string, time.Duration) error {
	r.verified = true
	return nil
}
func (r *otpTestRepo) IsVerified(context.Context, enum.OTPType, string) (bool, error) {
	return r.verified, nil
}

type otpTestTrx struct{}

func (otpTestTrx) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (otpTestTrx) WithWatch(ctx context.Context, _ []string, read, write func(context.Context) error) error {
	if read != nil {
		if err := read(ctx); err != nil {
			return err
		}
	}
	return write(ctx)
}

type otpTestPublisher struct {
	domainbroker.Publisher
	message           payload.SMSPayload
	options           domainbroker.PublishOptions
	exchange, routing string
	calls             int
	err               error
}

func (p *otpTestPublisher) PublishJSON(_ context.Context, exchange, routing string, value any, options ...domainbroker.PublishOption) error {
	p.calls++
	p.exchange, p.routing = exchange, routing
	for _, option := range options {
		option(&p.options)
	}
	raw, _ := json.Marshal(value)
	_ = json.Unmarshal(raw, &p.message)
	return p.err
}
func otpTestService(repo *otpTestRepo, pub domainbroker.Publisher, configured bool, digits int) adapter.OTPService {
	return NewOTPService(repo, otpTestTrx{}, nil, nil, pub, OTPServiceConfig{
		TTL: 3 * time.Minute, VerifiedTTL: 15 * time.Minute, Digits: digits, SMSConfigured: configured,
	}, bootstrap.NewConstant())
}

func TestSMSOTPQueuesTheStoredCodeAndPreservesVerificationContract(t *testing.T) {
	repo, publisher := &otpTestRepo{}, &otpTestPublisher{}
	svc := otpTestService(repo, publisher, true, 5)
	identifier := "09123456789"
	response, err := svc.SendOTP(context.Background(), identifier, enum.OTPTypePhone)
	if err != nil {
		t.Fatal(err)
	}
	code := repo.code
	if len(code) != 5 || publisher.message.Tokens["code"] != code || publisher.message.Recipient != identifier || publisher.message.TemplateID != "otp_verify" {
		t.Fatal("queued OTP does not match the stored code and original identifier")
	}
	if publisher.exchange != domainbroker.NotificationExchange || publisher.routing != domainbroker.SMSRoutingKey || publisher.options.TTL != 3*time.Minute || publisher.options.Urgency != domainbroker.UrgencyRealtime {
		t.Fatal("SMS routing, urgency or expiry changed")
	}
	if response.ExpiresInSeconds != 180 || response.Message != "verification code sent to "+identifier {
		t.Fatal("send response contract changed")
	}
	if _, err = svc.VerifyOTP(context.Background(), identifier, enum.OTPTypePhone, "wrong"); err == nil {
		t.Fatal("wrong OTP accepted")
	}
	verified, err := svc.VerifyOTP(context.Background(), identifier, enum.OTPTypePhone, code)
	if err != nil || verified.Status != "verified" || !repo.verified {
		t.Fatalf("verification failed: %v", err)
	}
	if _, err = svc.VerifyOTP(context.Background(), identifier, enum.OTPTypePhone, code); err == nil {
		t.Fatal("consumed OTP accepted twice")
	}
}

func TestSMSOTPRejectsInvalidOrUnconfiguredRequestsBeforeStoringCodes(t *testing.T) {
	for _, tt := range []struct {
		name, identifier   string
		configured, broker bool
		digits, status     int
	}{
		{"invalid number", "12345", true, true, 5, 400},
		{"empty number", "", true, true, 5, 400},
		{"missing token", "09123456789", false, true, 5, 500},
		{"missing publisher", "09123456789", true, false, 5, 500},
		{"unsupported digits", "09123456789", true, true, 9, 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo, publisher := &otpTestRepo{}, &otpTestPublisher{}
			var pub domainbroker.Publisher
			if tt.broker {
				pub = publisher
			}
			svc := otpTestService(repo, pub, tt.configured, tt.digits)
			_, err := svc.SendOTP(context.Background(), tt.identifier, enum.OTPTypePhone)
			var appErr *exception.AppError
			if !errors.As(err, &appErr) || appErr.HTTPStatus != tt.status {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.setCalls != 0 || publisher.calls != 0 {
				t.Fatal("invalid request changed cache or reached broker")
			}
		})
	}
}

func TestSMSOTPReportsStorageAndPublishFailures(t *testing.T) {
	repo, publisher := &otpTestRepo{setErr: errors.New("store unavailable")}, &otpTestPublisher{}
	svc := otpTestService(repo, publisher, true, 5)
	if _, err := svc.SendOTP(context.Background(), "09123456789", enum.OTPTypePhone); err == nil || publisher.calls != 0 {
		t.Fatal("storage failure was ignored")
	}
	repo.setErr = nil
	publisher.err = errors.New("broker unavailable")
	if _, err := svc.SendOTP(context.Background(), "09123456789", enum.OTPTypePhone); err == nil {
		t.Fatal("publish failure reported success")
	}
}

func TestEmailDevelopmentOTPDoesNotRequireFerzz(t *testing.T) {
	repo := &otpTestRepo{}
	svc := otpTestService(repo, nil, false, 5)
	if _, err := svc.SendOTP(context.Background(), "user@example.com", enum.OTPTypeEmail); err != nil {
		t.Fatalf("SMS configuration affected email: %v", err)
	}
}
