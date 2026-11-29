package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/bridge"
	"github.com/Juanqu261/conn/internal/protocol"
)

var _ application.BridgeTx = projectTx{}

func (t projectTx) InsertBridge(ctx context.Context, b application.StoredBridge) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO bridges (bridge_id, project_id, kind, url_ciphertext, key_id, url_hint, event_kinds, state,
			paused_reason, consecutive_failures, created_by_human_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13)`,
		b.BridgeID, b.ProjectID, b.Kind, b.Ciphertext, b.KeyID, b.URLHint, b.EventKinds, b.State,
		b.PausedReason, b.ConsecutiveFailures, b.CreatedByHumanID, b.CreatedAt.Time(), b.UpdatedAt.Time())
	return err
}

const bridgeColumns = `bridge_id, project_id, kind, url_ciphertext, key_id, url_hint, event_kinds, state,
	paused_reason, consecutive_failures, created_by_human_id, created_at, updated_at`

func scanBridge(row pgx.Row) (application.StoredBridge, error) {
	var b application.StoredBridge
	var reason *string
	var createdAt, updatedAt time.Time
	err := row.Scan(&b.BridgeID, &b.ProjectID, &b.Kind, &b.Ciphertext, &b.KeyID, &b.URLHint, &b.EventKinds, &b.State,
		&reason, &b.ConsecutiveFailures, &b.CreatedByHumanID, &createdAt, &updatedAt)
	if err != nil {
		return b, notFound(err)
	}
	if reason != nil {
		b.PausedReason = *reason
	}
	b.CreatedAt, b.UpdatedAt = protocol.NewTimestamp(createdAt), protocol.NewTimestamp(updatedAt)
	b.RecentAttempts = []protocol.BridgeAttempt{}
	return b, nil
}

func (t projectTx) queryBridges(ctx context.Context, where string, args ...any) ([]application.StoredBridge, error) {
	rows, err := t.tx.Query(ctx, `SELECT `+bridgeColumns+` FROM bridges `+where+` ORDER BY created_at, bridge_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []application.StoredBridge
	for rows.Next() {
		b, err := scanBridge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (t projectTx) Bridges(ctx context.Context, projectID uuid.UUID) ([]application.StoredBridge, error) {
	return t.queryBridges(ctx, `WHERE project_id = $1`, projectID)
}

func (t projectTx) ActiveBridges(ctx context.Context, projectID uuid.UUID) ([]application.StoredBridge, error) {
	return t.queryBridges(ctx, `WHERE project_id = $1 AND state = 'active'`, projectID)
}

func (t projectTx) LockBridge(ctx context.Context, projectID, bridgeID uuid.UUID) (application.StoredBridge, error) {
	return scanBridge(t.tx.QueryRow(ctx, `SELECT `+bridgeColumns+` FROM bridges
		WHERE project_id = $1 AND bridge_id = $2 FOR UPDATE`, projectID, bridgeID))
}

func (t projectTx) UpdateBridge(ctx context.Context, b application.StoredBridge) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE bridges SET kind = $2, url_ciphertext = $3, key_id = $4, url_hint = $5, event_kinds = $6, state = $7,
			paused_reason = NULLIF($8, ''), consecutive_failures = $9, updated_at = $10
		WHERE bridge_id = $1`,
		b.BridgeID, b.Kind, b.Ciphertext, b.KeyID, b.URLHint, b.EventKinds, b.State,
		b.PausedReason, b.ConsecutiveFailures, b.UpdatedAt.Time())
	return err
}

func (t projectTx) DeleteBridge(ctx context.Context, projectID, bridgeID uuid.UUID) error {
	_, err := t.tx.Exec(ctx, `DELETE FROM bridges WHERE project_id = $1 AND bridge_id = $2`, projectID, bridgeID)
	return err
}

func (t projectTx) RecentBridgeAttempts(ctx context.Context, bridgeID uuid.UUID, limit int) ([]protocol.BridgeAttempt, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT a.attempted_at, a.outcome, a.http_status, a.error_class
		FROM bridge_delivery_attempts a JOIN bridge_deliveries d ON d.delivery_id = a.delivery_id
		WHERE d.bridge_id = $1
		ORDER BY a.attempted_at DESC, a.delivery_id, a.attempt DESC
		LIMIT $2`, bridgeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	attempts := []protocol.BridgeAttempt{}
	for rows.Next() {
		var attempt protocol.BridgeAttempt
		var at time.Time
		var status *int
		var class *string
		if err := rows.Scan(&at, &attempt.Outcome, &status, &class); err != nil {
			return nil, err
		}
		attempt.AttemptedAt = protocol.NewTimestamp(at)
		if status != nil {
			attempt.HTTPStatus = *status
		}
		if class != nil {
			attempt.ErrorClass = *class
		}
		attempts = append(attempts, attempt)
	}
	return attempts, rows.Err()
}

