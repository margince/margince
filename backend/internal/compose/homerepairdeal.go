// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// A reviewed deal re-run asks the deal verdict again for the open deals the
// acting member's own imported mail is filed on, each deal once. It applies a
// close date or probability only where the stored value is untouched machine
// output. Amount and stage changes become approval cards for the owner, and
// only for corrections the owner's switches leave on.

const repairCorrectDeal homeRepairAction = "apply_deal_corrections"

const (
	reasonDealCorrections = "deal_corrections_ready"
	reasonDealCurrent     = "deal_verdict_current"
	reasonDealSwitchedOff = "deal_switched_off"
	reasonDealNoEvidence  = "deal_no_evidence"
	reasonDealOwnerOnly   = "deal_money_or_stage_left_to_owner"
	reasonDealProtected   = "human_changed_or_provenance_missing"
	reasonNotAttempted    = "classification_not_attempted"
)

// reviewedDealPlan is what a deal item would do. It stays in the reviewed scope,
// so activation writes what was shown and never asks the model again.
type reviewedDealPlan struct {
	Seen     deals.VerdictValues `json:"seen"`
	Changes  []dealPlanChange    `json:"changes,omitempty"`
	Proposed []dealProposal      `json:"proposed,omitempty"`
	// Scopes lets activation ask whether the deals weighed are still the same.
	Scopes map[string]string `json:"scopes,omitempty"`
}

// dealPlanChange is one close date or probability change to write.
type dealPlanChange struct {
	Correction    string    `json:"correction"`
	CloseDate     string    `json:"close_date,omitempty"`
	Probability   int       `json:"probability,omitempty"`
	Basis         string    `json:"basis"`
	QuotedWords   string    `json:"quoted_words,omitempty"`
	Cited         []string  `json:"cited"`
	QuotedIn      []string  `json:"quoted_in,omitempty"`
	NewestCitedAt time.Time `json:"newest_cited_at"`
}

// dealProposal is an amount or stage change the review shows and activation
// puts to the owner as an approval card; it is never written directly.
type dealProposal struct {
	Correction  string `json:"correction"`
	Value       string `json:"value"`
	Basis       string `json:"basis,omitempty"`
	AmountMinor *int64 `json:"amount_minor,omitempty"`
	// Currency is set only when the deal has none.
	Currency  string `json:"currency,omitempty"`
	ToStageID string `json:"to_stage_id,omitempty"`
}

// dealReviewFacts is what a deal's stored state allows, read in one transaction.
type dealReviewFacts struct {
	Version  int64
	Snapshot string
	Seen     deals.VerdictValues
	// CloseDateHuman and ProbabilityHuman say the stored value is not untouched
	// machine output: a member wrote it, or nothing proves a machine did.
	CloseDateHuman, ProbabilityHuman bool
}

// dealOutcome is what asking about one deal came to. Reason is set when no
// usable answer came back.
type dealOutcome struct {
	Reason    string
	Decisions []dealverdict.Decision
	// Scopes names, per judged activity, the deals its words were weighed against.
	Scopes map[string]string
}

// planDealDecisions sorts the model's corrections into what the run writes and
// what it only shows. protected reports a write held back by human-owned state.
func planDealDecisions(f dealReviewFacts, decisions []dealverdict.Decision) (reviewedDealPlan, bool) {
	plan := reviewedDealPlan{Seen: f.Seen}
	protected := false
	for _, d := range decisions {
		if d.Change == nil || d.Outcome != dealverdict.OutcomeApply {
			continue
		}
		switch d.Change.Correction {
		case deals.VerdictCloseDateCorrection, deals.VerdictProbabilityCorrection:
			if f.protects(d.Change.Correction) {
				protected = true
				continue
			}
			plan.Changes = append(plan.Changes, planChangeOf(*d.Change))
		default:
			plan.Proposed = append(plan.Proposed, proposalOf(*d.Change, f.Seen))
		}
	}
	return plan, protected
}

