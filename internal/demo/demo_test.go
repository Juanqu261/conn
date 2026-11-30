package demo_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/demo"
	"github.com/Juanqu261/conn/internal/migrations"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/postgres/postgrestest"
	"github.com/Juanqu261/conn/internal/protocol"
)

// TestSeedTellsTheStory protects the demo walkthrough in docs/demo.md: if a
// product change moves a card out of its lane or drops a live beat, the
// pitch script would lie, so this fails first.
func TestSeedTellsTheStory(t *testing.T) {
	ctx := context.Background()
	pool := postgrestest.NewDatabase(t)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrations.Up(ctx, db, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	auth := postgres.AuthStore{Pool: pool}
	presenter, err := auth.UpsertHuman(ctx, uuid.NewV7(), 501, "Presenter", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	judge, err := auth.UpsertHuman(ctx, uuid.NewV7(), 502, "a-judge", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := demo.Seed(ctx, pool, demo.Options{Owner: "nobody-yet"}); err == nil {
		t.Fatal("seeding for a login that never signed in succeeded")
	}
	summary, err := demo.Seed(ctx, pool, demo.Options{Owner: "@presenter", Members: []string{"a-judge"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := demo.Seed(ctx, pool, demo.Options{Owner: "presenter"}); !errors.Is(err, demo.ErrProjectExists) {
		t.Fatalf("second seed with the same name = %v, want ErrProjectExists", err)
	}

	projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
	lanes := func() map[string][]string {
		t.Helper()
		board, err := projects.BoardAs(ctx, application.HumanReader(presenter.HumanID), summary.ProjectID, 14)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][]string{}
		for _, lane := range board.Data.Lanes {
			for _, card := range lane.Cards {
				got[lane.Lane] = append(got[lane.Lane], card.SummaryLine)
			}
		}
		return got
	}
	want := map[string][]string{
		protocol.LaneStitching:  {"Retry button that keeps the original order", "Retry-safe checkout endpoint"},
		protocol.LaneAssembling: {"Send each receipt once"},
		protocol.LaneCharging:   {"Keyset pagination for order history", "Idempotency keys for payment capture"},
		protocol.LaneBuried:     {"Remove the legacy retry loop"},
	}
	assertLanes(t, lanes(), want)

	members, err := projects.ProjectMembers(ctx, presenter.HumanID, summary.ProjectID)
	if err != nil || len(members.Data.Members) != 6 {
		t.Fatalf("members = %d, %v; want the presenter, four cast members, and the judge", len(members.Data.Members), err)
	}
	if _, err := projects.Project(ctx, judge.HumanID, summary.ProjectID); err != nil {
		t.Fatalf("the judge cannot read the demo Project: %v", err)
	}

	radar, err := projects.Radar(ctx, presenter.HumanID, summary.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(radar.Data.OpenCollisions) != 1 || radar.Data.OpenCollisions[0].LatestCombinationOutcome != "merge_conflict" {
		t.Fatalf("open stitches = %+v, want one with a failing pair check for the presenter to decide", radar.Data.OpenCollisions)
	}
	if len(radar.Data.DecidedCollisions) != 2 {
		t.Fatalf("decided stitches = %d, want the binding capture contract and the dismissed orders overlap", len(radar.Data.DecidedCollisions))
	}

	inbox, err := projects.Notifications(ctx, presenter.HumanID, &summary.ProjectID, true)
	if err != nil {
		t.Fatal(err)
	}
	if inbox.UnreadCount < 3 {
		t.Fatalf("the presenter has %d unread notifications, want the mentions and the Charter", inbox.UnreadCount)
	}

	// The Blueprint waits only on the presenter's Charter; accepting it
	// activates the revision.
	if radar.Data.ActiveBlueprint != nil {
		t.Fatal("the Blueprint is active before the presenter accepts their Charter")
	}
	status, err := projects.Status(ctx, presenter.HumanID, summary.ProjectID)
	if err != nil || len(status.Data.Blueprints) != 1 {
		t.Fatalf("blueprints = %+v, %v", status.Data.Blueprints, err)
	}
	blueprint := status.Data.Blueprints[0].BlueprintID
	revision, err := projects.BlueprintRevision(ctx, presenter.HumanID, summary.ProjectID, blueprint, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range revision.Data.BlueprintRevision.CellCharters {
		if cell.AccountableHumanID == presenter.HumanID {
			if _, err := projects.AcceptCharter(ctx, presenter.HumanID, summary.ProjectID, blueprint, 1, cell.CellID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if radar, err := projects.Radar(ctx, presenter.HumanID, summary.ProjectID); err != nil || radar.Data.ActiveBlueprint == nil {
		t.Fatalf("after the presenter's acceptance the Blueprint is not active: %v", err)
	}

	// The live beat: the last proof lands and the idempotency card is Alive.
	title, err := demo.Alive(ctx, pool, summary.ProjectID)
	if err != nil || title != "Idempotency keys for payment capture" {
		t.Fatalf("alive = %q, %v", title, err)
	}
	want[protocol.LaneCharging] = []string{"Keyset pagination for order history"}
	want[protocol.LaneAlive] = []string{"Idempotency keys for payment capture"}
	assertLanes(t, lanes(), want)
}

func assertLanes(t *testing.T, got, want map[string][]string) {
	t.Helper()
	for lane, titles := range want {
		if len(got[lane]) != len(titles) {
			t.Fatalf("lane %s = %v, want %v (board %v)", lane, got[lane], titles, got)
		}
		for _, title := range titles {
			found := false
			for _, g := range got[lane] {
				found = found || g == title
			}
			if !found {
				t.Fatalf("lane %s = %v, want %q in it (board %v)", lane, got[lane], title, got)
			}
		}
	}
}
