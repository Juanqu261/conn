package postgres_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"uuid"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/protocol"
)

// TestSeanceHasNoAuthorityAndKeepsHistory protects decision 0014 on one
// collision thread: comments never change the collision, replies are one
// level deep, edits keep versions and refuse stale expectations, deletes and
// hides withhold the body, tokens name only members and records of the
// Project, mentions and replies notify everyone but the actor in the same
// transaction, and comment events carry no body.
func TestSeanceHasNoAuthorityAndKeepsHistory(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx, p := f.ctx, f.projects
	f.publish(t, f.owner, f.ownerParticipant, f.leftID, "invariant:checkout:one-charge")
	f.publish(t, f.member, f.memberParticipant, f.rightID, "invariant:checkout:one-charge")
	collision := f.only(t, 1)
	anchor := protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: collision.CollisionID}
	post := func(actor uuid.UUID, body string, parent *uuid.UUID) (protocol.Comment, error) {
		result, err := p.PostComment(ctx, actor, f.projectID, protocol.CommentInput{Anchor: anchor, ParentCommentID: parent, BodyMarkdown: body})
		return result.Data, err
	}

	const secretPhrase = "The refund flow only reads status"
	question, err := post(f.member, secretPhrase+"; <@human:"+f.owner.String()+"> can you keep it? Resolved, accepted, approved.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(question.Mentions) != 1 || question.Mentions[0] != f.owner {
		t.Fatalf("mentions = %v", question.Mentions)
	}
	if state := f.collision(t, collision.CollisionID).State; state != protocol.CollisionOpen {
		t.Fatalf("a comment changed the collision to %s", state)
	}
	if decisions, err := p.ResolutionProposals(ctx, f.owner, f.projectID, collision.CollisionID); err != nil || len(decisions.Data.Proposals) != 0 {
		t.Fatalf("a comment recorded a proposal: %+v, %v", decisions.Data, err)
	}

	answer, err := post(f.owner, "Yes, keeping `status`.", &question.CommentID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := post(f.member, "A reply to a reply", &answer.CommentID); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("second-level reply = %v, want invalid", err)
	}

	// Notifications: the mentioned owner and the replied-to member, never
	// the author.
	expectNotification := func(human uuid.UUID, kind string, want bool) {
		t.Helper()
		list, err := p.Notifications(ctx, human, &f.projectID, false)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, n := range list.Notifications {
			if n.Kind == kind && n.Subject.ID == collision.CollisionID {
				found = true
			}
		}
		if found != want {
			t.Fatalf("%s notification for %s = %v, want %v: %+v", kind, human, found, want, list.Notifications)
		}
	}
	expectNotification(f.owner, protocol.NotifyMention, true)
	expectNotification(f.member, protocol.NotifyMention, false)
	expectNotification(f.member, protocol.NotifyReply, true)
	expectNotification(f.owner, protocol.NotifyReply, false)

	// Tokens must name members and Project records.
	stranger := uuid.NewV7()
	for _, body := range []string{"<@human:" + stranger.String() + "> hi", "See <#intent:" + uuid.NewV7().String() + ">"} {
		if _, err := post(f.member, body, nil); !errors.Is(err, application.ErrInvalid) {
			t.Fatalf("post %q = %v, want invalid", body, err)
		}
	}
	var warning *application.CredentialWarningError
	if _, err := post(f.member, "token conn_ci_abcdefghijklmnopqrstuvwxyz", nil); !errors.As(err, &warning) {
		t.Fatalf("credential post = %v, want a warning", err)
	}
	if _, err := p.PostComment(ctx, f.member, f.projectID, protocol.CommentInput{Anchor: anchor, BodyMarkdown: "token conn_ci_abcdefghijklmnopqrstuvwxyz", ConfirmSensitive: true}); err != nil {
		t.Fatalf("confirmed credential post = %v", err)
	}

	// Edits: author only, current version only, every version kept.
	edit := protocol.CommentEditInput{ExpectedVersion: 1, BodyMarkdown: secretPhrase + ". Please keep it."}
	if _, err := p.EditComment(ctx, f.owner, f.projectID, question.CommentID, edit); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("edit by another Human = %v, want forbidden", err)
	}
	edited, err := p.EditComment(ctx, f.member, f.projectID, question.CommentID, edit)
	if err != nil || edited.Data.Version != 2 || !edited.Data.Edited {
		t.Fatalf("edit = %+v, %v", edited.Data, err)
	}
	if _, err := p.EditComment(ctx, f.member, f.projectID, question.CommentID, edit); !errors.Is(err, application.ErrStaleRevision) {
		t.Fatalf("stale edit = %v, want stale", err)
	}
	if versions, err := p.CommentVersions(ctx, f.owner, f.projectID, question.CommentID); err != nil || len(versions.Data.Versions) != 2 {
		t.Fatalf("versions = %+v, %v", versions.Data, err)
	}

	// Hide: owners only; the body is withheld from everyone, the reason
	// from non-owners, and any owner may unhide.
	if _, err := p.HideComment(ctx, f.member, f.projectID, answer.CommentID, "Off topic"); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("member hide = %v, want forbidden", err)
	}
	if _, err := p.HideComment(ctx, f.owner, f.projectID, question.CommentID, "Contains a customer address"); err != nil {
		t.Fatal(err)
	}
	if versions, err := p.CommentVersions(ctx, f.member, f.projectID, question.CommentID); err != nil || len(versions.Data.Versions) != 0 {
		t.Fatalf("member versions of a hidden comment = %+v, %v", versions.Data, err)
	}
	thread := func(actor uuid.UUID) protocol.ThreadView {
		t.Helper()
		view, err := p.Thread(ctx, actor, f.projectID, anchor, 0, protocol.MaxThreadPage)
		if err != nil {
			t.Fatal(err)
		}
		return view.Data
	}
	find := func(view protocol.ThreadView, id uuid.UUID) protocol.Comment {
		t.Helper()
		for _, entry := range view.Entries {
			if entry.Comment != nil && entry.Comment.CommentID == id {
				return *entry.Comment
			}
		}
		t.Fatalf("comment %s is missing from the thread", id)
		return protocol.Comment{}
	}
	if seen := find(thread(f.member), question.CommentID); seen.State != protocol.CommentStateHidden || seen.BodyMarkdown != "" || seen.HiddenReason != "" {
		t.Fatalf("member sees hidden comment as %+v", seen)
	}
	if seen := find(thread(f.owner), question.CommentID); seen.HiddenReason == "" || seen.HiddenByHumanID == nil || seen.BodyMarkdown != "" {
		t.Fatalf("owner sees hidden comment as %+v", seen)
	}
	if _, err := p.UnhideComment(ctx, f.owner, f.projectID, question.CommentID); err != nil {
		t.Fatal(err)
	}

	// Delete: a tombstone with author and time; the reply stays visible.
	if _, err := p.DeleteComment(ctx, f.owner, f.projectID, question.CommentID); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("delete by another Human = %v, want forbidden", err)
	}
	if _, err := p.DeleteComment(ctx, f.member, f.projectID, question.CommentID); err != nil {
		t.Fatal(err)
	}
	view := thread(f.outsider)
	tomb := find(view, question.CommentID)
	if tomb.State != protocol.CommentStateDeleted || tomb.BodyMarkdown != "" || tomb.AuthorHumanID != f.member {
		t.Fatalf("tombstone = %+v", tomb)
	}
	if reply := find(view, answer.CommentID); reply.State != protocol.CommentStateVisible || reply.BodyMarkdown == "" {
		t.Fatalf("reply after delete = %+v", reply)
	}
	if view.Entries[0].Kind != protocol.EntryEvent || view.Entries[0].Event.EventType() != protocol.EventCollisionOpened {
		t.Fatalf("timeline starts with %+v, want the collision opening", view.Entries[0])
	}
	if _, err := protocol.Encode(view); err != nil {
		t.Fatalf("thread view does not match its schema: %v", err)
	}
	export, err := p.ExportComments(ctx, f.member)
	if err != nil {
		t.Fatal(err)
	}
	exportedTomb := false
	for _, comment := range export.Comments {
		if comment.CommentID == question.CommentID && len(comment.Versions) == 2 {
			exportedTomb = true
		}
	}
	if !exportedTomb {
		t.Fatalf("export lacks the author's deleted comment with both versions: %+v", export.Comments)
	}

	// No comment event carries a body.
	events, err := p.Events(ctx, f.owner, f.projectID, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	comments := 0
	for _, event := range events.Data {
		if !strings.HasPrefix(string(event.EventType()), "comment.") {
			continue
		}
		comments++
		payload, _ := json.Marshal(event.Payload)
		if strings.Contains(string(payload), "refund flow") || strings.Contains(string(payload), "status") {
			t.Fatalf("%s payload carries the body: %s", event.EventType(), payload)
		}
	}
	if comments < 6 {
		t.Fatalf("comment events = %d, want posts, an edit, a hide, an unhide, and a delete", comments)
	}

	// The thread of the member's Intent references the collision, so the
	// collision is "Mentioned in" it, and the work context counts it.
	intentAnchor := protocol.ThreadAnchor{Kind: protocol.AnchorIntent, ID: f.rightID}
	if _, err := p.PostComment(ctx, f.owner, f.projectID, protocol.CommentInput{Anchor: intentAnchor, BodyMarkdown: "Discussed in <#collision:" + collision.CollisionID.String() + ">"}); err != nil {
		t.Fatal(err)
	}
	mentioned, err := p.MentionedIn(ctx, f.member, f.projectID, protocol.RecordReference{Kind: protocol.AnchorCollision, ID: collision.CollisionID})
	if err != nil || len(mentioned.Data.Threads) != 1 || mentioned.Data.Threads[0].Anchor.ID != f.rightID {
		t.Fatalf("mentioned in = %+v, %v", mentioned.Data, err)
	}
	zero := int64(0)
	work, err := p.WorkContext(ctx, f.memberHuman, f.projectID, application.WorkContextQuery{IntentID: f.rightID, After: &zero, Limit: 1, AdapterKind: "kiro"})
	if err != nil {
		t.Fatal(err)
	}
	if work.Data.Discussion == nil || work.Data.Discussion.NewComments < 3 || len(work.Data.Discussion.Threads) != 2 {
		t.Fatalf("discussion = %+v", work.Data.Discussion)
	}
	if body, _ := json.Marshal(work.Data.Discussion); strings.Contains(string(body), "keeping") {
		t.Fatalf("work context carries a body: %s", body)
	}
}

