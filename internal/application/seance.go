package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/Juanqu261/conn/internal/protocol"
)

// The Séance: one discussion thread per Objective, Intent, collision, and
// Blueprint revision (decision 0014). Nothing here has authority: no comment
// changes a collision, a Charter, an Objective, or a Blueprint.

// SeanceTx is the persistence of threads and comments inside one Store
// transaction.
type SeanceTx interface {
	// AnchorExists reports whether the record a thread would attach to is
	// in the Project.
	AnchorExists(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor) (bool, error)
	ThreadByAnchor(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor) (StoredThread, error)
	// InsertThread reports false, changing nothing, when the anchor already
	// has a thread.
	InsertThread(ctx context.Context, thread StoredThread) (bool, error)
	// InsertComment stores a comment and its first version.
	InsertComment(ctx context.Context, comment StoredComment) error
	// Comment returns a comment with its current version; LockComment also
	// locks it until the transaction ends.
	Comment(ctx context.Context, projectID, commentID uuid.UUID) (StoredComment, error)
	LockComment(ctx context.Context, projectID, commentID uuid.UUID) (StoredComment, error)
	// InsertCommentVersion appends a version and makes it current.
	InsertCommentVersion(ctx context.Context, comment StoredComment) error
	// SetCommentState records a delete, hide, or unhide.
	SetCommentState(ctx context.Context, comment StoredComment) error
	SetCommentPostedSequence(ctx context.Context, commentID uuid.UUID, sequence int64) error
	// CommentVersionMentions returns the Humans one version mentions.
	CommentVersionMentions(ctx context.Context, commentID uuid.UUID, version int) ([]uuid.UUID, error)
	CommentVersions(ctx context.Context, commentID uuid.UUID) ([]protocol.CommentVersion, error)
	// ThreadComments returns at most limit comments posted before the
	// sequence (0 for none), newest first.
	ThreadComments(ctx context.Context, threadID uuid.UUID, before int64, limit int) ([]StoredComment, error)
	CommentCount(ctx context.Context, threadID uuid.UUID) (int, error)
	// AnchorEvents returns at most limit of the record's events before the
	// sequence (0 for none), newest first, without comment and bridge
	// events. For an Intent they include its evidence and collisions.
	AnchorEvents(ctx context.Context, projectID uuid.UUID, anchor protocol.ThreadAnchor, before int64, limit int) ([]protocol.EventEnvelope, error)
	// ProposalByID returns a proposal in Project scope.
	ProposalByID(ctx context.Context, projectID, proposalID uuid.UUID) (protocol.ResolutionProposal, error)
	// ReferencingThreads lists threads, other than the target's own, whose
	// visible comments reference the target.
	ReferencingThreads(ctx context.Context, projectID uuid.UUID, target protocol.RecordReference) ([]protocol.ReferencingThread, error)
	// CommentsByAuthor returns every comment one Human wrote with every version.
	CommentsByAuthor(ctx context.Context, humanID uuid.UUID) ([]protocol.ExportedComment, error)
	// NewCommentCounts counts comments posted after the sequence in the
	// threads of the given anchors, keyed by anchor.
	NewCommentCounts(ctx context.Context, projectID uuid.UUID, anchors []protocol.ThreadAnchor, after int64) (map[protocol.ThreadAnchor]int, error)
}

// StoredThread is one thread row.
type StoredThread struct {
	ThreadID  uuid.UUID
	ProjectID uuid.UUID
	Anchor    protocol.ThreadAnchor
	CreatedAt time.Time
}

// StoredComment is a comment with its current version, whatever its state.
// The API decides what a reader may see.
type StoredComment struct {
	protocol.Comment
	ProjectID           uuid.UUID
	AuthorParticipantID uuid.UUID
	Anchor              protocol.ThreadAnchor
	PostedSequence      int64
	HiddenAt            *time.Time
}

// CredentialWarningError means the text looks like it contains a credential
// and the author has not confirmed posting it. Nothing was written.
type CredentialWarningError struct {
	// What names the kind of credential, never the matched text.
	What string
}

func (e *CredentialWarningError) Error() string {
	return "This text looks like it contains " + e.What + ". Remove it, or confirm that you want to post it."
}

