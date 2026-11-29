-- The Séance, the Bell tower, and outbound bridges (decision 0014).
--
-- A thread belongs to exactly one Objective, Intent, collision, or Blueprint
-- revision and is created by its first comment. Comment versions are
-- append-only; a delete or an owner hide changes only the comment's state,
-- so bodies stay for the life of the Project and are withheld by the API.
-- No row here has authority over any other Conn record.
--
-- Notifications are private to their recipient and are not Project events.
-- Bridge webhook URLs are stored only as AES-256-GCM ciphertext with the ID
-- of the key that sealed them.

-- +goose Up

ALTER TABLE participants DROP CONSTRAINT participants_adapter_kind_check;
ALTER TABLE participants ADD CONSTRAINT participants_adapter_kind_check
    CHECK (adapter_kind IN ('kiro', 'mcp', 'cli', 'browser', 'ci', 'github', 'other_registered_adapter'));

CREATE TABLE threads (
    thread_id       uuid        PRIMARY KEY CHECK (uuid_extract_version(thread_id) = 7),
    project_id      uuid        NOT NULL REFERENCES projects,
    anchor_kind     text        NOT NULL CHECK (anchor_kind IN ('objective', 'intent', 'collision', 'blueprint_revision')),
    anchor_id       uuid        NOT NULL,
    anchor_revision integer     CHECK (anchor_revision IS NULL OR anchor_revision > 0),
    created_at      timestamptz NOT NULL,
    UNIQUE (thread_id, project_id),
    UNIQUE NULLS NOT DISTINCT (project_id, anchor_kind, anchor_id, anchor_revision),
    -- Only a Blueprint revision anchor names a revision.
    CHECK ((anchor_kind = 'blueprint_revision') = (anchor_revision IS NOT NULL))
);

CREATE TABLE comments (
    comment_id            uuid        PRIMARY KEY CHECK (uuid_extract_version(comment_id) = 7),
    thread_id             uuid        NOT NULL,
    project_id            uuid        NOT NULL,
    author_human_id       uuid        NOT NULL,
    author_participant_id uuid        NOT NULL,
    parent_comment_id     uuid,
    current_version       integer     NOT NULL CHECK (current_version > 0),
    state                 text        NOT NULL CHECK (state IN ('visible', 'deleted', 'hidden')),
    hidden_by_human_id    uuid,
    hidden_reason         text        CHECK (hidden_reason IS NULL OR char_length(hidden_reason) BETWEEN 1 AND 1000),
    hidden_at             timestamptz,
    posted_event_sequence bigint      CHECK (posted_event_sequence IS NULL OR posted_event_sequence > 0),
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL,
    UNIQUE (comment_id, thread_id),
    FOREIGN KEY (thread_id, project_id) REFERENCES threads (thread_id, project_id),
    FOREIGN KEY (project_id, author_human_id) REFERENCES project_memberships (project_id, human_id),
    FOREIGN KEY (project_id, author_participant_id) REFERENCES participants (project_id, participant_id),
    -- A reply belongs to the same thread as its parent.
    FOREIGN KEY (parent_comment_id, thread_id) REFERENCES comments (comment_id, thread_id),
    FOREIGN KEY (project_id, hidden_by_human_id) REFERENCES project_memberships (project_id, human_id),
    CHECK (state <> 'hidden' OR (hidden_by_human_id IS NOT NULL AND hidden_reason IS NOT NULL AND hidden_at IS NOT NULL)),
    CHECK (updated_at >= created_at)
);
CREATE INDEX comments_thread_idx ON comments (thread_id, posted_event_sequence);
CREATE INDEX comments_author_idx ON comments (author_human_id, created_at);