// TestTimelineCarriesProposalsAndDecisions checks that a proposal entry is
// read in full with its agent adapter and that a decision entry names the
// state it set.
func TestTimelineCarriesProposalsAndDecisions(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx, p := f.ctx, f.projects
	f.publish(t, f.owner, f.ownerParticipant, f.leftID, "invariant:checkout:one-charge")
	f.publish(t, f.member, f.memberParticipant, f.rightID, "invariant:checkout:one-charge")
	collision := f.only(t, 1)
	if _, err := p.ProposeResolution(ctx, f.member, f.projectID, f.memberParticipant, collision.CollisionID, protocol.ResolutionProposalInput{Kind: "sequencing", RationaleMarkdown: "Ship the refund change first."}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.DecideResolution(ctx, f.owner, f.projectID, collision.CollisionID, protocol.ResolutionDecisionInput{Kind: "sequencing", RationaleMarkdown: "Refunds first."}); err != nil {
		t.Fatal(err)
	}
	view, err := p.Thread(ctx, f.outsider, f.projectID, protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: collision.CollisionID}, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	var proposal, decision *protocol.ThreadEntry
	for i, entry := range view.Data.Entries {
		if entry.Proposal != nil {
			proposal = &view.Data.Entries[i]
		}
		if entry.Decision != nil {
			decision = &view.Data.Entries[i]
		}
	}
	if decision == nil || decision.DecisionState != protocol.CollisionResolved {
		t.Fatalf("decision entry = %+v", decision)
	}
	if view.Data.OlderBefore == nil {
		t.Fatal("a two-entry page of a longer timeline has no older cursor")
	}
	older, err := p.Thread(ctx, f.outsider, f.projectID, protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: collision.CollisionID}, *view.Data.OlderBefore, 10)
	if err != nil {
		t.Fatal(err)
	}
	for i, entry := range older.Data.Entries {
		if entry.Proposal != nil {
			proposal = &older.Data.Entries[i]
		}
	}
	if proposal == nil || proposal.Proposal.RationaleMarkdown != "Ship the refund change first." || proposal.ProposalAuthorAdapter != "kiro" {
		t.Fatalf("proposal entry = %+v", proposal)
	}
	if older.Data.Entries[len(older.Data.Entries)-1].EventSequence >= view.Data.Entries[0].EventSequence {
		t.Fatal("the older page overlaps the newer one")
	}
}
