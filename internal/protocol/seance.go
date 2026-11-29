package protocol

import "uuid"

// Séance, Bell tower, and bridge contracts (decision 0014).
const (
	ThreadViewSchema              = "urn:conn:schema:v1:thread-view"
	CommentSchema                 = "urn:conn:schema:v1:comment"
	CommentInputSchema            = "urn:conn:schema:v1:comment-input"
	CommentEditInputSchema        = "urn:conn:schema:v1:comment-edit-input"
	CommentModerationInputSchema  = "urn:conn:schema:v1:comment-moderation-input"
	CommentVersionListSchema      = "urn:conn:schema:v1:comment-version-list"
	ReferenceListSchema           = "urn:conn:schema:v1:reference-list"
	NotificationListSchema        = "urn:conn:schema:v1:notification-list"
	NotificationReadInputSchema   = "urn:conn:schema:v1:notification-read-input"
	NotificationPreferencesSchema = "urn:conn:schema:v1:notification-preferences"
	BridgeSchema                  = "urn:conn:schema:v1:bridge"
	BridgeListSchema              = "urn:conn:schema:v1:bridge-list"
	BridgeInputSchema             = "urn:conn:schema:v1:bridge-input"
	BridgeUpdateInputSchema       = "urn:conn:schema:v1:bridge-update-input"
	BridgeTestResultSchema        = "urn:conn:schema:v1:bridge-test-result"
	CommentExportSchema           = "urn:conn:schema:v1:comment-export"
)

// Thread anchor kinds: the records a thread may attach to.
const (
	AnchorObjective         = "objective"
	AnchorIntent            = "intent"
	AnchorCollision         = "collision"
	AnchorBlueprintRevision = "blueprint_revision"
)

// MaxCommentRunes bounds one comment body.
const MaxCommentRunes = 8000

// Comment states. Only a visible comment carries its body.
const (
	CommentStateVisible = "visible"
	CommentStateDeleted = "deleted"
	CommentStateHidden  = "hidden"
)

// Timeline entry kinds.
const (
	EntryComment = "comment"
	EntryEvent   = "event"
)

// MaxThreadPage bounds one page of a thread timeline.
const MaxThreadPage = 200

// ThreadAnchor names the record a thread is attached to. Revision is set
// only for a Blueprint revision.
type ThreadAnchor struct {
	Kind     string    `json:"kind"`
	ID       uuid.UUID `json:"id"`
	Revision *int      `json:"revision,omitempty"`
}

// RecordReference is a record a comment references by ID.
type RecordReference struct {
	Kind string    `json:"kind"`
	ID   uuid.UUID `json:"id"`
}

// Comment is one comment as a reader may see it. Deleted and hidden
// comments carry no body; hidden-by facts are filled only for owners.
type Comment struct {
	CommentID       uuid.UUID         `json:"comment_id"`
	ThreadID        uuid.UUID         `json:"thread_id"`
	ParentCommentID *uuid.UUID        `json:"parent_comment_id,omitempty"`
	AuthorHumanID   uuid.UUID         `json:"author_human_id"`
	State           string            `json:"state"`
	Version         int               `json:"version"`
	Edited          bool              `json:"edited"`
	BodyMarkdown    string            `json:"body_markdown,omitempty"`
	Mentions        []uuid.UUID       `json:"mentions"`
	References      []RecordReference `json:"references"`
	HiddenByHumanID *uuid.UUID        `json:"hidden_by_human_id,omitempty"`
	HiddenReason    string            `json:"hidden_reason,omitempty"`
	CreatedAt       Timestamp         `json:"created_at"`
	UpdatedAt       Timestamp         `json:"updated_at"`
}

func (Comment) SchemaID() string { return CommentSchema }

// ThreadEntry is one timeline entry: a comment, or an event with the full
// proposal or decision it names.
type ThreadEntry struct {
	Kind                  string              `json:"kind"`
	EventSequence         int64               `json:"event_sequence"`
	Comment               *Comment            `json:"comment,omitempty"`
	Event                 *EventEnvelope      `json:"event,omitempty"`
	Proposal              *ResolutionProposal `json:"proposal,omitempty"`
	ProposalAuthorAdapter string              `json:"proposal_author_adapter,omitempty"`
	Decision              *ResolutionDecision `json:"decision,omitempty"`
	DecisionState         string              `json:"decision_state,omitempty"`
}

// ThreadViewer is the reader's role and whether they muted the thread.
type ThreadViewer struct {
	Role  Role `json:"role"`
	Muted bool `json:"muted"`
}

// ThreadView is one page of a record's timeline.
type ThreadView struct {
	ProjectID    uuid.UUID     `json:"project_id"`
	ThreadID     *uuid.UUID    `json:"thread_id,omitempty"`
	Anchor       ThreadAnchor  `json:"anchor"`
	Entries      []ThreadEntry `json:"entries"`
	OlderBefore  *int64        `json:"older_before,omitempty"`
	CommentCount int           `json:"comment_count"`
	Viewer       ThreadViewer  `json:"viewer"`
}

