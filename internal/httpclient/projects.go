package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"uuid"

	"github.com/Juanqu261/conn/internal/protocol"
)

// Result is a project-scoped response: the data and the project event
// cursor it reflects.
type Result[T any] struct {
	Data      T
	AsOfEvent int64
}

// Projects lists the projects visible to the authenticated human.
func (c *Client) Projects(ctx context.Context) (protocol.ProjectList, error) {
	return get[protocol.ProjectList](ctx, c, "/v1/projects")
}

// ProjectMembers lists every member of a Project visible to the caller.
func (c *Client) ProjectMembers(ctx context.Context, projectID uuid.UUID) (Result[protocol.ProjectMemberList], error) {
	return read[protocol.ProjectMemberList](ctx, c, projectPath(projectID)+"/members")
}

// CreateProject creates a Project owned by the session's human.
func (c *Client) CreateProject(ctx context.Context, input protocol.ProjectCreate) (Result[protocol.Project], error) {
	return post[protocol.Project](ctx, c, "/v1/projects", input)
}

// Project reads a Project the session's human belongs to.
func (c *Client) Project(ctx context.Context, projectID uuid.UUID) (Result[protocol.Project], error) {
	return read[protocol.Project](ctx, c, projectPath(projectID))
}

// AddMember adds an authenticated human to a Project as a member.
func (c *Client) AddMember(ctx context.Context, projectID, humanID uuid.UUID) (Result[protocol.ProjectMembership], error) {
	return post[protocol.ProjectMembership](ctx, c, projectPath(projectID)+"/members", protocol.ProjectMemberAdd{HumanID: humanID})
}

// Radar reads the complete member-authorized semantic coordination snapshot at one cursor.
func (c *Client) Radar(ctx context.Context, projectID uuid.UUID) (Result[protocol.RadarView], error) {
	return read[protocol.RadarView](ctx, c, projectPath(projectID)+"/radar")
}

// ConceptQuery selects one bounded page of the Project concept catalog.
type ConceptQuery struct {
	Kind        string
	Query       string
	ObjectiveID uuid.UUID
	Limit       int
	After       string
}