func (t projectTx) InsertBridgeDelivery(ctx context.Context, d application.BridgeDelivery) error {
	message, err := json.Marshal(d.Message)
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(ctx, `
		INSERT INTO bridge_deliveries (delivery_id, bridge_id, project_id, event_sequence, message_kind, subject_id,
			message, state, next_attempt_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', $8, $8)
		ON CONFLICT DO NOTHING`,
		d.DeliveryID, d.BridgeID, d.ProjectID, d.EventSequence, d.MessageKind, d.SubjectID, message, d.CreatedAt)
	return err
}

func (t projectTx) InsertAliveMark(ctx context.Context, projectID, intentID uuid.UUID, revision int, sequence int64) (bool, error) {
	tag, err := t.tx.Exec(ctx, `
		INSERT INTO bridge_alive_marks (project_id, intent_id, intent_revision, event_sequence)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, projectID, intentID, revision, sequence)
	return err == nil && tag.RowsAffected() == 1, err
}

func (t projectTx) EvidenceIntent(ctx context.Context, projectID, evidenceID uuid.UUID) (*uuid.UUID, error) {
	var intentID *uuid.UUID
	err := t.tx.QueryRow(ctx, `SELECT intent_id FROM evidence_references WHERE project_id = $1 AND evidence_id = $2`,
		projectID, evidenceID).Scan(&intentID)
	return intentID, notFound(err)
}

func (t projectTx) ExpireSendingDeliveries(ctx context.Context, cutoff time.Time) error {
	// A delivery left in sending may or may not have reached the service.
	// It is never retried, so a success can never repeat.
	_, err := t.tx.Exec(ctx, `
		WITH expired AS (
			UPDATE bridge_deliveries SET state = 'failed'
			WHERE state = 'sending' AND attempted_at < $1
			RETURNING delivery_id, attempt, attempted_at
		)
		INSERT INTO bridge_delivery_attempts (delivery_id, attempt, attempted_at, outcome, error_class)
		SELECT delivery_id, attempt, attempted_at, 'unknown', 'interrupted' FROM expired
		ON CONFLICT DO NOTHING`, cutoff)
	return err
}

func (t projectTx) ClaimDueDeliveries(ctx context.Context, now time.Time, limit int) ([]bridge.Claimed, error) {
	rows, err := t.tx.Query(ctx, `
		WITH due AS (
			SELECT d.delivery_id
			FROM bridge_deliveries d JOIN bridges b ON b.bridge_id = d.bridge_id
			WHERE d.state = 'pending' AND d.next_attempt_at <= $1 AND b.state = 'active'
			ORDER BY d.next_attempt_at, d.delivery_id
			LIMIT $2
			FOR UPDATE OF d SKIP LOCKED
		)
		UPDATE bridge_deliveries d
		SET state = 'sending', attempt = d.attempt + 1, attempted_at = $1
		FROM due, bridges b
		WHERE d.delivery_id = due.delivery_id AND b.bridge_id = d.bridge_id
		RETURNING d.delivery_id, d.bridge_id, d.project_id, b.kind, b.url_ciphertext, b.key_id, d.message, d.attempt`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var claimed []bridge.Claimed
	for rows.Next() {
		var c bridge.Claimed
		var message []byte
		if err := rows.Scan(&c.DeliveryID, &c.BridgeID, &c.ProjectID, &c.Kind, &c.Ciphertext, &c.KeyID, &message, &c.Attempt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(message, &c.Message); err != nil {
			return nil, fmt.Errorf("stored bridge message: %w", err)
		}
		claimed = append(claimed, c)
	}
	return claimed, rows.Err()
}

func (t projectTx) RecordDeliveryAttempt(ctx context.Context, d bridge.Claimed, outcome bridge.Outcome) error {
	state, attemptOutcome := "failed", "failed"
	next := outcome.AttemptedAt
	switch {
	case outcome.Delivered:
		state, attemptOutcome = "delivered", "delivered"
	case outcome.NextAttemptAt != nil:
		state, next = "pending", *outcome.NextAttemptAt
	}
	var status *int
	if outcome.HTTPStatus != 0 {
		status = &outcome.HTTPStatus
	}
	var class *string
	if outcome.ErrorClass != "" && !outcome.Delivered {
		class = &outcome.ErrorClass
	}
	if _, err := t.tx.Exec(ctx, `
		UPDATE bridge_deliveries SET state = $2, http_status = $3, next_attempt_at = $4
		WHERE delivery_id = $1 AND state = 'sending'`, d.DeliveryID, state, status, next); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO bridge_delivery_attempts (delivery_id, attempt, attempted_at, outcome, http_status, error_class)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT DO NOTHING`, d.DeliveryID, d.Attempt, outcome.AttemptedAt, attemptOutcome, status, class)
	return err
}

func (t projectTx) ResealBridge(ctx context.Context, bridgeID uuid.UUID, ciphertext []byte, keyID string) error {
	_, err := t.tx.Exec(ctx, `UPDATE bridges SET url_ciphertext = $2, key_id = $3 WHERE bridge_id = $1`, bridgeID, ciphertext, keyID)
	return err
}
