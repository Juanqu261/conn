package bridge_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/Juanqu261/conn/internal/bridge"
	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

const slackURL = "https://hooks.slack.com/services/T0000/B0000/XXXXsecretXXXX"

// TestValidate holds the exact-host rule that keeps a free-form URL from
// becoming a request-forgery path.
func TestValidate(t *testing.T) {
	tests := []struct {
		url  string
		kind string
	}{
		{slackURL, protocol.BridgeSlack},
		{"https://discord.com/api/webhooks/123456789/abcDEF-ghi_jkl", protocol.BridgeDiscord},
		{"http://hooks.slack.com/services/T0000/B0000/XXXX", ""},
		{"https://hooks.slack.com.evil.example/services/T/B/X", ""},
		{"https://evilhooks.slack.com/services/T/B/X", ""},
		{"https://hooks.slack.com:8443/services/T/B/X", ""},
		{"https://user:pass@hooks.slack.com/services/T/B/X", ""},
		{"https://hooks.slack.com@169.254.169.254/services/T/B/X", ""},
		{"https://HOOKS.SLACK.COM/services/T/B/X", ""},
		{"https://hooks.slack.com/api/webhooks/1/x", ""},
		{"https://hooks.slack.com/services/", ""},
		{"https://hooks.slack.com/services/T/../../admin", ""},
		{"https://hooks.slack.com/services/T/B/X?redirect=https://example.com", ""},
		{"https://hooks.slack.com/services/T/B/X#fragment", ""},
		{"https://hooks.slack.com/services/T/%2e%2e/X", ""},
		{"https://discordapp.com/api/webhooks/1/x", ""},
		{"https://discord.com/api/webhooks/", ""},
		{"https://discord.com/api/v10/webhooks/1/x", ""},
		{"https://127.0.0.1/services/T/B/X", ""},
		{"https://hooks.slack.com/services/T/B/X\n", ""},
		{"https://hooks.slack.com/services/T/B/ X", ""},
	}
	for _, tc := range tests {
		t.Run(tc.url, func(t *testing.T) {
			kind, err := bridge.Validate(secret.New(tc.url))
			if tc.kind == "" {
				if err == nil {
					t.Fatalf("accepted %q as %s", tc.url, kind)
				}
				// The one fixed error never quotes what was submitted.
				if err != bridge.ErrURL {
					t.Fatalf("error = %v, want ErrURL", err)
				}
				return
			}
			if err != nil || kind != tc.kind {
				t.Fatalf("Validate = %q, %v; want %s", kind, err, tc.kind)
			}
		})
	}
	if hint := bridge.Hint(secret.New(slackURL)); hint != "hooks.slack.com …XXXX" {
		t.Fatalf("Hint = %q", hint)
	}
}

func newKey(t *testing.T) secret.String {
	t.Helper()
	key := make([]byte, bridge.KeyBytes)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return secret.New(base64.StdEncoding.EncodeToString(key))
}

