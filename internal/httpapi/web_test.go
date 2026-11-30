package httpapi_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/eventstream"
	"github.com/Juanqu261/conn/internal/httpapi"
	"github.com/Juanqu261/conn/internal/migrations"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/postgres/postgrestest"
	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

const labOrigin = "https://lab.conn.test"

// fakeWebFlow is GitHub's web flow: one code per user, bound to the PKCE
// challenge GitHub received at authorization.
type fakeWebFlow struct {
	mu         sync.Mutex
	challenges map[string]string // state -> code challenge
	codes      map[string]string // code -> GitHub token
	issued     map[string]string // code -> state it was issued for
}

func (f *fakeWebFlow) AuthorizeURL(state, codeChallenge, redirectURI string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.challenges[state] = codeChallenge
	return "https://github.test/login/oauth/authorize?state=" + url.QueryEscape(state) +
		"&redirect_uri=" + url.QueryEscape(redirectURI)
}

func (f *fakeWebFlow) ExchangeCode(_ context.Context, code string, verifier secret.String, redirectURI string) (secret.String, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sum := sha256.Sum256([]byte(verifier.Reveal()))
	if redirectURI != labOrigin+"/v1/auth/github/web/callback" ||
		f.challenges[f.issued[code]] != base64.RawURLEncoding.EncodeToString(sum[:]) {
		return secret.String{}, fmt.Errorf("fake GitHub: verifier or redirect URI mismatch")
	}
	return secret.New(f.codes[code]), nil
}

