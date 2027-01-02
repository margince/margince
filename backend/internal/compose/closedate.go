// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Close-date correction wiring (formulas §11, B-E09.20): the deals
// module owns the nightly sweep and the approvals module owns the 🟡
// inbox — this file is the cross-module edge between them, injected
// here like every other one. The sweep stages kind
// "close_date_correction" through the adapter below; a human approval
// releases the confirm effect, which redeems the staging and applies
// the (possibly edited) date through the deals store's own gated
// update path.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// closeDatePolicy answers the deals module's CorrectionPolicy seam from the
// approvals module's autonomy table.
//
// Bound to the DEAL'S OWNER, never to whoever the sweep is running as: the
// setting is one rep's answer about their own deals, and the sweep is a system
// pass with no seat of its own.
type closeDatePolicy struct {
	owner dealOwnerAuthority
}

// LikelyThreshold is the installation's Likely threshold, which every
// forecast reader applies whatever the reader's grants.
func (p closeDatePolicy) LikelyThreshold(ctx context.Context) (int, error) {
	var threshold int
	err := database.WithTx(ctx, p.owner.db.Pool(), func(tx pgx.Tx) error {
		var err error
		threshold, err = identity.ForecastLikelyThresholdTx(ctx, tx)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("compose: reading the Likely threshold: %w", err)
	}
	return threshold, nil
}

// CorrectsWithoutAsking reports whether this owner has left close-date hygiene
// to the sweep. It reads in the write's transaction, so a switch turned off
// before the write holds.
//
// Compared against ModeAuto rather than "not manual", because there is a third
// rung: a rep on `veto` has asked to see a change before it lands, and reading
// the setting as a two-way switch would take that as consent.
func (p closeDatePolicy) CorrectsWithoutAsking(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error) {
	mode, err := approvals.AutoApplyModeTx(ctx, tx, owner, deals.CloseDateCorrectionKind)
	if err != nil {
		return false, err
	}
	return mode == approvals.ModeAuto, nil
}

// ActForOwner binds Margince acting for the deal's owner, as the four other
// deal writers do. An owner who no longer holds a seat answers
// apperrors.ErrNotFound, and the sweep leaves their deal alone.
func (p closeDatePolicy) ActForOwner(owner ids.UUID) deals.OwnerAuthorityTx {
	return agentForTx(p.owner.users, owner, marginceActorID)
}

// quietReviewReader adapts the deals module's QuietReviewReader seam: read one
// deal's correspondence as the DEAL'S OWNER, never as the sweep's own system
// principal.
//
// The reason it composes is stored in the approval payload and read later by
// anyone holding deal:update on that deal. A system principal passes
// auth.Require unconditionally and no row scope bounds it, so a name resolved
// under it would be any name in the workspace, frozen into a record no
// read-side gate can re-filter. Resolving the owner's real grants — their
// permissions, their teams, their seat, in ONE snapshot — makes the read no
// wider than the contact the card is for.
//
// Every failure here is the same answer: no facts, so the review falls back to
// a reason with no name in it. That covers a deal with no owner (owner_id is
// nullable and ON DELETE SET NULL), an owner who has been suspended, archived
// or removed (EffectiveAuthority answers ErrNotFound — absence of authority is
// denial, never empty permission), and an owner whose grants do not reach the
// correspondence. A deal's date hygiene must not depend on any of them.
type quietReviewReader struct {
	db *database.DB
	// owner resolves the reading authority. Shared with the overnight drafter,
	// which has the same obligation for the same reason.
	owner dealOwnerAuthority
}

func (r quietReviewReader) ReadForOwner(ctx context.Context, dealID ids.DealID) (deals.QuietFacts, deals.QuietNames, error) {
	ownerCtx, err := r.owner.contextFor(ctx, dealID.UUID)
	if errors.Is(err, errNoDealOwner) {
		// An unowned deal still gets its review; nobody's authority is the
		// right one to read its correspondence under, so it goes unnamed.
		return deals.QuietFacts{}, nil, nil
	}
	if err != nil {
		return deals.QuietFacts{}, nil, err
	}
	var facts deals.QuietFacts
	var names deals.QuietNames
	err = r.db.Tx(ownerCtx, func(tx pgx.Tx) error {
		var readErr error
		if facts, readErr = deals.ReadQuietFacts(ownerCtx, tx, dealID); readErr != nil {
			return readErr
		}
		names, readErr = r.nameCounterparties(ownerCtx, tx, facts)
		// An owner who may not read contacts still gets the dates. The two
		// answers are different sizes — WHEN the silence started is on the
		// deal's own correspondence, WHO it was with belongs to the contact
		// record — and collapsing the first into the second's refusal throws
		// away a fact the reader is entitled to.
		if errors.Is(readErr, apperrors.ErrPermissionDenied) {
			names = deals.QuietNames{}
			return nil
		}
		return readErr
	})
	if err != nil {
		return deals.QuietFacts{}, nil, err
	}
	return facts, names, nil
}

// nameCounterparties resolves both sides' contacts in ONE call, so a deal whose
// two directions share a contact costs one read rather than two. It runs inside
// the owner's transaction, so a contact the owner may not see simply has no
// entry and the reason says "the contact".
func (r quietReviewReader) nameCounterparties(ctx context.Context, tx pgx.Tx, facts deals.QuietFacts) (deals.QuietNames, error) {
	var contactIDs []ids.ContactID
	for _, side := range []*deals.QuietSide{facts.LastInbound, facts.LastOutbound} {
		if side != nil && !side.ContactID.IsZero() {
			contactIDs = append(contactIDs, ids.From[ids.ContactKind](side.ContactID))
		}
	}
	if len(contactIDs) == 0 {
		return deals.QuietNames{}, nil
	}
	found, err := contacts.NewStore(r.db).ContactNamesTx(ctx, tx, contactIDs)
	if err != nil {
		return nil, err
	}
	return deals.QuietNames(found), nil
}

// buyerProgressReader answers the deals module's BuyerProgressReader with the
// forecast check's own reading of the customer moving a deal. A later refusal
// cancels what came before it.
type buyerProgressReader struct{}

func (buyerProgressReader) CustomerMovedSince(ctx context.Context, tx pgx.Tx, dealID ids.DealID, since, now time.Time) (bool, error) {
	var moved bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM activity a JOIN activity_link al ON al.activity_id = a.id
		                WHERE al.deal_id = $1 AND a.archived_at IS NULL AND a.occurred_at > $2
		                  AND `+customerProgressSQL("a", "al.deal_id", "$3")+`
		                  AND NOT EXISTS (SELECT 1 FROM activity refusal
		                                    JOIN activity_link rl ON rl.activity_id = refusal.id
		                                   WHERE rl.deal_id = al.deal_id AND refusal.archived_at IS NULL
		                                     AND refusal.occurred_at > a.occurred_at
		                                     AND `+customerRefusalSQL("refusal", "rl.deal_id", "$3")+`))`,
		dealID, since, now).Scan(&moved)
	if err != nil {
		return false, fmt.Errorf("compose: reading whether the customer moved the deal: %w", err)
	}
	return moved, nil
}

// NewCloseDateCorrector assembles the nightly close-date corrector for
// the worker process role.
func NewCloseDateCorrector(pool *pgxpool.Pool, log *slog.Logger) *deals.CloseDateCorrector {
	db := InstallationDB(pool)
	owner := dealOwnerAuthority{db: db, users: identityServiceFor(db)}
	return deals.NewCloseDateCorrector(db,
		closeDatePolicy{owner: owner},
		quietReviewReader{db: db, owner: owner},
		buyerProgressReader{}, log, DealsInstallation()).WithBaseLanguage(installationLanguage(pool))
}

// closeDateConfirmEffect executes an approved close-date confirmation:
// redeem-then-execute like every 🟡 executor, then apply the confirmed
// (possibly human-edited) date through the deals store — the same
// RBAC-gated, INV-CLOSE-PAST-validating update a direct edit takes. It
// runs under the deciding authority: a human approval or the owner's
// automatic-change policy. The update also clears the provisional flag.
func closeDateConfirmEffect(svc *approvals.Service, store *deals.Store) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		correction, err := deals.UnmarshalCloseDateCorrection(proposedChange)
		if err != nil {
			return err
		}
		confirmed, err := time.Parse(time.DateOnly, correction.ExpectedCloseDate)
		if err != nil {
			return fmt.Errorf("compose: confirmed close date: %w", err)
		}
		// A reversal since this card was staged has already answered its
		// question, and this door is the unattended one: close_date_correction
		// is auto-applied when the owner's policy permits it, so a confirm
		// redeemed after an Undo would silently put back what the Undo removed.
		blocked, err := store.ReversalBlocksConfirming(ctx, correction, &confirmed)
		if err != nil {
			return err
		}
		if blocked {
			return fmt.Errorf("this correction was taken back: %w", apperrors.ErrConflict)
		}
		// The catalog read BEFORE the transaction opens, which is what
		// UpdateDealTx documents: it runs a transaction of its own, and taking
		// a second connection from inside the caller's would commit separately
		// and block against a lock that caller already holds.
		active, err := store.ActiveDealColumns(ctx)
		if err != nil {
			return err
		}
		// ONE transaction: the redemption and the write that answers it commit
		// together. Redeemed first and committed, a failed update left the
		// approval consumed with the date never moved and no way back — Decide
		// refuses a second decision and nothing else drives this effect.
		//
		// The pin still travels into the update, so the version compare happens
		// inside the transaction that moves the date and a deal edited in the
		// meantime loses to the compare rather than silently taking a date the
		// approver never saw.
		return svc.RedeemAndApplyPinned(ctx, approvalID, deals.CloseDateCorrectionKind, diffHash,
			func(tx pgx.Tx, version int64, pinned bool) error {
				update := deals.UpdateDealInput{ExpectedClose: &confirmed}
				if pinned {
					update.IfVersion = &version
				}
				return store.ApplyDealUpdateTx(ctx, tx, correction.DealID, update, active)
			})
	}
}