func (ThreadView) SchemaID() string { return ThreadViewSchema }

// CommentInput is a new comment or reply.
type CommentInput struct {
	Anchor           ThreadAnchor `json:"anchor"`
	ParentCommentID  *uuid.UUID   `json:"parent_comment_id,omitempty"`
	BodyMarkdown     string       `json:"body_markdown"`
	ConfirmSensitive bool         `json:"confirm_sensitive,omitempty"`
}

func (CommentInput) SchemaID() string { return CommentInputSchema }

// CommentEditInput is a new version of the author's own comment.
type CommentEditInput struct {
	ExpectedVersion  int    `json:"expected_version"`
	BodyMarkdown     string `json:"body_markdown"`
	ConfirmSensitive bool   `json:"confirm_sensitive,omitempty"`
}

func (CommentEditInput) SchemaID() string { return CommentEditInputSchema }

// CommentModerationInput is an owner's reason for hiding a comment.
type CommentModerationInput struct {
	Reason string `json:"reason"`
}

func (CommentModerationInput) SchemaID() string { return CommentModerationInputSchema }

// CommentVersion is one immutable version of a comment body.
type CommentVersion struct {
	Version      int       `json:"version"`
	BodyMarkdown string    `json:"body_markdown"`
	CreatedAt    Timestamp `json:"created_at"`
}

// CommentVersionList is a comment's history, oldest first.
type CommentVersionList struct {
	CommentID uuid.UUID        `json:"comment_id"`
	State     string           `json:"state"`
	Versions  []CommentVersion `json:"versions"`
}

func (CommentVersionList) SchemaID() string { return CommentVersionListSchema }

// ReferencingThread is one thread that references a record.
type ReferencingThread struct {
	ThreadID     uuid.UUID    `json:"thread_id"`
	Anchor       ThreadAnchor `json:"anchor"`
	CommentCount int          `json:"comment_count"`
	LastAt       Timestamp    `json:"last_at"`
}

// ReferenceList is "Mentioned in" for one record.
type ReferenceList struct {
	ProjectID uuid.UUID           `json:"project_id"`
	Target    RecordReference     `json:"target"`
	Threads   []ReferencingThread `json:"threads"`
}

func (ReferenceList) SchemaID() string { return ReferenceListSchema }

// Notification kinds (decision 0014).
const (
	NotifyMention            = "mention"
	NotifyReply              = "reply"
	NotifyCollisionOpened    = "collision_opened"
	NotifyCollisionState     = "collision_state"
	NotifyProposal           = "proposal"
	NotifyCombinationFailing = "combination_failing"
	NotifyCharterAssigned    = "charter_assigned"
	NotifyBridgePaused       = "bridge_paused"
)

// NotificationKinds lists every notification kind in display order.
var NotificationKinds = []string{
	NotifyMention, NotifyReply, NotifyCollisionOpened, NotifyCollisionState,
	NotifyProposal, NotifyCombinationFailing, NotifyCharterAssigned, NotifyBridgePaused,
}

// NotificationSubject is the record a notification is about. Kind is a
// thread anchor kind or "bridge".
type NotificationSubject struct {
	Kind     string    `json:"kind"`
	ID       uuid.UUID `json:"id"`
	Revision *int      `json:"revision,omitempty"`
}

// SubjectBridge is the notification subject kind of a bridge.
const SubjectBridge = "bridge"

// Notification is one Bell tower entry, visible only to its recipient.
type Notification struct {
	NotificationID uuid.UUID           `json:"notification_id"`
	ProjectID      uuid.UUID           `json:"project_id"`
	Kind           string              `json:"kind"`
	EventSequence  int64               `json:"event_sequence"`
	ActorHumanID   uuid.UUID           `json:"actor_human_id"`
	Subject        NotificationSubject `json:"subject"`
	ThreadID       *uuid.UUID          `json:"thread_id,omitempty"`
	CommentID      *uuid.UUID          `json:"comment_id,omitempty"`
	ReadAt         *Timestamp          `json:"read_at,omitempty"`
	CreatedAt      Timestamp           `json:"created_at"`
}

// MaxNotificationPage bounds one notification list.
const MaxNotificationPage = 200

// NotificationList is the signed-in Human's notifications, newest first.
type NotificationList struct {
	Notifications []Notification `json:"notifications"`
	UnreadCount   int            `json:"unread_count"`
}

func (NotificationList) SchemaID() string { return NotificationListSchema }

// NotificationReadInput marks notifications read or unread.
type NotificationReadInput struct {
	Read            bool        `json:"read"`
	ProjectID       *uuid.UUID  `json:"project_id,omitempty"`
	NotificationIDs []uuid.UUID `json:"notification_ids,omitempty"`
	All             bool        `json:"all,omitempty"`
}

func (NotificationReadInput) SchemaID() string { return NotificationReadInputSchema }

// NotificationPreferences are one Human's kinds and mutes in one Project.
type NotificationPreferences struct {
	ProjectID      uuid.UUID   `json:"project_id"`
	Kinds          []string    `json:"kinds"`
	MutedThreadIDs []uuid.UUID `json:"muted_thread_ids"`
}