// protects reports whether a member or an unknown writer owns the field a correction would change.
func (f dealReviewFacts) protects(correction string) bool {
	return (correction == deals.VerdictCloseDateCorrection && f.CloseDateHuman) ||
		(correction == deals.VerdictProbabilityCorrection && f.ProbabilityHuman)
}

// maxDealPlanLength is the longest encoded plan the review contract carries.
const maxDealPlanLength = 16384

func homeRepairDealRef(id ids.UUID, f dealReviewFacts, o dealOutcome) homeRepairTaskRef {
	item := homeRepairTaskRef{Source: repairSourceDeal, ID: id, Version: f.Version, Snapshot: f.Snapshot, Action: repairHumanReview, Reason: o.Reason}
	switch o.Reason {
	case "":
	case reasonDealSwitchedOff, reasonDealNoEvidence:
		item.Action = repairLeaveCurrent
		return item
	default:
		return item
	}
	plan, protected := planDealDecisions(f, o.Decisions)
	plan.Scopes = o.Scopes
	switch {
	case len(plan.Changes) > 0:
		item.Action, item.Reason = repairCorrectDeal, reasonDealCorrections
	case len(plan.Proposed) > 0:
		item.Action, item.Reason = repairCorrectDeal, reasonDealOwnerOnly
	case protected:
		item.Reason = reasonDealProtected
	default:
		item.Action, item.Reason = repairLeaveCurrent, reasonDealCurrent
		return item
	}
	if len(plan.Changes)+len(plan.Proposed) == 0 {
		return item
	}
	encoded, err := json.Marshal(plan)
	if err != nil || len(encoded) > maxDealPlanLength {
		item.Action, item.Reason = repairHumanReview, reasonClassificationUncertain
		return item
	}
	item.Plan = string(encoded)
	return item
}

func planChangeOf(change deals.VerdictChange) dealPlanChange {
	out := dealPlanChange{Correction: change.Correction, Cited: change.Cited(), NewestCitedAt: change.NewestCitedAt}
	out.Basis, _ = change.Evidence["basis"].(string)
	out.QuotedWords, _ = change.Evidence[deals.QuotedWordsEvidenceKey].(string)
	out.QuotedIn, _ = change.Evidence[deals.QuotedActivitiesEvidenceKey].([]string)
	if change.Correction == deals.VerdictCloseDateCorrection {
		out.CloseDate = change.CloseDate.Format(time.DateOnly)
	} else {
		out.Probability = change.Probability
	}
	return out
}

func proposalOf(change deals.VerdictChange, seen deals.VerdictValues) dealProposal {
	basis, _ := change.Evidence["basis"].(string)
	if change.Correction == deals.VerdictStageMoveCorrection {
		return dealProposal{Correction: change.Correction, Value: fmt.Sprint(change.Evidence["to_stage"]), Basis: basis, ToStageID: change.ToStageID.String()}
	}
	currency := change.Currency
	if seen.Currency != nil {
		currency = *seen.Currency
	}
	amount := change.AmountMinor
	return dealProposal{Correction: change.Correction, Value: values.MajorUnits(amount, currency) + " " + currency, Basis: basis, AmountMinor: &amount, Currency: change.Currency}
}

// changeFor rebuilds the approval payload this proposal stands for.
func (p dealProposal) changeFor(deal ids.UUID) (deals.DealChangeProposal, error) {
	change := deals.DealChangeProposal{DealID: deal, Basis: p.Basis}
	if p.Correction == deals.VerdictStageMoveCorrection {
		stage, err := ids.Parse(p.ToStageID)
		if err != nil {
			return change, apperrors.ErrInvalidArgument
		}
		change.Change, change.ToStageID = deals.DealChangeStage, &stage
		return change, nil
	}
	if p.AmountMinor == nil {
		return change, apperrors.ErrInvalidArgument
	}
	change.Change, change.AmountMinor, change.Currency = deals.DealChangeAmount, p.AmountMinor, p.Currency
	return change, nil
}

