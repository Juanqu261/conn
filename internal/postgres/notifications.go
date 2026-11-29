package postgres

import (
	"context"
	"slices"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/protocol"
)

var _ application.NotificationTx = projectTx{}

func (t projectTx) InsertNotification(ctx context.Context, recipient uuid.UUID, n protocol.Notification) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO notifications (notification_id, project_id, recipient_human_id, kind, event_sequence, actor_human_id,
			subject_kind, subject_id, subject_revision, thread_id, comment_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT DO NOTHING`,
		n.NotificationID, n.ProjectID, recipient, n.Kind, n.EventSequence, n.ActorHumanID,
		n.Subject.Kind, n.Subject.ID, revisionArg(n.Subject.Revision), n.ThreadID, n.CommentID, n.CreatedAt.Time())
	return err
}

func (t projectTx) NotificationPreferences(ctx context.Context, humanID, projectID uuid.UUID) (protocol.NotificationPreferences, bool, error) {
	prefs := protocol.NotificationPreferences{ProjectID: projectID}
	var muted []string
	err := t.tx.QueryRow(ctx, `
		SELECT kinds, muted_thread_ids::text[] FROM notification_preferences
		WHERE human_id = $1 AND project_id = $2`, humanID, projectID).Scan(&prefs.Kinds, &muted)
	if err == pgx.ErrNoRows {
		return protocol.NotificationPreferences{
			ProjectID: projectID, Kinds: slices.Clone(protocol.NotificationKinds), MutedThreadIDs: []uuid.UUID{},
		}, false, nil
	}
	if err != nil {
		return prefs, false, err
	}
	if prefs.Kinds == nil {
		prefs.Kinds = []string{}
	}
	prefs.MutedThreadIDs, err = parseUUIDs(muted)
	return prefs, true, err
}

func (t projectTx) PutNotificationPreferences(ctx context.Context, humanID uuid.UUID, prefs protocol.NotificationPreferences, at time.Time) error {
	if len(prefs.MutedThreadIDs) > 0 {
		var found int
		if err := t.tx.QueryRow(ctx, `SELECT count(*) FROM threads WHERE project_id = $1 AND thread_id = ANY($2::uuid[])`,
			prefs.ProjectID, uuidStrings(prefs.MutedThreadIDs)).Scan(&found); err != nil {
			return err
		}
		if found != len(prefs.MutedThreadIDs) {
			return &application.InvalidError{Pointer: "/muted_thread_ids", Message: "A muted thread is not in this Project."}
		}
	}
	kinds := prefs.Kinds
	if kinds == nil {
		kinds = []string{}
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO notification_preferences (human_id, project_id, kinds, muted_thread_ids, updated_at)
		VALUES ($1, $2, $3, $4::uuid[], $5)
		ON CONFLICT (human_id, project_id) DO UPDATE
			SET kinds = EXCLUDED.kinds, muted_thread_ids = EXCLUDED.muted_thread_ids, updated_at = EXCLUDED.updated_at`,
		humanID, prefs.ProjectID, kinds, uuidStrings(prefs.MutedThreadIDs), at)
	return err
}

const notificationColumns = `notification_id, project_id, kind, event_sequence, actor_human_id,
	subject_kind, subject_id, subject_revision, thread_id, comment_id, read_at, created_at`

func collectNotifications(rows pgx.Rows) ([]protocol.Notification, error) {
	defer rows.Close()
	out := []protocol.Notification{}
	for rows.Next() {
		var n protocol.Notification
		var readAt *time.Time
		var createdAt time.Time
		if err := rows.Scan(&n.NotificationID, &n.ProjectID, &n.Kind, &n.EventSequence, &n.ActorHumanID,
			&n.Subject.Kind, &n.Subject.ID, &n.Subject.Revision, &n.ThreadID, &n.CommentID, &readAt, &createdAt); err != nil {
			return nil, err
		}
		if readAt != nil {
			at := protocol.NewTimestamp(*readAt)
			n.ReadAt = &at
		}
		n.CreatedAt = protocol.NewTimestamp(createdAt)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (t projectTx) Notifications(ctx context.Context, humanID uuid.UUID, projectID *uuid.UUID, unreadOnly bool, limit int) ([]protocol.Notification, error) {
	rows, err := t.tx.Query(ctx, `SELECT `+notificationColumns+` FROM notifications
		WHERE recipient_human_id = $1 AND ($2::uuid IS NULL OR project_id = $2) AND (NOT $3 OR read_at IS NULL)
		ORDER BY created_at DESC, notification_id DESC
		LIMIT $4`, humanID, projectID, unreadOnly, limit)
	if err != nil {
		return nil, err
	}
	return collectNotifications(rows)
}

func (t projectTx) UnreadNotificationCount(ctx context.Context, humanID uuid.UUID, projectID *uuid.UUID) (int, error) {
	var count int
	err := t.tx.QueryRow(ctx, `SELECT count(*) FROM notifications
		WHERE recipient_human_id = $1 AND ($2::uuid IS NULL OR project_id = $2) AND read_at IS NULL`,
		humanID, projectID).Scan(&count)
	return count, err
}

func (t projectTx) MarkNotifications(ctx context.Context, humanID uuid.UUID, input protocol.NotificationReadInput, at time.Time) error {
	// Only the recipient's own rows match, so foreign IDs change nothing.
	_, err := t.tx.Exec(ctx, `
		UPDATE notifications SET read_at = CASE WHEN $2 THEN COALESCE(read_at, GREATEST($3, created_at)) ELSE NULL END
		WHERE recipient_human_id = $1
			AND ($4::uuid IS NULL OR project_id = $4)
			AND ($5 OR notification_id = ANY($6::uuid[]))`,
		humanID, input.Read, at, input.ProjectID, input.All, uuidStrings(input.NotificationIDs))
	return err
}

func (t projectTx) NotificationsAfter(ctx context.Context, humanID, projectID uuid.UUID, after, upTo int64) ([]protocol.Notification, error) {
	rows, err := t.tx.Query(ctx, `SELECT `+notificationColumns+` FROM notifications
		WHERE recipient_human_id = $1 AND project_id = $2 AND event_sequence > $3 AND event_sequence <= $4
		ORDER BY event_sequence, notification_id
		LIMIT 200`, humanID, projectID, after, upTo)
	if err != nil {
		return nil, err
	}
	return collectNotifications(rows)
}
