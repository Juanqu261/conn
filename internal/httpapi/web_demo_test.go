package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/demo"
	"github.com/Juanqu261/conn/internal/httpapi"
	"github.com/Juanqu261/conn/internal/migrations"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/postgres/postgrestest"
	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

// TestWebDemo protects "Try the demo" (CONN_DEMO, decision 0013 amendment
// 4): it is absent unless configured; starting one needs the exact Origin;
// each start is a fresh visitor with their own seeded Project; the visitor
// session is an ordinary browser session marked demo; only a visitor plays
// the live step, only in a Project they own, and only with CSRF.
func TestWebDemo(t *testing.T) {
	ctx := context.Background()
	pool := postgrestest.NewDatabase(t)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := migrations.Up(ctx, db, log); err != nil {
		t.Fatal(err)
	}
	publicURL, err := httpapi.ParsePublicURL(labOrigin)
	if err != nil {
		t.Fatal(err)
	}
	auth := &application.Auth{Store: postgres.AuthStore{Pool: pool}, VerifyToken: func(context.Context, secret.String) (application.GitHubIdentity, error) {
		return application.GitHubIdentity{}, application.ErrGitHubTokenRejected
	}}
	projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
	service := &demo.Service{Pool: pool, Limit: 3, Window: time.Hour}
	newServer := func(service httpapi.DemoService) *httptest.Server {
		web := httpapi.WebConfig{PublicURL: publicURL}
		if service != nil {
			web.Demo = service
		}
		server := httptest.NewServer(httpapi.NewHandler(httpapi.Config{
			Ready: func(context.Context) error { return nil }, Auth: auth, Projects: projects, Web: web, Log: log,
		}))
		t.Cleanup(server.Close)
		return server
	}
	on, off := newServer(service), newServer(nil)

	send := func(t *testing.T, srv *httptest.Server, method, path, cookie, origin, csrf, body string) (*http.Response, map[string]any) {
		t.Helper()
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		r, err := http.NewRequest(method, srv.URL+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-conn_web", Value: cookie})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if csrf != "" {
			r.Header.Set("X-Conn-CSRF", csrf)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var decoded map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&decoded)
		return resp, decoded
	}
	code := func(body map[string]any) string {
		if e, ok := body["error"].(map[string]any); ok {
			c, _ := e["code"].(string)
			return c
		}
		return ""
	}
	sessionCookie := func(resp *http.Response) string {
		for _, c := range resp.Cookies() {
			if c.Name == "__Host-conn_web" {
				return c.Value
			}
		}
		return ""
	}
	humans := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM humans`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("without CONN_DEMO the demo does not exist", func(t *testing.T) {
		_, lab := send(t, off, "GET", "/v1/web/lab", "", "", "", "")
		if _, offered := lab["data"].(map[string]any)["demo_available"]; offered {
			t.Fatalf("lab status offers the demo: %v", lab)
		}
		if resp, body := send(t, off, "POST", "/v1/web/demo", "", labOrigin, "", ""); resp.StatusCode != 404 || code(body) != "not_found" {
			t.Fatalf("got %d %q", resp.StatusCode, code(body))
		}
	})

	t.Run("a cross-site or Origin-less start creates nothing", func(t *testing.T) {
		before := humans()
		for _, origin := range []string{"", "https://evil.test"} {
			resp, body := send(t, on, "POST", "/v1/web/demo", "", origin, "", "")
			if resp.StatusCode != 403 || code(body) != "csrf_refused" || sessionCookie(resp) != "" {
				t.Fatalf("origin %q: got %d %q", origin, resp.StatusCode, code(body))
			}
		}
		if humans() != before {
			t.Fatal("a refused demo start created a Human")
		}
	})

	_, lab := send(t, on, "GET", "/v1/web/lab", "", "", "", "")
	if lab["data"].(map[string]any)["demo_available"] != true {
		t.Fatalf("lab status = %v, want demo_available", lab)
	}

	start := func(t *testing.T) (cookie, csrf string, human protocol.Human, project uuid.UUID) {
		t.Helper()
		resp, body := send(t, on, "POST", "/v1/web/demo", "", labOrigin, "", "")
		cookie = sessionCookie(resp)
		if resp.StatusCode != 204 || cookie == "" {
			t.Fatalf("start: %d %v", resp.StatusCode, body)
		}
		_, session := send(t, on, "GET", "/v1/web/session", cookie, "", "", "")
		data := session["data"].(map[string]any)
		if data["demo"] != true {
			t.Fatalf("visitor session = %v, want demo", data)
		}
		raw, _ := json.Marshal(data["human"])
		if err := json.Unmarshal(raw, &human); err != nil {
			t.Fatal(err)
		}
		list, err := projects.ProjectsForHuman(ctx, human.HumanID)
		if err != nil || len(list.Projects) != 1 || list.Projects[0].Role != protocol.RoleOwner {
			t.Fatalf("visitor projects = %+v, %v", list, err)
		}
		return cookie, data["csrf_token"].(string), human, list.Projects[0].Project.ProjectID
	}

	visitor, visitorCSRF, first, firstProject := start(t)
	otherCookie, otherCSRF, second, _ := start(t)
	if first.HumanID == second.HumanID {
		t.Fatal("two demo starts shared one visitor")
	}
	alivePath := "/v1/web/demo/alive"
	aliveBody := fmt.Sprintf(`{"project_id": %q}`, firstProject)

	t.Run("the live step needs CSRF", func(t *testing.T) {
		if resp, body := send(t, on, "POST", alivePath, visitor, labOrigin, "", aliveBody); resp.StatusCode != 403 || code(body) != "csrf_refused" {
			t.Fatalf("got %d %q", resp.StatusCode, code(body))
		}
	})

	t.Run("a visitor cannot play another visitor's demo", func(t *testing.T) {
		resp, body := send(t, on, "POST", alivePath, otherCookie, labOrigin, otherCSRF, aliveBody)
		if resp.StatusCode != 404 && resp.StatusCode != 403 {
			t.Fatalf("got %d %q", resp.StatusCode, code(body))
		}
	})

	t.Run("a GitHub sign-in is not a demo visitor", func(t *testing.T) {
		human, err := postgres.AuthStore{Pool: pool}.UpsertHuman(ctx, uuid.NewV7(), 7, "octo", time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		grant, err := auth.IssueBrowserSession(ctx, human)
		if err != nil {
			t.Fatal(err)
		}
		token := grant.Token.Reveal()
		_, session := send(t, on, "GET", "/v1/web/session", token, "", "", "")
		if _, marked := session["data"].(map[string]any)["demo"]; marked {
			t.Fatal("a GitHub session is marked demo")
		}
		resp, body := send(t, on, "POST", alivePath, token, labOrigin, application.CSRFToken(secret.New(token)), aliveBody)
		if resp.StatusCode != 403 || code(body) != "forbidden" {
			t.Fatalf("got %d %q", resp.StatusCode, code(body))
		}
	})

	t.Run("the visitor plays the live step", func(t *testing.T) {
		if resp, body := send(t, on, "POST", alivePath, visitor, labOrigin, visitorCSRF, aliveBody); resp.StatusCode != 204 {
			t.Fatalf("got %d %v", resp.StatusCode, body)
		}
		board, err := projects.BoardAs(ctx, application.HumanReader(first.HumanID), firstProject, 14)
		if err != nil {
			t.Fatal(err)
		}
		for _, lane := range board.Data.Lanes {
			if lane.Lane == protocol.LaneAlive && lane.Count == 1 {
				return
			}
		}
		t.Fatalf("no Intent is Alive after the live step: %+v", board.Data.Lanes)
	})

	t.Run("starts are rate limited", func(t *testing.T) {
		start(t) // the third of three
		resp, body := send(t, on, "POST", "/v1/web/demo", "", labOrigin, "", "")
		if resp.StatusCode != 429 || code(body) != "demo_busy" || sessionCookie(resp) != "" {
			t.Fatalf("got %d %q", resp.StatusCode, code(body))
		}
	})
}
