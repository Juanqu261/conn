package postgres_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/bridge"
	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

type toServer struct{ target *url.URL }

func (s toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme, clone.URL.Host = s.target.Scheme, s.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

// webhook stands in for hooks.slack.com and records what it received.
type webhook struct {
	mu     sync.Mutex
	status int
	bodies []string
}

func (h *webhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bodies = append(h.bodies, string(body))
	w.WriteHeader(h.status)
}

func (h *webhook) received() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string{}, h.bodies...)
}

func (h *webhook) set(status int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.status = status
}

// TestBridgeDeliveryIsAtMostOnceRetriesAndPauses protects decision 0014:
// a bridged event is delivered once, carries names and a Lab link but no
// identifier, comment, or rationale text, failures retry on the backoff
// schedule, five failed attempts in a row pause the bridge with an event
// and an owner notification, an interrupted send is never retried, and the
// URL appears in no log line, response, or event.
func TestBridgeDeliveryIsAtMostOnceRetriesAndPauses(t *testing.T) {
	const hookURL = "https://hooks.slack.com/services/T0000/B0000/AbCdsecretWXYZ"
	f := newLifecycleFixture(t)
	ctx, p := f.ctx, f.projects
	hook := &webhook{status: http.StatusOK}
	server := httptest.NewServer(hook)
	defer server.Close()
	target, _ := url.Parse(server.URL)
	key := make([]byte, bridge.KeyBytes)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	keys, err := bridge.ParseKeyring(secret.New(base64.StdEncoding.EncodeToString(key)), secret.String{})
	if err != nil {
		t.Fatal(err)
	}
	sender := bridge.Sender{Transport: toServer{target}}
	p.Bridges = application.BridgeSettings{Keys: keys, LabURL: "https://lab.example", Sender: sender}
	var logs bytes.Buffer
	now := time.Now().UTC()
	worker := &bridge.Worker{Store: application.BridgeDeliveries{Projects: p}, Keys: keys, Sender: sender,
		Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})), Now: func() time.Time { return now }}
	run := func() int {
		t.Helper()
		n, err := worker.RunOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, err := p.AddBridge(ctx, f.member, f.projectID, protocol.BridgeInput{URL: hookURL, EventKinds: []string{protocol.BridgeCollisionOpened}}); err == nil {
		t.Fatal("a member added a bridge")
	}
	if _, err := p.AddBridge(ctx, f.owner, f.projectID, protocol.BridgeInput{URL: "https://hooks.slack.com.evil.example/services/T/B/X", EventKinds: []string{protocol.BridgeCollisionOpened}}); err == nil {
		t.Fatal("a look-alike host was accepted")
	}
	added, err := p.AddBridge(ctx, f.owner, f.projectID, protocol.BridgeInput{URL: hookURL,
		EventKinds: []string{protocol.BridgeCollisionDecided, protocol.BridgeCollisionOpened}})
	if err != nil {
		t.Fatal(err)
	}
	if added.Data.URLHint != "hooks.slack.com …WXYZ" {
		t.Fatalf("hint = %q", added.Data.URLHint)
	}

	f.publish(t, f.owner, f.ownerParticipant, f.leftID, "invariant:checkout:one-charge")
	f.publish(t, f.member, f.memberParticipant, f.rightID, "invariant:checkout:one-charge")
	collision := f.only(t, 1)
	if _, err := p.PostComment(ctx, f.member, f.projectID, protocol.CommentInput{
		Anchor: protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: collision.CollisionID}, BodyMarkdown: "Private reasoning stays in the Lab.",
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Now().UTC().Add(time.Second)
	if attempted := run(); attempted != 1 {
		t.Fatalf("first pass attempted %d deliveries, want the collision opening", attempted)
	}
	if attempted := run(); attempted != 0 || len(hook.received()) != 1 {
		t.Fatalf("a delivered message was sent again: %d, %d", attempted, len(hook.received()))
	}
	opened := hook.received()[0]
	for _, forbidden := range []string{collision.CollisionID.String(), "Private reasoning", f.leftID.String()} {
		if strings.Contains(strings.SplitN(opened, `"url"`, 2)[0], forbidden) {
			t.Fatalf("message text contains %q: %s", forbidden, opened)
		}
	}
	if !strings.Contains(opened, "@lifecycle-owner") || !strings.Contains(opened, "invariant:checkout:one-charge") ||
		!strings.Contains(opened, "https://lab.example/p/"+f.projectID.String()+"/stitches/"+collision.CollisionID.String()) {
		t.Fatalf("message lacks names, the subject, or the Lab link: %s", opened)
	}

	// A failing endpoint: four attempts on the backoff schedule.
	hook.set(http.StatusInternalServerError)
	if _, err := p.DecideResolution(ctx, f.owner, f.projectID, collision.CollisionID, protocol.ResolutionDecisionInput{Kind: "sequencing", RationaleMarkdown: "Secret rationale text."}); err != nil {
		t.Fatal(err)
	}
	now = time.Now().UTC().Add(time.Second)
	for i, wait := range append([]time.Duration{0}, bridge.Backoff...) {
		now = now.Add(wait)
		if attempted := run(); attempted != 1 {
			t.Fatalf("attempt %d ran %d deliveries", i+1, attempted)
		}
		if i < len(bridge.Backoff) {
			if early := run(); early != 0 {
				t.Fatalf("retry %d ran before its backoff", i+1)
			}
		}
	}
	if strings.Contains(strings.Join(hook.received(), ""), "Secret rationale") {
		t.Fatal("a decision rationale was bridged")
	}
	if list, err := p.ListBridges(ctx, f.owner, f.projectID); err != nil || list.Data.Bridges[0].ConsecutiveFailures != 4 || list.Data.Bridges[0].State != protocol.BridgeActive {
		t.Fatalf("after four failures = %+v, %v", list.Data, err)
	}

	// A fifth failure in a row pauses the bridge and notifies its owner.
	if _, err := p.UpdateBridge(ctx, f.owner, f.projectID, added.Data.BridgeID, protocol.BridgeUpdateInput{
		EventKinds: []string{protocol.BridgeCollisionOpened, protocol.BridgeCollisionDecided, protocol.BridgeObjectiveRevision},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.CreateObjectiveRevision(ctx, f.owner, f.projectID, protocol.ObjectiveRevisionInput{
		ObjectiveID: f.objectiveID, Title: "Coordinate payment changes", OverviewMarkdown: "Keep payment and refund behavior coordinated.", AccountableHumanID: f.owner,
	}, 1); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	run()
	list, err := p.ListBridges(ctx, f.owner, f.projectID)
	if err != nil || list.Data.Bridges[0].State != protocol.BridgePaused || list.Data.Bridges[0].PausedReason != protocol.PausedByFailures {
		t.Fatalf("after five failures = %+v, %v", list.Data, err)
	}
	notes, err := p.Notifications(ctx, f.owner, &f.projectID, false)
	if err != nil {
		t.Fatal(err)
	}
	paused := false
	for _, n := range notes.Notifications {
		paused = paused || (n.Kind == protocol.NotifyBridgePaused && n.Subject.ID == added.Data.BridgeID)
	}
	if !paused {
		t.Fatalf("owner notifications lack the pause: %+v", notes.Notifications)
	}
	before := len(hook.received())
	now = now.Add(time.Hour)
	if attempted := run(); attempted != 0 || len(hook.received()) != before {
		t.Fatal("a paused bridge delivered")
	}

	// Resume; a delivery claimed by a worker that then vanished is never
	// retried, so it cannot repeat a request that may have succeeded.
	hook.set(http.StatusOK)
	if _, err := p.UpdateBridge(ctx, f.owner, f.projectID, added.Data.BridgeID, protocol.BridgeUpdateInput{State: protocol.BridgeActive}); err != nil {
		t.Fatal(err)
	}
	store := application.BridgeDeliveries{Projects: p}
	claimed, err := store.ClaimDue(ctx, now, 10)
	if err != nil || len(claimed) == 0 {
		t.Fatalf("claim = %d, %v", len(claimed), err)
	}
	if err := store.ExpireSending(ctx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if attempted := run(); attempted != 0 {
		t.Fatalf("an interrupted delivery was retried %d times", attempted)
	}

	// The URL is nowhere: not in logs, list responses, or events.
	listed, _ := protocol.Encode(list.Data)
	events, err := p.Events(ctx, f.owner, f.projectID, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	encodedEvents, _ := json.Marshal(events.Data)
	for name, text := range map[string]string{"logs": logs.String(), "bridge list": string(listed), "events": string(encodedEvents)} {
		if strings.Contains(text, "AbCdsecret") || strings.Contains(text, "/services/T0000") {
			t.Fatalf("%s contain the webhook URL:\n%s", name, text)
		}
	}
	if err := p.DeleteBridge(ctx, f.owner, f.projectID, added.Data.BridgeID); err != nil {
		t.Fatal(err)
	}
}
