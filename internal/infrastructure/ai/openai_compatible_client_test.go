package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
)

func TestNewClientFromEnv(t *testing.T) {
	avalaiCfg := bootstrap.AvalAIConfig{
		APIKey:  "avalai-key",
		BaseURL: "https://api.avalai.ir/v1",
		Model:   "gpt-4o-mini",
	}
	trCfg := bootstrap.TokenRouterConfig{
		APIKey:  "tr-key",
		BaseURL: "https://api.tokenrouter.com/v1",
		Model:   "deepseek/deepseek-v4.1-flash-1017-free",
	}

	t.Run("defaults to avalai when provider is empty", func(t *testing.T) {
		client, model, err := NewClientFromEnv(bootstrap.AIConfig{}, avalaiCfg, trCfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if client == nil {
			t.Fatal("expected non-nil client")
		}
		if model != avalaiCfg.Model {
			t.Fatalf("expected model %q, got %q", avalaiCfg.Model, model)
		}
	})

	t.Run("selects tokenrouter case-insensitively", func(t *testing.T) {
		client, model, err := NewClientFromEnv(bootstrap.AIConfig{Provider: " TokenRouter "}, avalaiCfg, trCfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if client == nil {
			t.Fatal("expected non-nil client")
		}
		if model != trCfg.Model {
			t.Fatalf("expected model %q, got %q", trCfg.Model, model)
		}
	})

	t.Run("rejects unknown provider", func(t *testing.T) {
		_, _, err := NewClientFromEnv(bootstrap.AIConfig{Provider: "unknown"}, avalaiCfg, trCfg)
		if err == nil {
			t.Fatal("expected error for unknown provider")
		}
	})
}

func TestOpenAICompatibleClient_Complete(t *testing.T) {
	var authHeader string
	var reqPath string
	var gotReq chatRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		reqPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"summary\":\"ok\",\"items\":[]}"}}]}`))
	}))
	defer srv.Close()

	client := NewOpenAICompatibleClient(OpenAICompatibleConfig{
		ProviderName: ProviderTokenRouter,
		APIKey:       "sk-test",
		BaseURL:      srv.URL + "/",
		Model:        "deepseek/deepseek-v4.1-flash-1017-free",
	})

	out, err := client.Complete(context.Background(), "sys", "usr")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != `{"summary":"ok","items":[]}` {
		t.Fatalf("unexpected output: %q", out)
	}
	if authHeader != "Bearer sk-test" {
		t.Fatalf("unexpected auth header: %q", authHeader)
	}
	if reqPath != "/chat/completions" {
		t.Fatalf("unexpected path: %q", reqPath)
	}
	if gotReq.Model != "deepseek/deepseek-v4.1-flash-1017-free" {
		t.Fatalf("unexpected model: %q", gotReq.Model)
	}
	if len(gotReq.Messages) != 2 || gotReq.Messages[0].Role != "system" || gotReq.Messages[1].Role != "user" {
		t.Fatalf("unexpected messages: %+v", gotReq.Messages)
	}
	if gotReq.ResponseFormat["type"] != "json_object" {
		t.Fatalf("expected json_object response format, got %+v", gotReq.ResponseFormat)
	}
}

func TestOpenAICompatibleClient_RetryAndNonRetryableError(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	client := NewOpenAICompatibleClient(OpenAICompatibleConfig{
		ProviderName: ProviderTokenRouter,
		APIKey:       "sk-test",
		BaseURL:      srv.URL,
		Model:        "test-model",
	})

	out, err := client.Complete(context.Background(), "sys", "usr")
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if out != "ok" || attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts and 'ok', got %d attempts and %q", attempts.Load(), out)
	}

	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`bad request`))
	}))
	defer srvBad.Close()

	badClient := NewOpenAICompatibleClient(OpenAICompatibleConfig{
		ProviderName: ProviderTokenRouter,
		APIKey:       "sk-test",
		BaseURL:      srvBad.URL,
		Model:        "test-model",
	})
	_, err = badClient.Complete(context.Background(), "sys", "usr")
	if err == nil || !strings.Contains(err.Error(), "tokenrouter status 400") {
		t.Fatalf("expected tokenrouter status 400 error, got: %v", err)
	}
}

func TestOpenAICompatibleClient_RespectsConfiguredTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	client, _, err := NewClientFromEnv(
		bootstrap.AIConfig{Provider: ProviderTokenRouter, RequestTimeout: 40 * time.Millisecond},
		bootstrap.AvalAIConfig{},
		bootstrap.TokenRouterConfig{APIKey: "sk-test", BaseURL: srv.URL, Model: "test-model"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = client.Complete(context.Background(), "sys", "usr")
	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}
