// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Settling a claim: saying the promise was kept, or that it no longer stands.
//
// The status column has carried open/done/dismissed since the table existed and
// every reader filters on `open` — the commitments card, the project rollup, the
// worklist lane. Nothing wrote the other two. A promise could be extracted from
// a conversation and shown to the rep who made it every morning, with no way to
// say they had kept it; the only writes of 'done' in the tree were test
// fixtures hand-inserting what production could not.

import (
	"context"
	"fmt"
	"maps"
	"net/http"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// claimStatusOpen is the state a claim is settled OUT of. A claim already
// settled is not settled again, and one settled the other way is a conflict
// rather than an overwrite.
const claimStatusOpen = "open"

// claimIDKey names the claim inside a contact's audit image. The trail's entity
// is the CONTACT — a claim is a fact about one — so the row has to say which of
// their claims moved.
const claimIDKey = "claim_id"

// claimTaskKey names the claim's task inside the same audit image.
const claimTaskKey = "task_activity_id"

// SettleConversationClaim records that a claim finished, and how.
//
// Gated on `contact` UPDATE and the contact's own writability, the same pair
// RecordConversationClaim holds: a claim is a fact about a contact, and settling
// one writes to that contact's record as much as recording it did.
//
// Checked in the STORE as well as the router table. Whether a contact kept
// their word is the user's to say, or their agent's, never an extractor's.
func (s *Store) SettleConversationClaim(ctx context.Context, claimID ids.UUID, outcome string) error {
	if outcome != string(contactsapi.SettleClaimRequestOutcomeDone) &&
		outcome != string(contactsapi.SettleClaimRequestOutcomeDismissed) {
		return httperr.Validation("outcome", "invalid",
			"a claim settles as done or dismissed")
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, "contact", principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		return moveClaimStatus(ctx, tx, claimID, claimStatusOpen, outcome)
	})
}

// moveClaimStatus moves one claim from status `from` to `to` under the gates a
// settlement holds. A claim already at `to` is left alone; one at any other
// status is a conflict rather than an overwrite.
func moveClaimStatus(ctx context.Context, tx pgx.Tx, claimID ids.UUID, from, to string) error {
	contactID, current, err := lockWritableClaim(ctx, tx, claimID)
	if err != nil {
		return err
	}
	if current == to {
		// The goal state already holds, so this is success. Nothing is written:
		// a second audit row would say the contact's record changed.
		return nil
	}
	if current != from {
		return fmt.Errorf("this claim was already settled as %s: %w", current, apperrors.ErrConflict)
	}
	return writeClaimStatus(ctx, tx, claimID, contactID, current, to, nil)
}

// lockWritableClaim locks one claim and answers its contact and status, under
// the gates every settlement holds.
func lockWritableClaim(ctx context.Context, tx pgx.Tx, claimID ids.UUID) (ids.UUID, string, error) {
	// LOCKED before the status is read. Without FOR UPDATE two concurrent
	// settles both read `open`, both pass the transition check, and the
	// second overwrites the first — 204 to both callers, and the loser's
	// audit row claims it moved a claim that was already settled. The
	// conflict below only refuses a settlement it can SEE.
	if _, err := storekit.LockRow(ctx, tx, "conversation_claim", claimID, storekit.NoArchiveColumn); err != nil {
		return ids.UUID{}, "", err
	}
	var contactID, activityID ids.UUID
	var current string
	if err := tx.QueryRow(ctx, `
		SELECT contact_id, source_activity_id, status FROM conversation_claim
		WHERE id = $1`, claimID).Scan(&contactID, &activityID, &current); err != nil {
		return ids.UUID{}, "", fmt.Errorf("read the claim to settle: %w", err)
	}
	// The contact's gate, not the claim's: a claim is reachable through the
	// contact it is about, so a caller who may not write that contact may not
	// settle their promises. A contact outside the caller's scope reads as
	// absent, which is what keeps the claim's existence from leaking.
	if err := auth.EnsureWritableLive(ctx, tx, "contact", contactID); err != nil {
		return ids.UUID{}, "", err
	}
	// And the message the claim was read from, the same gate the recording
	// path holds. A claim quotes words, and its evidence can be narrowed or
	// archived after it was written — a caller who once saw the conversation
	// must not go on settling promises read out of it, and the 204-vs-409
	// answer would report the claim's current status to somebody who may no
	// longer read what it rests on.
	if err := ensureClaimContentVisible(ctx, tx, claimID); err != nil {
		return ids.UUID{}, "", err
	}
	return contactID, current, nil
}

