package application

import (
	"context"
	"slices"
	"time"

	"uuid"

	"github.com/Juanqu261/conn/internal/notify"
	"github.com/Juanqu261/conn/internal/protocol"
)

// The Bell tower: a Human's own notifications (decision 0014). They are
// visible only to their recipient, and nothing derives a metric from them.

// NotificationTx is the persistence of notifications and preferences.
type NotificationTx interface {
	// InsertNotification stores one notification; a repeat is ignored.
	InsertNotification(ctx context.Context, recipient uuid.UUID, notification protocol.Notification) error
	// NotificationPreferences returns one Human's preferences in a Project,
	// or the defaults and false when they never chose.
	NotificationPreferences(ctx context.Context, humanID, projectID uuid.UUID) (protocol.NotificationPreferences, bool, error)
	PutNotificationPreferences(ctx context.Context, humanID uuid.UUID, preferences protocol.NotificationPreferences, at time.Time) error
	// Notifications returns at most limit of a Human's notifications,
	// newest first, optionally in one Project and unread only.
	Notifications(ctx context.Context, humanID uuid.UUID, projectID *uuid.UUID, unreadOnly bool, limit int) ([]protocol.Notification, error)
	UnreadNotificationCount(ctx context.Context, humanID uuid.UUID, projectID *uuid.UUID) (int, error)
	// MarkNotifications sets read state on the Human's own notifications:
	// the named ones, or all of them, optionally in one Project.
	MarkNotifications(ctx context.Context, humanID uuid.UUID, input protocol.NotificationReadInput, at time.Time) error
	// NotificationsAfter returns a Human's notifications in a Project for
	// events after the sequence and at or before upTo, oldest first.
	NotificationsAfter(ctx context.Context, humanID, projectID uuid.UUID, after, upTo int64) ([]protocol.Notification, error)
}

func defaultPreferences(projectID uuid.UUID) protocol.NotificationPreferences {
	return protocol.NotificationPreferences{ProjectID: projectID, Kinds: slices.Clone(protocol.NotificationKinds), MutedThreadIDs: []uuid.UUID{}}
}

// Notifications lists the signed-in Human's own notifications, newest
// first, in one Project or all of theirs.
func (p *Projects) Notifications(ctx context.Context, actor uuid.UUID, projectID *uuid.UUID, unreadOnly bool) (protocol.NotificationList, error) {
	list := protocol.NotificationList{Notifications: []protocol.Notification{}}
	err := p.Store.Read(ctx, func(tx Tx) error {
		if projectID != nil {
			if _, err := tx.Role(ctx, *projectID, actor); err != nil {
				return err
			}
		}
		var err error
		if list.Notifications, err = tx.Notifications(ctx, actor, projectID, unreadOnly, protocol.MaxNotificationPage); err != nil {
			return err
		}
		list.UnreadCount, err = tx.UnreadNotificationCount(ctx, actor, projectID)
		return err
	})
	return list, err
}

// MarkNotifications marks some or all of the Human's own notifications read
// or unread. IDs that are not the Human's own change nothing.
func (p *Projects) MarkNotifications(ctx context.Context, actor uuid.UUID, input protocol.NotificationReadInput) error {
	now := p.now()
	return p.write(ctx, func(tx Tx) error {
		if input.ProjectID != nil {
			if _, err := tx.Role(ctx, *input.ProjectID, actor); err != nil {
				return err
			}
		}
		return tx.MarkNotifications(ctx, actor, input, now)
	})
}

