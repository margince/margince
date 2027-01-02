// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealchange"
	"github.com/margince/margince/backend/internal/compose/dealverdict"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// checkOwnedOpenDealTx returns the deal's checksum once it is the member's, open, unheld and unchanged since the review.
func checkOwnedOpenDealTx(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef, member ids.UUID) (string, error) {
	var owner *ids.UUID
	var status, checksum string
	var hold bool
	err := tx.QueryRow(ctx, `SELECT d.owner_id, d.status, d.legal_hold, `+dealVerdictChecksumSQL()+` FROM deal d WHERE d.id = $1 AND d.archived_at IS NULL`, expected.ID).
		Scan(&owner, &status, &hold, &checksum)
	switch {
	case err != nil:
		return "", apperrors.ErrNotFound
	case owner == nil || *owner != member:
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
	member, err := actingMember(ctx)
	if err != nil {
		return err
	}
	checksum, err := checkOwnedOpenDealTx(ctx, tx, expected, member)
	if err != nil {
		return err
	}
	var plan reviewedDealPlan
	if expected.Plan != "" {
		if err := json.Unmarshal([]byte(expected.Plan), &plan); err != nil {
			return apperrors.ErrInvalidArgument
		}
	}
	facts, err := readDealReviewFactsTx(ctx, tx, expected.ID, member, dealVerdictRead{checksum: checksum, state: dealverdict.State{Seen: plan.Seen}})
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

// actingMember is the member the acting principal is: a user, or the user an agent acts for.
func actingMember(ctx context.Context) (ids.UUID, error) {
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
	member, err := actingMember(ctx)
	if err != nil {
		return false, err
	}
	pass := newDealVerdictPass(pool, nil, nil, nil)
	switched, err := ownerVerdictSwitches(ctx, tx, member)
	if err != nil {
		return false, err
	}
	holds, err := scopeHolds(ctx, tx, expected.ID, slices.Sorted(maps.Keys(plan.Scopes)), plan.Scopes)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !holds {
		return skip("deal_" + deals.VerdictDroppedMoved)
	}
	if err != nil {
		return false, err
	}
	wrote, dropped := false, ""
	if len(changes) > 0 {
		var skipReason string
		if wrote, dropped, skipReason, err = applyDealChanges(ctx, tx, pass, member, expected, plan, switched, changes); err != nil {
			return false, err
		} else if skipReason != "" {
			return skip(skipReason)
		}
	}
	staged, err := stageDealProposals(ctx, tx, pass, member, expected.ID, plan, switched)
	switch {
	case err != nil && !wrote:
		return false, err
	case err != nil:
		// The direct write stays in the batch and the failed savepoint is gone, so the cards wait for the nightly reading.
		slog.WarnContext(ctx, "deal cards were not staged after the direct write", "deal", expected.ID, "error", err)
		return true, nil
	case wrote || staged:
		return true, nil
	}
	if dropped != "" {
		return skip("deal_" + dropped)
	}
	return skip(reasonDealOwnerOnly)
}

// applyDealChanges writes the close date and probability corrections. dropped
// names why none applied, and skipReason is set when the whole deal must be skipped.
func applyDealChanges(
	ctx context.Context, tx pgx.Tx, pass dealVerdictPass, member ids.UUID, expected homeRepairTaskRef,
	plan reviewedDealPlan, switched map[string]bool, changes []deals.VerdictChange,
) (wrote bool, dropped, skipReason string, err error) {
	read := dealVerdictRead{checksum: expected.Snapshot, scopes: plan.Scopes, state: dealverdict.State{Seen: plan.Seen, SwitchedOn: switched}}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM offer o WHERE o.deal_id = $1 AND o.archived_at IS NULL AND o.accepted_at IS NOT NULL`, expected.ID).Scan(&read.acceptedOffers); err != nil {
		return false, "", "", err
	}
	// Joined to the batch transaction, so a later failure in the batch rolls this write back with it. The
	// savepoint keeps a refused write, such as a missing timeline right, from leaving a half-applied correction.
	var outcomes []string
	var applyErr error
	err = database.WithSavepoint(database.WithHeldTx(ctx, tx), func(c context.Context) error {
		outcomes, _, applyErr = pass.applyAsOwner(c, verdictCandidate{deal: expected.ID, owner: member, switched: switched}, read, changes)
		return applyErr
	})
	// A different error than the apply's own means the savepoint cleanup failed, which is never a skip.
	if err != nil && err != applyErr {
		return false, "", "", err
	}
	if replySkippable(err) {
		return false, "", classificationSkipReason(err), nil
	}
	if err != nil {
		return false, "", "", err
	}
	if slices.Contains(outcomes, deals.VerdictApplied) {
		return true, "", "", nil
	}
	return false, outcomes[0], "", nil
}

// stageDealProposals puts each amount or stage proposal to the owner as a card,
// staged by their agent. A correction the owner's switch no longer leaves on is
// never put, and a change the owner refused before is not asked again. The
// cards go in one savepoint, so a failure leaves the batch transaction usable.
func stageDealProposals(
	ctx context.Context, tx pgx.Tx, pass dealVerdictPass, owner, deal ids.UUID, plan reviewedDealPlan, switched map[string]bool,
) (bool, error) {
	type asked struct {
		change deals.DealChangeProposal
		label  string
	}
	var wanted []asked
	for _, proposal := range plan.Proposed {
		if !switched[proposal.Correction] {
			continue
		}
		change, err := proposal.changeFor(deal)
		if err != nil {
			return false, err
		}
		wanted = append(wanted, asked{change, proposal.Value})
	}
	if len(wanted) == 0 {
		return false, nil
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	asOwner, err := agentForTx(pass.users, owner, marginceActorID)(ctx, savepoint)
	if err != nil {
		return false, errors.Join(err, savepoint.Rollback(ctx))
	}
	staged := false
	svc := NewApprovalsService(InstallationDB(pass.pool))
	for _, ask := range wanted {
		put, err := dealchange.Stage(asOwner, savepoint, svc, owner, ask.change, ask.label)
		if err != nil {
			return false, errors.Join(err, savepoint.Rollback(ctx))
		}
		staged = staged || put
	}
	return staged, savepoint.Commit(ctx)
}
