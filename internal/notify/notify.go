// Package notify maps one committed Project event to the Bell tower
// notifications it causes (decision 0014). It is pure: callers load the facts
// inside the event's own transaction and store the result there, so a
// notification exists exactly when its event commits.
//
// Rules: a Human is notified when mentioned, when someone replies to their
// comment, when a collision opens or changes state on an Intent they own,
// when a proposal is recorded on such a collision, when a combination check
// on such a collision fails, when a Charter is assigned to them, and, as a
// Project owner, when a bridge pauses after failures. The Human who caused
// the event is never notified. Preferences remove kinds and muted threads.
package notify

import (
	"slices"

	"uuid"

	"github.com/Juanqu261/conn/internal/protocol"
)

// Facts are what the rules read about one event, loaded by the caller.
type Facts struct {
	Event protocol.EventEnvelope

	// Comment events: the thread's anchor and IDs, the Humans this version
	// mentions for the first time, and the author of the parent comment.
	Anchor       *protocol.ThreadAnchor
	ThreadID     *uuid.UUID
	NewMentions  []uuid.UUID
	ParentAuthor *uuid.UUID

	// Collision, proposal, and combination events: the collision and the
	// Humans who own its two Intents.
	CollisionID  uuid.UUID
	IntentOwners []uuid.UUID
	// CollisionThreadID is the collision's thread, when one exists, so a
	// mute of that thread applies to its record notifications too.
	CollisionThreadID *uuid.UUID

	// blueprint.revision_proposed: the Humans accountable for its Charters.
	CharterAssignees []uuid.UUID

	// bridge.paused by failures: the Project owners. The pause has no human
	// cause, so the actor rule does not apply.
	ProjectOwners []uuid.UUID
}

// Preferences are one recipient's choices in one Project. A nil Kinds
// receives every kind.
type Preferences struct {
	Kinds map[string]bool
	Muted map[uuid.UUID]bool
}

// Allows reports whether the recipient receives kind on thread.
func (p Preferences) Allows(kind string, thread *uuid.UUID) bool {
	if p.Kinds != nil && !p.Kinds[kind] {
		return false
	}
	return thread == nil || !p.Muted[*thread]
}

// Planned is one notification to store.
type Planned struct {
	Recipient uuid.UUID
	Kind      string
	Subject   protocol.NotificationSubject
	ThreadID  *uuid.UUID
	CommentID *uuid.UUID
}

// Plan returns the notifications one event causes, in a stable order, at
// most one per recipient and kind. prefs returns a recipient's preferences.
func Plan(f Facts, prefs func(uuid.UUID) Preferences) []Planned {
	var out []Planned
	seen := map[uuid.UUID]bool{}
	actor := f.Event.ActorHumanID
	add := func(kind string, subject protocol.NotificationSubject, thread, comment *uuid.UUID, humanCaused bool, recipients ...uuid.UUID) {
		for _, recipient := range recipients {
			if recipient == (uuid.UUID{}) || seen[recipient] || (humanCaused && recipient == actor) {
				continue
			}
			if !prefs(recipient).Allows(kind, thread) {
				continue
			}
			seen[recipient] = true
			out = append(out, Planned{Recipient: recipient, Kind: kind, Subject: subject, ThreadID: thread, CommentID: comment})
		}
	}
	collision := protocol.NotificationSubject{Kind: protocol.AnchorCollision, ID: f.CollisionID}

	switch payload := f.Event.Payload.(type) {
	case protocol.CommentPosted, protocol.CommentEdited:
		if f.Anchor == nil {
			return nil
		}
		subject := protocol.NotificationSubject{Kind: f.Anchor.Kind, ID: f.Anchor.ID, Revision: f.Anchor.Revision}
		comment := f.Event.EntityID
		// A mention is the more specific reason, so it wins over a reply.
		add(protocol.NotifyMention, subject, f.ThreadID, &comment, true, sorted(f.NewMentions)...)
		if _, posted := payload.(protocol.CommentPosted); posted && f.ParentAuthor != nil {
			add(protocol.NotifyReply, subject, f.ThreadID, &comment, true, *f.ParentAuthor)
		}
	case protocol.CollisionOpened:
		add(protocol.NotifyCollisionOpened, collision, f.CollisionThreadID, nil, true, sorted(f.IntentOwners)...)
	case protocol.CollisionUpdated:
		add(protocol.NotifyCollisionState, collision, f.CollisionThreadID, nil, true, sorted(f.IntentOwners)...)
	case protocol.ResolutionProposed:
		add(protocol.NotifyProposal, collision, f.CollisionThreadID, nil, true, sorted(f.IntentOwners)...)
	case protocol.CombinationChecked:
		if Failing(payload.Outcome) {
			add(protocol.NotifyCombinationFailing, collision, f.CollisionThreadID, nil, true, sorted(f.IntentOwners)...)
		}
	case protocol.BlueprintRevisionProposed:
		revision := payload.Revision
		subject := protocol.NotificationSubject{Kind: protocol.AnchorBlueprintRevision, ID: f.Event.EntityID, Revision: &revision}
		add(protocol.NotifyCharterAssigned, subject, nil, nil, true, sorted(f.CharterAssignees)...)
	case protocol.BridgePausedEvent:
		if payload.Reason == protocol.PausedByFailures {
			subject := protocol.NotificationSubject{Kind: protocol.SubjectBridge, ID: f.Event.EntityID}
			add(protocol.NotifyBridgePaused, subject, nil, nil, false, sorted(f.ProjectOwners)...)
		}
	}
	return out
}

// Failing reports whether a combination outcome counts as failing.
func Failing(outcome string) bool {
	return outcome == "failing" || outcome == "merge_conflict"
}

// NeedsCollisionFacts reports whether Plan reads IntentOwners for event.
func NeedsCollisionFacts(event protocol.EventEnvelope) bool {
	switch payload := event.Payload.(type) {
	case protocol.CollisionOpened, protocol.CollisionUpdated, protocol.ResolutionProposed:
		return true
	case protocol.CombinationChecked:
		return Failing(payload.Outcome)
	}
	return false
}

func sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int {
		switch {
		case a.String() < b.String():
			return -1
		case a.String() > b.String():
			return 1
		}
		return 0
	})
	return slices.Compact(out)
}
