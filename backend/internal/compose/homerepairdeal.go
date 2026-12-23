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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
// acting person's own imported mail is filed on, each deal once. It applies a
// close date or probability only where the stored value is untouched machine
// output. Amount and stage changes are shown and never written: the nightly
// reading decides them under the owner's own switches.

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
}

// dealPlanChange is one close date or probability change to write.
type dealPlanChange struct {
	Correction    string    `json:"correction"`
	CloseDate     string    `json:"close_date,omitempty"`
	Probability   int       `json:"probability,omitempty"`
	Basis         string    `json:"basis"`
	QuotedWords   string    `json:"quoted_words,omitempty"`
	Cited         []string  `json:"cited"`
	NewestCitedAt time.Time `json:"newest_cited_at"`
}

// dealProposal is a change the review shows and does not write.
type dealProposal struct {
	Correction string `json:"correction"`
	Value      string `json:"value"`
}

// dealReviewFacts is what a deal's stored state allows, read in one transaction.
type dealReviewFacts struct {
	Version  int64
	Snapshot string
	Seen     deals.VerdictValues
	// CloseDateHuman and ProbabilityHuman say the stored value is not untouched
	// machine output: a person wrote it, or nothing proves a machine did.
	CloseDateHuman, ProbabilityHuman bool
}