// credentialPatterns mirror the Lab's composer warning (decision 0014).
var credentialPatterns = []struct {
	what    string
	pattern *regexp.Regexp
}{
	{"a Conn CI credential", regexp.MustCompile(`conn_ci_[A-Za-z0-9_-]{16,}`)},
	{"a Conn session token", regexp.MustCompile(`conn_(sess|web)_[A-Za-z0-9_-]{16,}`)},
	{"a GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`)},
	{"a private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{"a Slack or Discord webhook URL", regexp.MustCompile(`hooks\.slack\.com/services/\S+|discord(app)?\.com/api/webhooks/\S+`)},
	{"a Slack token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`)},
	{"an AWS access key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
}

// LooksLikeCredential names the first credential pattern text matches.
func LooksLikeCredential(text string) (string, bool) {
	for _, item := range credentialPatterns {
		if item.pattern.MatchString(text) {
			return item.what, true
		}
	}
	return "", false
}

var (
	mentionToken   = regexp.MustCompile(`<@human:([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})>`)
	referenceToken = regexp.MustCompile(`<#(intent|collision|objective):([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})>`)
)

const maxCommentTokens = 50

// ParseTokens returns the Humans and records a body names through
// autocomplete tokens, each once, in order of first appearance.
func ParseTokens(body string) ([]uuid.UUID, []protocol.RecordReference) {
	mentions := []uuid.UUID{}
	for _, match := range mentionToken.FindAllStringSubmatch(body, -1) {
		if id, err := uuid.Parse(match[1]); err == nil && !slices.Contains(mentions, id) {
			mentions = append(mentions, id)
		}
	}
	references := []protocol.RecordReference{}
	for _, match := range referenceToken.FindAllStringSubmatch(body, -1) {
		id, err := uuid.Parse(match[2])
		ref := protocol.RecordReference{Kind: match[1], ID: id}
		if err == nil && !slices.Contains(references, ref) {
			references = append(references, ref)
		}
	}
	return mentions, references
}

// validateBody checks length, credential confirmation, and that every
// token names a member or a record of this Project.
func validateBody(ctx context.Context, tx Tx, projectID uuid.UUID, body string, confirmed bool) ([]uuid.UUID, []protocol.RecordReference, error) {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > protocol.MaxCommentRunes {
		return nil, nil, &InvalidError{Pointer: "/body_markdown", Message: fmt.Sprintf("A comment is 1 to %d characters.", protocol.MaxCommentRunes)}
	}
	if what, found := LooksLikeCredential(body); found && !confirmed {
		return nil, nil, &CredentialWarningError{What: what}
	}
	mentions, references := ParseTokens(body)
	if len(mentions) > maxCommentTokens || len(references) > maxCommentTokens {
		return nil, nil, &InvalidError{Pointer: "/body_markdown", Message: fmt.Sprintf("A comment may mention at most %d people and reference at most %d records.", maxCommentTokens, maxCommentTokens)}
	}
	for _, human := range mentions {
		if _, err := tx.Role(ctx, projectID, human); errors.Is(err, ErrNotFound) {
			return nil, nil, &InvalidError{Pointer: "/body_markdown", Message: "A mention names someone who is not a member of this Project. Choose people from the @ suggestions."}
		} else if err != nil {
			return nil, nil, err
		}
	}
	for _, ref := range references {
		exists, err := tx.AnchorExists(ctx, projectID, protocol.ThreadAnchor{Kind: ref.Kind, ID: ref.ID})
		if err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, &InvalidError{Pointer: "/body_markdown", Message: "A reference names a record that is not in this Project. Choose records from the # suggestions."}
		}
	}
	return mentions, references, nil
}

func validAnchor(anchor protocol.ThreadAnchor) error {
	switch anchor.Kind {
	case protocol.AnchorObjective, protocol.AnchorIntent, protocol.AnchorCollision:
		if anchor.Revision != nil {
			return &InvalidError{Pointer: "/anchor/revision", Message: "Only a Blueprint revision thread names a revision."}
		}
	case protocol.AnchorBlueprintRevision:
		if anchor.Revision == nil || *anchor.Revision < 1 {
			return &InvalidError{Pointer: "/anchor/revision", Message: "A Blueprint revision thread names its revision."}
		}
	default:
		return &InvalidError{Pointer: "/anchor/kind", Message: "A thread attaches to an Objective, an Intent, a collision, or a Blueprint revision."}
	}
	return nil
}

// browserParticipant returns the actor's browser participant in the
// Project, creating it on first use. It attributes comments to the browser
// surface and grants nothing.
func browserParticipant(ctx context.Context, tx Tx, projectID, actor uuid.UUID, now time.Time) (protocol.Participant, error) {
	existing, err := tx.Participant(ctx, projectID, actor, "browser", "")
	if err == nil || !errors.Is(err, ErrNotFound) {
		return existing, err
	}
	participant := protocol.Participant{ParticipantID: uuid.NewV7(), ProjectID: projectID, HumanID: actor, AdapterKind: "browser", CreatedAt: protocol.NewTimestamp(now)}
	inserted, err := tx.InsertParticipant(ctx, participant)
	if err != nil {
		return protocol.Participant{}, err
	}
	if !inserted {
		return tx.Participant(ctx, projectID, actor, "browser", "")
	}
	return participant, nil
}

func commentRef(comment StoredComment) protocol.CommentRef {
	return protocol.CommentRef{
		ThreadID: comment.ThreadID, AnchorKind: comment.Anchor.Kind, AnchorID: comment.Anchor.ID,
		AnchorRevision: comment.Anchor.Revision, ParentCommentID: comment.ParentCommentID,
	}
}

// PostComment adds a comment, or a one-level reply, to the thread of one
// record, creating the thread on its first comment. It is attributed to the
// Human and their browser participant and appends comment.posted.
func (p *Projects) PostComment(ctx context.Context, actor, projectID uuid.UUID, input protocol.CommentInput) (Result[protocol.Comment], error) {
	if err := validAnchor(input.Anchor); err != nil {
		return Result[protocol.Comment]{}, err
	}
	now := p.now()
	var result Result[protocol.Comment]
	err := p.write(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		exists, err := tx.AnchorExists(ctx, projectID, input.Anchor)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		mentions, references, err := validateBody(ctx, tx, projectID, input.BodyMarkdown, input.ConfirmSensitive)
		if err != nil {
			return err
		}
		thread, err := tx.ThreadByAnchor(ctx, projectID, input.Anchor)
		if errors.Is(err, ErrNotFound) {
			thread = StoredThread{ThreadID: uuid.NewV7(), ProjectID: projectID, Anchor: input.Anchor, CreatedAt: now}
			inserted, err := tx.InsertThread(ctx, thread)
			if err != nil {
				return err
			}
			if !inserted {
				if thread, err = tx.ThreadByAnchor(ctx, projectID, input.Anchor); err != nil {
					return err
				}
			}
		} else if err != nil {
			return err
		}
		if input.ParentCommentID != nil {
			parent, err := tx.Comment(ctx, projectID, *input.ParentCommentID)
			if errors.Is(err, ErrNotFound) || (err == nil && parent.ThreadID != thread.ThreadID) {
				return &InvalidError{Pointer: "/parent_comment_id", Message: "The parent comment is not in this thread."}
			}
			if err != nil {
				return err
			}
			if parent.ParentCommentID != nil {
				return &InvalidError{Pointer: "/parent_comment_id", Message: "Replies are one level deep. Reply to the top-level comment instead."}
			}
		}
		participant, err := browserParticipant(ctx, tx, projectID, actor, now)
		if err != nil {
			return err
		}
		comment := StoredComment{
			Comment: protocol.Comment{
				CommentID: uuid.NewV7(), ThreadID: thread.ThreadID, ParentCommentID: input.ParentCommentID,
				AuthorHumanID: actor, State: protocol.CommentStateVisible, Version: 1,
				BodyMarkdown: input.BodyMarkdown, Mentions: mentions, References: references,
				CreatedAt: protocol.NewTimestamp(now), UpdatedAt: protocol.NewTimestamp(now),
			},
			ProjectID: projectID, AuthorParticipantID: participant.ParticipantID, Anchor: thread.Anchor,
		}
		if err := tx.InsertComment(ctx, comment); err != nil {
			return err
		}
		ref := commentRef(comment)
		ref.Version, ref.Length = 1, utf8.RuneCountInString(input.BodyMarkdown)
		sequence, err := tx.AppendEvent(ctx, newEvent(projectID, comment.CommentID, actor, now, protocol.CommentPosted{CommentRef: ref}))
		if err != nil {
			return err
		}
		if err := tx.SetCommentPostedSequence(ctx, comment.CommentID, sequence); err != nil {
			return err
		}
		result.Data, result.AsOfEvent = comment.Comment, sequence
		return nil
	})
	return result, err
}

// EditComment appends a new version of the author's own visible comment.
// Every earlier version is kept and shown to any member.
func (p *Projects) EditComment(ctx context.Context, actor, projectID, commentID uuid.UUID, input protocol.CommentEditInput) (Result[protocol.Comment], error) {
	now := p.now()
	var result Result[protocol.Comment]
	err := p.write(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		comment, err := tx.LockComment(ctx, projectID, commentID)
		if err != nil {
			return err
		}
		if comment.AuthorHumanID != actor {
			return ErrForbidden
		}
		if comment.State != protocol.CommentStateVisible {
			return &InvalidError{Message: "Only a visible comment can be edited."}
		}
		if comment.Version != input.ExpectedVersion {
			return ErrStaleRevision
		}
		mentions, references, err := validateBody(ctx, tx, projectID, input.BodyMarkdown, input.ConfirmSensitive)
		if err != nil {
			return err
		}
		comment.Version++
		comment.Edited = true
		comment.BodyMarkdown, comment.Mentions, comment.References = input.BodyMarkdown, mentions, references
		comment.UpdatedAt = protocol.NewTimestamp(now)
		if err := tx.InsertCommentVersion(ctx, comment); err != nil {
			return err
		}
		ref := commentRef(comment)
		ref.Version, ref.Length = comment.Version, utf8.RuneCountInString(input.BodyMarkdown)
		result.Data = comment.Comment
		result.AsOfEvent, err = tx.AppendEvent(ctx, newEvent(projectID, commentID, actor, now, protocol.CommentEdited{CommentRef: ref}))
		return err
	})
	return result, err
}

// DeleteComment replaces the author's comment with a tombstone that keeps
// the author and time. Versions stay stored and replies stay visible.
func (p *Projects) DeleteComment(ctx context.Context, actor, projectID, commentID uuid.UUID) (Result[protocol.Comment], error) {
	return p.changeCommentState(ctx, actor, projectID, commentID, func(tx Tx, role protocol.Role, comment *StoredComment, now time.Time) (protocol.EventPayload, error) {
		if comment.AuthorHumanID != actor {
			return nil, ErrForbidden
		}
		if comment.State == protocol.CommentStateDeleted {
			return nil, nil
		}
		comment.State = protocol.CommentStateDeleted
		return protocol.CommentDeleted{CommentRef: commentRef(*comment)}, nil
	})
}

// HideComment lets a Project owner replace a comment for everyone with
// "Hidden by a Project owner", recording who hid it and why.
func (p *Projects) HideComment(ctx context.Context, actor, projectID, commentID uuid.UUID, reason string) (Result[protocol.Comment], error) {
	return p.changeCommentState(ctx, actor, projectID, commentID, func(tx Tx, role protocol.Role, comment *StoredComment, now time.Time) (protocol.EventPayload, error) {
		if role != protocol.RoleOwner {
			return nil, ErrForbidden
		}
		if comment.State != protocol.CommentStateVisible {
			return nil, &InvalidError{Message: "Only a visible comment can be hidden."}
		}
		at := now
		comment.State, comment.HiddenByHumanID, comment.HiddenReason, comment.HiddenAt = protocol.CommentStateHidden, &actor, reason, &at
		return protocol.CommentHidden{CommentRef: commentRef(*comment)}, nil
	})
}

// UnhideComment lets any Project owner make a hidden comment visible again.
func (p *Projects) UnhideComment(ctx context.Context, actor, projectID, commentID uuid.UUID) (Result[protocol.Comment], error) {
	return p.changeCommentState(ctx, actor, projectID, commentID, func(tx Tx, role protocol.Role, comment *StoredComment, now time.Time) (protocol.EventPayload, error) {
		if role != protocol.RoleOwner {
			return nil, ErrForbidden
		}
		if comment.State != protocol.CommentStateHidden {
			return nil, &InvalidError{Message: "Only a hidden comment can be unhidden."}
		}
		comment.State, comment.HiddenByHumanID, comment.HiddenReason, comment.HiddenAt = protocol.CommentStateVisible, nil, "", nil
		return protocol.CommentUnhidden{CommentRef: commentRef(*comment)}, nil
	})
}

func (p *Projects) changeCommentState(ctx context.Context, actor, projectID, commentID uuid.UUID, change func(Tx, protocol.Role, *StoredComment, time.Time) (protocol.EventPayload, error)) (Result[protocol.Comment], error) {
	now := p.now()
	var result Result[protocol.Comment]
	err := p.write(ctx, func(tx Tx) error {
		role, err := tx.Role(ctx, projectID, actor)
		if err != nil {
			return err
		}
		comment, err := tx.LockComment(ctx, projectID, commentID)
		if err != nil {
			return err
		}
		payload, err := change(tx, role, &comment, now)
		if err != nil {
			return err
		}
		result.Data = commentForReader(comment, role)
		if payload == nil {
			result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
			return err
		}
		comment.UpdatedAt = protocol.NewTimestamp(now)
		if err := tx.SetCommentState(ctx, comment); err != nil {
			return err
		}
		result.Data = commentForReader(comment, role)
		result.AsOfEvent, err = tx.AppendEvent(ctx, newEvent(projectID, commentID, actor, now, payload))
		return err
	})
	return result, err
}

// commentForReader withholds what a reader may not see: the body of a
// deleted or hidden comment, and who hid it and why from non-owners.
func commentForReader(comment StoredComment, role protocol.Role) protocol.Comment {
	view := comment.Comment
	if view.Mentions == nil {
		view.Mentions = []uuid.UUID{}
	}
	if view.References == nil {
		view.References = []protocol.RecordReference{}
	}
	if view.State != protocol.CommentStateVisible {
		view.BodyMarkdown, view.Mentions, view.References = "", []uuid.UUID{}, []protocol.RecordReference{}
	}
	if view.State != protocol.CommentStateHidden || role != protocol.RoleOwner {
		view.HiddenByHumanID, view.HiddenReason = nil, ""
	}
	return view
}

// CommentVersions returns a comment's history to a member: none for a
// deleted comment, and a hidden comment's only to Project owners.
func (p *Projects) CommentVersions(ctx context.Context, actor, projectID, commentID uuid.UUID) (Result[protocol.CommentVersionList], error) {
	var result Result[protocol.CommentVersionList]
	err := p.Store.Read(ctx, func(tx Tx) error {
		role, err := tx.Role(ctx, projectID, actor)
		if err != nil {
			return err
		}
		comment, err := tx.Comment(ctx, projectID, commentID)
		if err != nil {
			return err
		}
		list := protocol.CommentVersionList{CommentID: commentID, State: comment.State, Versions: []protocol.CommentVersion{}}
		if comment.State == protocol.CommentStateVisible || (comment.State == protocol.CommentStateHidden && role == protocol.RoleOwner) {
			if list.Versions, err = tx.CommentVersions(ctx, commentID); err != nil {
				return err
			}
		}
		result.Data = list
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

// Thread returns one page of a record's timeline to a member: comments
// interleaved with the record's events in cursor order. before is 0 for the
// newest page.
func (p *Projects) Thread(ctx context.Context, actor, projectID uuid.UUID, anchor protocol.ThreadAnchor, before int64, limit int) (Result[protocol.ThreadView], error) {
	if err := validAnchor(anchor); err != nil {
		return Result[protocol.ThreadView]{}, err
	}
	if limit < 1 || limit > protocol.MaxThreadPage {
		return Result[protocol.ThreadView]{}, &InvalidError{Message: fmt.Sprintf("The thread limit must be between 1 and %d.", protocol.MaxThreadPage)}
	}
	var result Result[protocol.ThreadView]
	err := p.Store.Read(ctx, func(tx Tx) error {
		role, err := tx.Role(ctx, projectID, actor)
		if err != nil {
			return err
		}
		exists, err := tx.AnchorExists(ctx, projectID, anchor)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		view := protocol.ThreadView{ProjectID: projectID, Anchor: anchor, Entries: []protocol.ThreadEntry{}, Viewer: protocol.ThreadViewer{Role: role}}
		var comments []StoredComment
		thread, err := tx.ThreadByAnchor(ctx, projectID, anchor)
		switch {
		case err == nil:
			id := thread.ThreadID
			view.ThreadID = &id
			if comments, err = tx.ThreadComments(ctx, id, before, limit+1); err != nil {
				return err
			}
			if view.CommentCount, err = tx.CommentCount(ctx, id); err != nil {
				return err
			}
			prefs, _, err := tx.NotificationPreferences(ctx, actor, projectID)
			if err != nil {
				return err
			}
			view.Viewer.Muted = slices.Contains(prefs.MutedThreadIDs, id)
		case !errors.Is(err, ErrNotFound):
			return err
		}
		events, err := tx.AnchorEvents(ctx, projectID, anchor, before, limit+1)
		if err != nil {
			return err
		}
		entries, more, err := timeline(ctx, tx, projectID, role, comments, events, limit)
		if err != nil {
			return err
		}
		view.Entries = entries
		if more && len(entries) > 0 {
			oldest := entries[0].EventSequence
			view.OlderBefore = &oldest
		}
		result.Data = view
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

// timeline merges newest-first comments and events into at most limit
// entries, oldest first, and reports whether older entries remain.
func timeline(ctx context.Context, tx Tx, projectID uuid.UUID, role protocol.Role, comments []StoredComment, events []protocol.EventEnvelope, limit int) ([]protocol.ThreadEntry, bool, error) {
	var newestFirst []protocol.ThreadEntry
	i, j := 0, 0
	for len(newestFirst) < limit && (i < len(comments) || j < len(events)) {
		if j >= len(events) || (i < len(comments) && comments[i].PostedSequence > events[j].EventSequence) {
			comment := commentForReader(comments[i], role)
			newestFirst = append(newestFirst, protocol.ThreadEntry{Kind: protocol.EntryComment, EventSequence: comments[i].PostedSequence, Comment: &comment})
			i++
			continue
		}
		entry, err := eventEntry(ctx, tx, projectID, events[j])
		if err != nil {
			return nil, false, err
		}
		newestFirst = append(newestFirst, entry)
		j++
	}
	more := i < len(comments) || j < len(events)
	slices.Reverse(newestFirst)
	return newestFirst, more, nil
}

// eventEntry carries the full proposal or decision an event names, so a
// proposal is read in full and a decision states the state it set.
func eventEntry(ctx context.Context, tx Tx, projectID uuid.UUID, event protocol.EventEnvelope) (protocol.ThreadEntry, error) {
	entry := protocol.ThreadEntry{Kind: protocol.EntryEvent, EventSequence: event.EventSequence, Event: &event}
	switch event.Payload.(type) {
	case protocol.ResolutionProposed:
		proposal, err := tx.ProposalByID(ctx, projectID, event.EntityID)
		if errors.Is(err, ErrNotFound) {
			return entry, nil
		}
		if err != nil {
			return entry, err
		}
		entry.Proposal = &proposal
		if proposal.ProposedByParticipantID != nil {
			if participant, err := tx.ParticipantByID(ctx, projectID, *proposal.ProposedByParticipantID); err == nil {
				entry.ProposalAuthorAdapter = participant.AdapterKind
			} else if !errors.Is(err, ErrNotFound) {
				return entry, err
			}
		}
	case protocol.ResolutionDecided:
		decision, err := tx.ResolutionDecision(ctx, projectID, event.EntityID)
		if errors.Is(err, ErrNotFound) {
			return entry, nil
		}
		if err != nil {
			return entry, err
		}
		entry.Decision, entry.DecisionState = &decision, decisionState(decision.Kind)
	}
	return entry, nil
}

// MentionedIn lists the threads elsewhere that reference one record.
func (p *Projects) MentionedIn(ctx context.Context, actor, projectID uuid.UUID, target protocol.RecordReference) (Result[protocol.ReferenceList], error) {
	var result Result[protocol.ReferenceList]
	err := p.Store.Read(ctx, func(tx Tx) error {
		if _, err := tx.Role(ctx, projectID, actor); err != nil {
			return err
		}
		exists, err := tx.AnchorExists(ctx, projectID, protocol.ThreadAnchor{Kind: target.Kind, ID: target.ID})
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		threads, err := tx.ReferencingThreads(ctx, projectID, target)
		if err != nil {
			return err
		}
		result.Data = protocol.ReferenceList{ProjectID: projectID, Target: target, Threads: threads}
		result.AsOfEvent, err = tx.LastEvent(ctx, projectID)
		return err
	})
	return result, err
}

// ExportComments returns every comment the Human wrote, with every version,
// including deleted and hidden ones: they are the author's own words.
func (p *Projects) ExportComments(ctx context.Context, human uuid.UUID) (protocol.CommentExport, error) {
	export := protocol.CommentExport{HumanID: human, ExportedAt: protocol.NewTimestamp(p.now())}
	err := p.Store.Read(ctx, func(tx Tx) error {
		var err error
		export.Comments, err = tx.CommentsByAuthor(ctx, human)
		return err
	})
	return export, err
}