// verdictChange rebuilds the change the verdict writer takes.
func (c dealPlanChange) verdictChange() (deals.VerdictChange, error) {
	change := deals.VerdictChange{
		Correction: c.Correction, Probability: c.Probability, NewestCitedAt: c.NewestCitedAt,
		Evidence: map[string]any{"basis": c.Basis, deals.CitedActivitiesEvidenceKey: c.Cited},
	}
	if c.QuotedWords != "" {
		change.Evidence[deals.QuotedWordsEvidenceKey] = c.QuotedWords
	}
	if len(c.QuotedIn) > 0 {
		change.Evidence[deals.QuotedActivitiesEvidenceKey] = c.QuotedIn
	}
	if c.CloseDate != "" {
		date, err := time.Parse(time.DateOnly, c.CloseDate)
		if err != nil {
			return change, apperrors.ErrInvalidArgument
		}
		change.CloseDate = date
	}
	return change, nil
}

func (p dealVerdictPass) previewHomeRepairDeals(
	ctx context.Context, member ids.UUID, after ids.UUID, scope activities.OwedReviewScope, limit int, asOf time.Time, config reviewConfiguration,
) (datatask.ReviewRequest, error) {
	if limit < 1 || limit > 1000 {
		return datatask.ReviewRequest{}, apperrors.ErrInvalidArgument
	}
	var picked []ids.UUID
	var switched map[string]bool
	night := verdictNight{at: p.now(), lang: identity.BaseLanguageForPrompt(ctx, p.pool)}
	err := InstallationDB(p.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if picked, err = reviewedDealIDsTx(ctx, tx, member, after, scope, min(limit, 25)); err != nil {
			return err
		}
		if night.today, err = installationToday(ctx, tx, night.at); err != nil {
			return err
		}
		switched, err = ownerVerdictSwitches(ctx, tx, member)
		return err
	})
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	reviewed := homeRepairScope{Tasks: make([]homeRepairTaskRef, 0, len(picked)), Configuration: &config}
	paused := false
	for _, id := range picked {
		ref, stop, err := p.previewDeal(ctx, id, member, switched, night, paused)
		if err != nil {
			return datatask.ReviewRequest{}, err
		}
		paused = paused || stop
		reviewed.Tasks = append(reviewed.Tasks, ref)
	}
	review, err := homeRepairReview(reviewed, asOf)
	if err != nil || len(reviewed.Tasks) == 0 {
		return review, err
	}
	err = InstallationDB(p.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		review.PreviewToken, err = datatask.SealReviewTx(ctx, tx, homeRepairTaskID, review, p.now())
		return err
	})
	return review, err
}

// previewDeal reads one deal and asks the model about it. stop reports that
// the budget or an unbound lane ended the preview; later deals stay unattempted.
func (p dealVerdictPass) previewDeal(
	ctx context.Context, id, member ids.UUID, switched map[string]bool, night verdictNight, paused bool,
) (homeRepairTaskRef, bool, error) {
	var read dealVerdictRead
	var facts dealReviewFacts
	err := InstallationDB(p.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if read, err = readDealVerdict(ctx, tx, id, nil, night.today, night.at); err != nil {
			return err
		}
		facts, err = readDealReviewFactsTx(ctx, tx, id, member, read)
		return err
	})
	if err != nil {
		return homeRepairTaskRef{}, false, err
	}
	read.state.SwitchedOn = switched
	ref := func(o dealOutcome) homeRepairTaskRef { return homeRepairDealRef(id, facts, o) }
	switch {
	case !anySwitchOn(switched):
		return ref(dealOutcome{Reason: reasonDealSwitchedOff}), false, nil
	case len(read.in.Activities) == 0:
		return ref(dealOutcome{Reason: reasonDealNoEvidence}), false, nil
	case paused || p.brain == nil:
		return ref(dealOutcome{Reason: reasonNotAttempted}), false, nil
	}
	about := ai.WithSubject(ctx, ids.From[ids.DealKind](id).Ref(), "")
	resp, askErr := ai.Ask(about, p.brain, dealverdict.Request(read.in, night.lang), dealverdict.Validator(read.in))
	if reason, stop, hard := dealAskReason(ctx, askErr); reason != "" || hard != nil {
		return ref(dealOutcome{Reason: reason}), stop, hard
	}
	payload, reason := parseDealAnswer(resp.Text, read.in)
	if reason != "" {
		return ref(dealOutcome{Reason: reason}), false, nil
	}
	decisions, judged, err := p.decide(ctx, id, read, payload, night.at)
	if reason, stop, hard := dealAskReason(ctx, err); reason != "" || hard != nil {
		return ref(dealOutcome{Reason: reason}), stop, hard
	}
	return ref(dealOutcome{Decisions: decisions, Scopes: judged}), false, nil
}

