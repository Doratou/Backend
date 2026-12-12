package bootstrap

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSMSConfigLoadsTokenWithoutExposingIt(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("FERZZ_ACCESS_TOKEN=file-test-token\nFERZZ_REQUEST_TIMEOUT=7s\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FERZZ_ACCESS_TOKEN", "environment-test-token")
	t.Setenv("FERZZ_REQUEST_TIMEOUT", "9s")
	env, err := NewEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if env.SMS.FerzzAccessToken != "environment-test-token" || env.SMS.RequestTimeout != 9*time.Second {
		t.Fatal("process environment did not override .env")
	}
	raw, err := json.Marshal(env)
	if err != nil || strings.Contains(string(raw), "environment-test-token") || strings.Contains(string(raw), "file-test-token") {
		t.Fatal("access token leaked into bootstrap JSON")
	}
}

func TestSMSConfigDefaultsAndTimeoutValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("FERZZ_ACCESS_TOKEN=\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FERZZ_ACCESS_TOKEN", "")
	t.Setenv("FERZZ_REQUEST_TIMEOUT", "")
	env, err := NewEnvironment()
	if err != nil || env.SMS.FerzzAccessToken != "" || env.SMS.RequestTimeout != 10*time.Second {
		t.Fatalf("invalid defaults: %v", err)
	}
	for _, value := range []string{"-1s", "0s", "invalid"} {
		t.Setenv("FERZZ_REQUEST_TIMEOUT", value)
		if _, err := NewEnvironment(); err == nil {
			t.Errorf("invalid timeout accepted: %s", value)
		}
	}
}
