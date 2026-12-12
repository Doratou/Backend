package sms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

func testSMS() payload.SMSPayload {
	return payload.SMSPayload{Recipient: "09123456789", TemplateID: "otp_verify", Tokens: map[string]string{"code": "01234"}}
}

func TestFerzzRequestMatchesDocumentedContract(t *testing.T) {
	receivedRequests := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/send" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected request method, path or content type")
		}
		var received map[string]any
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Error(err)
		}
		receivedRequests <- received
		fmt.Fprint(w, `{"status":200,"message":"Success","track_id":"cdd18c14-5ef8-407a-b2b0-d08877a718a7"}`)
	}))
	defer server.Close()
	sender, err := NewFerzzSender(FerzzConfig{AccessToken: "contract-test-token", Endpoint: server.URL + "/send"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), testSMS()); err != nil {
		t.Fatal(err)
	}
	received := <-receivedRequests
	if len(received) != 4 || received["token"] != "contract-test-token" || received["action"] != "sms" || received["destination"] != "989123456789" {
		t.Fatalf("unexpected provider contract fields: %v", received)
	}
	if received["payload"].(map[string]any)["code"] != "01234" {
		t.Fatal("leading zero in code was lost")
	}
}

func TestFerzzFailureClassificationAndRedaction(t *testing.T) {
	tests := []struct {
		name       string
		httpStatus int
		body       string
		code       string
		retry      bool
	}{
		{"invalid number", 400, `{"status":400,"error":{"code":"D01"}}`, "D01", false},
		{"invalid token", 403, `{"status":403,"error":{"code":"T01"}}`, "T01", false},
		{"inactive service", 404, `{"status":404,"error":{"code":"T02"}}`, "T02", false},
		{"no credit", 403, `{"status":403,"error":{"code":"T05"}}`, "T05", false},
		{"cooldown", 429, `{"status":429,"error":{"code":"T03"}}`, "T03", true},
		{"gateway error", 502, `{"status":502,"error":{"code":"N01"}}`, "N01", true},
		{"non JSON error", 503, `unavailable: test-secret 01234 09123456789`, "HTTP_ERROR", true},
		{"embedded failure", 200, `{"status":403,"error":{"code":"T05"}}`, "T05", false},
		{"malformed success", 200, `not json: test-secret 01234`, "INVALID_RESPONSE", true},
		{"empty success", 200, `{}`, "INVALID_RESPONSE", true},
		{"unexpected response", 200, `{"status":200,"error":{"code":"T01"}}`, "INVALID_RESPONSE", true},
		{"untrusted code", 403, `{"status":403,"error":{"code":"test-secret 01234 09123456789"}}`, "HTTP_ERROR", false},
		{"oversized success", 200, strings.Repeat("x", 20<<10), "INVALID_RESPONSE", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.httpStatus)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			sender, err := NewFerzzSender(FerzzConfig{AccessToken: "test-secret", Endpoint: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			err = sender.Send(context.Background(), testSMS())
			var failure *DeliveryError
			if !errors.As(err, &failure) || failure.Code != tt.code || failure.Retryable != tt.retry {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, secret := range []string{"test-secret", "01234", "09123456789"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("sensitive value in error: %v", err)
				}
			}
		})
	}
}

func TestFerzzRejectsInvalidInputWithoutNetworkRequest(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"status":200}`)
	}))
	defer server.Close()
	sender, err := NewFerzzSender(FerzzConfig{AccessToken: "test-token", Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"", "123", "12345678901234567", "a1234", "۱۲۳۴۵"} {
		message := testSMS()
		message.Tokens["code"] = code
		if err := sender.Send(context.Background(), message); err == nil {
			t.Error("accepted malformed OTP")
		}
	}
	message := testSMS()
	message.Recipient = "not-a-number"
	if err := sender.Send(context.Background(), message); err == nil {
		t.Error("accepted invalid destination")
	}
	if calls.Load() != 0 {
		t.Fatal("invalid input reached the provider")
	}
}

func TestFerzzTimeoutCancellationAndRedirect(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(100 * time.Millisecond):
			}
		}))
		defer server.Close()
		sender, _ := NewFerzzSender(FerzzConfig{AccessToken: "token", Endpoint: server.URL, Timeout: 20 * time.Millisecond})
		var failure *DeliveryError
		if err := sender.Send(context.Background(), testSMS()); !errors.As(err, &failure) || !failure.Retryable || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected retryable timeout, got %v", err)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		sender, _ := NewFerzzSender(FerzzConfig{AccessToken: "token"})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := sender.Send(ctx, testSMS()); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation: %v", err)
		}
	})
	t.Run("redirect", func(t *testing.T) {
		var leaked atomic.Bool
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { leaked.Store(true) }))
		defer target.Close()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
		}))
		defer server.Close()
		sender, _ := NewFerzzSender(FerzzConfig{AccessToken: "token", Endpoint: server.URL})
		if err := sender.Send(context.Background(), testSMS()); err == nil {
			t.Fatal("redirect accepted")
		}
		if leaked.Load() {
			t.Fatal("token-bearing request followed redirect")
		}
	})
}

func TestFerzzConfiguration(t *testing.T) {
	for _, cfg := range []FerzzConfig{
		{}, {AccessToken: " \t "}, {AccessToken: "token\r\nvalue"},
		{AccessToken: "token", Endpoint: "http://example.com/send"},
		{AccessToken: "token", Endpoint: "https://user:pass@example.com/send"},
		{AccessToken: "token", Endpoint: "https://example.com/send?token=secret"},
		{AccessToken: "token", Timeout: -time.Second},
	} {
		if _, err := NewFerzzSender(cfg); err == nil {
			t.Errorf("invalid configuration accepted")
		}
	}
	sender, err := NewFerzzSender(FerzzConfig{AccessToken: "token"})
	if err != nil || sender.endpoint != FerzzSendURL || sender.client.Timeout != 10*time.Second {
		t.Fatal("incorrect defaults")
	}
}
