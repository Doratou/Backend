package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-telegram/bot"
)

// ErrorKind categorizes Telegram Bot API failures for queue retry vs skip decisions.
type ErrorKind int

const (
	ErrorKindTransient ErrorKind = iota
	ErrorKindRateLimit
	ErrorKindPermanentRecipient
)

// Client owns the single shared *bot.Bot instance and coordinates inbound update delivery
// (Long Polling or standalone Webhook HTTP server) alongside outbound API usage.
type Client struct {
	cfg Config
	bot *bot.Bot
}

// NewClient initializes and validates the single shared Telegram Bot client.
func NewClient(cfg Config, extraOpts ...bot.Option) (*Client, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	httpClient := &http.Client{
		Timeout: cfg.PollTimeout + 15*time.Second,
	}

	opts := []bot.Option{
		bot.WithWorkers(cfg.Workers),
		bot.WithShutdownGrace(5 * time.Second),
		bot.WithHTTPClient(cfg.PollTimeout, httpClient),
		bot.WithErrorsHandler(cfg.Logger.ErrorsHandler()),
	}

	if cfg.Logger != nil {
		opts = append(opts, bot.WithDebugHandler(cfg.Logger.DebugHandler()))
	}
	if cfg.Debug {
		opts = append(opts, bot.WithDebug())
	}

	if cfg.WebhookSecretToken != "" {
		opts = append(opts, bot.WithWebhookSecretToken(cfg.WebhookSecretToken))
	}
	if cfg.ServerURL != "" {
		opts = append(opts, bot.WithServerURL(cfg.ServerURL))
	}
	if cfg.SkipGetMe {
		opts = append(opts, bot.WithSkipGetMe())
	}

	opts = append(opts, extraOpts...)

	b, err := bot.New(cfg.BotToken, opts...)
	if err != nil {
		return nil, fmt.Errorf("telegram: initialize bot client: %w", err)
	}

	return &Client{
		cfg: cfg,
		bot: b,
	}, nil
}

// Bot returns the underlying shared *bot.Bot client.
func (c *Client) Bot() *bot.Bot {
	if c == nil {
		return nil
	}
	return c.bot
}

// Config returns the resolved client configuration.
func (c *Client) Config() Config {
	return c.cfg
}

// WebhookHTTPHandler builds the HTTP handler serving Telegram webhook deliveries and /health.
func (c *Client) WebhookHTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(c.cfg.WebhookPath, c.bot.WebhookHandler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	return mux
}

// RunUpdates starts receiving updates in either polling or standalone webhook mode and blocks
// until ctx is canceled or an unrecoverable HTTP listener error occurs.
func (c *Client) RunUpdates(ctx context.Context) error {
	if c == nil || c.bot == nil {
		return errors.New("telegram: client is not initialized")
	}

	switch c.cfg.UpdateMode {
	case UpdateModePolling:
		return c.runPolling(ctx)
	case UpdateModeWebhook:
		return c.runWebhook(ctx)
	default:
		return fmt.Errorf("telegram: unsupported update mode %q", c.cfg.UpdateMode)
	}
}

func (c *Client) runPolling(ctx context.Context) error {
	delCtx, cancelDel := context.WithTimeout(ctx, 10*time.Second)
	_, err := c.bot.DeleteWebhook(delCtx, &bot.DeleteWebhookParams{DropPendingUpdates: false})
	cancelDel()
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("telegram: delete webhook before polling: %w", err)
	}

	c.cfg.Logger.Infof("[TELEGRAM ENGINE] Starting bot in POLLING mode (workers=%d, poll_timeout=%v)",
		c.cfg.Workers, c.cfg.PollTimeout)
	c.bot.Start(ctx)
	return nil
}

func (c *Client) runWebhook(ctx context.Context) error {
	if c.cfg.WebhookSetOnStart && c.cfg.WebhookURL != "" {
		setCtx, cancelSet := context.WithTimeout(ctx, 10*time.Second)
		_, err := c.bot.SetWebhook(setCtx, &bot.SetWebhookParams{
			URL:         c.cfg.WebhookURL,
			SecretToken: c.cfg.WebhookSecretToken,
		})
		cancelSet()
		if err != nil && ctx.Err() == nil {
			return fmt.Errorf("telegram: register webhook %q: %w", c.cfg.WebhookURL, err)
		}
		c.cfg.Logger.Infof("[TELEGRAM ENGINE] Webhook registered at %s", c.cfg.WebhookURL)
	}

	srv := &http.Server{
		Addr:              c.cfg.WebhookListenAddr,
		Handler:           c.WebhookHTTPHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	webhookCtx, cancelWebhook := context.WithCancel(ctx)
	defer cancelWebhook()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.bot.StartWebhook(webhookCtx)
	}()

	errCh := make(chan error, 1)
	go func() {
		c.cfg.Logger.Infof("[TELEGRAM ENGINE] Starting standalone WEBHOOK server on %s%s (workers=%d)",
			c.cfg.WebhookListenAddr, c.cfg.WebhookPath, c.cfg.Workers)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	var runErr error
	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			runErr = fmt.Errorf("telegram: webhook HTTP server error: %w", err)
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil && runErr == nil {
		c.cfg.Logger.Warnf("[TELEGRAM ENGINE WARNING] webhook HTTP shutdown error: %v", err)
	}

	cancelWebhook()
	wg.Wait()
	return runErr
}

// ClassifyError inspects a Telegram API error to decide whether delivery failed permanently
// for the target recipient, hit rate limiting (returning Retry-After), or failed transiently.
func ClassifyError(err error) (ErrorKind, time.Duration) {
	if err == nil {
		return ErrorKindTransient, 0
	}

	if errors.Is(err, bot.ErrorForbidden) || errors.Is(err, bot.ErrorBadRequest) || errors.Is(err, bot.ErrorNotFound) {
		return ErrorKindPermanentRecipient, 0
	}

	var rateErr *bot.TooManyRequestsError
	if errors.As(err, &rateErr) {
		var retryAfter time.Duration
		if rateErr.RetryAfter > 0 {
			retryAfter = time.Duration(rateErr.RetryAfter) * time.Second
		}
		return ErrorKindRateLimit, retryAfter
	}
	if errors.Is(err, bot.ErrorTooManyRequests) || bot.IsTooManyRequestsError(err) {
		return ErrorKindRateLimit, 0
	}

	return ErrorKindTransient, 0
}