// TestWebLab protects Conn Lab's public guarantees (decision 0013): GitHub
// web sign-in bound to the browser by state and PKCE; browser sessions only
// in the HttpOnly cookie and never interchangeable with bearer sessions; a
// read-only browser surface in this version; sign-out that a cross-site
// request cannot trigger; Lab routes that reveal nothing before sign-in;
// and an event stream that resumes after Last-Event-ID with no gap.
func TestWebLab(t *testing.T) {
	ctx := context.Background()
	pool := postgrestest.NewDatabase(t)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := migrations.Up(ctx, db, log); err != nil {
		t.Fatal(err)
	}

	githubUsers := map[string]application.GitHubIdentity{
		"gh-alice": {UserID: 1, Login: "alice"},
		"gh-bob":   {UserID: 2, Login: "bob"},
	}
	verify := func(_ context.Context, token secret.String) (application.GitHubIdentity, error) {
		if identity, ok := githubUsers[token.Reveal()]; ok {
			return identity, nil
		}
		return application.GitHubIdentity{}, application.ErrGitHubTokenRejected
	}
	flow := &fakeWebFlow{challenges: map[string]string{}, codes: map[string]string{}, issued: map[string]string{}}
	publicURL, err := httpapi.ParsePublicURL(labOrigin)
	if err != nil {
		t.Fatal(err)
	}
	hub := eventstream.New(2, 10)
	listenCtx, stopListening := context.WithCancel(ctx)
	t.Cleanup(stopListening)
	go postgres.ListenEvents(listenCtx, pool, hub, log)

	newServer := func(backlog int64) *httptest.Server {
		server := httptest.NewServer(httpapi.NewHandler(httpapi.Config{
			Ready:    func(context.Context) error { return nil },
			Auth:     &application.Auth{Store: postgres.AuthStore{Pool: pool}, VerifyToken: verify},
			Projects: &application.Projects{Store: postgres.ProjectStore{Pool: pool}},
			Web: httpapi.WebConfig{
				PublicURL:     publicURL,
				GitHub:        flow,
				Assets:        fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Conn Lab</title>")}},
				Streams:       hub,
				StreamBacklog: backlog,
			},
			Log: log,
		}))
		t.Cleanup(server.Close)
		return server
	}
	server := newServer(0)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	type request struct {
		method, path, bearer, cookie, origin, csrf, body string
		extraCookies                                     []*http.Cookie
	}
	do := func(t *testing.T, srv *httptest.Server, req request) *http.Response {
		t.Helper()
		var body io.Reader
		if req.body != "" {
			body = strings.NewReader(req.body)
		}
		r, err := http.NewRequest(req.method, srv.URL+req.path, body)
		if err != nil {
			t.Fatal(err)
		}
		if req.body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if req.bearer != "" {
			r.Header.Set("Authorization", "Bearer "+req.bearer)
		}
		if req.cookie != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-conn_web", Value: req.cookie})
		}
		for _, c := range req.extraCookies {
			r.AddCookie(c)
		}
		if req.origin != "" {
			r.Header.Set("Origin", req.origin)
		}
		if req.csrf != "" {
			r.Header.Set("X-Conn-CSRF", req.csrf)
		}
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	status := func(t *testing.T, req request) (int, string) {
		t.Helper()
		resp := do(t, server, req)
		defer resp.Body.Close()
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&envelope)
		return resp.StatusCode, envelope.Error.Code
	}
	cookieNamed := func(resp *http.Response, name string) *http.Cookie {
		for _, c := range resp.Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}

	// signIn runs the browser flow and returns the session cookie value.
	signIn := func(t *testing.T, githubToken, returnTo, wantRedirect string) string {
		t.Helper()
		start := do(t, server, request{method: "GET", path: "/v1/auth/github/web/start?return_to=" + url.QueryEscape(returnTo)})
		start.Body.Close()
		if start.StatusCode != http.StatusFound {
			t.Fatalf("start: status %d", start.StatusCode)
		}
		authorize, _ := url.Parse(start.Header.Get("Location"))
		state := authorize.Query().Get("state")
		oauth := cookieNamed(start, "__Host-conn_oauth")
		if state == "" || oauth == nil || !oauth.HttpOnly || !oauth.Secure {
			t.Fatalf("start must bind a state to an HttpOnly, Secure cookie: %+v", oauth)
		}
		code := "code-" + githubToken
		flow.mu.Lock()
		flow.codes[code], flow.issued[code] = githubToken, state
		flow.mu.Unlock()
		callback := do(t, server, request{method: "GET",
			path:         "/v1/auth/github/web/callback?state=" + url.QueryEscape(state) + "&code=" + code,
			extraCookies: []*http.Cookie{oauth}})
		callback.Body.Close()
		session := cookieNamed(callback, "__Host-conn_web")
		if callback.StatusCode != http.StatusFound || session == nil {
			t.Fatalf("callback: status %d, location %q", callback.StatusCode, callback.Header.Get("Location"))
		}
		if !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode || session.Path != "/" {
			t.Fatalf("session cookie attributes: %+v", session)
		}
		if got := callback.Header.Get("Location"); got != wantRedirect {
			t.Fatalf("callback redirected to %q, want %q", got, wantRedirect)
		}
		return session.Value
	}
	cliLogin := func(t *testing.T, githubToken string) (string, string) {
		t.Helper()
		resp := do(t, server, request{method: "POST", path: "/v1/auth/github/exchange", bearer: githubToken})
		defer resp.Body.Close()
		var envelope struct {
			Data struct {
				Token string `json:"token"`
				Human struct {
					HumanID string `json:"human_id"`
				} `json:"human"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || resp.StatusCode != http.StatusCreated {
			t.Fatalf("CLI login: %d %v", resp.StatusCode, err)
		}
		return envelope.Data.Token, envelope.Data.Human.HumanID
	}
	csrfOf := func(t *testing.T, cookie string) string {
		t.Helper()
		resp := do(t, server, request{method: "GET", path: "/v1/web/session", cookie: cookie})
		defer resp.Body.Close()
		var envelope struct {
			Data struct {
				CSRFToken string `json:"csrf_token"`
				Human     struct {
					GitHubLogin string `json:"github_login"`
				} `json:"human"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("web session: %d %v", resp.StatusCode, err)
		}
		return envelope.Data.CSRFToken
	}

	aliceWeb := signIn(t, "gh-alice", "/p/checkout~1", "/p/checkout~1")
	aliceCLI, _ := cliLogin(t, "gh-alice")
	_, bobID := cliLogin(t, "gh-bob")
	aliceCSRF := csrfOf(t, aliceWeb)

	t.Run("sign-in refuses a callback whose state the browser did not start", func(t *testing.T) {
		resp := do(t, server, request{method: "GET", path: "/v1/auth/github/web/callback?state=forged&code=code-gh-alice"})
		resp.Body.Close()
		if resp.Header.Get("Location") != "/sign-in?error=state_mismatch" || cookieNamed(resp, "__Host-conn_web") != nil {
			t.Fatalf("got %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
	})

	t.Run("sign-in never returns to another origin or the API", func(t *testing.T) {
		for _, returnTo := range []string{"//evil.test/x", "https://evil.test/", "/v1/projects", `/\evil.test`} {
			signIn(t, "gh-alice", returnTo, "/")
		}
	})

	cases := []struct {
		name       string
		req        request
		wantStatus int
		wantCode   string
	}{
		{"the browser cookie reads Project routes", request{method: "GET", path: "/v1/projects", cookie: aliceWeb}, 200, ""},
		{"a browser token is refused as a bearer credential", request{method: "GET", path: "/v1/projects", bearer: aliceWeb}, 401, "unauthenticated"},
		{"a CLI token is refused as the browser cookie", request{method: "GET", path: "/v1/projects", cookie: aliceCLI}, 401, "unauthenticated"},
		{"a CLI token is refused by the web session route", request{method: "GET", path: "/v1/web/session", cookie: aliceCLI}, 401, "unauthenticated"},
		{"the browser surface is read-only", request{method: "POST", path: "/v1/projects/" + uuid.NewV7().String() + "/repositories", cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF,
			body: `{}`}, 403, "browser_read_only"},
		{"a browser Project creation without Origin has no effect", request{method: "POST", path: "/v1/projects", cookie: aliceWeb, csrf: aliceCSRF,
			body: fmt.Sprintf(`{"project_id": %q, "name": "From the browser"}`, uuid.NewV7())}, 403, "csrf_refused"},
		{"a browser Project creation without the CSRF token has no effect", request{method: "POST", path: "/v1/projects", cookie: aliceWeb, origin: labOrigin,
			body: fmt.Sprintf(`{"project_id": %q, "name": "From the browser"}`, uuid.NewV7())}, 403, "csrf_refused"},
		{"the browser creates a Project", request{method: "POST", path: "/v1/projects", cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF,
			body: fmt.Sprintf(`{"project_id": %q, "name": "From the browser"}`, uuid.NewV7())}, 201, ""},
		{"sign-out without Origin has no effect", request{method: "DELETE", path: "/v1/web/session", cookie: aliceWeb, csrf: aliceCSRF}, 403, "csrf_refused"},
		{"sign-out from another origin has no effect", request{method: "DELETE", path: "/v1/web/session", cookie: aliceWeb, origin: "https://evil.test", csrf: aliceCSRF}, 403, "csrf_refused"},
		{"sign-out without the CSRF token has no effect", request{method: "DELETE", path: "/v1/web/session", cookie: aliceWeb, origin: labOrigin}, 403, "csrf_refused"},
		{"sign-out with another session's CSRF token has no effect", request{method: "DELETE", path: "/v1/web/session", cookie: aliceWeb, origin: labOrigin,
			csrf: application.CSRFToken(secret.New(aliceCLI))}, 403, "csrf_refused"},
		{"a refused sign-out left the session valid", request{method: "GET", path: "/v1/web/session", cookie: aliceWeb}, 200, ""},
		{"the event stream serves browsers only", request{method: "GET", path: "/v1/projects/" + uuid.NewV7().String() + "/events/stream", bearer: aliceCLI}, 403, "browser_only"},
		{"the event stream authorizes membership", request{method: "GET", path: "/v1/projects/" + uuid.NewV7().String() + "/events/stream", cookie: aliceWeb}, 404, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotStatus, gotCode := status(t, tc.req)
			if gotStatus != tc.wantStatus || gotCode != tc.wantCode {
				t.Fatalf("got %d %q, want %d %q", gotStatus, gotCode, tc.wantStatus, tc.wantCode)
			}
		})
	}

	t.Run("an owner in the browser adds a member by GitHub login", func(t *testing.T) {
		labProject := uuid.NewV7()
		if gotStatus, gotCode := status(t, request{method: "POST", path: "/v1/projects", cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF,
			body: fmt.Sprintf(`{"project_id": %q, "name": "Made in the Lab"}`, labProject)}); gotStatus != 201 {
			t.Fatalf("create: %d %q", gotStatus, gotCode)
		}
		membersPath := "/v1/projects/" + labProject.String() + "/members"
		add := func(body string) (int, string, string) {
			resp := do(t, server, request{method: "POST", path: membersPath, cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF, body: body})
			defer resp.Body.Close()
			var envelope struct {
				Data struct {
					HumanID string `json:"human_id"`
				} `json:"data"`
				Error struct {
					Code    string `json:"code"`
					Pointer string `json:"pointer"`
				} `json:"error"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Error.Code != "" {
				return resp.StatusCode, envelope.Error.Code, envelope.Error.Pointer
			}
			return resp.StatusCode, "", envelope.Data.HumanID
		}
		if gotStatus, gotCode, got := add(`{"github_login": "nobody"}`); gotStatus != 422 || gotCode != "invalid_input" || got != "/github_login" {
			t.Fatalf("unknown login: %d %q %q", gotStatus, gotCode, got)
		}
		if gotStatus, _, got := add(`{"github_login": "BOB"}`); gotStatus != 201 || got != bobID {
			t.Fatalf("add bob: %d %q, want %q", gotStatus, got, bobID)
		}
		if gotStatus, _, got := add(`{"github_login": "bob"}`); gotStatus != 201 || got != bobID {
			t.Fatalf("repeat add: %d %q", gotStatus, got)
		}
		if gotStatus, gotCode := status(t, request{method: "POST", path: membersPath, cookie: aliceWeb, origin: labOrigin,
			body: `{"github_login": "bob"}`}); gotStatus != 403 || gotCode != "csrf_refused" {
			t.Fatalf("without CSRF: %d %q", gotStatus, gotCode)
		}
	})

	t.Run("a Lab route before sign-in serves only the static page", func(t *testing.T) {
		resp := do(t, server, request{method: "GET", path: "/p/checkout~1"})
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || string(body) != "<!doctype html><title>Conn Lab</title>" ||
			!strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Fatalf("got %d %q, CSP %q", resp.StatusCode, body, resp.Header.Get("Content-Security-Policy"))
		}
	})

	// The stream test needs a Project with events: alice creates it from the
	// CLI (event 1) and later adds bob (event 2) while a stream is open.
	project := uuid.NewV7()
	createProject := do(t, server, request{method: "POST", path: "/v1/projects", bearer: aliceCLI,
		body: fmt.Sprintf(`{"project_id": %q, "name": "Checkout reliability"}`, project)})
	createProject.Body.Close()
	if createProject.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d", createProject.StatusCode)
	}
	streamPath := "/v1/projects/" + project.String() + "/events/stream"

	type sseMessage struct{ id, event, data string }
	open := func(t *testing.T, srv *httptest.Server, cookie, path, lastEventID string) (*http.Response, <-chan sseMessage) {
		t.Helper()
		r, err := http.NewRequest("GET", srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.AddCookie(&http.Cookie{Name: "__Host-conn_web", Value: cookie})
		if lastEventID != "" {
			r.Header.Set("Last-Event-ID", lastEventID)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		messages := make(chan sseMessage, 16)
		go func() {
			defer close(messages)
			scanner := bufio.NewScanner(resp.Body)
			var msg sseMessage
			for scanner.Scan() {
				line := scanner.Text()
				switch {
				case line == "":
					if msg.data != "" {
						messages <- msg
					}
					msg = sseMessage{}
				case strings.HasPrefix(line, "id: "):
					msg.id = strings.TrimPrefix(line, "id: ")
				case strings.HasPrefix(line, "event: "):
					msg.event = strings.TrimPrefix(line, "event: ")
				case strings.HasPrefix(line, "data: "):
					msg.data = strings.TrimPrefix(line, "data: ")
				}
			}
		}()
		return resp, messages
	}
	next := func(t *testing.T, messages <-chan sseMessage) sseMessage {
		t.Helper()
		select {
		case msg, ok := <-messages:
			if !ok {
				t.Fatal("stream closed")
			}
			return msg
		case <-time.After(10 * time.Second):
			t.Fatal("no stream message within 10 s")
		}
		return sseMessage{}
	}
	eventType := func(t *testing.T, msg sseMessage) string {
		t.Helper()
		var event struct {
			EventType string `json:"event_type"`
		}
		if err := json.Unmarshal([]byte(msg.data), &event); err != nil {
			t.Fatal(err)
		}
		return event.EventType
	}

	t.Run("the stream replays, then delivers a committed event live", func(t *testing.T) {
		resp, messages := open(t, server, aliceWeb, streamPath+"?after=0", "")
		defer resp.Body.Close()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
			t.Fatalf("got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if msg := next(t, messages); msg.id != "1" || eventType(t, msg) != "project.created" {
			t.Fatalf("first message %+v", msg)
		}
		add := do(t, server, request{method: "POST", path: "/v1/projects/" + project.String() + "/members", bearer: aliceCLI,
			body: fmt.Sprintf(`{"human_id": %q}`, bobID)})
		add.Body.Close()
		if add.StatusCode != http.StatusCreated {
			t.Fatalf("add member: %d", add.StatusCode)
		}
		if msg := next(t, messages); msg.id != "2" || eventType(t, msg) != "project.member_added" {
			t.Fatalf("live message %+v", msg)
		}
	})

	t.Run("a reconnect resumes after Last-Event-ID without a gap or repeat", func(t *testing.T) {
		resp, messages := open(t, server, aliceWeb, streamPath+"?after=0", "1")
		defer resp.Body.Close()
		if msg := next(t, messages); msg.id != "2" {
			t.Fatalf("resumed at %+v, want event 2", msg)
		}
	})

	t.Run("one browser session holds a bounded number of streams", func(t *testing.T) {
		// A fresh session, so streams of earlier subtests that the server
		// has not yet seen close cannot hold its slots.
		tab := signIn(t, "gh-alice", "/", "/")
		first, _ := open(t, server, tab, streamPath+"?after=2", "")
		defer first.Body.Close()
		second, _ := open(t, server, tab, streamPath+"?after=2", "")
		defer second.Body.Close()
		third, _ := open(t, server, tab, streamPath+"?after=2", "")
		third.Body.Close()
		if first.StatusCode != 200 || second.StatusCode != 200 || third.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("got %d, %d, %d", first.StatusCode, second.StatusCode, third.StatusCode)
		}
	})

	t.Run("a backlog beyond the bound sends resync instead", func(t *testing.T) {
		small := newServer(1)
		resp, messages := open(t, small, aliceWeb, streamPath+"?after=0", "")
		defer resp.Body.Close()
		msg := next(t, messages)
		if msg.event != "resync" || msg.data != `{"as_of_event":2}` {
			t.Fatalf("got %+v", msg)
		}
	})

	// Decisions from the browser (decision 0013, amendment 1): the Origin
	// and CSRF checks come first, a stale precondition returns 409 and
	// writes nothing, a current one records the browser surface, and nobody
	// decides another Human's Charter from the browser.
	t.Run("browser decisions are checked, current, and attributed", func(t *testing.T) {
		projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
		_, aliceRaw := cliLogin(t, "gh-alice")
		alice, bob := uuid.MustParse(aliceRaw), uuid.MustParse(bobID)
		decided, objectiveID, blueprintID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
		leftID, rightID, aliceCell, bobCell := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
		setup := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		_, err := projects.CreateProject(ctx, alice, protocol.ProjectCreate{ProjectID: decided, Name: "Browser decisions"})
		setup(err)
		_, err = projects.AddMember(ctx, alice, decided, bob)
		setup(err)
		_, err = projects.CreateObjectiveRevision(ctx, alice, decided, protocol.ObjectiveRevisionInput{
			ObjectiveID: objectiveID, Title: "Coordinate payments", OverviewMarkdown: "Keep payment behavior coordinated.", AccountableHumanID: alice,
		}, 0)
		setup(err)
		shared := protocol.SemanticClaimCandidate{SubjectKind: "invariant", NormalizedSubject: "invariant:checkout:one-charge",
			DisplayName: "One charge per order", Relation: "changes", ProvenanceKind: "declared"}
		for _, side := range []struct{ human, intent uuid.UUID }{{alice, leftID}, {bob, rightID}} {
			participant, err := projects.ResolveParticipant(ctx, side.human, decided, "kiro", "")
			setup(err)
			_, err = projects.PublishIntent(ctx, side.human, decided, participant.Data.ParticipantID, protocol.IntentInput{
				IntentID: side.intent, ObjectiveID: objectiveID, ObjectiveRevision: 1, SummaryMarkdown: "Change payment invariants.",
				DeclaredClaims: []protocol.SemanticClaimCandidate{shared},
			})
			setup(err)
		}
		radar, err := projects.RadarAs(ctx, application.HumanReader(alice), decided)
		setup(err)
		if len(radar.Data.OpenCollisions) != 1 {
			t.Fatalf("open collisions = %+v, want one", radar.Data.OpenCollisions)
		}
		collision := radar.Data.OpenCollisions[0]
		decisionPath := fmt.Sprintf("/v1/projects/%s/collisions/%s/decisions", decided, collision.CollisionID)
		decision := func(left, right int, state string) string {
			return fmt.Sprintf(`{"kind": "sequencing", "binding": false, "rationale_markdown": "Payments land first.",
				"expected_left_intent_revision": %d, "expected_right_intent_revision": %d, "expected_state": %q}`, left, right, state)
		}
		current := decision(collision.LeftIntentRevision, collision.RightIntentRevision, collision.State)
		lastEvent := func() int64 {
			t.Helper()
			events, err := projects.Events(ctx, alice, decided, 0, 1)
			setup(err)
			return events.AsOfEvent
		}
		before := lastEvent()

		refused := []struct {
			name             string
			req              request
			wantStatus       int
			wantCode         string
			wantMessagePart  string
			skipMessageCheck bool
		}{
			{name: "without Origin", req: request{method: "POST", path: decisionPath, cookie: aliceWeb, csrf: aliceCSRF, body: current}, wantStatus: 403, wantCode: "csrf_refused", skipMessageCheck: true},
			{name: "without the CSRF token", req: request{method: "POST", path: decisionPath, cookie: aliceWeb, origin: labOrigin, body: current}, wantStatus: 403, wantCode: "csrf_refused", skipMessageCheck: true},
			{name: "at a revision the Intent no longer has", req: request{method: "POST", path: decisionPath, cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF,
				body: decision(collision.LeftIntentRevision+1, collision.RightIntentRevision, collision.State)}, wantStatus: 409, wantCode: "stale_decision", wantMessagePart: "not revision 2"},
			{name: "in a state the collision has left", req: request{method: "POST", path: decisionPath, cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF,
				body: decision(collision.LeftIntentRevision, collision.RightIntentRevision, "under_review")}, wantStatus: 409, wantCode: "stale_decision", wantMessagePart: "now open, not under review"},
		}
		for _, tc := range refused {
			resp := do(t, server, tc.req)
			var envelope struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&envelope)
			resp.Body.Close()
			if resp.StatusCode != tc.wantStatus || envelope.Error.Code != tc.wantCode ||
				(!tc.skipMessageCheck && !strings.Contains(envelope.Error.Message, tc.wantMessagePart)) {
				t.Fatalf("%s: got %d %q %q", tc.name, resp.StatusCode, envelope.Error.Code, envelope.Error.Message)
			}
		}
		if after := lastEvent(); after != before {
			t.Fatalf("refused decisions appended events %d..%d", before, after)
		}

		if gotStatus, gotCode := status(t, request{method: "POST", path: decisionPath, cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF, body: current}); gotStatus != 201 {
			t.Fatalf("current decision: %d %q", gotStatus, gotCode)
		}
		events, err := projects.Events(ctx, alice, decided, before, 10)
		setup(err)
		if len(events.Data) != 2 || events.Data[0].EventType() != protocol.EventResolutionDecided {
			t.Fatalf("decision events = %+v", events.Data)
		}
		if payload, ok := events.Data[0].Payload.(protocol.ResolutionDecided); !ok || payload.DecisionSurface != protocol.DecisionSurfaceBrowser {
			t.Fatalf("decision payload = %+v, want the browser surface", events.Data[0].Payload)
		}

		_, err = projects.ProposeBlueprintRevision(ctx, alice, decided, protocol.BlueprintProposal{
			BlueprintID: blueprintID, ObjectiveID: objectiveID, ObjectiveRevision: 1,
			CellCharters: []protocol.CellCharter{
				{CellID: aliceCell, AccountableHumanID: alice, Title: "Payments", OverviewMarkdown: "Own payment retries."},
				{CellID: bobCell, AccountableHumanID: bob, Title: "Refunds", OverviewMarkdown: "Own refund flow."},
			},
		}, 0)
		setup(err)
		cellPath := func(cell uuid.UUID) string {
			return fmt.Sprintf("/v1/projects/%s/blueprints/%s/revisions/1/cells/%s/accept", decided, blueprintID, cell)
		}
		if gotStatus, gotCode := status(t, request{method: "POST", path: cellPath(bobCell), cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF}); gotStatus != 403 || gotCode != "forbidden" {
			t.Fatalf("accepting another Human's Charter: %d %q", gotStatus, gotCode)
		}
		if gotStatus, gotCode := status(t, request{method: "POST", path: cellPath(aliceCell), cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF}); gotStatus != 201 {
			t.Fatalf("accepting her own Charter: %d %q", gotStatus, gotCode)
		}
	})

	// Séance writes (decision 0014) take the browser path only, pass the
	// Origin and CSRF checks first, warn on credentials, and announce a
	// mention only on the mentioned Human's own stream.
	t.Run("Séance writes are browser-only and notify only the recipient", func(t *testing.T) {
		projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
		_, aliceRaw := cliLogin(t, "gh-alice")
		alice, bob := uuid.MustParse(aliceRaw), uuid.MustParse(bobID)
		seance, objectiveID := uuid.NewV7(), uuid.NewV7()
		if _, err := projects.CreateProject(ctx, alice, protocol.ProjectCreate{ProjectID: seance, Name: "Séance"}); err != nil {
			t.Fatal(err)
		}
		if _, err := projects.AddMember(ctx, alice, seance, bob); err != nil {
			t.Fatal(err)
		}
		if _, err := projects.CreateObjectiveRevision(ctx, alice, seance, protocol.ObjectiveRevisionInput{
			ObjectiveID: objectiveID, Title: "Refunds", OverviewMarkdown: "Refund failed payments.", AccountableHumanID: alice,
		}, 0); err != nil {
			t.Fatal(err)
		}
		bobWeb := signIn(t, "gh-bob", "/", "/")
		bobCSRF := csrfOf(t, bobWeb)
		post := "/v1/projects/" + seance.String() + "/threads/comments"
		body := fmt.Sprintf(`{"anchor": {"kind": "objective", "id": %q}, "body_markdown": "<@human:%s> which cell owns refunds?"}`, objectiveID, alice)

		for _, tc := range []struct {
			name string
			req  request
			code string
		}{
			{"a CLI bearer session", request{method: "POST", path: post, bearer: aliceCLI, body: body}, "browser_only"},
			{"a browser without the CSRF token", request{method: "POST", path: post, cookie: bobWeb, origin: labOrigin, body: body}, "csrf_refused"},
			{"a browser on another origin", request{method: "POST", path: post, cookie: bobWeb, origin: "https://evil.test", csrf: bobCSRF, body: body}, "csrf_refused"},
			{"a bridge write from the CLI", request{method: "POST", path: "/v1/projects/" + seance.String() + "/bridges", bearer: aliceCLI,
				body: `{"url": "https://hooks.slack.com/services/T/B/XXXXXXXXXXXX", "event_kinds": ["collision_opened"]}`}, "browser_only"},
		} {
			if gotStatus, gotCode := status(t, tc.req); gotStatus != 403 || gotCode != tc.code {
				t.Fatalf("%s: %d %q, want 403 %q", tc.name, gotStatus, gotCode, tc.code)
			}
		}
		if gotStatus, gotCode := status(t, request{method: "POST", path: post, cookie: bobWeb, origin: labOrigin, csrf: bobCSRF,
			body: fmt.Sprintf(`{"anchor": {"kind": "objective", "id": %q}, "body_markdown": "my token is ghp_abcdefghijklmnopqrstuvwxyz0123"}`, objectiveID)}); gotStatus != 422 || gotCode != "possible_credential" {
			t.Fatalf("credential: %d %q", gotStatus, gotCode)
		}
		if threads, err := projects.Thread(ctx, alice, seance, protocol.ThreadAnchor{Kind: protocol.AnchorObjective, ID: objectiveID}, 0, 10); err != nil || threads.Data.CommentCount != 0 {
			t.Fatalf("a refused write left a comment: %+v, %v", threads.Data, err)
		}

		aliceStream, aliceMessages := open(t, server, aliceWeb, "/v1/projects/"+seance.String()+"/events/stream?after=0", "")
		defer aliceStream.Body.Close()
		bobStream, bobMessages := open(t, server, bobWeb, "/v1/projects/"+seance.String()+"/events/stream?after=0", "")
		defer bobStream.Body.Close()
		if gotStatus, gotCode := status(t, request{method: "POST", path: post, cookie: bobWeb, origin: labOrigin, csrf: bobCSRF, body: body}); gotStatus != 201 {
			t.Fatalf("browser comment: %d %q", gotStatus, gotCode)
		}
		awaitPost := func(messages <-chan sseMessage) []sseMessage {
			var seen []sseMessage
			for {
				msg := next(t, messages)
				seen = append(seen, msg)
				if msg.event == "" && eventType(t, msg) == "comment.posted" {
					// A notification follows its event in the same pass.
					select {
					case extra, ok := <-messages:
						if ok {
							seen = append(seen, extra)
						}
					case <-time.After(500 * time.Millisecond):
					}
					return seen
				}
			}
		}
		notified := func(seen []sseMessage) bool {
			for _, msg := range seen {
				if msg.event == "notification" {
					if strings.Contains(msg.data, "which cell") || !strings.Contains(msg.data, `"kind":"mention"`) {
						t.Fatalf("notification message = %s", msg.data)
					}
					return true
				}
			}
			return false
		}
		if !notified(awaitPost(aliceMessages)) {
			t.Fatal("the mentioned Human's stream carried no notification")
		}
		if notified(awaitPost(bobMessages)) {
			t.Fatal("the author's stream carried a notification")
		}

		// Agents read the thread with a CLI session, as read_thread does.
		read := do(t, server, request{method: "GET", bearer: aliceCLI,
			path: "/v1/projects/" + seance.String() + "/threads?anchor_kind=objective&anchor_id=" + objectiveID.String()})
		defer read.Body.Close()
		var thread struct {
			Data protocol.ThreadView `json:"data"`
		}
		if err := json.NewDecoder(read.Body).Decode(&thread); err != nil || read.StatusCode != 200 || thread.Data.CommentCount != 1 {
			t.Fatalf("CLI thread read: %d %+v %v", read.StatusCode, thread.Data, err)
		}
	})

	t.Run("sign-out from the Lab revokes the session", func(t *testing.T) {
		if gotStatus, _ := status(t, request{method: "DELETE", path: "/v1/web/session", cookie: aliceWeb, origin: labOrigin, csrf: aliceCSRF}); gotStatus != 204 {
			t.Fatalf("sign-out: %d", gotStatus)
		}
		if gotStatus, gotCode := status(t, request{method: "GET", path: "/v1/projects", cookie: aliceWeb}); gotStatus != 401 || gotCode != "unauthenticated" {
			t.Fatalf("after sign-out: %d %q", gotStatus, gotCode)
		}
	})
}
