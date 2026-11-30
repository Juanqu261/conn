package demo

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/httpapi"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/protocol"
)

// Demo visitors get GitHub user IDs in a reserved range far above any real
// account (and above the cast), so a visitor can never be a GitHub user and
// the Lab can tell a visitor from a GitHub sign-in by the ID alone.
const (
	visitorIDFloor = 9_200_000_000_000
	visitorIDSpan  = 100_000_000_000
)

// Service is the "Try the demo" sign-in (CONN_DEMO): every start creates a
// new visitor who owns a freshly seeded Project, so visitors never see or
// change each other's demo.
type Service struct {
	Pool *pgxpool.Pool
	// Limit caps starts per Window; zero selects 30 per 10 minutes.
	Limit  int
	Window time.Duration
	// Now defaults to the real clock.
	Now func() time.Time

	mu      sync.Mutex
	started []time.Time
}

var _ httpapi.DemoService = (*Service)(nil)

// Start creates a visitor and seeds their Project.
func (s *Service) Start(ctx context.Context) (protocol.Human, error) {
	if !s.admit() {
		return protocol.Human{}, httpapi.ErrDemoBusy
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return protocol.Human{}, err
	}
	githubID := visitorIDFloor + int64(binary.BigEndian.Uint64(random[:])%visitorIDSpan)
	login := "visitor-" + hex.EncodeToString(random[:3])
	visitor, err := postgres.AuthStore{Pool: s.Pool}.UpsertHuman(ctx, uuid.NewV7(), githubID, login, s.now())
	if err != nil {
		return protocol.Human{}, fmt.Errorf("create demo visitor: %w", err)
	}
	if _, err := Seed(ctx, s.Pool, Options{OwnerHumanID: visitor.HumanID, Now: s.now()}); err != nil {
		return protocol.Human{}, fmt.Errorf("seed demo Project: %w", err)
	}
	return visitor, nil
}

// Visitor reports whether a Human is a demo visitor.
func (s *Service) Visitor(human protocol.Human) bool { return IsVisitor(human.GitHubUserID) }

// IsVisitor reports whether a GitHub user ID is in the demo visitor range.
func IsVisitor(githubUserID int64) bool {
	return githubUserID >= visitorIDFloor && githubUserID < visitorIDFloor+visitorIDSpan
}

// Alive lands the last proof, but only in a Project the visitor owns.
func (s *Service) Alive(ctx context.Context, visitor, projectID uuid.UUID) error {
	projects := &application.Projects{Store: postgres.ProjectStore{Pool: s.Pool}}
	project, err := projects.Project(ctx, visitor, projectID)
	if err != nil {
		return err
	}
	if project.Data.OwnerHumanID != visitor {
		return application.ErrForbidden
	}
	_, err = Alive(ctx, s.Pool, projectID)
	return err
}

func (s *Service) admit() bool {
	limit, window := s.Limit, s.Window
	if limit == 0 {
		limit, window = 30, 10*time.Minute
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.started[:0]
	for _, at := range s.started {
		if now.Sub(at) < window {
			kept = append(kept, at)
		}
	}
	s.started = kept
	if len(s.started) >= limit {
		return false
	}
	s.started = append(s.started, now)
	return true
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}