// parseDealAnswer reads the model's answer; an unreadable one is the deal's own reason.
func parseDealAnswer(text string, in dealverdict.Input) (dealverdict.Payload, string) {
	payload, err := dealverdict.Parse(text, in)
	if err != nil {
		return dealverdict.Payload{}, reasonClassificationUncertain
	}
	return payload, ""
}

// dealAskReason turns a failed model call into the deal's own reason. A failure
// the models do not own comes back as hard, so it reaches the caller.
func dealAskReason(ctx context.Context, err error) (reason string, stop bool, hard error) {
	switch {
	case err == nil:
		return "", false, nil
	case sweepPaused(err):
		return reasonNotAttempted, true, nil
	case declinedByTheModels(err) || modelFault(ctx, err):
		return reasonClassificationDeclined, false, nil
	}
	return "", false, err
}

// reviewedDealIDsTx lists the open deals of the member that their own
// imported, readable mail is filed on. Chosen mail narrows by id or time.
func reviewedDealIDsTx(ctx context.Context, tx pgx.Tx, member, after ids.UUID, scope activities.OwedReviewScope, limit int) ([]ids.UUID, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{}
	arg := func(value any) int { args = append(args, value); return len(args) }
	gate, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	memberArg, afterArg, idsArg := arg(member), arg(after), arg(scope.IDs)
	fromArg, toArg, limitArg := arg(scope.From), arg(scope.To), arg(limit)
	query := fmt.Sprintf(`SELECT d.id FROM deal d
 WHERE d.status = 'open' AND d.archived_at IS NULL AND NOT d.legal_hold AND d.owner_id = $%[1]d AND d.id > $%[2]d
   AND EXISTS (SELECT 1 FROM activity_link l JOIN activity a ON a.id = l.activity_id
                 JOIN capture_import ci ON ci.activity_id = a.id AND ci.user_id = $%[1]d
                WHERE l.deal_id = d.id AND a.kind = 'email' AND a.archived_at IS NULL
                  AND (%[3]s) AND NOT %[4]s
                  AND (coalesce(cardinality($%[5]d::uuid[]), 0) = 0 OR a.id = ANY($%[5]d::uuid[]))
                  AND ($%[6]d::timestamptz IS NULL OR %[9]s)
                  AND ($%[7]d::timestamptz IS NULL OR %[10]s))
 ORDER BY d.id LIMIT $%[8]d`, memberArg, afterArg, gate, auth.ActivityRestrictedSQL("a.id"), idsArg, fromArg, toArg, limitArg,
		occurredday.FromSQL("a", fmt.Sprintf("$%d::timestamptz", fromArg)), occurredday.BeforeSQL("a", fmt.Sprintf("$%d::timestamptz", toArg)))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// readDealReviewFactsTx reads the version and what protects each field. The
// last audit row that wrote a field decides: a member's protects it, even when
// they cleared the field. With no row at all, an empty field is unprotected.
// A probability Margince wrote is open only when it wrote it for member.
func readDealReviewFactsTx(ctx context.Context, tx pgx.Tx, id, member ids.UUID, read dealVerdictRead) (dealReviewFacts, error) {
	facts := dealReviewFacts{Snapshot: read.checksum, Seen: read.state.Seen}
	err := tx.QueryRow(ctx, dealProtectionSQL(), id, string(deals.SourceMargince), member).
		Scan(&facts.Version, &facts.CloseDateHuman, &facts.ProbabilityHuman)
	if err != nil {
		return facts, fmt.Errorf("compose: reading what protects a deal's fields: %w", err)
	}
	// A marked date is a human's only where they put it back with Undo.
	who, provisional, err := deals.ReadCloseDateProvenance(ctx, tx, ids.From[ids.DealKind](id))
	if err != nil {
		return facts, err
	}
	facts.CloseDateHuman = facts.CloseDateHuman || (provisional && who == deals.CloseDateHumanEntered)
	return facts, nil
}

func (h dataTaskHandlers) previewDeals(ctx context.Context, after ids.UUID, scope activities.OwedReviewScope, limit int) (datatask.ReviewRequest, error) {
	member, err := actingMember(ctx)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	config, err := h.configurationFor(ctx, ai.TaskDealVerdict)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	pass := newDealVerdictPass(h.pool, h.dealBrain, h.replyBrain, slog.Default())
	pass.now = func() time.Time { return h.now().UTC() }
	return pass.previewHomeRepairDeals(ctx, member, after, scope, limit, h.now(), config)
}

// configurationHolds refuses a reviewed page whose configuration is no longer
// the one the acting member is under.
func (h dataTaskHandlers) configurationHolds(ctx context.Context, review identityapi.HomeRepairReview) error {
	if review.Configuration == nil {
		return nil
	}
	current, err := h.configurationFor(ctx, ai.TaskDealVerdict)
	if err != nil {
		return err
	}
	if current.Name != review.Configuration.Name || current.Version != review.Configuration.Version {
		return apperrors.ErrConflict
	}
	return nil
}

// dealCorrectionsWire lists what a deal item would write and what it only shows.
func dealCorrectionsWire(task homeRepairTaskRef) *[]identityapi.HomeRepairCorrection {
	if task.Source != repairSourceDeal || task.Plan == "" {
		return nil
	}
	var plan reviewedDealPlan
	if json.Unmarshal([]byte(task.Plan), &plan) != nil {
		return nil
	}
	out := make([]identityapi.HomeRepairCorrection, 0, len(plan.Changes)+len(plan.Proposed))
	for _, change := range plan.Changes {
		value := change.CloseDate
		if change.Correction == deals.VerdictProbabilityCorrection {
			value = strconv.Itoa(change.Probability)
		}
		out = append(out, identityapi.HomeRepairCorrection{Correction: identityapi.HomeRepairCorrectionCorrection(change.Correction), Value: value, Applies: true})
	}
	for _, proposal := range plan.Proposed {
		out = append(out, identityapi.HomeRepairCorrection{Correction: identityapi.HomeRepairCorrectionCorrection(proposal.Correction), Value: proposal.Value})
	}
	return &out
}

// dealProtectionSQL selects the deal's version and whether a member or an
// unknown writer owns its close date and its win probability. The last audit
// row that wrote a field decides, so a member's clear stays protected even when
// the provisional flag is still set. An unknown answer counts as protected.
func dealProtectionSQL() string {
	lastWriter := func(field, selected string) string {
		return `(SELECT ` + selected + ` FROM audit_log w WHERE w.entity_type = 'deal' AND w.entity_id = d.id
		          AND w.after ? '` + field + `' ORDER BY w.occurred_at DESC, w.id DESC LIMIT 1)`
	}
	closeDate := lastWriter("expected_close_date", storekit.AuditForAUser("w"))
	probability := lastWriter("win_probability_set_by", storekit.AuditForAUser("w"))
	writtenForMember := lastWriter("win_probability_set_by", "w.actor_type = 'agent' AND w.on_behalf_of = $3")
	return `SELECT d.version,
		       coalesce(CASE WHEN ` + closeDate + ` IS NULL THEN d.expected_close_date IS NOT NULL AND NOT d.close_date_provisional
		                     ELSE ` + closeDate + ` AND (d.expected_close_date IS NULL OR NOT d.close_date_provisional) END, true),
		       NOT coalesce((d.win_probability_set_by IS NOT DISTINCT FROM $2 AND ` + writtenForMember + `)
		                    OR (d.win_probability_set_by IS NULL AND NOT coalesce(` + probability + `, false)), false)
		  FROM deal d WHERE d.id = $1`
}