-- Replies are one level deep: a parent must itself be top-level.
-- +goose StatementBegin
CREATE FUNCTION conn_comment_one_level() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.parent_comment_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM comments WHERE comment_id = NEW.parent_comment_id AND parent_comment_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'a reply cannot have replies' USING ERRCODE = 'check_violation';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.parent_comment_id IS DISTINCT FROM OLD.parent_comment_id THEN
        RAISE EXCEPTION 'a comment cannot move' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER comments_one_level BEFORE INSERT OR UPDATE ON comments
    FOR EACH ROW EXECUTE FUNCTION conn_comment_one_level();
CREATE TRIGGER comments_no_delete BEFORE DELETE ON comments
    FOR EACH ROW EXECUTE FUNCTION conn_reject_mutation();

CREATE TABLE comment_versions (
    comment_id      uuid        NOT NULL REFERENCES comments,
    version         integer     NOT NULL CHECK (version > 0),
    project_id      uuid        NOT NULL REFERENCES projects,
    body_markdown   text        NOT NULL CHECK (char_length(body_markdown) BETWEEN 1 AND 8000),
    mentions        uuid[]      NOT NULL DEFAULT '{}',
    references_json jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(references_json) = 'array'),
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (comment_id, version)
);
CREATE INDEX comment_versions_references_idx ON comment_versions USING gin (references_json jsonb_path_ops);
CREATE TRIGGER comment_versions_append_only BEFORE UPDATE OR DELETE ON comment_versions
    FOR EACH ROW EXECUTE FUNCTION conn_reject_mutation();

CREATE TABLE notifications (
    notification_id    uuid        PRIMARY KEY CHECK (uuid_extract_version(notification_id) = 7),
    project_id         uuid        NOT NULL,
    recipient_human_id uuid        NOT NULL,
    kind               text        NOT NULL CHECK (kind IN (
        'mention', 'reply', 'collision_opened', 'collision_state', 'proposal',
        'combination_failing', 'charter_assigned', 'bridge_paused'
    )),
    event_sequence     bigint      NOT NULL,
    actor_human_id     uuid        NOT NULL REFERENCES humans,
    subject_kind       text        NOT NULL CHECK (subject_kind IN ('objective', 'intent', 'collision', 'blueprint_revision', 'bridge')),
    subject_id         uuid        NOT NULL,
    subject_revision   integer     CHECK (subject_revision IS NULL OR subject_revision > 0),
    thread_id          uuid,
    comment_id         uuid,
    read_at            timestamptz,
    created_at         timestamptz NOT NULL,
    FOREIGN KEY (project_id, recipient_human_id) REFERENCES project_memberships (project_id, human_id),
    FOREIGN KEY (project_id, event_sequence) REFERENCES events (project_id, event_sequence),
    FOREIGN KEY (thread_id, project_id) REFERENCES threads (thread_id, project_id),
    UNIQUE (recipient_human_id, project_id, event_sequence, kind, subject_id),
    -- internal/notify never notifies the Human who caused an event. A bridge
    -- paused by failures has no human cause; its event names the bridge's
    -- creator as actor, who is still notified.
    CHECK (read_at IS NULL OR read_at >= created_at)
);
CREATE INDEX notifications_recipient_idx ON notifications (recipient_human_id, project_id, event_sequence DESC);

CREATE TABLE notification_preferences (
    human_id         uuid        NOT NULL,
    project_id       uuid        NOT NULL,
    kinds            text[]      NOT NULL CHECK (kinds <@ ARRAY[
        'mention', 'reply', 'collision_opened', 'collision_state', 'proposal',
        'combination_failing', 'charter_assigned', 'bridge_paused'
    ]::text[]),
    muted_thread_ids uuid[]      NOT NULL DEFAULT '{}' CHECK (cardinality(muted_thread_ids) <= 500),
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (human_id, project_id),
    FOREIGN KEY (project_id, human_id) REFERENCES project_memberships (project_id, human_id)
);