// writeClaimStatus is the one write of a claim's status: the row, its audit
// row and the changed event commit together. `extra` adds keys to the audit
// image after.
func writeClaimStatus(ctx context.Context, tx pgx.Tx, claimID, contactID ids.UUID, current, to string, extra map[string]any) error {
	if _, err := tx.Exec(ctx, `
		UPDATE conversation_claim SET status = $2 WHERE id = $1`,
		claimID, to); err != nil {
		return fmt.Errorf("settle the claim: %w", err)
	}
	after := map[string]any{"claim_status": to, claimIDKey: claimID.String()}
	maps.Copy(after, extra)
	auditID, err := storekit.Audit(ctx, tx, "update", "contact", contactID,
		map[string]any{"claim_status": current, claimIDKey: claimID.String()}, after)
	if err != nil {
		return fmt.Errorf("audit the settlement: %w", err)
	}
	// The EXISTING changed event, not a settled one of its own. Its
	// contract already names this case — "a human typed over the machine,
	// or dismissed a claim outright" — and carries the two facts a
	// subscriber needs, so a second event would be a second way to learn
	// the same thing.
	return storekit.EmitEvent(ctx, tx, auditID, contactID,
		eventsapi.PublicEventConversationClaimChanged{
			ClaimId: openapi_types.UUID(claimID),
			Status:  to,
		})
}

// SettleConversationClaim implements (POST /claims/{id}/settle).
//
// 204 and no body: the caller told the server how a claim finished, and there is
// nothing to read back that they did not just send. The lanes it leaves are
// re-read by the surfaces that list open claims.
func (h Handlers) SettleConversationClaim(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req contactsapi.SettleClaimRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := h.store.SettleConversationClaim(r.Context(), ids.UUID(id), string(req.Outcome)); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WithdrawClaimsTx dismisses the named claims that are still open and became
// no task, inside the caller's transaction. A promise its promiser turned down
// as a proposal no longer stands, so the customer's record stops saying we owe
// it. A claim already settled, or one a task now carries, is left alone.
func WithdrawClaimsTx(ctx context.Context, tx pgx.Tx, claimIDs []ids.UUID) error {
	if len(claimIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id FROM conversation_claim
		 WHERE id = ANY($1) AND status = $2 AND task_activity_id IS NULL
		 ORDER BY id`, claimIDs, claimStatusOpen)
	if err != nil {
		return fmt.Errorf("read the claims to withdraw: %w", err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return fmt.Errorf("read the claims to withdraw: %w", err)
	}
	for _, claim := range open {
		if err := moveClaimStatus(ctx, tx, claim, claimStatusOpen, string(contactsapi.SettleClaimRequestOutcomeDismissed)); err != nil {
			return err
		}
	}
	return nil
}

// WithdrawUnplacedCopiesTx dismisses the open claims no one holds that one
// promise was filed under while its promiser was still unnamed. Each locator
// is one earlier spelling of the same promise on the same source. A non-empty
// recipients limits it to the claims on those contacts. A claim a task or a
// taker holds is left alone.
func (s *Store) WithdrawUnplacedCopiesTx(ctx context.Context, tx pgx.Tx, source ids.UUID, locators []string, recipients []ids.UUID) error {
	var claims []ids.UUID
	for _, locator := range locators {
		copies, err := s.ownerlessCopies(ctx, tx, PromiseToTake{Source: source, Locator: locator}, recipients)
		if err != nil {
			return err
		}
		claims = append(claims, copies...)
	}
	return WithdrawClaimsTx(ctx, tx, claims)
}