// Concepts reads one page of the Project concept catalog: Objective-derived
// subjects and the normalized subjects of active claims.
func (c *Client) Concepts(ctx context.Context, projectID uuid.UUID, query ConceptQuery) (Result[protocol.ConceptList], error) {
	values := url.Values{}
	if query.Kind != "" {
		values.Set("kind", query.Kind)
	}
	if query.Query != "" {
		values.Set("q", query.Query)
	}
	if query.ObjectiveID != (uuid.UUID{}) {
		values.Set("objective_id", query.ObjectiveID.String())
	}
	if query.Limit > 0 {
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.After != "" {
		values.Set("after", query.After)
	}
	path := projectPath(projectID) + "/concepts"
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return read[protocol.ConceptList](ctx, c, path)
}

// WorkContext reads one exact participant-focused coordination snapshot.
func (c *Client) WorkContext(ctx context.Context, projectID, objectiveID, intentID uuid.UUID, after *int64, limit int) (Result[protocol.WorkContext], error) {
	query := url.Values{}
	if objectiveID != (uuid.UUID{}) {
		query.Set("objective_id", objectiveID.String())
	}
	if intentID != (uuid.UUID{}) {
		query.Set("intent_id", intentID.String())
	}
	if after != nil {
		query.Set("after", strconv.FormatInt(*after, 10))
	}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	path := projectPath(projectID) + "/work-context"
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	result, err := read[protocol.WorkContext](ctx, c, path)
	if err != nil {
		return Result[protocol.WorkContext]{}, err
	}
	if result.Data.AsOfEvent != result.AsOfEvent {
		return Result[protocol.WorkContext]{}, errors.New("the Conn server returned inconsistent work-context event cursors")
	}
	return result, nil
}

// ConflictContext reads a portable, source-free context pack for one collision.
func (c *Client) ConflictContext(ctx context.Context, projectID, collisionID uuid.UUID) (Result[protocol.ConflictContextPack], error) {
	return read[protocol.ConflictContextPack](ctx, c, fmt.Sprintf("%s/collisions/%s/context", projectPath(projectID), collisionID))
}

// ResolutionProposals lists the most recent non-binding proposals for one collision.
func (c *Client) ResolutionProposals(ctx context.Context, projectID, collisionID uuid.UUID) (Result[protocol.ResolutionProposalList], error) {
	return read[protocol.ResolutionProposalList](ctx, c, fmt.Sprintf("%s/collisions/%s/proposals", projectPath(projectID), collisionID))
}

// ProposeResolution records the caller's non-binding participant proposal.
func (c *Client) ProposeResolution(ctx context.Context, projectID, collisionID uuid.UUID, input protocol.ResolutionProposalInput) (Result[protocol.ResolutionProposal], error) {
	return post[protocol.ResolutionProposal](ctx, c, fmt.Sprintf("%s/collisions/%s/proposals", projectPath(projectID), collisionID), input)
}

// DecideResolution records an immutable decision by the authenticated human.
func (c *Client) DecideResolution(ctx context.Context, projectID, collisionID uuid.UUID, input protocol.ResolutionDecisionInput) (Result[protocol.ResolutionDecision], error) {
	return post[protocol.ResolutionDecision](ctx, c, fmt.Sprintf("%s/collisions/%s/decisions", projectPath(projectID), collisionID), input)
}

// ConnectRepository connects an owner-authorized repository scope to a Project.
func (c *Client) ConnectRepository(ctx context.Context, projectID uuid.UUID, input protocol.RepositoryConnectInput) (Result[protocol.RepositoryConnection], error) {
	return post[protocol.RepositoryConnection](ctx, c, projectPath(projectID)+"/repositories", input)
}

// RepositoryConnections lists the repository scopes visible to the caller.
func (c *Client) RepositoryConnections(ctx context.Context, projectID uuid.UUID) (Result[protocol.RepositoryConnectionList], error) {
	return read[protocol.RepositoryConnectionList](ctx, c, projectPath(projectID)+"/repositories")
}

// PublishIntent creates the caller's default CLI-bound participant Intent.
func (c *Client) PublishIntent(ctx context.Context, projectID uuid.UUID, input protocol.IntentInput) (Result[protocol.IntentView], error) {
	return post[protocol.IntentView](ctx, c, projectPath(projectID)+"/intents", input)
}

// ReviseIntent appends a revision after expectedRevision for the caller's participant.
func (c *Client) ReviseIntent(ctx context.Context, projectID, intentID uuid.UUID, expectedRevision int, input protocol.IntentInput) (Result[protocol.IntentView], error) {
	path := fmt.Sprintf("%s/intents/%s/revisions?expected_revision=%d", projectPath(projectID), intentID, expectedRevision)
	return post[protocol.IntentView](ctx, c, path, input)
}

// ReleaseIntent releases the caller's own active Intent.
func (c *Client) ReleaseIntent(ctx context.Context, projectID, intentID uuid.UUID) (Result[protocol.IntentView], error) {
	body, err := c.send(ctx, http.MethodPost, fmt.Sprintf("%s/intents/%s/release", projectPath(projectID), intentID), c.token, nil)
	if err != nil {
		return Result[protocol.IntentView]{}, err
	}
	return decodeResult[protocol.IntentView](body)
}

// AttachEvidence attaches a bounded, reference-only evidence item to an
// active Intent owned by any Participant of the session's Human.
func (c *Client) AttachEvidence(ctx context.Context, projectID, intentID uuid.UUID, input protocol.EvidenceAttachmentInput) (Result[protocol.EvidenceReference], error) {
	return post[protocol.EvidenceReference](ctx, c, fmt.Sprintf("%s/intents/%s/evidence", projectPath(projectID), intentID), input)
}

// IntentEvidence lists one Intent's most recent evidence references, newest first.
func (c *Client) IntentEvidence(ctx context.Context, projectID, intentID uuid.UUID) (Result[protocol.EvidenceReferenceList], error) {
	return read[protocol.EvidenceReferenceList](ctx, c, fmt.Sprintf("%s/intents/%s/evidence", projectPath(projectID), intentID))
}

// ResolutionDecision reads one immutable human decision.
func (c *Client) ResolutionDecision(ctx context.Context, projectID, decisionID uuid.UUID) (Result[protocol.ResolutionDecision], error) {
	return read[protocol.ResolutionDecision](ctx, c, fmt.Sprintf("%s/decisions/%s", projectPath(projectID), decisionID))
}

// AttachStaticAnalysis attaches a validated source-free local analyzer report
// to the caller's active Intent revision.
func (c *Client) AttachStaticAnalysis(ctx context.Context, projectID, intentID uuid.UUID, report protocol.LocalAnalyzerReport) (Result[protocol.IntentView], error) {
	return post[protocol.IntentView](ctx, c, fmt.Sprintf("%s/intents/%s/analysis", projectPath(projectID), intentID), report)
}

// AttachStaticAnalysisAtRevision attaches a validated source-free report only
// while expectedRevision remains the caller's current active Intent revision.
func (c *Client) AttachStaticAnalysisAtRevision(ctx context.Context, projectID, intentID uuid.UUID, expectedRevision int, report protocol.LocalAnalyzerReport) (Result[protocol.IntentView], error) {
	path := fmt.Sprintf("%s/intents/%s/analysis?expected_revision=%d", projectPath(projectID), intentID, expectedRevision)
	return post[protocol.IntentView](ctx, c, path, report)
}

// Intent reads one current Intent snapshot.
func (c *Client) Intent(ctx context.Context, projectID, intentID uuid.UUID) (Result[protocol.IntentView], error) {
	return read[protocol.IntentView](ctx, c, fmt.Sprintf("%s/intents/%s", projectPath(projectID), intentID))
}

// Intents lists current snapshots, including released Intents.
func (c *Client) Intents(ctx context.Context, projectID uuid.UUID) (Result[protocol.IntentList], error) {
	return read[protocol.IntentList](ctx, c, projectPath(projectID)+"/intents")
}

// CreateObjective creates revision 1 of an Objective.
func (c *Client) CreateObjective(ctx context.Context, projectID uuid.UUID, input protocol.ObjectiveRevisionInput) (Result[protocol.Objective], error) {
	return post[protocol.Objective](ctx, c, projectPath(projectID)+"/objectives", input)
}

// ImportKiroSpecObjective records a human-authorized snapshot from a local
// Kiro specification. The client provides only reviewed Objective content,
// a safe source reference, and a digest; it never uploads the source file.
func (c *Client) ImportKiroSpecObjective(ctx context.Context, projectID uuid.UUID, expectedRevision int, input protocol.ObjectiveImportInput) (Result[protocol.Objective], error) {
	path := fmt.Sprintf("%s/objective-imports/kiro-spec?expected_revision=%d", projectPath(projectID), expectedRevision)
	return post[protocol.Objective](ctx, c, path, input)
}

// ReviseObjective appends the revision after expectedRevision.
func (c *Client) ReviseObjective(ctx context.Context, projectID uuid.UUID, expectedRevision int, input protocol.ObjectiveRevisionInput) (Result[protocol.Objective], error) {
	path := fmt.Sprintf("%s/objectives/%s/revisions?expected_revision=%d", projectPath(projectID), input.ObjectiveID, expectedRevision)
	return post[protocol.Objective](ctx, c, path, input)
}

// ObjectiveRevision reads one immutable Objective revision.
func (c *Client) ObjectiveRevision(ctx context.Context, projectID, objectiveID uuid.UUID, revision int) (Result[protocol.Objective], error) {
	return read[protocol.Objective](ctx, c, fmt.Sprintf("%s/objectives/%s/revisions/%d", projectPath(projectID), objectiveID, revision))
}

// ProposeBlueprint proposes revision 1 of a Blueprint.
func (c *Client) ProposeBlueprint(ctx context.Context, projectID uuid.UUID, input protocol.BlueprintProposal) (Result[protocol.BlueprintRevisionView], error) {
	return post[protocol.BlueprintRevisionView](ctx, c, projectPath(projectID)+"/blueprints", input)
}

// ReviseBlueprint proposes the revision after expectedRevision.
func (c *Client) ReviseBlueprint(ctx context.Context, projectID uuid.UUID, expectedRevision int, input protocol.BlueprintProposal) (Result[protocol.BlueprintRevisionView], error) {
	path := fmt.Sprintf("%s/blueprints/%s/revisions?expected_revision=%d", projectPath(projectID), input.BlueprintID, expectedRevision)
	return post[protocol.BlueprintRevisionView](ctx, c, path, input)
}

// BlueprintRevision reads one BlueprintRevision and its status.
func (c *Client) BlueprintRevision(ctx context.Context, projectID, blueprintID uuid.UUID, revision int) (Result[protocol.BlueprintRevisionView], error) {
	return read[protocol.BlueprintRevisionView](ctx, c, revisionPath(projectID, blueprintID, revision))
}

// AcceptCharter accepts the session human's own charter.
func (c *Client) AcceptCharter(ctx context.Context, projectID, blueprintID uuid.UUID, revision int, cellID uuid.UUID) (Result[protocol.CharterDecision], error) {
	path := fmt.Sprintf("%s/cells/%s/accept", revisionPath(projectID, blueprintID, revision), cellID)
	body, err := c.send(ctx, http.MethodPost, path, c.token, nil)
	if err != nil {
		return Result[protocol.CharterDecision]{}, err
	}
	return decodeResult[protocol.CharterDecision](body)
}

// RejectCharter rejects the session human's own charter with a rationale.
func (c *Client) RejectCharter(ctx context.Context, projectID, blueprintID uuid.UUID, revision int, cellID uuid.UUID, rationale string) (Result[protocol.CharterDecision], error) {
	path := fmt.Sprintf("%s/cells/%s/reject", revisionPath(projectID, blueprintID, revision), cellID)
	return post[protocol.CharterDecision](ctx, c, path, protocol.CharterRejection{Rationale: rationale})
}

// Status reads the Project's coordination state.
func (c *Client) Status(ctx context.Context, projectID uuid.UUID) (Result[protocol.ProjectStatus], error) {
	return read[protocol.ProjectStatus](ctx, c, projectPath(projectID)+"/status")
}

// Events reads at most limit committed events after the cursor.
func (c *Client) Events(ctx context.Context, projectID uuid.UUID, after int64, limit int) (Result[[]protocol.EventEnvelope], error) {
	query := url.Values{"after": {strconv.FormatInt(after, 10)}, "limit": {strconv.Itoa(limit)}}
	body, err := c.send(ctx, http.MethodGet, projectPath(projectID)+"/events?"+query.Encode(), c.token, nil)
	if err != nil {
		return Result[[]protocol.EventEnvelope]{}, err
	}
	var envelope struct {
		Data      []json.RawMessage `json:"data"`
		AsOfEvent *int64            `json:"as_of_event"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data == nil || envelope.AsOfEvent == nil {
		return Result[[]protocol.EventEnvelope]{}, errors.New("the Conn server returned an unreadable response")
	}
	result := Result[[]protocol.EventEnvelope]{Data: make([]protocol.EventEnvelope, 0, len(envelope.Data)), AsOfEvent: *envelope.AsOfEvent}
	for _, raw := range envelope.Data {
		event, err := protocol.Decode[protocol.EventEnvelope](raw)
		if err != nil {
			return Result[[]protocol.EventEnvelope]{}, fmt.Errorf("the Conn server returned an invalid event: %w", err)
		}
		result.Data = append(result.Data, event)
	}
	return result, nil
}

// post encodes input, which validates it against its schema before it
// leaves the process, and sends it.
func post[T protocol.Document](ctx context.Context, c *Client, path string, input protocol.Document) (Result[T], error) {
	data, err := protocol.Encode(input)
	if err != nil {
		return Result[T]{}, err
	}
	body, err := c.send(ctx, http.MethodPost, path, c.token, data)
	if err != nil {
		return Result[T]{}, err
	}
	return decodeResult[T](body)
}

func read[T protocol.Document](ctx context.Context, c *Client, path string) (Result[T], error) {
	body, err := c.send(ctx, http.MethodGet, path, c.token, nil)
	if err != nil {
		return Result[T]{}, err
	}
	return decodeResult[T](body)
}

func decodeResult[T protocol.Document](body []byte) (Result[T], error) {
	doc, err := decodeData[T](body)
	if err != nil {
		return Result[T]{}, err
	}
	var envelope struct {
		AsOfEvent *int64 `json:"as_of_event"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.AsOfEvent == nil {
		return Result[T]{}, errors.New("the Conn server response has no event cursor")
	}
	return Result[T]{Data: doc, AsOfEvent: *envelope.AsOfEvent}, nil
}

func projectPath(projectID uuid.UUID) string { return "/v1/projects/" + projectID.String() }

func revisionPath(projectID, blueprintID uuid.UUID, revision int) string {
	return fmt.Sprintf("%s/blueprints/%s/revisions/%d", projectPath(projectID), blueprintID, revision)
}

// Thread reads the most recent entries of one record's Séance thread. Agents
// read threads; they never write them (decision 0014).
func (c *Client) Thread(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor, limit int) (Result[protocol.ThreadView], error) {
	query := url.Values{}
	query.Set("anchor_kind", anchor.Kind)
	query.Set("anchor_id", anchor.ID.String())
	if anchor.Revision != nil {
		query.Set("anchor_revision", strconv.Itoa(*anchor.Revision))
	}
	query.Set("limit", strconv.Itoa(limit))
	return read[protocol.ThreadView](ctx, c, projectPath(projectID)+"/threads?"+query.Encode())
}
