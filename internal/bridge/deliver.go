package bridge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"uuid"

	"github.com/Juanqu261/conn/internal/secret"
)

// Delivery limits (decision 0014).
const (
	RequestTimeout = 5 * time.Second
	maxResponse    = 64 << 10
	// MaxAttempts is the first attempt and at most three retries.
	MaxAttempts = 4
	// PauseAfter failed attempts in a row pause a bridge.
	PauseAfter = 5
	// sendingTimeout ends a delivery whose sender vanished mid-request.
	sendingTimeout = 2 * time.Minute
	maxRetryAfter  = time.Hour
	claimBatch     = 20
	pollInterval   = 5 * time.Second
)

// Backoff is the wait before retry n (1-based).
var Backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// Error classes recorded instead of error text, which could quote the URL.
const (
	ClassTimeout     = "timeout"
	ClassNetwork     = "network"
	ClassHTTP        = "http"
	ClassInterrupted = "interrupted"
	ClassKey         = "key"
)

// Result is the outcome of one request, without the URL.
type Result struct {
	Delivered  bool
	HTTPStatus int
	ErrorClass string
	// RetryAfter is a Slack 429's Retry-After, when present.
	RetryAfter time.Duration
}

// Sender posts bodies to webhook URLs.
type Sender struct {
	// Transport defaults to http.DefaultTransport. Tests route requests to
	// a local server with it.
	Transport http.RoundTripper
}

// Send posts body once. It follows no redirect, times out after 5 seconds,
// and reads at most 64 KiB of the response. The returned result never
// contains the URL or error text.
func (s Sender) Send(ctx context.Context, target secret.String, body []byte) Result {
	client := &http.Client{
		Transport: s.Transport,
		Timeout:   RequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.Reveal(), bytes.NewReader(body))
	if err != nil {
		return Result{ErrorClass: ClassNetwork}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Conn-Bridge/1")
	response, err := client.Do(request)
	if err != nil {
		return Result{ErrorClass: classify(err)}
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponse))
	result := Result{HTTPStatus: response.StatusCode}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		result.Delivered = true
		return result
	}
	result.ErrorClass = ClassHTTP
	if response.StatusCode == http.StatusTooManyRequests {
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			result.RetryAfter = min(time.Duration(seconds)*time.Second, maxRetryAfter)
		}
	}
	return result
}

func classify(err error) string {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return ClassTimeout
	}
	return ClassNetwork
}

// Claimed is one delivery the worker owns. Its state is already sending
// and committed, so a crash cannot repeat a successful request.
type Claimed struct {
	DeliveryID uuid.UUID
	BridgeID   uuid.UUID
	ProjectID  uuid.UUID
	Kind       string
	Ciphertext []byte
	KeyID      string
	Message    Message
	// Attempt is this attempt's number, from 1.
	Attempt int
}

// Outcome is what one attempt recorded.
type Outcome struct {
	Result
	AttemptedAt time.Time
	// NextAttemptAt is set when the delivery should be retried.
	NextAttemptAt *time.Time
}

// Store is the persistence the worker needs. Record runs in one
// transaction: it updates the delivery and its bridge, and pauses the bridge
// with an event and owner notifications after PauseAfter failures in a row.
type Store interface {
	// ExpireSending ends deliveries left in sending before cutoff as
	// unknown, without retrying them.
	ExpireSending(ctx context.Context, cutoff time.Time) error
	// ClaimDue moves at most limit due deliveries of active bridges to
	// sending, with FOR UPDATE SKIP LOCKED, and commits.
	ClaimDue(ctx context.Context, now time.Time, limit int) ([]Claimed, error)
	Record(ctx context.Context, delivery Claimed, outcome Outcome) error
	// Reseal replaces a bridge's ciphertext sealed with an earlier key.
	Reseal(ctx context.Context, bridgeID uuid.UUID, ciphertext []byte, keyID string) error
}

// Worker delivers due bridge messages. One runs per conn server instance.
type Worker struct {
	Store  Store
	Keys   *Keyring
	Sender Sender
	Log    *slog.Logger
	// Now defaults to the real clock.
	Now func() time.Time
}

// Run delivers until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if _, err := w.RunOnce(ctx); err != nil && ctx.Err() == nil {
			w.Log.Warn("bridge delivery pass failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunOnce delivers every due message once and reports how many it attempted.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	now := w.now()
	if err := w.Store.ExpireSending(ctx, now.Add(-sendingTimeout)); err != nil {
		return 0, err
	}
	total := 0
	for {
		claimed, err := w.Store.ClaimDue(ctx, w.now(), claimBatch)
		if err != nil {
			return total, err
		}
		for _, delivery := range claimed {
			if err := w.deliver(ctx, delivery); err != nil {
				return total, err
			}
			total++
		}
		if len(claimed) < claimBatch {
			return total, nil
		}
	}
}

func (w *Worker) deliver(ctx context.Context, delivery Claimed) error {
	result := Result{ErrorClass: ClassKey}
	target, err := w.Keys.Open(delivery.BridgeID, delivery.Ciphertext, delivery.KeyID)
	if err == nil {
		if delivery.KeyID != w.Keys.CurrentID() {
			if sealed, keyID, err := w.Keys.Seal(delivery.BridgeID, target); err == nil {
				if err := w.Store.Reseal(ctx, delivery.BridgeID, sealed, keyID); err != nil {
					w.Log.Warn("bridge URL re-encryption failed", "bridge_id", delivery.BridgeID, "error", err)
				}
			}
		}
		body, err := Body(delivery.Kind, delivery.Message)
		if err != nil {
			return err
		}
		result = w.Sender.Send(ctx, target, body)
	} else {
		w.Log.Warn("bridge URL cannot be opened", "bridge_id", delivery.BridgeID, "error", err)
	}
	outcome := Outcome{Result: result, AttemptedAt: w.now()}
	if !result.Delivered && delivery.Attempt < MaxAttempts {
		wait := Backoff[delivery.Attempt-1]
		if result.RetryAfter > wait {
			wait = result.RetryAfter
		}
		next := outcome.AttemptedAt.Add(wait)
		outcome.NextAttemptAt = &next
	}
	if !result.Delivered {
		w.Log.Info("bridge delivery failed", "bridge_id", delivery.BridgeID, "attempt", delivery.Attempt,
			"http_status", result.HTTPStatus, "error_class", result.ErrorClass)
	}
	// The request has happened; record it even if the caller is stopping.
	return w.Store.Record(context.WithoutCancel(ctx), delivery, outcome)
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now().UTC().Truncate(time.Microsecond)
	}
	return time.Now().UTC().Truncate(time.Microsecond)
}
