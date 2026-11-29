package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"uuid"

	"github.com/Juanqu261/conn/internal/board"
	"github.com/Juanqu261/conn/internal/bridge"
	"github.com/Juanqu261/conn/internal/notify"
	"github.com/Juanqu261/conn/internal/protocol"
	"github.com/Juanqu261/conn/internal/secret"
)

// Outbound Slack and Discord bridges (decision 0014). An owner manages
// them; every change is a Project event; messages carry names, the event
// sentence, and a Lab link, nothing else.

// BridgeSettings configure bridges. Without Keys or LabURL the server
// refuses new bridges and enqueues nothing.
type BridgeSettings struct {
	Keys *bridge.Keyring
	// LabURL is CONN_PUBLIC_URL, the origin of every Lab link.
	LabURL string
	Sender bridge.Sender
}

func (s BridgeSettings) available() bool { return s.Keys != nil && s.LabURL != "" }

// ErrBridgesUnavailable means this server has no CONN_SECRET_KEY or no
// CONN_PUBLIC_URL.
var ErrBridgesUnavailable = errors.New("bridges need CONN_SECRET_KEY and CONN_PUBLIC_URL on this Conn server")

const maxBridges = 50

// BridgeTx is the persistence of bridges and their deliveries.
type BridgeTx interface {
	InsertBridge(ctx context.Context, bridge StoredBridge) error
	Bridges(ctx context.Context, projectID uuid.UUID) ([]StoredBridge, error)
	LockBridge(ctx context.Context, projectID, bridgeID uuid.UUID) (StoredBridge, error)
	UpdateBridge(ctx context.Context, bridge StoredBridge) error
	DeleteBridge(ctx context.Context, projectID, bridgeID uuid.UUID) error
	ActiveBridges(ctx context.Context, projectID uuid.UUID) ([]StoredBridge, error)
	RecentBridgeAttempts(ctx context.Context, bridgeID uuid.UUID, limit int) ([]protocol.BridgeAttempt, error)
	// InsertBridgeDelivery enqueues one message; a repeat is ignored.
	InsertBridgeDelivery(ctx context.Context, delivery BridgeDelivery) error
	// InsertAliveMark records that an Intent revision was bridged as ready
	// for review, and reports false when it already was.
	InsertAliveMark(ctx context.Context, projectID, intentID uuid.UUID, revision int, sequence int64) (bool, error)
	// EvidenceIntent returns the Intent an evidence reference is attached to.
	EvidenceIntent(ctx context.Context, projectID, evidenceID uuid.UUID) (*uuid.UUID, error)

	ExpireSendingDeliveries(ctx context.Context, cutoff time.Time) error
	ClaimDueDeliveries(ctx context.Context, now time.Time, limit int) ([]bridge.Claimed, error)
	RecordDeliveryAttempt(ctx context.Context, delivery bridge.Claimed, outcome bridge.Outcome) error
	ResealBridge(ctx context.Context, bridgeID uuid.UUID, ciphertext []byte, keyID string) error
}

// StoredBridge is a bridge with its sealed URL.
type StoredBridge struct {
	protocol.Bridge
	Ciphertext []byte
	KeyID      string
}

// BridgeDelivery is one enqueued message.
type BridgeDelivery struct {
	DeliveryID    uuid.UUID
	BridgeID      uuid.UUID
	ProjectID     uuid.UUID
	EventSequence int64
	MessageKind   string
	SubjectID     uuid.UUID
	Message       bridge.Message
	CreatedAt     time.Time
}

func (p *Projects) bridgeList(ctx context.Context, tx Tx, projectID uuid.UUID) (protocol.BridgeList, error) {
	list := protocol.BridgeList{ProjectID: projectID, Available: p.Bridges.available(), Bridges: []protocol.Bridge{}}
	if !list.Available {
		list.UnavailableReason = "This Conn server has no CONN_SECRET_KEY or no CONN_PUBLIC_URL, so it can neither store nor deliver bridges."
	}
	stored, err := tx.Bridges(ctx, projectID)
	if err != nil {
		return list, err
	}
	for _, item := range stored {
		view := item.Bridge
		if view.RecentAttempts, err = tx.RecentBridgeAttempts(ctx, item.BridgeID, 10); err != nil {
			return list, err
		}
		list.Bridges = append(list.Bridges, view)
	}
	return list, nil
}

