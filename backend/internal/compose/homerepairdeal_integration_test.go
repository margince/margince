// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealchange"
	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// dealReview drives the reviewed deal re-run for the owner of the fixture deal.
type dealReview struct {
	*dealVerdictEnv
	operator, system context.Context
	engine           *datatask.Engine
}

func setupDealReview(t *testing.T) *dealReview {
	t.Helper()
	v := setupDealVerdict(t)
	v.WsExec(t, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, v.note, v.Rep1)
	v.WsExec(t, `UPDATE role SET permissions=jsonb_set(permissions,'{objects,data_task}','{"read":true,"update":true,"create":false,"delete":false}'::jsonb) WHERE key='rep'`)
	permissions := integration.AdminPerms
	permissions.Objects = maps.Clone(permissions.Objects)
	permissions.Objects["data_task"] = principal.ObjectGrant{Read: true, Update: true}
	r := &dealReview{dealVerdictEnv: v, operator: v.As(v.Rep1, nil, permissions)}
	r.system = principal.SystemActing(r.operator, "system:review-fixture")
	clock := v.pass.now
	engine, err := datatask.New(v.Pool, []datatask.Task{homeRepairDataTask(v.Pool, clock)}, "test", clock, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(r.system); err != nil {
		t.Fatal(err)
	}
	r.engine = engine
	return r
}

func (r *dealReview) preview(t *testing.T, member ids.UUID) (datatask.ReviewRequest, []homeRepairTaskRef) {
	t.Helper()
	scope := activities.OwedReviewScope{IDs: []ids.UUID{ids.MustParse(r.note)}}
	review, err := r.pass.previewHomeRepairDeals(r.operator, member, ids.Nil, scope, 25, r.pass.now(), reviewConfiguration{Name: "core", Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	var reviewed homeRepairScope
	if err := json.Unmarshal(review.Scope, &reviewed); err != nil {
		t.Fatal(err)
	}
	return review, reviewed.Tasks
}

func (r *dealReview) activate(t *testing.T, review datatask.ReviewRequest) error {
	t.Helper()
	if err := r.engine.Activate(r.operator, homeRepairTaskID, "reviewed_tasks", 1, review); err != nil {
		return err
	}
	_, err := r.engine.Execute(r.system)
	return err
}

func TestAReviewedDealRerunWritesTheCloseDateAndProbabilityAndProposesTheAmount(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	review, tasks := r.preview(t, r.Rep1)
	if review.PreviewToken == "" || len(tasks) != 1 || tasks[0].Action != repairCorrectDeal || tasks[0].Reason != reasonDealCorrections {
		t.Fatalf("review %q tasks %+v, want one correction", review.PreviewToken, tasks)
	}
	applies := map[string]bool{}
	for _, c := range *dealCorrectionsWire(tasks[0]) {
		applies[string(c.Correction)] = c.Applies
	}
	if !applies["deal_close_date"] || !applies["deal_probability"] || applies["deal_amount"] {
		t.Fatalf("corrections %v: the money must wait for the owner", applies)
	}
	if got := r.field(t, "expected_close_date"); got != "" {
		t.Fatalf("a preview wrote the close date %q", got)
	}
	if err := r.activate(t, review); err != nil {
		t.Fatal(err)
	}
	if got := r.field(t, "expected_close_date"); got != r.lane.date {
		t.Fatalf("close date %q, want %s", got, r.lane.date)
	}
	if got := r.field(t, "win_probability_set_by"); got != "margince" {
		t.Fatalf("probability set by %q, want margince", got)
	}
	if got := r.field(t, "amount_minor"); got != "4000000" {
		t.Fatalf("amount %s: the review must not write money", got)
	}
	var proposal deals.DealChangeProposal
	card := r.WsScalar(t, `SELECT id::text FROM approval WHERE kind = $1 AND target_entity_id = $2 AND status = 'pending'`, deals.DealChangeProposalKind, r.deal)
	raw := r.WsScalar(t, `SELECT proposed_change::text FROM approval WHERE id = $1`, card)
	if err := json.Unmarshal([]byte(raw), &proposal); err != nil || proposal.Change != deals.DealChangeAmount || proposal.AmountMinor == nil {
		t.Fatalf("the amount card %q: %v", raw, err)
	}
	svc := approvals.NewService(r.DB()).WithEffectActor(NewApprovalEffectActor(r.DB()))
	dealchange.Register(svc, deals.NewStore(r.DB(), DealsInstallation()))
	if _, err := svc.Decide(r.operator, ids.From[ids.ApprovalKind](ids.MustParse(card)), true, nil); err != nil {
		t.Fatalf("approving the amount card: %v", err)
	}
	if got := r.field(t, "amount_minor"); got != strconv.FormatInt(*proposal.AmountMinor, 10) {
		t.Fatalf("amount %s after approval, want %d", got, *proposal.AmountMinor)
	}
}

// writesNothing reports that no planned correction would be written; money and stage only wait for the owner.
func writesNothing(tasks []homeRepairTaskRef) bool {
	for _, task := range tasks {
		if task.Action == repairCorrectDeal && task.Reason != reasonDealOwnerOnly {
			return false
		}
		if shown := dealCorrectionsWire(task); shown != nil {
			for _, c := range *shown {
				if c.Applies {
					return false
				}
			}
		}
	}
	return true
}

func TestAReviewedDealRerunKeepsWhatAMemberSetOrCleared(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	date, probability := r.now.AddDate(0, 5, 0), 33
	id := ids.From[ids.DealKind](r.deal)
	if _, err := r.Deals.UpdateDeal(r.Admin(), id, deals.UpdateDealInput{ExpectedClose: &date, WinProbability: &probability}); err != nil {
		t.Fatal(err)
	}
	review, tasks := r.preview(t, r.Rep1)
	if len(tasks) != 1 || !writesNothing(tasks) {
		t.Fatalf("a member's values were not protected: %+v", tasks)
	}
	if err := r.activate(t, review); err != nil {
		t.Fatal(err)
	}
	if got := r.field(t, "expected_close_date"); got != date.Format("2006-01-02") {
		t.Fatalf("close date %q: the review overwrote a member's value", got)
	}
	// Clearing a field is a member's decision too, and it stays theirs.
	if _, err := r.Deals.UpdateDeal(r.Admin(), id, deals.UpdateDealInput{Clear: []string{"expected_close_date", "win_probability"}}); err != nil {
		t.Fatal(err)
	}
	if _, tasks := r.preview(t, r.Rep1); len(tasks) != 1 || !writesNothing(tasks) {
		t.Fatalf("a member's clear was not protected: %+v", tasks)
	}
}

func TestAReviewedDealRerunKeepsAProbabilityAnotherOwnersAgentWrote(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	r.run(t)
	if got := r.field(t, "win_probability_set_by"); got != "margince" {
		t.Fatalf("probability set by %q, want the nightly reading's value", got)
	}
	protected := func(member ids.UUID) bool {
		var facts dealReviewFacts
		err := database.WithTx(r.Admin(), r.Pool, func(tx pgx.Tx) error {
			var err error
			facts, err = readDealReviewFactsTx(r.Admin(), tx, r.deal, member, dealVerdictRead{})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return facts.ProbabilityHuman
	}
	if protected(r.Rep1) {
		t.Error("the owner's own agent value was protected from the owner")
	}
	if !protected(r.Rep2) {
		t.Error("a value another owner's agent wrote was open to a different owner")
	}
	// After a reassignment the new owner's review keeps the old owner's agent value, through activation too.
	r.WsExec(t, `UPDATE deal SET owner_id = @other WHERE id = @id`, pgx.NamedArgs{"id": r.deal, "other": r.Rep2})
	review, tasks := r.preview(t, r.Rep2)
	for _, task := range tasks {
		for _, c := range derefCorrections(dealCorrectionsWire(task)) {
			if c.Applies && c.Correction == identityapi.HomeRepairCorrectionCorrection(deals.VerdictProbabilityCorrection) {
				t.Fatalf("the new owner's review would rewrite the old owner's agent probability: %+v", task)
			}
		}
	}
	t.Logf("activation after the reassignment: %v", r.activate(t, review))
	if got := r.field(t, "win_probability_set_by"); got != "margince" {
		t.Fatalf("probability set by %q after the new owner's review, want it untouched", got)
	}
}

func derefCorrections(shown *[]identityapi.HomeRepairCorrection) []identityapi.HomeRepairCorrection {
	if shown == nil {
		return nil
	}
	return *shown
}

func TestAReviewedDealRerunReadsOnlyTheMembersOwnDeals(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	if review, tasks := r.preview(t, r.Rep2); len(tasks) != 0 || review.PreviewToken != "" {
		t.Fatalf("a colleague's review read the deal: %+v", tasks)
	}
}

func TestAReviewedDealRerunRefusesADealChangedSinceThePreview(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	review, _ := r.preview(t, r.Rep1)
	amount := int64(5_000_000)
	if _, err := r.Deals.UpdateDeal(r.Admin(), ids.From[ids.DealKind](r.deal), deals.UpdateDealInput{AmountMinor: &amount}); err != nil {
		t.Fatal(err)
	}
	if err := r.activate(t, review); err == nil {
		if got := r.field(t, "expected_close_date"); got != "" {
			t.Fatalf("a stale review wrote the close date %q", got)
		}
	}
}

func TestAReviewedDealRerunWithNothingToChangeLeavesTheDealCurrent(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	r.pass.brain = replyReviewBrain{text: `{"actions":[]}`}
	review, tasks := r.preview(t, r.Rep1)
	if len(tasks) != 1 || tasks[0].Action != repairLeaveCurrent || tasks[0].Reason != reasonDealCurrent || tasks[0].Plan != "" {
		t.Fatalf("tasks %+v, want the deal left current", tasks)
	}
	if err := r.activate(t, review); err != nil {
		t.Fatal(err)
	}
	if got := r.field(t, "expected_close_date"); got != "" {
		t.Fatalf("close date %q written with nothing to change", got)
	}
}

func TestAReviewedDealRerunSaysWhenTheAnswerCannotBeRead(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	r.pass.brain = replyReviewBrain{text: `not json`}
	if _, tasks := r.preview(t, r.Rep1); len(tasks) != 1 || tasks[0].Reason != reasonClassificationUncertain {
		t.Fatalf("tasks %+v, want an unreadable answer named", tasks)
	}
	r.pass.brain = nil
	if _, tasks := r.preview(t, r.Rep1); len(tasks) != 1 || tasks[0].Reason != reasonNotAttempted {
		t.Fatalf("tasks %+v, want no model named", tasks)
	}
}

func TestAReviewedDealRerunWritesNothingToADealThatLeftTheOwnersOpenHands(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"archived":   `UPDATE deal SET archived_at = now() WHERE id = @id`,
		"held":       `UPDATE deal SET legal_hold = true WHERE id = @id`,
		"reassigned": `UPDATE deal SET owner_id = @other WHERE id = @id`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := setupDealReview(t)
			review, _ := r.preview(t, r.Rep1)
			r.WsExec(t, change, pgx.NamedArgs{"id": r.deal, "other": r.Rep2})
			t.Logf("activation of a deal that was %s: %v", name, r.activate(t, review))
			if got := r.field(t, "expected_close_date"); got != "" {
				t.Fatalf("a deal that was %s received the close date %q", name, got)
			}
		})
	}
}

// putCards stages the plan's proposals for the fixture deal as its owner's agent.
func (r *dealReview) putCards(t *testing.T, plan reviewedDealPlan, switched map[string]bool) bool {
	t.Helper()
	var staged bool
	err := database.WithTx(r.operator, r.Pool, func(tx pgx.Tx) error {
		var err error
		staged, err = stageDealProposals(r.operator, tx, r.pass, r.Rep1, r.deal, plan, switched)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return staged
}

func (r *dealReview) cardService() *approvals.Service {
	svc := NewApprovalsService(r.DB())
	dealchange.Register(svc, deals.NewStore(r.DB(), DealsInstallation()))
	return svc
}

func (r *dealReview) pendingCard(t *testing.T) ids.ApprovalID {
	t.Helper()
	return ids.From[ids.ApprovalKind](ids.MustParse(r.WsScalar(t,
		`SELECT id::text FROM approval WHERE kind = $1 AND target_entity_id = $2 AND status = 'pending' ORDER BY created_at DESC LIMIT 1`,
		deals.DealChangeProposalKind, r.deal)))
}

func TestAStageCardMovesTheDealOnlyWhenTheOwnerApproves(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	later, err := r.Deals.CreateStage(r.Admin(), deals.CreateStageInput{PipelineID: r.pipeline, Name: "Verbal yes", Position: 9, Semantic: string(deals.SemanticOpen)})
	if err != nil {
		t.Fatal(err)
	}
	plan := reviewedDealPlan{Proposed: []dealProposal{{Correction: deals.VerdictStageMoveCorrection, Value: "Verbal yes", ToStageID: ids.UUID(later.Id).String()}}}
	switched := map[string]bool{deals.VerdictStageMoveCorrection: true}
	if r.putCards(t, plan, map[string]bool{}) {
		t.Fatal("a stage move the owner's switch does not leave on was put")
	}
	if !r.putCards(t, plan, switched) {
		t.Fatal("no card was put for the stage move")
	}
	if got := r.field(t, "stage_id"); got != r.stage.String() {
		t.Fatalf("raising the card moved the deal to %s", got)
	}
	if _, err := r.cardService().Decide(r.operator, r.pendingCard(t), true, nil); err != nil {
		t.Fatalf("approving the stage card: %v", err)
	}
	if got := r.field(t, "stage_id"); got != ids.UUID(later.Id).String() {
		t.Fatalf("stage %s after approval, want %s", got, ids.UUID(later.Id))
	}
}

func TestADeclinedAmountIsNotAskedAgainButAnotherCurrencyIs(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	amount := int64(1200)
	card := func(currency string) reviewedDealPlan {
		return reviewedDealPlan{Proposed: []dealProposal{{Correction: deals.VerdictAmountCorrection, Value: "12.00", AmountMinor: &amount, Currency: currency, Basis: "The buyer quoted it"}}}
	}
	switched := map[string]bool{deals.VerdictAmountCorrection: true}
	if !r.putCards(t, card("EUR"), switched) {
		t.Fatal("no card was put for the amount")
	}
	if _, err := r.cardService().Decide(r.operator, r.pendingCard(t), false, nil); err != nil {
		t.Fatalf("declining the amount card: %v", err)
	}
	if r.putCards(t, card("EUR"), switched) {
		t.Fatal("a declined amount was asked again")
	}
	if !r.putCards(t, card("USD"), switched) {
		t.Fatal("the same number in another currency was treated as the declined change")
	}
	if got := r.field(t, "amount_minor"); got != "4000000" {
		t.Fatalf("amount %s: a declined or waiting card wrote money", got)
	}
}

func TestAStageCardForADealAlreadyOnThatStageMovesNothing(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	later, err := r.Deals.CreateStage(r.Admin(), deals.CreateStageInput{PipelineID: r.pipeline, Name: "Verbal yes", Position: 9, Semantic: string(deals.SemanticOpen)})
	if err != nil {
		t.Fatal(err)
	}
	plan := reviewedDealPlan{Proposed: []dealProposal{{Correction: deals.VerdictStageMoveCorrection, Value: "Verbal yes", ToStageID: ids.UUID(later.Id).String()}}}
	if !r.putCards(t, plan, map[string]bool{deals.VerdictStageMoveCorrection: true}) {
		t.Fatal("no card was put for the stage move")
	}
	// A hand edit that leaves the version alone still makes the move a no-op.
	r.WsExec(t, `UPDATE deal SET stage_id = $2 WHERE id = $1`, r.deal, ids.UUID(later.Id))
	if _, err := r.cardService().Decide(r.operator, r.pendingCard(t), true, nil); err == nil {
		t.Log("the card was decided; the deal must stay where it is")
	}
	if got := r.field(t, "stage_id"); got != ids.UUID(later.Id).String() {
		t.Fatalf("stage %s, want the stage the member chose", got)
	}
}

func TestAnAmountCardNamingTheCurrencyWritesBoth(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	amount := int64(1200)
	plan := reviewedDealPlan{Proposed: []dealProposal{{Correction: deals.VerdictAmountCorrection, Value: "12.00 EUR", AmountMinor: &amount, Currency: "EUR"}}}
	if !r.putCards(t, plan, map[string]bool{deals.VerdictAmountCorrection: true}) {
		t.Fatal("no card was put for the amount")
	}
	if _, err := r.cardService().Decide(r.operator, r.pendingCard(t), true, nil); err != nil {
		t.Fatalf("approving the amount card: %v", err)
	}
	if got := r.field(t, "amount_minor"); got != "1200" {
		t.Fatalf("amount %s after approval, want 1200", got)
	}
}

func TestAReviewedDealCorrectionRollsBackWithItsDataTaskBatch(t *testing.T) {
	t.Parallel()
	r := setupDealReview(t)
	_, tasks := r.preview(t, r.Rep1)
	if len(tasks) != 1 || tasks[0].Action != repairCorrectDeal {
		t.Fatalf("tasks %+v, want one correction", tasks)
	}
	failed := errors.New("a later item in the batch failed")
	err := InstallationDB(r.Pool).Tx(r.operator, func(tx pgx.Tx) error {
		wrote, err := applyHomeRepairDeal(r.operator, tx, r.Pool, tasks[0], datatask.Activation{RuleVersion: "test"}, ids.NewV7())
		if err != nil || !wrote {
			t.Fatalf("wrote=%v err=%v, want the correction written", wrote, err)
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("batch error %v", err)
	}
	if got := r.field(t, "expected_close_date") + "/" + r.field(t, "win_probability_override") + "/" + r.field(t, "win_probability_set_by"); got != "//" {
		t.Fatalf("correction %q survived the batch rollback", got)
	}
}