func (NotificationPreferences) SchemaID() string { return NotificationPreferencesSchema }

// Bridge kinds and the event kinds a bridge may post.
const (
	BridgeSlack   = "slack"
	BridgeDiscord = "discord"

	BridgeCollisionOpened    = "collision_opened"
	BridgeCollisionDecided   = "collision_decided"
	BridgeCombinationFailing = "combination_failing"
	BridgeIntentAlive        = "intent_alive"
	BridgeObjectiveRevision  = "objective_revision"
	BridgeCharterDecided     = "charter_decided"

	BridgeActive = "active"
	BridgePaused = "paused"

	PausedByOwner    = "owner"
	PausedByFailures = "failures"
)

// BridgeEventKinds lists every bridgeable event kind in display order.
var BridgeEventKinds = []string{
	BridgeCollisionOpened, BridgeCollisionDecided, BridgeCombinationFailing,
	BridgeIntentAlive, BridgeObjectiveRevision, BridgeCharterDecided,
}

// BridgeAttempt is one delivery attempt without the URL.
type BridgeAttempt struct {
	AttemptedAt Timestamp `json:"attempted_at"`
	Outcome     string    `json:"outcome"`
	HTTPStatus  int       `json:"http_status,omitempty"`
	ErrorClass  string    `json:"error_class,omitempty"`
}

// Bridge is an outbound bridge as Project owners see it. It never carries
// the webhook URL.
type Bridge struct {
	BridgeID            uuid.UUID       `json:"bridge_id"`
	ProjectID           uuid.UUID       `json:"project_id"`
	Kind                string          `json:"kind"`
	URLHint             string          `json:"url_hint"`
	EventKinds          []string        `json:"event_kinds"`
	State               string          `json:"state"`
	PausedReason        string          `json:"paused_reason,omitempty"`
	ConsecutiveFailures int             `json:"consecutive_failures"`
	CreatedByHumanID    uuid.UUID       `json:"created_by_human_id"`
	CreatedAt           Timestamp       `json:"created_at"`
	UpdatedAt           Timestamp       `json:"updated_at"`
	RecentAttempts      []BridgeAttempt `json:"recent_attempts"`
}

func (Bridge) SchemaID() string { return BridgeSchema }

// BridgeList is the Project's bridges.
type BridgeList struct {
	ProjectID         uuid.UUID `json:"project_id"`
	Available         bool      `json:"available"`
	UnavailableReason string    `json:"unavailable_reason,omitempty"`
	Bridges           []Bridge  `json:"bridges"`
}

func (BridgeList) SchemaID() string { return BridgeListSchema }

// BridgeInput is a new bridge. URL is a secret and is never echoed.
type BridgeInput struct {
	URL        string   `json:"url"`
	EventKinds []string `json:"event_kinds"`
}

func (BridgeInput) SchemaID() string { return BridgeInputSchema }

// BridgeUpdateInput changes a bridge.
type BridgeUpdateInput struct {
	State      string   `json:"state,omitempty"`
	URL        string   `json:"url,omitempty"`
	EventKinds []string `json:"event_kinds,omitempty"`
}

func (BridgeUpdateInput) SchemaID() string { return BridgeUpdateInputSchema }

// BridgeTestResult is the outcome of one test message.
type BridgeTestResult struct {
	Delivered  bool   `json:"delivered"`
	HTTPStatus int    `json:"http_status,omitempty"`
	ErrorClass string `json:"error_class,omitempty"`
}

func (BridgeTestResult) SchemaID() string { return BridgeTestResultSchema }

// ExportedComment is one of the Human's own comments with every version.
type ExportedComment struct {
	ProjectID       uuid.UUID        `json:"project_id"`
	ThreadID        uuid.UUID        `json:"thread_id"`
	Anchor          ThreadAnchor     `json:"anchor"`
	CommentID       uuid.UUID        `json:"comment_id"`
	ParentCommentID *uuid.UUID       `json:"parent_comment_id,omitempty"`
	State           string           `json:"state"`
	CreatedAt       Timestamp        `json:"created_at"`
	Versions        []CommentVersion `json:"versions"`
}

// CommentExport is every comment one Human wrote.
type CommentExport struct {
	HumanID    uuid.UUID         `json:"human_id"`
	ExportedAt Timestamp         `json:"exported_at"`
	Comments   []ExportedComment `json:"comments"`
}

func (CommentExport) SchemaID() string { return CommentExportSchema }

// WorkContextDiscussion counts new comments on the focused Intent and its
// collisions since the reader's cursor. It never carries bodies.
type WorkContextDiscussion struct {
	NewComments int                     `json:"new_comments"`
	Threads     []WorkContextThreadName `json:"threads"`
}

// WorkContextThreadName names one thread with new comments.
type WorkContextThreadName struct {
	Anchor      ThreadAnchor `json:"anchor"`
	Name        string       `json:"name"`
	NewComments int          `json:"new_comments"`
}
