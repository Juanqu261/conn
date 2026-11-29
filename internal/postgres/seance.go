package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/protocol"
)

var _ application.SeanceTx = projectTx{}

func (t projectTx) AnchorExists(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor) (bool, error) {
	var query string
	args := []any{projectID, anchor.ID}
	switch anchor.Kind {
	case protocol.AnchorObjective:
		query = `SELECT EXISTS (SELECT 1 FROM objectives WHERE project_id = $1 AND objective_id = $2)`
	case protocol.AnchorIntent:
		query = `SELECT EXISTS (SELECT 1 FROM intents WHERE project_id = $1 AND intent_id = $2)`
	case protocol.AnchorCollision:
		query = `SELECT EXISTS (SELECT 1 FROM collision_assessments WHERE project_id = $1 AND collision_id = $2)`
	case protocol.AnchorBlueprintRevision:
		if anchor.Revision == nil {
			return false, nil
		}
		query = `SELECT EXISTS (SELECT 1 FROM blueprint_revisions WHERE project_id = $1 AND blueprint_id = $2 AND revision = $3)`
		args = append(args, *anchor.Revision)
	default:
		return false, nil
	}
	var exists bool
	err := t.tx.QueryRow(ctx, query, args...).Scan(&exists)
	return exists, err
}

func revisionArg(revision *int) any {
	if revision == nil {
		return nil
	}
	return *revision
}

func (t projectTx) ThreadByAnchor(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor) (application.StoredThread, error) {
	thread := application.StoredThread{ProjectID: projectID, Anchor: anchor}
	err := t.tx.QueryRow(ctx, `
		SELECT thread_id, created_at FROM threads
		WHERE project_id = $1 AND anchor_kind = $2 AND anchor_id = $3
			AND anchor_revision IS NOT DISTINCT FROM $4::integer`,
		projectID, anchor.Kind, anchor.ID, revisionArg(anchor.Revision)).Scan(&thread.ThreadID, &thread.CreatedAt)
	return thread, notFound(err)
}