// NotificationPreferences returns the Human's own preferences in a Project.
func (p *Projects) NotificationPreferences(ctx context.Context, actor, projectID uuid.UUID) (Result[protocol.NotificationPreferences], error) {
	var result Result[protocol.NotificationPreferences]
	err := p.Store.Read(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		var err error
		if result.Data, _, err = tx.NotificationPreferences(ctx, actor, projectID); err != nil {
			return err
		}
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

// PutNotificationPreferences replaces the Human's own kinds and mutes in a
// Project. A muted thread must belong to the Project.
func (p *Projects) PutNotificationPreferences(ctx context.Context, actor, projectID uuid.UUID, input protocol.NotificationPreferences) (Result[protocol.NotificationPreferences], error) {
	if input.ProjectID != projectID {
		return Result[protocol.NotificationPreferences]{}, &InvalidError{Pointer: "/project_id", Message: "The project_id must match the Project in the request path."}
	}
	now := p.now()
	var result Result[protocol.NotificationPreferences]
	err := p.write(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		if err := tx.PutNotificationPreferences(ctx, actor, input, now); err != nil {
			return err
		}
		result.Data = input
		var err error
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

// NotificationsAfter returns the Human's notifications for events in
// (after, upTo], for the private messages of their own event streams.
func (p *Projects) NotificationsAfter(ctx context.Context, actor, projectID uuid.UUID, after, upTo int64) ([]protocol.Notification, error) {
	var out []protocol.Notification
	err := p.Store.Read(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		var err error
		out, err = tx.NotificationsAfter(ctx, actor, projectID, after, upTo)
		return err
	})
	return out, err
}

// notifyEvent creates the notifications one event causes, inside the
// event's own transaction.
func (p *Projects) notifyEvent(ctx context.Context, tx Tx, event protocol.EventEnvelope) error {
	facts := notify.Facts{Event: event}
	switch payload := event.Payload.(type) {
	case protocol.CommentPosted, protocol.CommentEdited:
		comment, err := tx.Comment(ctx, event.ProjectID, event.EntityID)
		if err != nil {
			return err
		}
		anchor, thread := comment.Anchor, comment.ThreadID
		facts.Anchor, facts.ThreadID = &anchor, &thread
		facts.NewMentions = comment.Mentions
		if _, edited := payload.(protocol.CommentEdited); edited && comment.Version > 1 {
			earlier, err := tx.CommentVersionMentions(ctx, comment.CommentID, comment.Version-1)
			if err != nil {
				return err
			}
			facts.NewMentions = slices.DeleteFunc(slices.Clone(comment.Mentions), func(id uuid.UUID) bool { return slices.Contains(earlier, id) })
		}
		if comment.ParentCommentID != nil {
			parent, err := tx.Comment(ctx, event.ProjectID, *comment.ParentCommentID)
			if err != nil {
				return err
			}
			author := parent.AuthorHumanID
			facts.ParentAuthor = &author
		}
	case protocol.BlueprintRevisionProposed:
		revision, err := tx.BlueprintRevision(ctx, event.ProjectID, event.EntityID, payload.Revision)
		if err != nil {
			return err
		}
		for _, charter := range revision.BlueprintRevision.CellCharters {
			facts.CharterAssignees = append(facts.CharterAssignees, charter.AccountableHumanID)
		}
	case protocol.BridgePausedEvent:
		members, err := tx.ProjectMembers(ctx, event.ProjectID)
		if err != nil {
			return err
		}
		for _, member := range members {
			if member.Membership.Role == protocol.RoleOwner {
				facts.ProjectOwners = append(facts.ProjectOwners, member.Human.HumanID)
			}
		}
	default:
		if !notify.NeedsCollisionFacts(event) {
			return nil
		}
		collisionID, err := eventCollision(ctx, tx, event)
		if err != nil {
			return err
		}
		owners, err := collisionOwners(ctx, tx, event.ProjectID, collisionID)
		if err != nil {
			return err
		}
		facts.CollisionID, facts.IntentOwners = collisionID, owners
		if thread, err := tx.ThreadByAnchor(ctx, event.ProjectID, protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: collisionID}); err == nil {
			id := thread.ThreadID
			facts.CollisionThreadID = &id
		} else if !isNotFound(err) {
			return err
		}
	}

	cache := map[uuid.UUID]notify.Preferences{}
	var loadErr error
	prefs := func(human uuid.UUID) notify.Preferences {
		if cached, ok := cache[human]; ok {
			return cached
		}
		stored, _, err := tx.NotificationPreferences(ctx, human, event.ProjectID)
		if err != nil {
			loadErr = err
			return notify.Preferences{Kinds: map[string]bool{}}
		}
		loaded := notify.Preferences{Kinds: map[string]bool{}, Muted: map[uuid.UUID]bool{}}
		for _, kind := range stored.Kinds {
			loaded.Kinds[kind] = true
		}
		for _, thread := range stored.MutedThreadIDs {
			loaded.Muted[thread] = true
		}
		cache[human] = loaded
		return loaded
	}
	planned := notify.Plan(facts, prefs)
	if loadErr != nil {
		return loadErr
	}
	for _, item := range planned {
		notification := protocol.Notification{
			NotificationID: uuid.NewV7(), ProjectID: event.ProjectID, Kind: item.Kind, EventSequence: event.EventSequence,
			ActorHumanID: event.ActorHumanID, Subject: item.Subject, ThreadID: item.ThreadID, CommentID: item.CommentID,
			CreatedAt: event.OccurredAt,
		}
		if err := tx.InsertNotification(ctx, item.Recipient, notification); err != nil {
			return err
		}
	}
	return nil
}

// eventCollision returns the collision a collision, proposal, decision, or
// combination event is about.
func eventCollision(ctx context.Context, tx Tx, event protocol.EventEnvelope) (uuid.UUID, error) {
	switch payload := event.Payload.(type) {
	case protocol.CollisionOpened, protocol.CollisionUpdated:
		return event.EntityID, nil
	case protocol.ResolutionProposed:
		proposal, err := tx.ProposalByID(ctx, event.ProjectID, event.EntityID)
		return proposal.CollisionID, err
	case protocol.ResolutionDecided:
		decision, err := tx.ResolutionDecision(ctx, event.ProjectID, event.EntityID)
		return decision.CollisionID, err
	case protocol.CombinationChecked:
		return payload.CollisionID, nil
	}
	return uuid.UUID{}, ErrNotFound
}

// collisionOwners returns the Humans behind a collision's two Intents.
func collisionOwners(ctx context.Context, tx Tx, projectID, collisionID uuid.UUID) ([]uuid.UUID, error) {
	collision, err := tx.CollisionAssessment(ctx, projectID, collisionID)
	if err != nil {
		return nil, err
	}
	var owners []uuid.UUID
	for _, side := range []struct {
		intentID uuid.UUID
		revision int
	}{{collision.LeftIntentID, collision.LeftIntentRevision}, {collision.RightIntentID, collision.RightIntentRevision}} {
		owner, err := intentOwner(ctx, tx, projectID, side.intentID, side.revision)
		if err != nil {
			return nil, err
		}
		owners = append(owners, owner)
	}
	return owners, nil
}

func intentOwner(ctx context.Context, tx Tx, projectID, intentID uuid.UUID, revision int) (uuid.UUID, error) {
	intent, err := tx.IntentRevision(ctx, projectID, intentID, revision)
	if err != nil {
		return uuid.UUID{}, err
	}
	participant, err := tx.ParticipantByID(ctx, projectID, intent.ParticipantID)
	if err != nil {
		return uuid.UUID{}, err
	}
	return participant.HumanID, nil
}
