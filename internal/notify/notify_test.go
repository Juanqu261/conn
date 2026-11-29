package notify_test

import (
	"testing"

	"uuid"

	"github.com/Juanqu261/conn/internal/notify"
	"github.com/Juanqu261/conn/internal/protocol"
)

var (
	ana    = uuid.MustParse("019a8f00-0000-7000-8000-00000000000a")
	luis   = uuid.MustParse("019a8f00-0000-7000-8000-00000000000b")
	carol  = uuid.MustParse("019a8f00-0000-7000-8000-00000000000c")
	thread = uuid.MustParse("019a8f00-0030-7000-8000-000000000001")
	entity = uuid.MustParse("019a8f00-0031-7000-8000-000000000001")
)

func event(actor uuid.UUID, payload protocol.EventPayload) protocol.EventEnvelope {
	return protocol.EventEnvelope{EntityID: entity, ActorHumanID: actor, Payload: payload}
}

// TestPlan covers every notification kind and the rule that the Human who
// caused an event is never notified (decision 0014).
func TestPlan(t *testing.T) {
	anchor := &protocol.ThreadAnchor{Kind: protocol.AnchorCollision, ID: entity}
	everyone := func(uuid.UUID) notify.Preferences { return notify.Preferences{} }
	tests := []struct {
		name  string
		facts notify.Facts
		prefs func(uuid.UUID) notify.Preferences
		want  map[uuid.UUID]string
	}{
		{
			name:  "a mention notifies the mentioned Human but not the author who mentions themselves",
			facts: notify.Facts{Event: event(ana, protocol.CommentPosted{}), Anchor: anchor, ThreadID: &thread, NewMentions: []uuid.UUID{luis, ana}},
			want:  map[uuid.UUID]string{luis: protocol.NotifyMention},
		},
		{
			name:  "a reply notifies the parent's author",
			facts: notify.Facts{Event: event(luis, protocol.CommentPosted{}), Anchor: anchor, ThreadID: &thread, ParentAuthor: &ana},
			want:  map[uuid.UUID]string{ana: protocol.NotifyReply},
		},
		{
			name:  "replying to one's own comment notifies nobody",
			facts: notify.Facts{Event: event(ana, protocol.CommentPosted{}), Anchor: anchor, ThreadID: &thread, ParentAuthor: &ana},
			want:  map[uuid.UUID]string{},
		},
		{
			name:  "a reply that also mentions the parent's author is one mention",
			facts: notify.Facts{Event: event(luis, protocol.CommentPosted{}), Anchor: anchor, ThreadID: &thread, ParentAuthor: &ana, NewMentions: []uuid.UUID{ana}},
			want:  map[uuid.UUID]string{ana: protocol.NotifyMention},
		},
		{
			name:  "an edit notifies only newly mentioned Humans and never as a reply",
			facts: notify.Facts{Event: event(luis, protocol.CommentEdited{}), Anchor: anchor, ThreadID: &thread, ParentAuthor: &ana, NewMentions: []uuid.UUID{carol}},
			want:  map[uuid.UUID]string{carol: protocol.NotifyMention},
		},
		{
			name:  "a collision opening notifies both owners except the one who caused it",
			facts: notify.Facts{Event: event(ana, protocol.CollisionOpened{}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{luis: protocol.NotifyCollisionOpened},
		},
		{
			name:  "a collision state change notifies both owners when a third member decides",
			facts: notify.Facts{Event: event(carol, protocol.CollisionUpdated{}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{ana: protocol.NotifyCollisionState, luis: protocol.NotifyCollisionState},
		},
		{
			name:  "a proposal notifies the owners",
			facts: notify.Facts{Event: event(carol, protocol.ResolutionProposed{}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, ana}},
			want:  map[uuid.UUID]string{ana: protocol.NotifyProposal},
		},
		{
			name:  "a failing combination check notifies the owners",
			facts: notify.Facts{Event: event(ana, protocol.CombinationChecked{Outcome: "merge_conflict"}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{luis: protocol.NotifyCombinationFailing},
		},
		{
			name:  "a passing combination check notifies nobody",
			facts: notify.Facts{Event: event(ana, protocol.CombinationChecked{Outcome: "passing"}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{},
		},
		{
			name:  "a proposed Blueprint revision notifies each Charter assignee but the proposer",
			facts: notify.Facts{Event: event(ana, protocol.BlueprintRevisionProposed{Revision: 2}), CharterAssignees: []uuid.UUID{ana, luis, carol}},
			want:  map[uuid.UUID]string{luis: protocol.NotifyCharterAssigned, carol: protocol.NotifyCharterAssigned},
		},
		{
			name:  "a bridge paused by failures notifies every owner, including the actor of record",
			facts: notify.Facts{Event: event(ana, protocol.BridgePausedEvent{BridgeChange: protocol.BridgeChange{Kind: "slack", Reason: protocol.PausedByFailures}}), ProjectOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{ana: protocol.NotifyBridgePaused, luis: protocol.NotifyBridgePaused},
		},
		{
			name:  "a bridge paused by an owner notifies nobody",
			facts: notify.Facts{Event: event(ana, protocol.BridgePausedEvent{BridgeChange: protocol.BridgeChange{Kind: "slack", Reason: protocol.PausedByOwner}}), ProjectOwners: []uuid.UUID{ana, luis}},
			want:  map[uuid.UUID]string{},
		},
		{
			name:  "a muted thread silences its mentions",
			facts: notify.Facts{Event: event(ana, protocol.CommentPosted{}), Anchor: anchor, ThreadID: &thread, NewMentions: []uuid.UUID{luis}},
			prefs: func(uuid.UUID) notify.Preferences { return notify.Preferences{Muted: map[uuid.UUID]bool{thread: true}} },
			want:  map[uuid.UUID]string{},
		},
		{
			name:  "a muted collision thread silences its state changes",
			facts: notify.Facts{Event: event(carol, protocol.CollisionUpdated{}), CollisionID: entity, IntentOwners: []uuid.UUID{ana}, CollisionThreadID: &thread},
			prefs: func(uuid.UUID) notify.Preferences { return notify.Preferences{Muted: map[uuid.UUID]bool{thread: true}} },
			want:  map[uuid.UUID]string{},
		},
		{
			name:  "a kind the recipient turned off is not created",
			facts: notify.Facts{Event: event(carol, protocol.CollisionOpened{}), CollisionID: entity, IntentOwners: []uuid.UUID{ana, luis}},
			prefs: func(human uuid.UUID) notify.Preferences {
				if human == ana {
					return notify.Preferences{Kinds: map[string]bool{protocol.NotifyMention: true}}
				}
				return notify.Preferences{}
			},
			want: map[uuid.UUID]string{luis: protocol.NotifyCollisionOpened},
		},
		{
			name:  "events without a rule notify nobody",
			facts: notify.Facts{Event: event(ana, protocol.IntentRevised{Revision: 2}), IntentOwners: []uuid.UUID{luis}},
			want:  map[uuid.UUID]string{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prefs := tc.prefs
			if prefs == nil {
				prefs = everyone
			}
			got := map[uuid.UUID]string{}
			for _, planned := range notify.Plan(tc.facts, prefs) {
				if _, twice := got[planned.Recipient]; twice {
					t.Fatalf("%s notified twice", planned.Recipient)
				}
				got[planned.Recipient] = planned.Kind
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for human, kind := range tc.want {
				if got[human] != kind {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}