CREATE TABLE bridges (
    bridge_id            uuid        PRIMARY KEY CHECK (uuid_extract_version(bridge_id) = 7),
    project_id           uuid        NOT NULL REFERENCES projects,
    kind                 text        NOT NULL CHECK (kind IN ('slack', 'discord')),
    url_ciphertext       bytea       NOT NULL CHECK (octet_length(url_ciphertext) BETWEEN 29 AND 4096),
    key_id               text        NOT NULL CHECK (key_id ~ '^[0-9a-f]{16}$'),
    url_hint             text        NOT NULL CHECK (char_length(url_hint) BETWEEN 1 AND 64),
    event_kinds          text[]      NOT NULL CHECK (cardinality(event_kinds) >= 1 AND event_kinds <@ ARRAY[
        'collision_opened', 'collision_decided', 'combination_failing',
        'intent_alive', 'objective_revision', 'charter_decided'
    ]::text[]),
    state                text        NOT NULL CHECK (state IN ('active', 'paused')),
    paused_reason        text        CHECK (paused_reason IS NULL OR paused_reason IN ('owner', 'failures')),
    consecutive_failures integer     NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    created_by_human_id  uuid        NOT NULL,
    created_at           timestamptz NOT NULL,
    updated_at           timestamptz NOT NULL,
    UNIQUE (bridge_id, project_id),
    FOREIGN KEY (project_id, created_by_human_id) REFERENCES project_memberships (project_id, human_id),
    CHECK ((state = 'paused') = (paused_reason IS NOT NULL)),
    CHECK (updated_at >= created_at)
);

-- One row per message a bridge owes. The message is rendered in the event
-- transaction from names and the event sentence only.
CREATE TABLE bridge_deliveries (
    delivery_id     uuid        PRIMARY KEY CHECK (uuid_extract_version(delivery_id) = 7),
    bridge_id       uuid        NOT NULL REFERENCES bridges ON DELETE CASCADE,
    project_id      uuid        NOT NULL,
    event_sequence  bigint      NOT NULL,
    message_kind    text        NOT NULL,
    subject_id      uuid        NOT NULL,
    message         jsonb       NOT NULL CHECK (jsonb_typeof(message) = 'object'),
    attempt         integer     NOT NULL DEFAULT 0 CHECK (attempt BETWEEN 0 AND 4),
    state           text        NOT NULL CHECK (state IN ('pending', 'sending', 'delivered', 'failed')),
    http_status     integer     CHECK (http_status IS NULL OR http_status BETWEEN 100 AND 599),
    next_attempt_at timestamptz NOT NULL,
    attempted_at    timestamptz,
    created_at      timestamptz NOT NULL,
    FOREIGN KEY (project_id, event_sequence) REFERENCES events (project_id, event_sequence),
    UNIQUE (bridge_id, event_sequence, message_kind, subject_id)
);
CREATE INDEX bridge_deliveries_due_idx ON bridge_deliveries (next_attempt_at) WHERE state = 'pending';
CREATE INDEX bridge_deliveries_sending_idx ON bridge_deliveries (attempted_at) WHERE state = 'sending';

CREATE TABLE bridge_delivery_attempts (
    delivery_id  uuid        NOT NULL REFERENCES bridge_deliveries ON DELETE CASCADE,
    attempt      integer     NOT NULL CHECK (attempt BETWEEN 1 AND 4),
    attempted_at timestamptz NOT NULL,
    outcome      text        NOT NULL CHECK (outcome IN ('delivered', 'failed', 'unknown')),
    http_status  integer     CHECK (http_status IS NULL OR http_status BETWEEN 100 AND 599),
    error_class  text        CHECK (error_class IS NULL OR error_class IN ('timeout', 'network', 'http', 'interrupted', 'key')),
    PRIMARY KEY (delivery_id, attempt)
);

-- "It's alive!" is bridged once per Intent revision.
CREATE TABLE bridge_alive_marks (
    project_id      uuid        NOT NULL,
    intent_id       uuid        NOT NULL,
    intent_revision integer     NOT NULL,
    event_sequence  bigint      NOT NULL,
    PRIMARY KEY (project_id, intent_id, intent_revision),
    FOREIGN KEY (project_id, intent_id, intent_revision) REFERENCES intent_revisions (project_id, intent_id, revision)
);

