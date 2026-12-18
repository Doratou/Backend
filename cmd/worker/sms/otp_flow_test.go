package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service"
	domainbroker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/enum"
	smsInfra "github.com/Doratou/Backend/internal/infrastructure/sms"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

type flowOTPRepo struct {
	smsTestRepo
	verified bool
}

func (r *flowOTPRepo) SetOTP(_ context.Context, _ enum.OTPType, _, code string, ttl time.Duration) error {
	r.code, r.ttl = code, ttl
	return nil
}
func (r *flowOTPRepo) DeleteOTP(context.Context, enum.OTPType, string) error {
	r.code = ""
	return nil
}
func (r *flowOTPRepo) SetVerified(context.Context, enum.OTPType, string, time.Duration) error {
	r.verified = true
	return nil
}

type flowTrx struct{}

func (flowTrx) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (flowTrx) WithWatch(ctx context.Context, _ []string, read, write func(context.Context) error) error {
	if read != nil {
		if err := read(ctx); err != nil {
			return err
		}
	}
	return write(ctx)
}

type flowPublisher struct {
	domainbroker.Publisher
	message domainbroker.Message
}

func (p *flowPublisher) PublishJSON(_ context.Context, _, _ string, value any, _ ...domainbroker.PublishOption) error {
	raw, err := json.Marshal(value)
	p.message = domainbroker.NewJSONMessage("flow-test", raw)
	return err
}

type flowAuth struct {
	adapter.AuthService
	otp adapter.OTPService
}

func (a flowAuth) SendOTP(ctx context.Context, req dto.SendOTPRequest) (*dto.SendOTPResponse, error) {
	return a.otp.SendOTP(ctx, req.Identifier, enum.OTPTypePhone)
}
func (a flowAuth) VerifyOTP(ctx context.Context, req dto.VerifyOTPRequest) (*dto.VerifyOTPResponse, error) {
	return a.otp.VerifyOTP(ctx, req.Identifier, enum.OTPTypePhone, req.Code)
}

// Exercises the real HTTP handlers, OTP service, worker handler and Ferzz client
// together. Only queue/cache storage and the external gateway are test doubles.
func TestPhoneOTPHTTPToWorkerToFerzzAndVerification(t *testing.T) {
	received := make(chan map[string]any, 1)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message map[string]any
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Error(err)
		}
		received <- message
		fmt.Fprint(w, `{"status":200,"message":"Success","track_id":"cdd18c14-5ef8-407a-b2b0-d08877a718a7"}`)
	}))
	defer gateway.Close()
	sender, err := smsInfra.NewFerzzSender(smsInfra.FerzzConfig{AccessToken: "flow-test-token", Endpoint: gateway.URL})
	if err != nil {
		t.Fatal(err)
	}
	repo, publisher := &flowOTPRepo{}, &flowPublisher{}
	otp := service.NewOTPService(repo, flowTrx{}, nil, nil, publisher, service.OTPServiceConfig{
		TTL: 3 * time.Minute, VerifiedTTL: 15 * time.Minute, Digits: 5, SMSConfigured: true,
	}, bootstrap.NewConstant())
	authHandler := handler.NewAuthHandler(nil, flowAuth{otp: otp})
	engine := gin.New()
	engine.POST("/api/v1/auth/otp/send", authHandler.SendOTP)
	engine.POST("/api/v1/auth/otp/verify", authHandler.VerifyOTP)
	call := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	sent := call("/api/v1/auth/otp/send", `{"identifier":"09123456789"}`)
	if sent.Code != 200 || !strings.Contains(sent.Body.String(), `"expires_in_seconds":180`) || strings.Contains(sent.Body.String(), "flow-test-token") {
		t.Fatalf("unexpected send response: %s", sent.Body.String())
	}
	code := repo.code
	workerHandler := newSMSHandler(sender, repo)
	if err := workerHandler(context.Background(), smsTestDelivery{message: publisher.message}); err != nil {
		t.Fatal(err)
	}
	message := <-received
	if message["action"] != "sms" || message["destination"] != "989123456789" || message["payload"].(map[string]any)["code"] != code {
		t.Fatal("worker/gateway did not receive the stored OTP for the expected destination")
	}
	wrong := call("/api/v1/auth/otp/verify", `{"identifier":"09123456789","code":"0000"}`)
	if wrong.Code != 401 {
		t.Fatalf("wrong OTP: %s", wrong.Body.String())
	}
	verified := call("/api/v1/auth/otp/verify", fmt.Sprintf(`{"identifier":"09123456789","code":%q}`, code))
	if verified.Code != 200 || !repo.verified || !strings.Contains(verified.Body.String(), `"status":"verified"`) {
		t.Fatalf("verification failed: %s", verified.Body.String())
	}
	consumed := call("/api/v1/auth/otp/verify", fmt.Sprintf(`{"identifier":"09123456789","code":%q}`, code))
	if consumed.Code != 404 {
		t.Fatalf("consumed code accepted: %s", consumed.Body.String())
	}
	if err := workerHandler(context.Background(), smsTestDelivery{message: publisher.message}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
		t.Fatal("consumed OTP sent again")
	default:
	}
}
