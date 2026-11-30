// Package demo seeds a guided demo of Conn: one Project with a cast of
// fictional teammates, two Objectives, six Intents spread over nine days, a
// resolved stitch, an open stitch with a failing pair check for the
// presenter to decide live, a pending Charter for the presenter to accept,
// and one Intent one proof away from "It's alive!".
//
// Everything goes through the application layer with a scripted clock, so
// events, the feed, the board, notifications, and Pulse look exactly as if
// the work had happened. It is development and pitch tooling only; nothing
// in the product depends on it. See docs/demo.md for the walkthrough.
package demo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/protocol"
)

// DefaultProjectName names the seeded Project unless the caller chooses one.
const DefaultProjectName = "Northwind Checkout"

// Remote is the fictional repository every Intent works in.
const Remote = "github.com/example/northwind-checkout"

// The cast. GitHub user IDs far above any real account keep avatars generic;
// logins carry a themed surname so the cast reads as fictional.
var cast = []member{
	{key: "mara", githubID: 9_100_000_001, login: "mara-stitch", role: "payments engineer, works with Kiro"},
	{key: "theo", githubID: 9_100_000_002, login: "theo-volt", role: "checkout API engineer, works with Kiro"},
	{key: "priya", githubID: 9_100_000_003, login: "priya-flask", role: "web client engineer, works with an MCP agent"},
	{key: "jun", githubID: 9_100_000_004, login: "jun-graft", role: "platform and performance engineer"},
}

type member struct {
	key, login, role string
	githubID         int64
}

// Options configure Seed.
type Options struct {
	// Owner is the presenter's GitHub login. They must have signed in to
	// Conn once; they become the Project owner and the accountable Human.
	Owner string
	// OwnerHumanID names the owner directly instead of Owner, as for a demo
	// visitor.
	OwnerHumanID uuid.UUID
	// ProjectName defaults to DefaultProjectName.
	ProjectName string
	// Members are extra GitHub logins (judges, co-presenters) to add as
	// members. Each must have signed in to Conn once.
	Members []string
	// Now anchors the story: the last scripted step happens a few hours
	// before it. Zero means the real clock.
	Now time.Time
}

// Summary reports what Seed made, for the command to print.
type Summary struct {
	ProjectID   uuid.UUID
	ProjectName string
	Owner       string
	Cast        []string
}

// ErrProjectExists reports a Project of the same name the owner already has.
var ErrProjectExists = errors.New("the owner already has a Project with this name")

// Seed builds the demo Project. It never changes an existing Project.
func Seed(ctx context.Context, pool *pgxpool.Pool, opts Options) (Summary, error) {
	if opts.ProjectName == "" {
		opts.ProjectName = DefaultProjectName
	}
	end := opts.Now
	if end.IsZero() {
		end = time.Now()
	}
	end = end.UTC()

	s := &story{
		ctx:    ctx,
		clock:  &clock{start: end.Add(-9 * 24 * time.Hour).Truncate(time.Hour)},
		humans: map[string]uuid.UUID{},
		parts:  map[string]uuid.UUID{},
		ids:    map[string]uuid.UUID{},
		end:    end,
	}
	s.projects = &application.Projects{Store: postgres.ProjectStore{Pool: pool}, Now: s.clock.now}

	owner := opts.OwnerHumanID
	if owner == (uuid.UUID{}) {
		var err error
		if owner, err = humanByLogin(ctx, pool, opts.Owner); err != nil {
			return Summary{}, err
		}
	}
	s.humans["you"] = owner
	existing, err := s.projects.ProjectsForHuman(ctx, owner)
	if err != nil {
		return Summary{}, err
	}
	for _, entry := range existing.Projects {
		if entry.Project.Name == opts.ProjectName {
			return Summary{}, fmt.Errorf("%w: %q (choose another with --name)", ErrProjectExists, opts.ProjectName)
		}
	}
	extra := make([]uuid.UUID, 0, len(opts.Members))
	for _, login := range opts.Members {
		id, err := humanByLogin(ctx, pool, login)
		if err != nil {
			return Summary{}, err
		}
		extra = append(extra, id)
	}

	auth := postgres.AuthStore{Pool: pool}
	summary := Summary{ProjectName: opts.ProjectName, Owner: opts.Owner}
	for _, m := range cast {
		human, err := auth.UpsertHuman(ctx, uuid.NewV7(), m.githubID, m.login, s.clock.now())
		if err != nil {
			return Summary{}, fmt.Errorf("cast member %s: %w", m.login, err)
		}
		s.humans[m.key] = human.HumanID
		summary.Cast = append(summary.Cast, fmt.Sprintf("@%s, %s", m.login, m.role))
	}

	if err := s.run(opts.ProjectName, extra); err != nil {
		return Summary{}, err
	}
	summary.ProjectID = s.project
	return summary, nil
}