ALTER TABLE events DROP CONSTRAINT events_check;
ALTER TABLE events ADD CONSTRAINT events_check CHECK ((event_type, entity_type) IN (
    ('project.created', 'project'),
    ('project.member_added', 'project'),
    ('objective.revision_created', 'objective'),
    ('blueprint.revision_proposed', 'blueprint'),
    ('blueprint.revision_activated', 'blueprint'),
    ('blueprint.revision_rejected', 'blueprint'),
    ('charter.accepted', 'charter_decision'),
    ('charter.rejected', 'charter_decision'),
    ('repository.connected', 'repository'),
    ('intent.published', 'intent'),
    ('intent.revised', 'intent'),
    ('intent.released', 'intent'),
    ('claims.observed', 'semantic_claim'),
    ('collision.opened', 'collision'),
    ('collision.updated', 'collision'),
    ('resolution.proposed', 'resolution_proposal'),
    ('resolution.decided', 'resolution_decision'),
    ('evidence.attached', 'evidence_reference'),
    ('objective.imported', 'objective'),
    ('combination.checked', 'combination_check'),
    ('ci_credential.created', 'ci_credential'),
    ('ci_credential.revoked', 'ci_credential'),
    ('comment.posted', 'comment'),
    ('comment.edited', 'comment'),
    ('comment.deleted', 'comment'),
    ('comment.hidden', 'comment'),
    ('comment.unhidden', 'comment'),
    ('bridge.added', 'bridge'),
    ('bridge.updated', 'bridge'),
    ('bridge.paused', 'bridge'),
    ('bridge.removed', 'bridge')
));
CREATE INDEX IF NOT EXISTS events_entity_idx ON events (project_id, entity_id);

-- +goose Down
-- Development only. Automation never runs down migrations.

DROP INDEX IF EXISTS events_entity_idx;
ALTER TABLE events DROP CONSTRAINT events_check;
ALTER TABLE events ADD CONSTRAINT events_check CHECK ((event_type, entity_type) IN (
    ('project.created', 'project'),
    ('project.member_added', 'project'),
    ('objective.revision_created', 'objective'),
    ('blueprint.revision_proposed', 'blueprint'),
    ('blueprint.revision_activated', 'blueprint'),
    ('blueprint.revision_rejected', 'blueprint'),
    ('charter.accepted', 'charter_decision'),
    ('charter.rejected', 'charter_decision'),
    ('repository.connected', 'repository'),
    ('intent.published', 'intent'),
    ('intent.revised', 'intent'),
    ('intent.released', 'intent'),
    ('claims.observed', 'semantic_claim'),
    ('collision.opened', 'collision'),
    ('collision.updated', 'collision'),
    ('resolution.proposed', 'resolution_proposal'),
    ('resolution.decided', 'resolution_decision'),
    ('evidence.attached', 'evidence_reference'),
    ('objective.imported', 'objective'),
    ('combination.checked', 'combination_check'),
    ('ci_credential.created', 'ci_credential'),
    ('ci_credential.revoked', 'ci_credential')
));
DROP TABLE bridge_alive_marks;
DROP TABLE bridge_delivery_attempts;
DROP TABLE bridge_deliveries;
DROP TABLE bridges;
DROP TABLE notification_preferences;
DROP TABLE notifications;
DROP TABLE comment_versions;
DROP TABLE comments;
DROP FUNCTION conn_comment_one_level();
DROP TABLE threads;
ALTER TABLE participants DROP CONSTRAINT participants_adapter_kind_check;
ALTER TABLE participants ADD CONSTRAINT participants_adapter_kind_check
    CHECK (adapter_kind IN ('kiro', 'mcp', 'cli', 'ci', 'github', 'other_registered_adapter'));
