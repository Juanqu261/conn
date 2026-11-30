package demo

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"uuid"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/protocol"
)

// Intent titles: the first line of each summary is the name the Lab shows.
const (
	idempotencyTitle = "Idempotency keys for payment capture"
	retryAPITitle    = "Retry-safe checkout endpoint"
	clientRetryTitle = "Retry button that keeps the original order"
	historyTitle     = "Keyset pagination for order history"
	receiptTitle     = "Send each receipt once"
	legacyTitle      = "Remove the legacy retry loop"
)

// Subjects the Intents claim. Two Intents that change the same subject
// collide; that is the whole story.
const (
	subjectCapture   = "contract:typescript:src/payments/capture.ts/capturePayment"
	subjectRetryAPI  = "contract:http:post/checkout/orders/retry"
	subjectOneCharge = "invariant:checkout:one-charge-per-order"
	subjectOrders    = "data_resource:postgres:public.orders"
)

type story struct {
	ctx      context.Context
	projects *application.Projects
	clock    *clock
	end      time.Time

	project uuid.UUID
	humans  map[string]uuid.UUID // cast key or "you" → Human
	parts   map[string]uuid.UUID // cast key → Participant
	ids     map[string]uuid.UUID // story names → record IDs
	repo    uuid.UUID
}

// at moves the scripted clock to day (0 is nine days before the end) and
// hour:minute. Steps only ever move forward.
func (s *story) at(day, hour, minute int) {
	t := s.clock.start.Add(time.Duration(day)*24*time.Hour + time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	if t.After(s.end) {
		t = s.end.Add(-time.Minute)
	}
	if !t.After(s.clock.now()) {
		t = s.clock.now().Add(time.Minute)
	}
	s.clock.at = t
}

func (s *story) run(name string, extra []uuid.UUID) error {
	steps := []struct {
		what string
		do   func() error
	}{
		{"create the Project and its team", func() error { return s.team(name, extra) }},
		{"publish the Objectives", s.objectives},
		{"start the first Intents", s.firstIntents},
		{"revise and analyze the idempotency Intent", s.idempotencyProgress},
		{"discuss and decide the capture stitch", s.captureStitch},
		{"publish the client retry Intent", s.clientRetry},
		{"prove most of the idempotency work", s.idempotencyProof},
		{"publish the order history work", s.history},
		{"open and dismiss the orders stitch", s.ordersStitch},
		{"leave the retry stitch for the presenter", s.retryStitch},
		{"propose the checkout Blueprint", s.blueprint},
	}
	for _, step := range steps {
		if err := step.do(); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return nil
}

func (s *story) team(name string, extra []uuid.UUID) error {
	s.at(0, 9, 5)
	s.project = uuid.NewV7()
	if _, err := s.projects.CreateProject(s.ctx, s.humans["you"], protocol.ProjectCreate{ProjectID: s.project, Name: name}); err != nil {
		return err
	}
	for i, m := range cast {
		s.at(0, 9, 10+i*7)
		if _, err := s.projects.AddMember(s.ctx, s.humans["you"], s.project, s.humans[m.key]); err != nil {
			return err
		}
	}
	for _, human := range extra {
		if human == s.humans["you"] {
			continue
		}
		if _, err := s.projects.AddMember(s.ctx, s.humans["you"], s.project, human); err != nil {
			return err
		}
	}
	s.at(0, 9, 50)
	s.repo = uuid.NewV7()
	if _, err := s.projects.ConnectRepository(s.ctx, s.humans["you"], s.project, protocol.RepositoryConnectInput{
		RepositoryID: s.repo, HostKind: "github", CanonicalRemote: Remote, DefaultBranch: "main", AnalysisEnabled: true,
	}); err != nil {
		return err
	}
	adapters := map[string]string{"mara": "kiro", "theo": "kiro", "priya": "mcp", "jun": "kiro"}
	for _, m := range cast {
		participant, err := s.projects.ResolveParticipant(s.ctx, s.humans[m.key], s.project, adapters[m.key], "")
		if err != nil {
			return err
		}
		s.parts[m.key] = participant.Data.ParticipantID
	}
	return nil
}

var checkoutPoints = []protocol.KeyPoint{
	{Key: "one-charge", Kind: protocol.KeyPointInvariant, Statement: "An order is charged at most once, however many times checkout is retried."},
	{Key: "retry-succeeds", Kind: protocol.KeyPointAcceptanceCriterion, Statement: "A retried checkout completes with the original order, not a new one."},
	{Key: "duplicate-capture-ignored", Kind: protocol.KeyPointAcceptanceCriterion, Statement: "A second capture with the same idempotency key changes nothing."},
	{Key: "auto-retry-declines", Kind: protocol.KeyPointQuestion, Statement: "Should a declined card ever be retried automatically?"},
}

func (s *story) objectives() error {
	s.at(0, 10, 15)
	s.ids["checkout"] = uuid.NewV7()
	if _, err := s.projects.CreateObjectiveRevision(s.ctx, s.humans["you"], s.project, protocol.ObjectiveRevisionInput{
		ObjectiveID: s.ids["checkout"], Key: "safe-checkout-retries", Title: "Make checkout retries safe",
		OverviewMarkdown: "Customers who hit **Retry** after a timeout are sometimes charged twice. " +
			"Retrying a checkout must finish the original order and never charge again.",
		AccountableHumanID: s.humans["you"],
		SourceRefs:         []protocol.SourceRef{{URI: "https://github.com/example/northwind-checkout/issues/42", Title: "Customers charged twice after retry"}},
		KeyPoints:          checkoutPoints,
	}, 0); err != nil {
		return err
	}
	s.at(0, 10, 40)
	s.ids["history"] = uuid.NewV7()
	_, err := s.projects.CreateObjectiveRevision(s.ctx, s.humans["you"], s.project, protocol.ObjectiveRevisionInput{
		ObjectiveID: s.ids["history"], Key: "fast-order-history", Title: "Order history that keeps up",
		OverviewMarkdown:   "Large customers wait seconds for their order history, and pages repeat or skip orders while new ones arrive.",
		AccountableHumanID: s.humans["jun"],
		KeyPoints: []protocol.KeyPoint{
			{Key: "history-p95", Kind: protocol.KeyPointAcceptanceCriterion, Statement: "Order history answers in under 200 ms at p95 for 50,000 orders."},
			{Key: "pagination-stable", Kind: protocol.KeyPointAcceptanceCriterion, Statement: "Paging never repeats or skips an order while new orders arrive."},
		},
	}, 0)
	return err
}

func (s *story) firstIntents() error {
	s.at(1, 9, 20)
	s.ids["legacy"] = uuid.NewV7()
	if _, err := s.projects.PublishIntent(s.ctx, s.humans["theo"], s.project, s.parts["theo"], protocol.IntentInput{
		IntentID: s.ids["legacy"], ObjectiveID: s.ids["checkout"], ObjectiveRevision: 1, RepositoryID: &s.repo,
		BranchRef: "theo/remove-legacy-retry", BaseRevisionRef: commit("main-1"),
		SummaryMarkdown: legacyTitle + "\n\nDelete `legacyRetry`, which re-submits the whole checkout form and is the source of most double charges.",
		DeclaredClaims:  []protocol.SemanticClaimCandidate{declared("code_symbol", "symbol:typescript:src/checkout/legacy.ts/legacyRetry", "legacyRetry", "removes")},
	}); err != nil {
		return err
	}

	s.at(1, 11, 5)
	s.ids["idempotency"] = uuid.NewV7()
	if _, err := s.projects.PublishIntent(s.ctx, s.humans["mara"], s.project, s.parts["mara"], s.idempotencyInput(1, "")); err != nil {
		return err
	}

	s.at(2, 10, 30)
	s.ids["retryAPI"] = uuid.NewV7()
	if _, err := s.projects.PublishIntent(s.ctx, s.humans["theo"], s.project, s.parts["theo"], s.retryAPIInput("")); err != nil {
		return err
	}

	// Removing the legacy loop is done: Theo releases it, and it rests in Buried.
	s.at(3, 16, 45)
	_, err := s.projects.ReleaseIntent(s.ctx, s.humans["theo"], s.project, s.parts["theo"], s.ids["legacy"])
	return err
}

func (s *story) idempotencyInput(objectiveRevision int, head string) protocol.IntentInput {
	return protocol.IntentInput{
		IntentID: s.ids["idempotency"], ObjectiveID: s.ids["checkout"], ObjectiveRevision: objectiveRevision, RepositoryID: &s.repo,
		BranchRef: "mara/idempotency-keys", BaseRevisionRef: commit("main-1"), HeadRevisionRef: head,
		SummaryMarkdown: idempotencyTitle + "\n\nIssue one idempotency key per checkout attempt and make `capturePayment` " +
			"ignore a second capture with the same key.",
		Assumptions: []string{"The payment provider honours idempotency keys for 24 hours."},
		DeclaredClaims: []protocol.SemanticClaimCandidate{
			declared("contract", subjectCapture, "capturePayment", "changes"),
			declared("invariant", subjectOneCharge, "One charge per order", "changes"),
		},
	}
}

func (s *story) retryAPIInput(head string) protocol.IntentInput {
	return protocol.IntentInput{
		IntentID: s.ids["retryAPI"], ObjectiveID: s.ids["checkout"], ObjectiveRevision: 1, RepositoryID: &s.repo,
		BranchRef: "theo/retry-endpoint", BaseRevisionRef: commit("main-1"), HeadRevisionRef: head,
		SummaryMarkdown: retryAPITitle + "\n\nAdd `POST /checkout/orders/{id}/retry`, which resumes the original order " +
			"and calls `capturePayment` again instead of creating a new order.",
		DeclaredClaims: []protocol.SemanticClaimCandidate{
			declared("contract", subjectCapture, "capturePayment", "consumes"),
			declared("contract", subjectRetryAPI, "POST /checkout/orders/{id}/retry", "changes"),
		},
	}
}

func (s *story) idempotencyProgress() error {
	// The Objective learns a third acceptance criterion from support tickets.
	s.at(3, 9, 0)
	points := append(append([]protocol.KeyPoint{}, checkoutPoints...),
		protocol.KeyPoint{Key: "receipt-once", Kind: protocol.KeyPointAcceptanceCriterion, Statement: "A customer gets exactly one receipt per order."})
	if _, err := s.projects.CreateObjectiveRevision(s.ctx, s.humans["you"], s.project, protocol.ObjectiveRevisionInput{
		ObjectiveID: s.ids["checkout"], Key: "safe-checkout-retries", Title: "Make checkout retries safe",
		OverviewMarkdown: "Customers who hit **Retry** after a timeout are sometimes charged twice, and some get two receipts. " +
			"Retrying a checkout must finish the original order, never charge again, and never send a second receipt.",
		AccountableHumanID: s.humans["you"],
		SourceRefs:         []protocol.SourceRef{{URI: "https://github.com/example/northwind-checkout/issues/42", Title: "Customers charged twice after retry"}},
		KeyPoints:          points,
	}, 1); err != nil {
		return err
	}

	s.at(3, 14, 20)
	head := commit("mara-idempotency-2")
	if _, err := s.projects.ReviseIntent(s.ctx, s.humans["mara"], s.project, s.parts["mara"], 1, s.idempotencyInput(2, head)); err != nil {
		return err
	}
	s.at(3, 14, 32)
	if err := s.analyze("mara", s.ids["idempotency"], head,
		observed("code_symbol", "symbol:typescript:src/payments/idempotency.ts/issueKey", "issueKey", "produces", "src/payments/idempotency.ts", 12),
		observed("code_symbol", "symbol:typescript:src/payments/idempotency.ts/rememberCapture", "rememberCapture", "produces", "src/payments/idempotency.ts", 41),
	); err != nil {
		return err
	}

	s.at(4, 10, 5)
	_, err := s.projects.ReviseIntent(s.ctx, s.humans["theo"], s.project, s.parts["theo"], 1, s.retryAPIInput(commit("theo-retry-2")))
	return err
}

func (s *story) captureStitch() error {
	capture, err := s.collision(s.ids["idempotency"], s.ids["retryAPI"])
	if err != nil {
		return err
	}
	s.at(4, 11, 0)
	proposal, err := s.projects.ProposeResolution(s.ctx, s.humans["theo"], s.project, s.parts["theo"], capture, protocol.ResolutionProposalInput{
		Kind: "contract_agreement",
		RationaleMarkdown: "Both Intents change `capturePayment`. Proposed contract: `capturePayment(orderId, idempotencyKey)`; " +
			"the retry endpoint passes the key it stored with the original attempt, and a repeated key returns the first capture.",
	})
	if err != nil {
		return err
	}

	s.at(4, 11, 40)
	first, err := s.comment(protocol.AnchorCollision, capture, "mara", nil,
		"The signature works for me. I'd rather the key come from the order than from the request, so a client can't send a fresh one by accident.")
	if err != nil {
		return err
	}
	s.at(4, 12, 15)
	if _, err := s.comment(protocol.AnchorCollision, capture, "theo", &first,
		fmt.Sprintf("Agreed, the endpoint reads it from the order. %s can you make this binding so neither of us drifts?", mention(s.humans["you"]))); err != nil {
		return err
	}

	s.at(4, 15, 30)
	_, err = s.projects.DecideResolutionFrom(s.ctx, s.humans["you"], s.project, capture, protocol.ResolutionDecisionInput{
		SelectedProposalID: &proposal.Data.ProposalID, Kind: "contract_agreement", Binding: true,
		RationaleMarkdown: "Binding contract: `capturePayment(orderId, idempotencyKey)` with the key read from the order. " +
			"Both branches build against it.",
	}, protocol.DecisionSurfaceBrowser)
	return err
}

func (s *story) clientRetry() error {
	s.at(5, 9, 45)
	s.ids["clientRetry"] = uuid.NewV7()
	_, err := s.projects.PublishIntent(s.ctx, s.humans["priya"], s.project, s.parts["priya"], protocol.IntentInput{
		IntentID: s.ids["clientRetry"], ObjectiveID: s.ids["checkout"], ObjectiveRevision: 2, RepositoryID: &s.repo,
		BranchRef: "priya/retry-button", BaseRevisionRef: commit("main-1"), HeadRevisionRef: commit("priya-retry-1"),
		SummaryMarkdown: clientRetryTitle + "\n\nThe checkout page retries through the new endpoint, disables the button while a " +
			"retry is in flight, and changes the endpoint's response to include the receipt state.",
		Assumptions: []string{"The retry endpoint can return the order's receipt state."},
		DeclaredClaims: []protocol.SemanticClaimCandidate{
			declared("contract", subjectRetryAPI, "POST /checkout/orders/{id}/retry", "consumes"),
			declared("code_symbol", "symbol:typescript:web/src/checkout/RetryButton.tsx/RetryButton", "RetryButton", "changes"),
		},
	})
	return err
}

// idempotencyProof leaves Mara's Intent one proof short: receipt-once is the
// proof that lands live (Alive), so the board plays "It's alive!" on stage.
func (s *story) idempotencyProof() error {
	s.at(5, 14, 5)
	if err := s.evidence("mara", s.ids["idempotency"], s.ids["checkout"], 2, "duplicate-capture-ignored", "passing",
		"ci:payments/capture.test.ts#ignores a second capture with the same key", "Captured twice with one key: one charge, same capture ID returned."); err != nil {
		return err
	}
	s.at(5, 14, 9)
	return s.evidence("mara", s.ids["idempotency"], s.ids["checkout"], 2, "retry-succeeds", "passing",
		"ci:checkout/retry.e2e.ts#retry completes the original order", "Timed out the first attempt, retried: the original order completed.")
}

func (s *story) history() error {
	s.at(5, 11, 10)
	s.ids["history-intent"] = uuid.NewV7()
	head := commit("jun-history-1")
	if _, err := s.projects.PublishIntent(s.ctx, s.humans["jun"], s.project, s.parts["jun"], protocol.IntentInput{
		IntentID: s.ids["history-intent"], ObjectiveID: s.ids["history"], ObjectiveRevision: 1, RepositoryID: &s.repo,
		BranchRef: "jun/keyset-history", BaseRevisionRef: commit("main-1"), HeadRevisionRef: head,
		SummaryMarkdown: historyTitle + "\n\nReplace `OFFSET` paging with a `(created_at, id)` keyset and add the index it needs.",
		DeclaredClaims: []protocol.SemanticClaimCandidate{
			declared("data_resource", subjectOrders, "orders table", "changes"),
			declared("contract", "contract:http:get/orders", "GET /orders", "changes"),
		},
	}); err != nil {
		return err
	}
	s.at(5, 11, 25)
	if err := s.analyze("jun", s.ids["history-intent"], head,
		observed("code_symbol", "symbol:typescript:src/orders/history.ts/listOrders", "listOrders", "changes", "src/orders/history.ts", 18),
	); err != nil {
		return err
	}
	s.at(6, 16, 0)
	if err := s.evidence("jun", s.ids["history-intent"], s.ids["history"], 1, "pagination-stable", "passing",
		"ci:orders/history.test.ts#never repeats while orders arrive", "Paged 50,000 orders while inserting 2,000 more: no repeats, no gaps."); err != nil {
		return err
	}
	s.at(6, 16, 20)
	return s.evidence("jun", s.ids["history-intent"], s.ids["history"], 1, "history-p95", "failing",
		"ci:bench/history-p95", "p95 is 340 ms at 50,000 orders; the new index is not used for the first page yet.")
}

func (s *story) ordersStitch() error {
	s.at(6, 10, 0)
	s.ids["receipt"] = uuid.NewV7()
	if _, err := s.projects.PublishIntent(s.ctx, s.humans["mara"], s.project, s.parts["mara"], protocol.IntentInput{
		IntentID: s.ids["receipt"], ObjectiveID: s.ids["checkout"], ObjectiveRevision: 2, RepositoryID: &s.repo,
		BranchRef: "mara/receipt-once", BaseRevisionRef: commit("main-1"),
		SummaryMarkdown: receiptTitle + "\n\nRecord `receipt_sent_at` on the order and skip the email when it is already set.",
		DeclaredClaims: []protocol.SemanticClaimCandidate{
			declared("data_resource", subjectOrders, "orders table", "changes"),
		},
	}); err != nil {
		return err
	}
	orders, err := s.collision(s.ids["history-intent"], s.ids["receipt"])
	if err != nil {
		return err
	}
	s.at(6, 13, 30)
	_, err = s.projects.DecideResolutionFrom(s.ctx, s.humans["jun"], s.project, orders, protocol.ResolutionDecisionInput{
		Kind: "false_positive",
		RationaleMarkdown: "Both touch `orders`, but different columns: the keyset index reads `created_at, id`, " +
			"Mara adds `receipt_sent_at`. No shared behavior.",
	}, protocol.DecisionSurfaceCLI)
	return err
}

func (s *story) retryStitch() error {
	retry, err := s.collision(s.ids["retryAPI"], s.ids["clientRetry"])
	if err != nil {
		return err
	}
	s.at(7, 10, 15)
	if _, err := s.projects.ProposeResolution(s.ctx, s.humans["priya"], s.project, s.parts["priya"], retry, protocol.ResolutionProposalInput{
		Kind: "sequencing",
		RationaleMarkdown: "Ship Theo's endpoint first. The button follows as a second revision against the merged response, " +
			"so the client never builds against a shape that is still moving.",
	}); err != nil {
		return err
	}

	s.at(7, 14, 50)
	view, err := s.projects.Radar(s.ctx, s.humans["theo"], s.project)
	if err != nil {
		return err
	}
	var left, right protocol.CombinationSide
	for _, c := range view.Data.OpenCollisions {
		if c.CollisionID != retry {
			continue
		}
		left = s.side(c.LeftIntentID, c.LeftIntentRevision)
		right = s.side(c.RightIntentID, c.RightIntentRevision)
	}
	if _, err := s.projects.RecordCombinationCheck(s.ctx, s.humans["theo"], s.project, s.parts["theo"], retry, protocol.CombinationCheckInput{
		Left: left, Right: right, MergeResult: "merge_conflict", ConflictedPaths: []string{"src/checkout/retryResponse.ts"},
		Diagnostics: protocol.CombinationDiagnostics{New: []protocol.CombinationDiagnostic{}}, Checks: []protocol.CombinationCheckRun{},
		Outcome: "merge_conflict", Runner: "local",
	}); err != nil {
		return err
	}

	s.at(7, 15, 5)
	first, err := s.comment(protocol.AnchorCollision, retry, "theo", nil,
		"`conn verify-pair` says our branches conflict in `retryResponse.ts`. Priya's sequencing proposal works for me.")
	if err != nil {
		return err
	}
	s.at(7, 16, 40)
	_, err = s.comment(protocol.AnchorCollision, retry, "priya", &first,
		fmt.Sprintf("Same. %s this one needs your call before either of us merges.", mention(s.humans["you"])))
	return err
}

func (s *story) side(intentID uuid.UUID, revision int) protocol.CombinationSide {
	branch := map[uuid.UUID]string{s.ids["retryAPI"]: "theo/retry-endpoint", s.ids["clientRetry"]: "priya/retry-button"}
	head := map[uuid.UUID]string{s.ids["retryAPI"]: commit("theo-retry-2"), s.ids["clientRetry"]: commit("priya-retry-1")}
	return protocol.CombinationSide{IntentID: intentID, IntentRevision: revision, BranchRef: branch[intentID], Commit: head[intentID], HeadMatchesIntent: true}
}

func (s *story) blueprint() error {
	s.at(8, 9, 30)
	s.ids["blueprint"] = uuid.NewV7()
	cells := map[string]uuid.UUID{"mara": uuid.NewV7(), "theo": uuid.NewV7(), "priya": uuid.NewV7(), "you": uuid.NewV7()}
	document, err := json.Marshal(map[string]any{
		"blueprint_id": s.ids["blueprint"], "objective_id": s.ids["checkout"], "objective_revision": 2,
		"cell_charters": []map[string]any{
			{
				"cell_id": cells["mara"], "accountable_human_id": s.humans["mara"], "title": "Payment idempotency",
				"overview_markdown": "Own idempotency keys and the capture contract.", "objective_point_refs": []string{"one-charge", "duplicate-capture-ignored"},
				"boundary_points": []map[string]string{
					{"key": "idempotency-keys", "kind": "responsibility", "statement": "Issue and store one idempotency key per checkout attempt."},
					{"key": "capture-test", "kind": "evidence_obligation", "statement": "Show a test proving a duplicate capture is ignored."},
				},
			},
			{
				"cell_id": cells["theo"], "accountable_human_id": s.humans["theo"], "title": "Checkout API",
				"overview_markdown": "Expose the retry endpoint on top of the capture contract.", "objective_point_refs": []string{"retry-succeeds"},
				"boundary_points": []map[string]string{
					{"key": "no-payment-storage", "kind": "exclusion", "statement": "Never store payment state outside the payment cell."},
				},
				"dependencies": []map[string]any{{"cell_id": cells["mara"], "summary": "Builds on capturePayment(orderId, idempotencyKey)."}},
			},
			{
				"cell_id": cells["priya"], "accountable_human_id": s.humans["priya"], "title": "Checkout client retry",
				"overview_markdown": "Retry from the web client through the new endpoint.", "objective_point_refs": []string{"retry-succeeds"},
				"dependencies": []map[string]any{{"cell_id": cells["theo"], "summary": "Calls the retry endpoint."}},
			},
			{
				"cell_id": cells["you"], "accountable_human_id": s.humans["you"], "title": "Release gate",
				"overview_markdown": "Decide when retries ship to customers, from the proof each cell attaches.", "objective_point_refs": []string{"receipt-once"},
				"boundary_points": []map[string]string{
					{"key": "ship-on-proof", "kind": "responsibility", "statement": "Ship only when every acceptance criterion has passing evidence."},
				},
			},
		},
	})
	if err != nil {
		return err
	}
	proposal, err := protocol.Decode[protocol.BlueprintProposal](document)
	if err != nil {
		return err
	}
	if _, err := s.projects.ProposeBlueprintRevision(s.ctx, s.humans["you"], s.project, proposal, 0); err != nil {
		return err
	}
	// Everyone but the presenter has accepted; the presenter accepts live.
	for i, key := range []string{"mara", "theo", "priya"} {
		s.at(8, 11+i, 10)
		if _, err := s.projects.AcceptCharter(s.ctx, s.humans[key], s.project, s.ids["blueprint"], 1, cells[key]); err != nil {
			return err
		}
	}
	s.at(8, 15, 0)
	_, err = s.comment(protocol.AnchorObjective, s.ids["checkout"], "priya", nil,
		fmt.Sprintf("Open question for %s: should a declined card ever retry on its own? %s and %s both assume it never does.",
			mention(s.humans["you"]), reference("intent", s.ids["retryAPI"]), reference("intent", s.ids["clientRetry"])))
	return err
}

// collision returns the current assessment between two Intents, open or decided.
func (s *story) collision(a, b uuid.UUID) (uuid.UUID, error) {
	view, err := s.projects.Radar(s.ctx, s.humans["you"], s.project)
	if err != nil {
		return uuid.UUID{}, err
	}
	for _, c := range append(view.Data.OpenCollisions, view.Data.DecidedCollisions...) {
		if (c.LeftIntentID == a && c.RightIntentID == b) || (c.LeftIntentID == b && c.RightIntentID == a) {
			return c.CollisionID, nil
		}
	}
	return uuid.UUID{}, fmt.Errorf("no collision between %s and %s", a, b)
}

func (s *story) analyze(key string, intentID uuid.UUID, head string, claims ...protocol.SemanticClaimCandidate) error {
	_, err := s.projects.AttachStaticAnalysis(s.ctx, s.humans[key], s.project, s.parts[key], intentID, protocol.LocalAnalyzerReport{
		ReportVersion: 2, Mode: "observed",
		Repository:  protocol.AnalyzerRepository{CanonicalRemote: Remote, BaseRevisionRef: commit("main-1"), HeadRevisionRef: head},
		Claims:      claims,
		Diagnostics: []protocol.AnalyzerDiagnostic{},
	})
	return err
}

func (s *story) evidence(key string, intentID, objectiveID uuid.UUID, objectiveRevision int, acceptance, state, locator, summary string) error {
	_, err := s.projects.AttachEvidence(s.ctx, s.humans[key], s.project, s.parts[key], protocol.EvidenceAttachmentInput{
		IntentID: intentID, ObjectiveID: objectiveID, ObjectiveRevision: objectiveRevision, AcceptanceKey: acceptance,
		Kind: "test_case", State: state, Locator: locator, Summary: summary,
	})
	return err
}

func (s *story) comment(kind string, id uuid.UUID, key string, parent *uuid.UUID, body string) (uuid.UUID, error) {
	result, err := s.projects.PostComment(s.ctx, s.humans[key], s.project, protocol.CommentInput{
		Anchor: protocol.ThreadAnchor{Kind: kind, ID: id}, ParentCommentID: parent, BodyMarkdown: body,
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	return result.Data.CommentID, nil
}

func declared(kind, subject, display, relation string) protocol.SemanticClaimCandidate {
	return protocol.SemanticClaimCandidate{SubjectKind: kind, NormalizedSubject: subject, DisplayName: display, Relation: relation, ProvenanceKind: "declared"}
}

func observed(kind, subject, display, relation, path string, line int) protocol.SemanticClaimCandidate {
	c := protocol.SemanticClaimCandidate{SubjectKind: kind, NormalizedSubject: subject, DisplayName: display, Relation: relation, ProvenanceKind: "static_analysis"}
	c.EvidenceRefs = []protocol.ClaimEvidenceRef{{Kind: "source_location", Locator: "typescript:" + path + ":" + display, Path: path, Line: &line}}
	return c
}

func mention(human uuid.UUID) string { return "<@human:" + human.String() + ">" }

func reference(kind string, id uuid.UUID) string { return "<#" + kind + ":" + id.String() + ">" }

// commit is a stable, fake 40-character commit for a story label.
func commit(label string) string {
	sum := sha1.Sum([]byte("northwind/" + label))
	return strings.ToLower(hex.EncodeToString(sum[:]))
}