// dealOutcome is what asking about one deal came to. Reason is set when no
// usable answer came back.
type dealOutcome struct {
	Reason    string
	Decisions []dealverdict.Decision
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
		switch {
		case d.Change.Correction == deals.VerdictCloseDateCorrection || d.Change.Correction == deals.VerdictProbabilityCorrection:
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

// protects reports whether a person or an unknown writer owns the field a correction would change.
func (f dealReviewFacts) protects(correction string) bool {
	return (correction == deals.VerdictCloseDateCorrection && f.CloseDateHuman) ||
		(correction == deals.VerdictProbabilityCorrection && f.ProbabilityHuman)
}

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
	switch {
	case len(plan.Changes) > 0:
		item.Action, item.Reason = repairCorrectDeal, reasonDealCorrections
	case len(plan.Proposed) > 0:
		item.Reason = reasonDealOwnerOnly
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
	if err != nil {
		item.Action, item.Reason = repairHumanReview, reasonClassificationUncertain
		return item
	}
	item.Plan = string(encoded)
	return item
}

func planChangeOf(change deals.VerdictChange) dealPlanChange {
	out := dealPlanChange{Correction: change.Correction, Cited: change.Cited(), NewestCitedAt: change.NewestCitedAt}
	out.Basis, _ = change.Evidence["basis"].(string)
	out.QuotedWords, _ = change.Evidence["quoted_words"].(string)
	if change.Correction == deals.VerdictCloseDateCorrection {
		out.CloseDate = change.CloseDate.Format(time.DateOnly)
	} else {
		out.Probability = change.Probability
	}
	return out
}

func proposalOf(change deals.VerdictChange, seen deals.VerdictValues) dealProposal {
	if change.Correction == deals.VerdictStageMoveCorrection {
		return dealProposal{Correction: change.Correction, Value: fmt.Sprint(change.Evidence["to_stage"])}
	}
	currency := change.Currency
	if seen.Currency != nil {
		currency = *seen.Currency
	}
	return dealProposal{Correction: change.Correction, Value: values.MajorUnits(change.AmountMinor, currency) + " " + currency}
}

// verdictChange rebuilds the change the verdict writer takes.
func (c dealPlanChange) verdictChange() (deals.VerdictChange, error) {
	change := deals.VerdictChange{
		Correction: c.Correction, Probability: c.Probability, NewestCitedAt: c.NewestCitedAt,
		Evidence: map[string]any{"basis": c.Basis, deals.CitedActivitiesEvidenceKey: c.Cited},
	}
	if c.QuotedWords != "" {
		change.Evidence["quoted_words"] = c.QuotedWords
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
	ctx context.Context, person ids.UUID, after ids.UUID, scope activities.OwedReviewScope, limit int, asOf time.Time, config reviewConfiguration,
) (datatask.ReviewRequest, error) {
	if limit < 1 || limit > 1000 {
		return datatask.ReviewRequest{}, apperrors.ErrInvalidArgument
	}
	var picked []ids.UUID
	var switched map[string]bool
	night := verdictNight{at: p.now(), lang: identity.BaseLanguageForPrompt(ctx, p.pool)}
	err := InstallationDB(p.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if picked, err = reviewedDealIDsTx(ctx, tx, person, after, scope, min(limit, 25)); err != nil {
			return err
		}
		if night.today, err = installationToday(ctx, tx, night.at); err != nil {
			return err
		}
		switched, err = ownerVerdictSwitches(ctx, tx, person)
		return err
	})
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	reviewed := homeRepairScope{Tasks: make([]homeRepairTaskRef, 0, len(picked)), Configuration: &config}
	paused := false
	for _, id := range picked {
		ref, stop, err := p.previewDeal(ctx, id, switched, night, paused)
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
	ctx context.Context, id ids.UUID, switched map[string]bool, night verdictNight, paused bool,
) (homeRepairTaskRef, bool, error) {
	var read dealVerdictRead
	var facts dealReviewFacts
	err := InstallationDB(p.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if read, err = readDealVerdict(ctx, tx, id, nil, night.today, night.at); err != nil {
			return err
		}
		facts, err = readDealReviewFactsTx(ctx, tx, id, read)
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
	payload, parseErr := dealverdict.Parse(resp.Text, read.in)
	if parseErr != nil {
		return ref(dealOutcome{Reason: reasonClassificationUncertain}), false, nil
	}
	decisions, err := p.decide(ctx, read, payload, night.at)
	return ref(dealOutcome{Decisions: decisions}), false, err
}

// dealAskReason turns a failed model call into the deal's own reason, or hard
// when the failure is not the models' to own and must reach the caller.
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

// reviewedDealIDsTx lists the open deals of the person that their own
// imported, readable mail is filed on. Chosen mail narrows by id or time.
func reviewedDealIDsTx(ctx context.Context, tx pgx.Tx, person, after ids.UUID, scope activities.OwedReviewScope, limit int) ([]ids.UUID, error) {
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
	personArg, afterArg, idsArg := arg(person), arg(after), arg(scope.IDs)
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
 ORDER BY d.id LIMIT $%[8]d`, personArg, afterArg, gate, auth.ActivityRestrictedSQL("a.id"), idsArg, fromArg, toArg, limitArg,
		occurredday.FromSQL("a", fmt.Sprintf("$%d::timestamptz", fromArg)), occurredday.BeforeSQL("a", fmt.Sprintf("$%d::timestamptz", toArg)))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// readDealReviewFactsTx reads the version and what protects each field. The
// last audit row that wrote a field decides: a person's or none at all
// protects it, and an estimate nobody confirmed does not.
func readDealReviewFactsTx(ctx context.Context, tx pgx.Tx, id ids.UUID, read dealVerdictRead) (dealReviewFacts, error) {
	facts := dealReviewFacts{Snapshot: read.checksum, Seen: read.state.Seen}
	lastWriterIsUser := func(field string) string {
		return `(SELECT ` + storekit.AuditForAUser("w") + ` FROM audit_log w WHERE w.entity_type = 'deal' AND w.entity_id = d.id
		          AND w.after ? '` + field + `' ORDER BY w.occurred_at DESC, w.id DESC LIMIT 1)`
	}
	err := tx.QueryRow(ctx, `
		SELECT d.version,
		       NOT (d.expected_close_date IS NULL OR d.close_date_provisional OR coalesce(NOT `+lastWriterIsUser("expected_close_date")+`, false)),
		       NOT (d.win_probability_set_by IS NULL OR d.win_probability_set_by = $2)
		  FROM deal d WHERE d.id = $1`, id, string(deals.SourceMargince)).
		Scan(&facts.Version, &facts.CloseDateHuman, &facts.ProbabilityHuman)
	if err != nil {
		return facts, fmt.Errorf("compose: reading what protects a deal's fields: %w", err)
	}
	return facts, nil
}

// checkOwnedOpenDealTx returns the deal's checksum once it is the person's, open, unheld and unchanged since the review.
func checkOwnedOpenDealTx(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef, person ids.UUID) (string, error) {
	var owner *ids.UUID
	var status, checksum string
	var hold bool
	err := tx.QueryRow(ctx, `SELECT d.owner_id, d.status, d.legal_hold, `+dealVerdictChecksumSQL()+` FROM deal d WHERE d.id = $1 AND d.archived_at IS NULL`, expected.ID).
		Scan(&owner, &status, &hold, &checksum)
	switch {
	case err != nil:
		return "", apperrors.ErrNotFound
	case owner == nil || *owner != person:
		return "", apperrors.ErrPermissionDenied
	case deals.DealStatus(status) != deals.DealOpen || hold || checksum != expected.Snapshot:
		return "", apperrors.ErrConflict
	}
	return checksum, nil
}

func validateHomeRepairDealTx(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef) error {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return err
	}
	person, err := actingPerson(ctx)
	if err != nil {
		return err
	}
	checksum, err := checkOwnedOpenDealTx(ctx, tx, expected, person)
	if err != nil {
		return err
	}
	var plan reviewedDealPlan
	if expected.Plan != "" {
		if err := json.Unmarshal([]byte(expected.Plan), &plan); err != nil {
			return apperrors.ErrInvalidArgument
		}
	}
	facts, err := readDealReviewFactsTx(ctx, tx, expected.ID, dealVerdictRead{checksum: checksum, state: dealverdict.State{Seen: plan.Seen}})
	if err != nil {
		return err
	}
	if facts.Version != expected.Version {
		return apperrors.ErrConflict
	}
	for _, change := range plan.Changes {
		if facts.protects(change.Correction) {
			return apperrors.ErrConflict
		}
	}
	return nil
}

// actingPerson is the person the acting principal is: a user, or the user an agent acts for.
func actingPerson(ctx context.Context) (ids.UUID, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	if actor.Type == principal.PrincipalAgent && !actor.OnBehalfOf.IsZero() {
		return actor.OnBehalfOf, nil
	}
	return actor.UserID, nil
}

func applyHomeRepairDeal(ctx context.Context, tx pgx.Tx, pool *pgxpool.Pool, expected homeRepairTaskRef, activation datatask.Activation, runID ids.UUID) (bool, error) {
	skip := func(reason string) (bool, error) {
		return false, recordHomeRepairSkip(ctx, tx, expected, reason, activation.RuleVersion, runID)
	}
	if err := validateHomeRepairDealTx(ctx, tx, expected); replySkippable(err) {
		return skip(classificationSkipReason(err))
	} else if err != nil {
		return false, err
	}
	if expected.Action != repairCorrectDeal {
		return skip(expected.Reason)
	}
	var plan reviewedDealPlan
	if err := json.Unmarshal([]byte(expected.Plan), &plan); err != nil {
		return false, apperrors.ErrInvalidArgument
	}
	changes := make([]deals.VerdictChange, 0, len(plan.Changes))
	for _, planned := range plan.Changes {
		change, err := planned.verdictChange()
		if err != nil {
			return false, err
		}
		changes = append(changes, change)
	}
	person, err := actingPerson(ctx)
	if err != nil {
		return false, err
	}
	if len(changes) == 0 {
		return skip(expected.Reason)
	}
	pass := newDealVerdictPass(pool, nil, nil)
	switched, err := ownerVerdictSwitches(ctx, tx, person)
	if err != nil {
		return false, err
	}
	read := dealVerdictRead{checksum: expected.Snapshot, state: dealverdict.State{Seen: plan.Seen, SwitchedOn: switched}}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM offer o WHERE o.deal_id = $1 AND o.archived_at IS NULL AND o.accepted_at IS NOT NULL`, expected.ID).Scan(&read.acceptedOffers); err != nil {
		return false, err
	}
	outcomes, _, err := pass.applyAsOwner(ctx, verdictCandidate{deal: expected.ID, owner: person, switched: switched}, read, changes)
	if replySkippable(err) {
		return skip(classificationSkipReason(err))
	}
	if err != nil {
		return false, err
	}
	for _, outcome := range outcomes {
		if outcome == deals.VerdictApplied {
			return true, nil
		}
	}
	return skip("deal_" + outcomes[0])
}

func (h dataTaskHandlers) previewDeals(ctx context.Context, after ids.UUID, scope activities.OwedReviewScope, limit int) (datatask.ReviewRequest, error) {
	person, err := actingPerson(ctx)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	config, err := h.configurationFor(ctx, ai.TaskDealVerdict)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	pass := newDealVerdictPass(h.pool, h.dealBrain, slog.Default())
	pass.now = func() time.Time { return h.now().UTC() }
	return pass.previewHomeRepairDeals(ctx, person, after, scope, limit, h.now(), config)
}

// configurationHolds refuses a reviewed page whose configuration is no longer
// the one the acting person is under.
func (h dataTaskHandlers) configurationHolds(ctx context.Context, review crmcontracts.HomeRepairReview) error {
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
func dealCorrectionsWire(task homeRepairTaskRef) *[]crmcontracts.HomeRepairCorrection {
	if task.Source != repairSourceDeal || task.Plan == "" {
		return nil
	}
	var plan reviewedDealPlan
	if json.Unmarshal([]byte(task.Plan), &plan) != nil {
		return nil
	}
	out := make([]crmcontracts.HomeRepairCorrection, 0, len(plan.Changes)+len(plan.Proposed))
	for _, change := range plan.Changes {
		value := change.CloseDate
		if change.Correction == deals.VerdictProbabilityCorrection {
			value = strconv.Itoa(change.Probability)
		}
		out = append(out, crmcontracts.HomeRepairCorrection{Correction: crmcontracts.HomeRepairCorrectionCorrection(change.Correction), Value: value, Applies: true})
	}
	for _, proposal := range plan.Proposed {
		out = append(out, crmcontracts.HomeRepairCorrection{Correction: crmcontracts.HomeRepairCorrectionCorrection(proposal.Correction), Value: proposal.Value})
	}
	return &out
}