func (t projectTx) InsertThread(ctx context.Context, thread application.StoredThread) (bool, error) {
	tag, err := t.tx.Exec(ctx, `
		INSERT INTO threads (thread_id, project_id, anchor_kind, anchor_id, anchor_revision, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT DO NOTHING`,
		thread.ThreadID, thread.ProjectID, thread.Anchor.Kind, thread.Anchor.ID, revisionArg(thread.Anchor.Revision), thread.CreatedAt)
	return err == nil && tag.RowsAffected() == 1, err
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func parseUUIDs(values []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func (t projectTx) InsertComment(ctx context.Context, comment application.StoredComment) error {
	if _, err := t.tx.Exec(ctx, `
		INSERT INTO comments (comment_id, thread_id, project_id, author_human_id, author_participant_id,
			parent_comment_id, current_version, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 1, 'visible', $7, $7)`,
		comment.CommentID, comment.ThreadID, comment.ProjectID, comment.AuthorHumanID, comment.AuthorParticipantID,
		comment.ParentCommentID, comment.CreatedAt.Time()); err != nil {
		return err
	}
	return t.insertVersion(ctx, comment)
}

func (t projectTx) insertVersion(ctx context.Context, comment application.StoredComment) error {
	references := comment.References
	if references == nil {
		references = []protocol.RecordReference{}
	}
	encoded, err := json.Marshal(references)
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(ctx, `
		INSERT INTO comment_versions (comment_id, version, project_id, body_markdown, mentions, references_json, created_at)
		VALUES ($1, $2, $3, $4, $5::uuid[], $6, $7)`,
		comment.CommentID, comment.Version, comment.ProjectID, comment.BodyMarkdown, uuidStrings(comment.Mentions), encoded, comment.UpdatedAt.Time())
	return err
}

func (t projectTx) InsertCommentVersion(ctx context.Context, comment application.StoredComment) error {
	if err := t.insertVersion(ctx, comment); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx, `UPDATE comments SET current_version = $2, updated_at = $3 WHERE comment_id = $1`,
		comment.CommentID, comment.Version, comment.UpdatedAt.Time())
	return err
}

func (t projectTx) SetCommentState(ctx context.Context, comment application.StoredComment) error {
	var reason *string
	if comment.HiddenReason != "" {
		reason = &comment.HiddenReason
	}
	_, err := t.tx.Exec(ctx, `
		UPDATE comments SET state = $2, hidden_by_human_id = $3, hidden_reason = $4, hidden_at = $5, updated_at = $6
		WHERE comment_id = $1`,
		comment.CommentID, comment.State, comment.HiddenByHumanID, reason, comment.HiddenAt, comment.UpdatedAt.Time())
	return err
}

func (t projectTx) SetCommentPostedSequence(ctx context.Context, commentID uuid.UUID, sequence int64) error {
	_, err := t.tx.Exec(ctx, `UPDATE comments SET posted_event_sequence = $2 WHERE comment_id = $1`, commentID, sequence)
	return err
}

const commentColumns = `
	c.comment_id, c.thread_id, c.project_id, c.author_human_id, c.author_participant_id, c.parent_comment_id,
	c.current_version, c.state, c.hidden_by_human_id, c.hidden_reason, c.hidden_at, c.posted_event_sequence,
	c.created_at, c.updated_at, v.body_markdown, v.mentions::text[], v.references_json,
	t.anchor_kind, t.anchor_id, t.anchor_revision`

const commentJoins = `
	FROM comments c
	JOIN comment_versions v ON v.comment_id = c.comment_id AND v.version = c.current_version
	JOIN threads t ON t.thread_id = c.thread_id`

func scanComment(row pgx.Row) (application.StoredComment, error) {
	var c application.StoredComment
	var reason *string
	var posted *int64
	var createdAt, updatedAt time.Time
	var mentions []string
	var references []byte
	if err := row.Scan(&c.CommentID, &c.ThreadID, &c.ProjectID, &c.AuthorHumanID, &c.AuthorParticipantID, &c.ParentCommentID,
		&c.Version, &c.State, &c.HiddenByHumanID, &reason, &c.HiddenAt, &posted,
		&createdAt, &updatedAt, &c.BodyMarkdown, &mentions, &references,
		&c.Anchor.Kind, &c.Anchor.ID, &c.Anchor.Revision); err != nil {
		return c, notFound(err)
	}
	if reason != nil {
		c.HiddenReason = *reason
	}
	if posted != nil {
		c.PostedSequence = *posted
	}
	c.CreatedAt, c.UpdatedAt = protocol.NewTimestamp(createdAt), protocol.NewTimestamp(updatedAt)
	c.Edited = c.Version > 1
	var err error
	if c.Mentions, err = parseUUIDs(mentions); err != nil {
		return c, err
	}
	if err := json.Unmarshal(references, &c.References); err != nil {
		return c, fmt.Errorf("stored comment references: %w", err)
	}
	if c.References == nil {
		c.References = []protocol.RecordReference{}
	}
	return c, nil
}

func (t projectTx) Comment(ctx context.Context, projectID, commentID uuid.UUID) (application.StoredComment, error) {
	return scanComment(t.tx.QueryRow(ctx, `SELECT `+commentColumns+commentJoins+`
		WHERE c.project_id = $1 AND c.comment_id = $2`, projectID, commentID))
}

func (t projectTx) LockComment(ctx context.Context, projectID, commentID uuid.UUID) (application.StoredComment, error) {
	return scanComment(t.tx.QueryRow(ctx, `SELECT `+commentColumns+commentJoins+`
		WHERE c.project_id = $1 AND c.comment_id = $2
		FOR UPDATE OF c`, projectID, commentID))
}

func (t projectTx) CommentVersionMentions(ctx context.Context, commentID uuid.UUID, version int) ([]uuid.UUID, error) {
	var mentions []string
	err := t.tx.QueryRow(ctx, `SELECT mentions::text[] FROM comment_versions WHERE comment_id = $1 AND version = $2`,
		commentID, version).Scan(&mentions)
	if err != nil {
		return nil, notFound(err)
	}
	return parseUUIDs(mentions)
}

func (t projectTx) CommentVersions(ctx context.Context, commentID uuid.UUID) ([]protocol.CommentVersion, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT version, body_markdown, created_at FROM comment_versions
		WHERE comment_id = $1 ORDER BY version LIMIT 1000`, commentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := []protocol.CommentVersion{}
	for rows.Next() {
		var version protocol.CommentVersion
		var createdAt time.Time
		if err := rows.Scan(&version.Version, &version.BodyMarkdown, &createdAt); err != nil {
			return nil, err
		}
		version.CreatedAt = protocol.NewTimestamp(createdAt)
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

func (t projectTx) ThreadComments(ctx context.Context, threadID uuid.UUID, before int64, limit int) ([]application.StoredComment, error) {
	rows, err := t.tx.Query(ctx, `SELECT `+commentColumns+commentJoins+`
		WHERE c.thread_id = $1 AND c.posted_event_sequence IS NOT NULL
			AND ($2::bigint = 0 OR c.posted_event_sequence < $2)
		ORDER BY c.posted_event_sequence DESC
		LIMIT $3`, threadID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var comments []application.StoredComment
	for rows.Next() {
		comment, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (t projectTx) CommentCount(ctx context.Context, threadID uuid.UUID) (int, error) {
	var count int
	err := t.tx.QueryRow(ctx, `SELECT count(*) FROM comments WHERE thread_id = $1`, threadID).Scan(&count)
	return count, err
}

// anchorEventFilters select a record's own events. Comment and bridge
// events never match: comments are their own timeline entries.
var anchorEventFilters = map[string]string{
	protocol.AnchorCollision: `
		(e.entity_type = 'collision' AND e.entity_id = $4)
		OR (e.entity_type = 'resolution_proposal' AND e.entity_id IN (
			SELECT proposal_id FROM resolution_proposals WHERE project_id = $1 AND collision_id = $4))
		OR (e.entity_type = 'resolution_decision' AND e.entity_id IN (
			SELECT decision_id FROM resolution_decisions WHERE project_id = $1 AND collision_id = $4))
		OR (e.event_type = 'combination.checked' AND e.payload ->> 'collision_id' = $4::text)`,
	protocol.AnchorIntent: `
		(e.entity_type = 'intent' AND e.entity_id = $4)
		OR (e.event_type = 'claims.observed' AND e.payload ->> 'intent_id' = $4::text)
		OR (e.entity_type = 'evidence_reference' AND e.entity_id IN (
			SELECT evidence_id FROM evidence_references WHERE project_id = $1 AND intent_id = $4))
		OR (e.entity_type = 'collision' AND e.entity_id IN (SELECT collision_id FROM related))
		OR (e.entity_type = 'resolution_proposal' AND e.entity_id IN (
			SELECT proposal_id FROM resolution_proposals WHERE project_id = $1 AND collision_id IN (SELECT collision_id FROM related)))
		OR (e.entity_type = 'resolution_decision' AND e.entity_id IN (
			SELECT decision_id FROM resolution_decisions WHERE project_id = $1 AND collision_id IN (SELECT collision_id FROM related)))
		OR (e.event_type = 'combination.checked' AND e.payload ->> 'collision_id' IN (SELECT collision_id::text FROM related))`,
	protocol.AnchorObjective: `
		(e.entity_type = 'objective' AND e.entity_id = $4)
		OR (e.entity_type = 'blueprint' AND e.entity_id IN (SELECT blueprint_id FROM plans))
		OR (e.entity_type = 'charter_decision' AND e.payload ->> 'blueprint_id' IN (SELECT blueprint_id::text FROM plans))`,
	protocol.AnchorBlueprintRevision: `
		(e.entity_type = 'blueprint' AND e.entity_id = $4 AND (e.payload ->> 'revision')::integer = $5::integer)
		OR (e.entity_type = 'charter_decision' AND e.payload ->> 'blueprint_id' = $4::text
			AND (e.payload ->> 'blueprint_revision')::integer = $5::integer)`,
}

func (t projectTx) AnchorEvents(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor, before int64, limit int) ([]protocol.EventEnvelope, error) {
	filter, ok := anchorEventFilters[anchor.Kind]
	if !ok {
		return nil, fmt.Errorf("unknown anchor kind %q", anchor.Kind)
	}
	revision := 0
	if anchor.Revision != nil {
		revision = *anchor.Revision
	}
	rows, err := t.tx.Query(ctx, `
		WITH related AS (
			SELECT collision_id FROM collision_assessments
			WHERE project_id = $1 AND (left_intent_id = $4 OR right_intent_id = $4)
		), plans AS (
			SELECT blueprint_id FROM blueprints WHERE project_id = $1 AND objective_id = $4
		)
		SELECT e.project_id, e.event_sequence, e.event_id, e.event_type, e.entity_type,
			e.entity_id, e.actor_human_id, e.occurred_at, e.payload
		FROM events e
		WHERE e.project_id = $1 AND ($2::bigint = 0 OR e.event_sequence < $2)
			AND $5::integer >= 0 AND (`+filter+`)
		ORDER BY e.event_sequence DESC
		LIMIT $3`, projectID, before, limit, anchor.ID, revision)
	if err != nil {
		return nil, err
	}
	return collectEvents(rows)
}

// collectEvents decodes and schema-validates stored event rows.
func collectEvents(rows pgx.Rows) ([]protocol.EventEnvelope, error) {
	defer rows.Close()
	events := []protocol.EventEnvelope{}
	for rows.Next() {
		var row storedEvent
		var occurredAt time.Time
		if err := rows.Scan(&row.ProjectID, &row.EventSequence, &row.EventID, &row.EventType, &row.EntityType,
			&row.EntityID, &row.ActorHumanID, &occurredAt, &row.Payload); err != nil {
			return nil, err
		}
		row.OccurredAt = protocol.NewTimestamp(occurredAt)
		wire, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		event, err := protocol.Decode[protocol.EventEnvelope](wire)
		if err != nil {
			return nil, fmt.Errorf("stored event %d: %w", row.EventSequence, err)
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (t projectTx) ProposalByID(ctx context.Context, projectID, proposalID uuid.UUID) (protocol.ResolutionProposal, error) {
	var collisionID uuid.UUID
	err := t.tx.QueryRow(ctx, `SELECT collision_id FROM resolution_proposals WHERE project_id = $1 AND proposal_id = $2`,
		projectID, proposalID).Scan(&collisionID)
	if err != nil {
		return protocol.ResolutionProposal{}, notFound(err)
	}
	return t.Proposal(ctx, projectID, collisionID, proposalID)
}

func (t projectTx) ReferencingThreads(ctx context.Context, projectID uuid.UUID, target protocol.RecordReference) ([]protocol.ReferencingThread, error) {
	needle, err := json.Marshal([]protocol.RecordReference{target})
	if err != nil {
		return nil, err
	}
	rows, err := t.tx.Query(ctx, `
		SELECT t.thread_id, t.anchor_kind, t.anchor_id, t.anchor_revision, count(DISTINCT c.comment_id), max(c.created_at)
		FROM comments c
		JOIN comment_versions v ON v.comment_id = c.comment_id AND v.version = c.current_version
		JOIN threads t ON t.thread_id = c.thread_id
		WHERE c.project_id = $1 AND c.state = 'visible' AND v.references_json @> $2::jsonb
			AND NOT (t.anchor_kind = $3 AND t.anchor_id = $4)
		GROUP BY t.thread_id, t.anchor_kind, t.anchor_id, t.anchor_revision
		ORDER BY max(c.created_at) DESC
		LIMIT 200`, projectID, needle, target.Kind, target.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	threads := []protocol.ReferencingThread{}
	for rows.Next() {
		var item protocol.ReferencingThread
		var last time.Time
		if err := rows.Scan(&item.ThreadID, &item.Anchor.Kind, &item.Anchor.ID, &item.Anchor.Revision, &item.CommentCount, &last); err != nil {
			return nil, err
		}
		item.LastAt = protocol.NewTimestamp(last)
		threads = append(threads, item)
	}
	return threads, rows.Err()
}

func (t projectTx) CommentsByAuthor(ctx context.Context, humanID uuid.UUID) ([]protocol.ExportedComment, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT c.comment_id, c.project_id, c.thread_id, t.anchor_kind, t.anchor_id, t.anchor_revision,
			c.parent_comment_id, c.state, c.created_at
		FROM comments c JOIN threads t ON t.thread_id = c.thread_id
		WHERE c.author_human_id = $1
		ORDER BY c.created_at, c.comment_id
		LIMIT 100000`, humanID)
	if err != nil {
		return nil, err
	}
	comments := []protocol.ExportedComment{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var item protocol.ExportedComment
		var createdAt time.Time
		if err := rows.Scan(&item.CommentID, &item.ProjectID, &item.ThreadID, &item.Anchor.Kind, &item.Anchor.ID, &item.Anchor.Revision,
			&item.ParentCommentID, &item.State, &createdAt); err != nil {
			rows.Close()
			return nil, err
		}
		item.CreatedAt = protocol.NewTimestamp(createdAt)
		item.Versions = []protocol.CommentVersion{}
		index[item.CommentID] = len(comments)
		comments = append(comments, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	versions, err := t.tx.Query(ctx, `
		SELECT v.comment_id, v.version, v.body_markdown, v.created_at
		FROM comment_versions v JOIN comments c ON c.comment_id = v.comment_id
		WHERE c.author_human_id = $1
		ORDER BY v.comment_id, v.version`, humanID)
	if err != nil {
		return nil, err
	}
	defer versions.Close()
	for versions.Next() {
		var commentID uuid.UUID
		var version protocol.CommentVersion
		var createdAt time.Time
		if err := versions.Scan(&commentID, &version.Version, &version.BodyMarkdown, &createdAt); err != nil {
			return nil, err
		}
		version.CreatedAt = protocol.NewTimestamp(createdAt)
		if i, ok := index[commentID]; ok {
			comments[i].Versions = append(comments[i].Versions, version)
		}
	}
	return comments, versions.Err()
}

func (t projectTx) NewCommentCounts(ctx context.Context, projectID uuid.UUID, anchors []protocol.ThreadAnchor, after int64) (map[protocol.ThreadAnchor]int, error) {
	counts := map[protocol.ThreadAnchor]int{}
	if len(anchors) == 0 {
		return counts, nil
	}
	kinds, ids := make([]string, len(anchors)), make([]string, len(anchors))
	for i, anchor := range anchors {
		kinds[i], ids[i] = anchor.Kind, anchor.ID.String()
	}
	rows, err := t.tx.Query(ctx, `
		SELECT t.anchor_kind, t.anchor_id, count(*)
		FROM comments c JOIN threads t ON t.thread_id = c.thread_id
		WHERE c.project_id = $1 AND c.posted_event_sequence > $2 AND t.anchor_revision IS NULL
			AND (t.anchor_kind, t.anchor_id::text) IN (SELECT * FROM unnest($3::text[], $4::text[]))
		GROUP BY t.anchor_kind, t.anchor_id`, projectID, after, kinds, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var anchor protocol.ThreadAnchor
		var count int
		if err := rows.Scan(&anchor.Kind, &anchor.ID, &count); err != nil {
			return nil, err
		}
		counts[anchor] = count
	}
	return counts, rows.Err()
}
