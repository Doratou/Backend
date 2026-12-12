package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/pkg/phone"
)

const FerzzSendURL = "https://gateway.ferzz.ir/send"

type FerzzConfig struct {
	AccessToken string
	// Endpoint is optional and primarily useful for contract tests.
	Endpoint string
	Timeout  time.Duration
}

type FerzzSender struct {
	token    string
	endpoint string
	client   *http.Client
}

type ferzzPayload struct {
	Code string `json:"code"`
}

type ferzzRequest struct {
	Token       string       `json:"token"`
	Destination string       `json:"destination"`
	Action      string       `json:"action"`
	Payload     ferzzPayload `json:"payload"`
}

var _ adapter.SMSSender = (*FerzzSender)(nil)

// DeliveryError deliberately excludes the response body, phone number, OTP and
// access token. Only transient failures should be retried by the worker.
type DeliveryError struct {
	StatusCode int
	Code       string
	Retryable  bool
	cause      error
}

func (e *DeliveryError) Error() string {
	return fmt.Sprintf("ferzz SMS request failed (status=%d, code=%s)", e.StatusCode, e.Code)
}

func (e *DeliveryError) Unwrap() error { return e.cause }

func NewFerzzSender(cfg FerzzConfig) (*FerzzSender, error) {
	token := strings.TrimSpace(cfg.AccessToken)
	if token == "" {
		return nil, errors.New("FERZZ_ACCESS_TOKEN is required for SMS delivery")
	}
	if strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("invalid FERZZ_ACCESS_TOKEN")
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = FerzzSendURL
	}
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, errors.New("invalid Ferzz endpoint")
	}
	loopback := endpoint.Hostname() == "localhost"
	if ip := net.ParseIP(endpoint.Hostname()); ip != nil {
		loopback = ip.IsLoopback()
	}
	if endpoint.Scheme != "https" && !(endpoint.Scheme == "http" && loopback) {
		return nil, errors.New("Ferzz endpoint must use HTTPS")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.Timeout < 0 {
		return nil, errors.New("FERZZ_REQUEST_TIMEOUT must be positive")
	}
	return &FerzzSender{
		token: token, endpoint: endpoint.String(),
		client: &http.Client{
			Timeout: cfg.Timeout,
			// Never forward a token-bearing request to a redirect target.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (s *FerzzSender) Send(ctx context.Context, message payload.SMSPayload) error {
	destination, err := phone.NormalizeMobile(message.Recipient)
	if err != nil {
		return &DeliveryError{Code: "INVALID_DESTINATION"}
	}
	code := message.Tokens["code"]
	if len(code) < 4 || len(code) > 16 {
		return &DeliveryError{Code: "INVALID_CODE"}
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return &DeliveryError{Code: "INVALID_CODE"}
		}
	}
	body, err := json.Marshal(ferzzRequest{
		Token: s.token, Destination: destination, Action: "sms", Payload: ferzzPayload{Code: code},
	})
	if err != nil {
		return &DeliveryError{Code: "ENCODING_ERROR"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return &DeliveryError{Code: "REQUEST_ERROR"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	response, err := s.client.Do(req)
	if err != nil {
		return &DeliveryError{Code: "TRANSPORT_ERROR", Retryable: true, cause: err}
	}
	defer response.Body.Close()
	var result struct {
		Status int `json:"status"`
		Error  *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	// Read a bounded response, including a possible embedded application error.
	raw, readErr := io.ReadAll(io.LimitReader(response.Body, (16<<10)+1))
	decodeErr := json.Unmarshal(raw, &result)
	status := response.StatusCode
	if status == http.StatusOK && result.Status >= 400 && result.Status <= 599 {
		status = result.Status
	}
	if status != http.StatusOK {
		providerCode := "HTTP_ERROR"
		if result.Error != nil && safeErrorCode(result.Error.Code) {
			providerCode = result.Error.Code
		}
		return &DeliveryError{StatusCode: status, Code: providerCode,
			Retryable: status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500}
	}
	if readErr != nil || len(raw) > 16<<10 || decodeErr != nil || result.Status != http.StatusOK || result.Error != nil {
		return &DeliveryError{StatusCode: status, Code: "INVALID_RESPONSE", Retryable: true}
	}
	return nil // Accepted by the provider; handset delivery is reported in Ferzz's panel.
}

func safeErrorCode(value string) bool {
	// Documented provider errors are D01/D02, T01..T05, N01, etc.
	return len(value) == 3 && value[0] >= 'A' && value[0] <= 'Z' &&
		value[1] >= '0' && value[1] <= '9' && value[2] >= '0' && value[2] <= '9'
}