// TestKeyring covers sealing, binding to the bridge, and rotation.
func TestKeyring(t *testing.T) {
	oldKey, newKeyValue := newKey(t), newKey(t)
	oldRing, err := bridge.ParseKeyring(oldKey, secret.String{})
	if err != nil {
		t.Fatal(err)
	}
	bridgeID, otherID := uuid.NewV7(), uuid.NewV7()
	sealed, keyID, err := oldRing.Seal(bridgeID, secret.New(slackURL))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("hooks.slack.com")) {
		t.Fatal("ciphertext contains the URL")
	}
	if _, err := oldRing.Open(otherID, sealed, keyID); err == nil {
		t.Fatal("a ciphertext opened for another bridge")
	}

	rotated, err := bridge.ParseKeyring(newKeyValue, secret.New(" "+oldKey.Reveal()+" ,"))
	if err != nil {
		t.Fatal(err)
	}
	if rotated.CurrentID() == keyID {
		t.Fatal("the rotated keyring kept the old key as current")
	}
	opened, err := rotated.Open(bridgeID, sealed, keyID)
	if err != nil || opened.Reveal() != slackURL {
		t.Fatalf("rotated Open = %v", err)
	}
	withoutOld, err := bridge.ParseKeyring(newKeyValue, secret.String{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withoutOld.Open(bridgeID, sealed, keyID); err == nil {
		t.Fatal("a retired key still opened the ciphertext")
	}
	for _, bad := range []string{"", "short", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		if _, err := bridge.ParseKeyring(secret.New(bad), secret.String{}); err == nil {
			t.Fatalf("ParseKeyring accepted %q", bad)
		}
	}
}

// TestBody checks that names cannot format, link, or ping, and that the
// link is never visible text.
func TestBody(t *testing.T) {
	message := bridge.Message{Text: "@ana's “<!channel> *now* [x](https://evil)” collides on contract:Pay", Link: "https://lab.example/p/x~1/stitches/2"}
	slack, err := bridge.Body(protocol.BridgeSlack, message)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Text   string `json:"text"`
		Blocks []struct {
			Elements []struct {
				URL string `json:"url"`
			} `json:"elements"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(slack, &s); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.Text, "<!channel>") || strings.Contains(s.Text, message.Link) || s.Blocks[1].Elements[0].URL != message.Link {
		t.Fatalf("slack body = %s", slack)
	}

	discord, err := bridge.Body(protocol.BridgeDiscord, message)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Content         string              `json:"content"`
		AllowedMentions map[string][]string `json:"allowed_mentions"`
	}
	if err := json.Unmarshal(discord, &d); err != nil {
		t.Fatal(err)
	}
	if parse, ok := d.AllowedMentions["parse"]; !ok || len(parse) != 0 {
		t.Fatalf("discord allowed_mentions = %v", d.AllowedMentions)
	}
	if strings.Contains(d.Content, "[x](") || !strings.Contains(d.Content, "[Open in Conn Lab](<"+message.Link+">)") {
		t.Fatalf("discord content = %q", d.Content)
	}
}

// redirectTo routes every request to a local test server, standing in for
// hooks.slack.com.
type redirectTo struct{ target *url.URL }

func (r redirectTo) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme, clone.URL.Host = r.target.Scheme, r.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

// TestSend covers success, no redirect following, Retry-After, and errors
// that never carry the URL.
func TestSend(t *testing.T) {
	followed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/services/ok":
			w.WriteHeader(http.StatusOK)
		case "/services/redirect":
			http.Redirect(w, r, "/services/followed", http.StatusFound)
		case "/services/followed":
			followed = true
		case "/services/limited":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	sender := bridge.Sender{Transport: redirectTo{target}}
	ctx := context.Background()

	if result := sender.Send(ctx, secret.New("https://hooks.slack.com/services/ok"), []byte(`{}`)); !result.Delivered || result.HTTPStatus != 200 {
		t.Fatalf("ok = %+v", result)
	}
	if result := sender.Send(ctx, secret.New("https://hooks.slack.com/services/redirect"), []byte(`{}`)); result.Delivered || followed || result.HTTPStatus != http.StatusFound {
		t.Fatalf("redirect = %+v, followed %v", result, followed)
	}
	if result := sender.Send(ctx, secret.New("https://hooks.slack.com/services/limited"), []byte(`{}`)); result.Delivered || result.RetryAfter != 2*time.Minute {
		t.Fatalf("limited = %+v", result)
	}
	broken := bridge.Sender{Transport: redirectTo{&url.URL{Scheme: "http", Host: "127.0.0.1:1"}}}
	if result := broken.Send(ctx, secret.New(slackURL), []byte(`{}`)); result.Delivered || result.ErrorClass != bridge.ClassNetwork {
		t.Fatalf("network = %+v", result)
	}
}

// fakeStore records the worker's calls in memory.
type fakeStore struct {
	due      []bridge.Claimed
	outcomes []bridge.Outcome
}

func (s *fakeStore) ExpireSending(context.Context, time.Time) error { return nil }
func (s *fakeStore) ClaimDue(context.Context, time.Time, int) ([]bridge.Claimed, error) {
	due := s.due
	s.due = nil
	return due, nil
}
func (s *fakeStore) Record(_ context.Context, _ bridge.Claimed, outcome bridge.Outcome) error {
	s.outcomes = append(s.outcomes, outcome)
	return nil
}
func (s *fakeStore) Reseal(context.Context, uuid.UUID, []byte, string) error { return nil }

// TestWorkerRetriesWithBackoffAndNeverLogsTheURL drives one failing delivery
// through every attempt.
func TestWorkerRetriesWithBackoffAndNeverLogsTheURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	keys, err := bridge.ParseKeyring(newKey(t), secret.String{})
	if err != nil {
		t.Fatal(err)
	}
	bridgeID := uuid.NewV7()
	sealed, keyID, err := keys.Seal(bridgeID, secret.New(slackURL))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	store := &fakeStore{}
	worker := &bridge.Worker{Store: store, Keys: keys, Sender: bridge.Sender{Transport: redirectTo{target}},
		Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})), Now: func() time.Time { return now }}

	for attempt := 1; attempt <= bridge.MaxAttempts; attempt++ {
		store.due = []bridge.Claimed{{DeliveryID: uuid.NewV7(), BridgeID: bridgeID, Kind: protocol.BridgeSlack,
			Ciphertext: sealed, KeyID: keyID, Message: bridge.Message{Text: "x", Link: "https://lab"}, Attempt: attempt}}
		if _, err := worker.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		outcome := store.outcomes[len(store.outcomes)-1]
		if outcome.Delivered || outcome.HTTPStatus != 500 {
			t.Fatalf("attempt %d = %+v", attempt, outcome)
		}
		if attempt < bridge.MaxAttempts {
			if outcome.NextAttemptAt == nil || outcome.NextAttemptAt.Sub(now) != bridge.Backoff[attempt-1] {
				t.Fatalf("attempt %d retry = %v", attempt, outcome.NextAttemptAt)
			}
		} else if outcome.NextAttemptAt != nil {
			t.Fatal("the last attempt scheduled another retry")
		}
	}
	if strings.Contains(logs.String(), "XXXXsecretXXXX") || strings.Contains(logs.String(), "hooks.slack.com") {
		t.Fatalf("logs contain the URL:\n%s", logs.String())
	}
}