// ListBridges shows the Project's bridges to an owner.
func (p *Projects) ListBridges(ctx context.Context, actor, projectID uuid.UUID) (Result[protocol.BridgeList], error) {
	var result Result[protocol.BridgeList]
	err := p.Store.Read(ctx, func(tx Tx) error {
		if err := requireOwner(ctx, tx, projectID, actor); err != nil {
			return err
		}
		var err error
		if result.Data, err = p.bridgeList(ctx, tx, projectID); err != nil {
			return err
		}
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

func validEventKinds(kinds []string) error {
	for i, kind := range kinds {
		if !slices.Contains(protocol.BridgeEventKinds, kind) {
			return &InvalidError{Pointer: fmt.Sprintf("/event_kinds/%d", i), Message: "Unknown bridge event kind."}
		}
	}
	return nil
}

// AddBridge lets an owner add a Slack or Discord webhook. The URL is
// validated, sealed, and never returned.
func (p *Projects) AddBridge(ctx context.Context, actor, projectID uuid.UUID, input protocol.BridgeInput) (Result[protocol.Bridge], error) {
	if !p.Bridges.available() {
		return Result[protocol.Bridge]{}, ErrBridgesUnavailable
	}
	target := secret.New(input.URL)
	kind, err := bridge.Validate(target)
	if err != nil {
		return Result[protocol.Bridge]{}, &InvalidError{Pointer: "/url", Message: err.Error()}
	}
	if err := validEventKinds(input.EventKinds); err != nil {
		return Result[protocol.Bridge]{}, err
	}
	now := p.now()
	id := uuid.NewV7()
	sealed, keyID, err := p.Bridges.Keys.Seal(id, target)
	if err != nil {
		return Result[protocol.Bridge]{}, err
	}
	stored := StoredBridge{
		Bridge: protocol.Bridge{
			BridgeID: id, ProjectID: projectID, Kind: kind, URLHint: bridge.Hint(target),
			EventKinds: orderedKinds(input.EventKinds), State: protocol.BridgeActive, CreatedByHumanID: actor,
			CreatedAt: protocol.NewTimestamp(now), UpdatedAt: protocol.NewTimestamp(now), RecentAttempts: []protocol.BridgeAttempt{},
		},
		Ciphertext: sealed, KeyID: keyID,
	}
	var result Result[protocol.Bridge]
	err = p.write(ctx, func(tx Tx) error {
		if err := requireOwner(ctx, tx, projectID, actor); err != nil {
			return err
		}
		existing, err := tx.Bridges(ctx, projectID)
		if err != nil {
			return err
		}
		if len(existing) >= maxBridges {
			return &InvalidError{Message: fmt.Sprintf("A Project has at most %d bridges.", maxBridges)}
		}
		if err := tx.InsertBridge(ctx, stored); err != nil {
			return err
		}
		result.Data = stored.Bridge
		result.AsOfEvent, err = tx.AppendEvent(ctx, newEvent(projectID, id, actor, now, protocol.BridgeAdded{BridgeChange: protocol.BridgeChange{Kind: kind}}))
		return err
	})
	return result, err
}

func orderedKinds(kinds []string) []string {
	out := []string{}
	for _, kind := range protocol.BridgeEventKinds {
		if slices.Contains(kinds, kind) {
			out = append(out, kind)
		}
	}
	return out
}

// UpdateBridge lets an owner pause, resume, change event kinds, or replace
// the URL. Each change is recorded as its own Project event.
func (p *Projects) UpdateBridge(ctx context.Context, actor, projectID, bridgeID uuid.UUID, input protocol.BridgeUpdateInput) (Result[protocol.Bridge], error) {
	if input.EventKinds != nil {
		if err := validEventKinds(input.EventKinds); err != nil {
			return Result[protocol.Bridge]{}, err
		}
	}
	var replacement secret.String
	var replacementKind string
	if input.URL != "" {
		if !p.Bridges.available() {
			return Result[protocol.Bridge]{}, ErrBridgesUnavailable
		}
		replacement = secret.New(input.URL)
		kind, err := bridge.Validate(replacement)
		if err != nil {
			return Result[protocol.Bridge]{}, &InvalidError{Pointer: "/url", Message: err.Error()}
		}
		replacementKind = kind
	}
	now := p.now()
	var result Result[protocol.Bridge]
	err := p.write(ctx, func(tx Tx) error {
		if err := requireOwner(ctx, tx, projectID, actor); err != nil {
			return err
		}
		stored, err := tx.LockBridge(ctx, projectID, bridgeID)
		if err != nil {
			return err
		}
		var payloads []protocol.EventPayload
		if replacementKind != "" {
			sealed, keyID, err := p.Bridges.Keys.Seal(bridgeID, replacement)
			if err != nil {
				return err
			}
			stored.Kind, stored.URLHint, stored.Ciphertext, stored.KeyID = replacementKind, bridge.Hint(replacement), sealed, keyID
			stored.ConsecutiveFailures = 0
			payloads = append(payloads, protocol.BridgeUpdated{BridgeChange: protocol.BridgeChange{Kind: stored.Kind, Change: protocol.BridgeChangeURL}})
		}
		if input.EventKinds != nil {
			if kinds := orderedKinds(input.EventKinds); !slices.Equal(kinds, stored.EventKinds) {
				stored.EventKinds = kinds
				payloads = append(payloads, protocol.BridgeUpdated{BridgeChange: protocol.BridgeChange{Kind: stored.Kind, Change: protocol.BridgeChangeEventKinds}})
			}
		}
		switch {
		case input.State == protocol.BridgePaused && stored.State == protocol.BridgeActive:
			stored.State, stored.PausedReason = protocol.BridgePaused, protocol.PausedByOwner
			payloads = append(payloads, protocol.BridgePausedEvent{BridgeChange: protocol.BridgeChange{Kind: stored.Kind, Reason: protocol.PausedByOwner}})
		case input.State == protocol.BridgeActive && stored.State == protocol.BridgePaused:
			stored.State, stored.PausedReason, stored.ConsecutiveFailures = protocol.BridgeActive, "", 0
			payloads = append(payloads, protocol.BridgeUpdated{BridgeChange: protocol.BridgeChange{Kind: stored.Kind, Change: protocol.BridgeChangeResumed}})
		}
		if len(payloads) > 0 {
			stored.UpdatedAt = protocol.NewTimestamp(now)
			if err := tx.UpdateBridge(ctx, stored); err != nil {
				return err
			}
		}
		result.Data = stored.Bridge
		if result.Data.RecentAttempts, err = tx.RecentBridgeAttempts(ctx, bridgeID, 10); err != nil {
			return err
		}
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		for _, payload := range payloads {
			if err != nil {
				return err
			}
			result.AsOfEvent, err = tx.AppendEvent(ctx, newEvent(projectID, bridgeID, actor, now, payload))
		}
		return err
	})
	return result, err
}

// DeleteBridge lets an owner remove a bridge and its pending deliveries.
func (p *Projects) DeleteBridge(ctx context.Context, actor, projectID, bridgeID uuid.UUID) error {
	now := p.now()
	return p.write(ctx, func(tx Tx) error {
		if err := requireOwner(ctx, tx, projectID, actor); err != nil {
			return err
		}
		stored, err := tx.LockBridge(ctx, projectID, bridgeID)
		if err != nil {
			return err
		}
		if _, err := tx.AppendEvent(ctx, newEvent(projectID, bridgeID, actor, now, protocol.BridgeRemoved{BridgeChange: protocol.BridgeChange{Kind: stored.Kind}})); err != nil {
			return err
		}
		return tx.DeleteBridge(ctx, projectID, bridgeID)
	})
}

// TestBridge sends one test message now and reports the outcome without
// the URL. It records nothing.
func (p *Projects) TestBridge(ctx context.Context, actor, projectID, bridgeID uuid.UUID) (protocol.BridgeTestResult, error) {
	if !p.Bridges.available() {
		return protocol.BridgeTestResult{}, ErrBridgesUnavailable
	}
	var stored StoredBridge
	var project protocol.Project
	err := p.Store.Read(ctx, func(tx Tx) error {
		if err := requireOwner(ctx, tx, projectID, actor); err != nil {
			return err
		}
		var err error
		if project, err = tx.Project(ctx, projectID); err != nil {
			return err
		}
		bridges, err := tx.Bridges(ctx, projectID)
		if err != nil {
			return err
		}
		for _, item := range bridges {
			if item.BridgeID == bridgeID {
				stored = item
				return nil
			}
		}
		return ErrNotFound
	})
	if err != nil {
		return protocol.BridgeTestResult{}, err
	}
	target, err := p.Bridges.Keys.Open(bridgeID, stored.Ciphertext, stored.KeyID)
	if err != nil {
		return protocol.BridgeTestResult{ErrorClass: bridge.ClassKey}, nil
	}
	body, err := bridge.Body(stored.Kind, bridge.Message{
		Text: project.Name + " · Conn Lab test message. Bridged events from this Project will appear here.",
		Link: p.labLink(projectID, "/bridges"),
	})
	if err != nil {
		return protocol.BridgeTestResult{}, err
	}
	sent := p.Bridges.Sender.Send(ctx, target, body)
	return protocol.BridgeTestResult{Delivered: sent.Delivered, HTTPStatus: sent.HTTPStatus, ErrorClass: sent.ErrorClass}, nil
}

func (p *Projects) labLink(projectID uuid.UUID, path string) string {
	return strings.TrimSuffix(p.Bridges.LabURL, "/") + "/p/" + projectID.String() + path
}

// enqueueBridges renders and enqueues the messages one event owes the
// Project's active bridges, inside the event's own transaction.
func (p *Projects) enqueueBridges(ctx context.Context, tx Tx, event protocol.EventEnvelope) error {
	if p.Bridges.LabURL == "" || !bridgeRelevant(event) {
		return nil
	}
	bridges, err := tx.ActiveBridges(ctx, event.ProjectID)
	if err != nil || len(bridges) == 0 {
		return err
	}
	wanted := map[string]bool{}
	for _, item := range bridges {
		for _, kind := range item.EventKinds {
			wanted[kind] = true
		}
	}
	names := newNameBook(tx, event.ProjectID)
	type message struct {
		kind    string
		subject uuid.UUID
		bridge.Message
	}
	var messages []message
	add := func(kind string, subject uuid.UUID, text, path string, err error) error {
		if err != nil {
			return err
		}
		project, err := names.project(ctx)
		if err != nil {
			return err
		}
		messages = append(messages, message{kind, subject, bridge.Message{Text: project + " · " + text, Link: p.labLink(event.ProjectID, path)}})
		return nil
	}

	switch payload := event.Payload.(type) {
	case protocol.CollisionOpened:
		if wanted[protocol.BridgeCollisionOpened] {
			text, err := names.collisionOpened(ctx, event.EntityID)
			if err := add(protocol.BridgeCollisionOpened, event.EntityID, text, "/stitches/"+event.EntityID.String(), err); err != nil {
				return err
			}
		}
	case protocol.ResolutionDecided:
		if wanted[protocol.BridgeCollisionDecided] {
			decision, err := tx.ResolutionDecision(ctx, event.ProjectID, event.EntityID)
			if err != nil {
				return err
			}
			text, err := names.collisionDecided(ctx, event.ActorHumanID, decision)
			if err := add(protocol.BridgeCollisionDecided, decision.CollisionID, text, "/stitches/"+decision.CollisionID.String(), err); err != nil {
				return err
			}
		}
	case protocol.CombinationChecked:
		if wanted[protocol.BridgeCombinationFailing] && notify.Failing(payload.Outcome) {
			text, err := names.combinationFailing(ctx, payload.CollisionID, payload.Outcome)
			if err := add(protocol.BridgeCombinationFailing, payload.CollisionID, text, "/stitches/"+payload.CollisionID.String(), err); err != nil {
				return err
			}
		}
	case protocol.ObjectiveRevisionCreated:
		if wanted[protocol.BridgeObjectiveRevision] {
			text, err := names.objectiveRevision(ctx, event.ActorHumanID, event.EntityID, payload.Revision, "published")
			if err := add(protocol.BridgeObjectiveRevision, event.EntityID, text, "/blueprints", err); err != nil {
				return err
			}
		}
	case protocol.ObjectiveImported:
		if wanted[protocol.BridgeObjectiveRevision] {
			text, err := names.objectiveRevision(ctx, event.ActorHumanID, event.EntityID, payload.Revision, "imported")
			if err := add(protocol.BridgeObjectiveRevision, event.EntityID, text, "/blueprints", err); err != nil {
				return err
			}
		}
	case protocol.CharterAccepted:
		if wanted[protocol.BridgeCharterDecided] {
			text, err := names.charterDecided(ctx, event.ActorHumanID, payload.BlueprintID, payload.BlueprintRevision, payload.CellID, "accepted")
			if err := add(protocol.BridgeCharterDecided, event.EntityID, text, "/blueprints", err); err != nil {
				return err
			}
		}
	case protocol.CharterRejected:
		if wanted[protocol.BridgeCharterDecided] {
			text, err := names.charterDecided(ctx, event.ActorHumanID, payload.BlueprintID, payload.BlueprintRevision, payload.CellID, "rejected")
			if err := add(protocol.BridgeCharterDecided, event.EntityID, text, "/blueprints", err); err != nil {
				return err
			}
		}
	}

	if wanted[protocol.BridgeIntentAlive] {
		alive, err := p.newlyAlive(ctx, tx, event)
		if err != nil {
			return err
		}
		for _, intentID := range alive {
			text, err := names.intentAlive(ctx, intentID)
			if err := add(protocol.BridgeIntentAlive, intentID, text, "/intents/"+intentID.String(), err); err != nil {
				return err
			}
		}
	}

	for _, item := range bridges {
		for _, m := range messages {
			if !slices.Contains(item.EventKinds, m.kind) {
				continue
			}
			if err := tx.InsertBridgeDelivery(ctx, BridgeDelivery{
				DeliveryID: uuid.NewV7(), BridgeID: item.BridgeID, ProjectID: event.ProjectID, EventSequence: event.EventSequence,
				MessageKind: m.kind, SubjectID: m.subject, Message: m.Message, CreatedAt: event.OccurredAt.Time(),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func bridgeRelevant(event protocol.EventEnvelope) bool {
	switch event.Payload.(type) {
	case protocol.CollisionOpened, protocol.CollisionUpdated, protocol.ResolutionDecided, protocol.CombinationChecked,
		protocol.ObjectiveRevisionCreated, protocol.ObjectiveImported, protocol.CharterAccepted, protocol.CharterRejected,
		protocol.IntentPublished, protocol.IntentRevised, protocol.ClaimsObserved, protocol.EvidenceAttached:
		return true
	}
	return false
}

// newlyAlive returns the Intents this event moved into the ready-for-review
// lane, by the same internal/board rules the Lab shows, once per revision.
func (p *Projects) newlyAlive(ctx context.Context, tx Tx, event protocol.EventEnvelope) ([]uuid.UUID, error) {
	var candidates []uuid.UUID
	switch payload := event.Payload.(type) {
	case protocol.IntentPublished, protocol.IntentRevised:
		candidates = append(candidates, event.EntityID)
	case protocol.ClaimsObserved:
		candidates = append(candidates, payload.IntentID)
	case protocol.EvidenceAttached:
		intentID, err := tx.EvidenceIntent(ctx, event.ProjectID, event.EntityID)
		if err != nil {
			return nil, err
		}
		if intentID != nil {
			candidates = append(candidates, *intentID)
		}
	case protocol.CollisionUpdated, protocol.ResolutionDecided:
		collisionID, err := eventCollision(ctx, tx, event)
		if err != nil {
			return nil, err
		}
		collision, err := tx.CollisionAssessment(ctx, event.ProjectID, collisionID)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, collision.LeftIntentID, collision.RightIntentID)
	default:
		return nil, nil
	}
	snapshot, err := loadBoardSnapshot(ctx, tx, event.ProjectID, event.OccurredAt.Time(), board.DefaultWindowDays)
	if err != nil {
		return nil, err
	}
	var alive []uuid.UUID
	for _, intent := range snapshot.Intents {
		id := intent.IntentRevision.IntentID
		if !slices.Contains(candidates, id) || slices.Contains(alive, id) {
			continue
		}
		lane, card, ok := board.Card(intent, snapshot)
		if !ok || lane != protocol.LaneAlive {
			continue
		}
		inserted, err := tx.InsertAliveMark(ctx, event.ProjectID, id, card.IntentRevision, event.EventSequence)
		if err != nil {
			return nil, err
		}
		if inserted {
			alive = append(alive, id)
		}
	}
	return alive, nil
}

// BridgeDeliveries is the worker's store: it runs each step in its own
// transaction through the Projects use cases, so a pause after failures
// appends its event and notifies owners like any other write.
type BridgeDeliveries struct {
	Projects *Projects
}

var _ bridge.Store = BridgeDeliveries{}

func (d BridgeDeliveries) ExpireSending(ctx context.Context, cutoff time.Time) error {
	return d.Projects.write(ctx, func(tx Tx) error { return tx.ExpireSendingDeliveries(ctx, cutoff) })
}

func (d BridgeDeliveries) ClaimDue(ctx context.Context, now time.Time, limit int) ([]bridge.Claimed, error) {
	var claimed []bridge.Claimed
	err := d.Projects.write(ctx, func(tx Tx) error {
		var err error
		claimed, err = tx.ClaimDueDeliveries(ctx, now, limit)
		return err
	})
	return claimed, err
}

func (d BridgeDeliveries) Reseal(ctx context.Context, bridgeID uuid.UUID, ciphertext []byte, keyID string) error {
	return d.Projects.write(ctx, func(tx Tx) error { return tx.ResealBridge(ctx, bridgeID, ciphertext, keyID) })
}

// Record stores one attempt and the bridge's failure count, and pauses the
// bridge after bridge.PauseAfter failed attempts in a row.
func (d BridgeDeliveries) Record(ctx context.Context, delivery bridge.Claimed, outcome bridge.Outcome) error {
	return d.Projects.write(ctx, func(tx Tx) error {
		if err := tx.RecordDeliveryAttempt(ctx, delivery, outcome); err != nil {
			return err
		}
		stored, err := tx.LockBridge(ctx, delivery.ProjectID, delivery.BridgeID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if outcome.Delivered {
			if stored.ConsecutiveFailures == 0 {
				return nil
			}
			stored.ConsecutiveFailures = 0
			return tx.UpdateBridge(ctx, stored)
		}
		stored.ConsecutiveFailures++
		pause := stored.ConsecutiveFailures >= bridge.PauseAfter && stored.State == protocol.BridgeActive
		if pause {
			stored.State, stored.PausedReason = protocol.BridgePaused, protocol.PausedByFailures
			stored.UpdatedAt = protocol.NewTimestamp(outcome.AttemptedAt)
		}
		if err := tx.UpdateBridge(ctx, stored); err != nil {
			return err
		}
		if !pause {
			return nil
		}
		// The pause has no human cause; the event names the bridge's creator.
		_, err = tx.AppendEvent(ctx, newEvent(delivery.ProjectID, delivery.BridgeID, stored.CreatedByHumanID, outcome.AttemptedAt,
			protocol.BridgePausedEvent{BridgeChange: protocol.BridgeChange{Kind: stored.Kind, Reason: protocol.PausedByFailures}}))
		return err
	})
}

// nameBook renders bridged sentences from names only, loading each name
// once per event.
type nameBook struct {
	tx          Tx
	projectID   uuid.UUID
	projectName string
	logins      map[uuid.UUID]string
}

func newNameBook(tx Tx, projectID uuid.UUID) *nameBook {
	return &nameBook{tx: tx, projectID: projectID}
}

func (n *nameBook) project(ctx context.Context) (string, error) {
	if n.projectName == "" {
		project, err := n.tx.Project(ctx, n.projectID)
		if err != nil {
			return "", err
		}
		n.projectName = project.Name
	}
	return n.projectName, nil
}

func (n *nameBook) human(ctx context.Context, id uuid.UUID) (string, error) {
	if n.logins == nil {
		members, err := n.tx.ProjectMembers(ctx, n.projectID)
		if err != nil {
			return "", err
		}
		n.logins = map[uuid.UUID]string{}
		for _, member := range members {
			n.logins[member.Human.HumanID] = "@" + member.Human.GitHubLogin
		}
	}
	if login, ok := n.logins[id]; ok {
		return login, nil
	}
	return "Someone", nil
}

// intent returns “name” and the owner's login of an Intent's current revision.
func (n *nameBook) intent(ctx context.Context, id uuid.UUID) (string, string, error) {
	view, err := n.tx.Intent(ctx, n.projectID, id)
	if err != nil {
		return "", "", err
	}
	owner := "Someone"
	if view.OwnerHumanID != nil {
		if owner, err = n.human(ctx, *view.OwnerHumanID); err != nil {
			return "", "", err
		}
	}
	return "“" + board.SummaryLine(view.IntentRevision.SummaryMarkdown) + "”", owner, nil
}

func (n *nameBook) pair(ctx context.Context, collisionID uuid.UUID) (protocol.CollisionAssessment, [2]string, [2]string, error) {
	var names, owners [2]string
	collision, err := n.tx.CollisionAssessment(ctx, n.projectID, collisionID)
	if err != nil {
		return collision, names, owners, err
	}
	for i, id := range []uuid.UUID{collision.LeftIntentID, collision.RightIntentID} {
		if names[i], owners[i], err = n.intent(ctx, id); err != nil {
			return collision, names, owners, err
		}
	}
	return collision, names, owners, nil
}

func (n *nameBook) collisionOpened(ctx context.Context, collisionID uuid.UUID) (string, error) {
	collision, names, owners, err := n.pair(ctx, collisionID)
	if err != nil {
		return "", err
	}
	subject := "a shared subject"
	if len(collision.MatchedSubjects) > 0 {
		subject = collision.MatchedSubjects[0]
	}
	text := fmt.Sprintf("%s's %s now collides with %s's %s on %s", owners[0], names[0], owners[1], names[1], subject)
	if more := len(collision.MatchedSubjects) - 1; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text, nil
}

var decisionKindLabels = map[string]string{
	"dependency": "dependency", "sequencing": "sequencing", "contract_agreement": "contract agreement",
	"accepted_risk": "accepted risk", "false_positive": "false positive", "revise_objective": "revise the Objective",
	"revise_blueprint": "revise the Blueprint", "other": "other",
}

func (n *nameBook) collisionDecided(ctx context.Context, actor uuid.UUID, decision protocol.ResolutionDecision) (string, error) {
	_, names, _, err := n.pair(ctx, decision.CollisionID)
	if err != nil {
		return "", err
	}
	who, err := n.human(ctx, actor)
	if err != nil {
		return "", err
	}
	state := strings.ReplaceAll(decisionState(decision.Kind), "_", " ")
	return fmt.Sprintf("%s decided the stitch between %s and %s: %s (%s)", who, names[0], names[1], state, decisionKindLabels[decision.Kind]), nil
}

func (n *nameBook) combinationFailing(ctx context.Context, collisionID uuid.UUID, outcome string) (string, error) {
	_, names, _, err := n.pair(ctx, collisionID)
	if err != nil {
		return "", err
	}
	result := "failing"
	if outcome == "merge_conflict" {
		result = "a merge conflict"
	}
	return fmt.Sprintf("Pair check of %s with %s: %s", names[0], names[1], result), nil
}

func (n *nameBook) intentAlive(ctx context.Context, intentID uuid.UUID) (string, error) {
	name, owner, err := n.intent(ctx, intentID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("It's alive! %s's %s is ready for review", owner, name), nil
}

func (n *nameBook) objectiveRevision(ctx context.Context, actor, objectiveID uuid.UUID, revision int, verb string) (string, error) {
	objective, err := n.tx.ObjectiveRevision(ctx, n.projectID, objectiveID, revision)
	if err != nil {
		return "", err
	}
	who, err := n.human(ctx, actor)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("%s %s the Objective “%s”", who, verb, objective.Title)
	if revision > 1 {
		text += fmt.Sprintf(" (revision %d)", revision)
	}
	return text, nil
}

func (n *nameBook) charterDecided(ctx context.Context, actor, blueprintID uuid.UUID, revision int, cellID uuid.UUID, verb string) (string, error) {
	view, err := n.tx.BlueprintRevision(ctx, n.projectID, blueprintID, revision)
	if err != nil {
		return "", err
	}
	objective, err := n.tx.ObjectiveRevision(ctx, n.projectID, view.BlueprintRevision.ObjectiveID, view.BlueprintRevision.ObjectiveRevision)
	if err != nil {
		return "", err
	}
	who, err := n.human(ctx, actor)
	if err != nil {
		return "", err
	}
	cell := "their Cell Charter"
	for _, charter := range view.BlueprintRevision.CellCharters {
		if charter.CellID == cellID {
			cell = "their Cell Charter “" + charter.Title + "”"
		}
	}
	return fmt.Sprintf("%s %s %s in Blueprint revision %d of “%s”", who, verb, cell, revision, objective.Title), nil
}