// Alive attaches the last missing proof to Mara's idempotency Intent, at the
// real time, so the board's "It's alive!" moment plays live.
func Alive(ctx context.Context, pool *pgxpool.Pool, projectID uuid.UUID) (string, error) {
	projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
	auth := postgres.AuthStore{Pool: pool}
	mara, err := auth.UpsertHuman(ctx, uuid.NewV7(), cast[0].githubID, cast[0].login, time.Now().UTC())
	if err != nil {
		return "", err
	}
	intents, err := projects.Intents(ctx, mara.HumanID, projectID)
	if err != nil {
		return "", fmt.Errorf("read the demo Project's Intents: %w", err)
	}
	for _, view := range intents.Data.Intents {
		revision := view.IntentRevision
		if view.Status != "active" || !strings.HasPrefix(revision.SummaryMarkdown, idempotencyTitle) {
			continue
		}
		participant, err := projects.ResolveParticipant(ctx, mara.HumanID, projectID, "kiro", "")
		if err != nil {
			return "", err
		}
		_, err = projects.AttachEvidence(ctx, mara.HumanID, projectID, participant.Data.ParticipantID, protocol.EvidenceAttachmentInput{
			IntentID: revision.IntentID, ObjectiveID: revision.ObjectiveID, ObjectiveRevision: revision.ObjectiveRevision,
			AcceptanceKey: "receipt-once", Kind: "test_case", State: "passing",
			Locator: "ci:receipts.test.ts#sends one receipt per order", Summary: "One receipt per order, even after two retries.",
		})
		if err != nil {
			return "", err
		}
		return idempotencyTitle, nil
	}
	return "", errors.New("the demo Project has no active idempotency Intent; was it seeded by conn-demo seed?")
}

// ProjectNamed finds the owner's Project with this name, so the live step
// needs no identifier.
func ProjectNamed(ctx context.Context, pool *pgxpool.Pool, owner, name string) (uuid.UUID, error) {
	if name == "" {
		name = DefaultProjectName
	}
	human, err := humanByLogin(ctx, pool, owner)
	if err != nil {
		return uuid.UUID{}, err
	}
	projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}}
	list, err := projects.ProjectsForHuman(ctx, human)
	if err != nil {
		return uuid.UUID{}, err
	}
	for _, entry := range list.Projects {
		if entry.Project.Name == name && entry.Project.OwnerHumanID == human {
			return entry.Project.ProjectID, nil
		}
	}
	return uuid.UUID{}, fmt.Errorf("@%s owns no Project named %q; run conn-demo seed first", strings.TrimPrefix(owner, "@"), name)
}

func humanByLogin(ctx context.Context, pool *pgxpool.Pool, login string) (uuid.UUID, error) {
	login = strings.TrimPrefix(strings.TrimSpace(login), "@")
	if login == "" {
		return uuid.UUID{}, errors.New("a GitHub login is required")
	}
	rows, err := pool.Query(ctx, `SELECT human_id FROM humans WHERE lower(github_login) = lower($1)`, login)
	if err != nil {
		return uuid.UUID{}, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return uuid.UUID{}, err
	}
	switch len(ids) {
	case 1:
		return ids[0], nil
	case 0:
		return uuid.UUID{}, fmt.Errorf("no one has signed in to Conn as @%s yet; sign in to the Lab once, then run this again", login)
	default:
		return uuid.UUID{}, fmt.Errorf("more than one Conn human was last seen as @%s", login)
	}
}

// clock is the scripted time the application layer reads.
type clock struct {
	start, at time.Time
}

func (c *clock) now() time.Time {
	if c.at.IsZero() {
		return c.start
	}
	return c.at
}
