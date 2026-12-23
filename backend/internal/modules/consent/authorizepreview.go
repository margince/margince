// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// Asking the engine what it would decide, without deciding.
//
// The question exists because a refusal is only useful while somebody can act
// on it. A held draft waits in an approval inbox for days, and the answer that
// matters — is this still sendable — has to reach the approver BEFORE their
// decision commits, not from the release that follows it.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/messagingrules"
)

// Preview answers what the engine would decide for this message, and records
// nothing.
//
// It runs the SAME per-recipient decision AuthorizeStagingTx runs, from the
// same decideOne, so a preview and the staging decision that follows cannot
// answer differently about an unchanged record. What it does not do is write:
// no decision rows, and no basis — the basis is the ground a send RELIES on,
// and a message nobody has sent has relied on nothing. That is also why
// commsauthz has no PhasePreview: a preview authorizes nothing, so there is no
// row for a phase to appear on.
//
// It opens its own transaction and rolls it back. Rolling back rather than
// promising read-only is what makes "records nothing" true of code rather than
// of intentions: decideOne reaches stampDerivedBasis on an allow, which writes,
// and a future arm that writes something else would be undone by the same
// rollback rather than discovered by a reader.
func (g *Gate) Preview(ctx context.Context, req commsauthz.Request) (commsauthz.DecisionSet, error) {
	if err := previewable(req); err != nil {
		return commsauthz.DecisionSet{}, err
	}
	if err := refuseAMachineStatedCountry(ctx, req); err != nil {
		return commsauthz.DecisionSet{}, err
	}
	var set commsauthz.DecisionSet
	// Safe to run again: the rollback below undoes everything an attempt wrote.
	err := storekit.RetryLockCycles(ctx, func() error {
		return g.store.db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			if set, err = g.decidePreviewTx(ctx, tx, req); err != nil {
				return err
			}
			// The rollback is the contract. Returning an error is how pgx.Tx is
			// told to roll back, and the caller never sees errPreviewComplete.
			return errPreviewComplete
		})
	})
	if err != nil && !errors.Is(err, errPreviewComplete) {
		return commsauthz.DecisionSet{}, err
	}
	return set, nil
}

// PreviewTx is Preview on the caller's transaction, inside a savepoint it
// rolls back, so it sees what the caller's transaction has written. It may wait
// for the anchor's thread, so ask about a reply before locking any row.
func (g *Gate) PreviewTx(ctx context.Context, tx pgx.Tx, req commsauthz.Request) (commsauthz.DecisionSet, error) {
	if err := previewable(req); err != nil {
		return commsauthz.DecisionSet{}, err
	}
	if err := refuseAMachineStatedCountry(ctx, req); err != nil {
		return commsauthz.DecisionSet{}, err
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return commsauthz.DecisionSet{}, err
	}
	set, err := g.decidePreviewTx(ctx, savepoint, req)
	if rollback := savepoint.Rollback(ctx); err == nil && rollback != nil {
		return commsauthz.DecisionSet{}, rollback
	}
	return set, err
}

func previewable(req commsauthz.Request) error {
	for _, r := range req.Recipients {
		if err := r.Validate(); err != nil {
			return fmt.Errorf("consent: this recipient cannot be put to the engine: %w", err)
		}
	}
	if len(req.Recipients) == 0 {
		return fmt.Errorf("a preview needs at least one recipient: %w", apperrors.ErrInvalidArgument)
	}
	return nil
}

func (g *Gate) decidePreviewTx(ctx context.Context, tx pgx.Tx, req commsauthz.Request) (commsauthz.DecisionSet, error) {
	var set commsauthz.DecisionSet
	// recordBasis takes the thread's lock without waiting, so previews of one
	// thread would refuse each other faster than a retry clears them. An ambient
	// transaction may already hold rows, so it does not queue.
	if !database.InTransaction(ctx) {
		if err := storekit.WaitActivityThreadTx(ctx, tx, req.AnchorActivityID); err != nil {
			return set, err
		}
	}
	modes, err := authorizationModesTx(ctx, tx)
	if err != nil {
		return set, err
	}
	if req, err = withSendFacts(ctx, tx, req); err != nil {
		return set, err
	}
	countries, err := g.store.resolveRecipientCountries(ctx, tx, req.Recipients, func(connector.Recipient) commsauthz.Request { return req })
	if err != nil {
		return set, err
	}
	for i, r := range req.Recipients {
		d, err := g.decideOneIn(ctx, tx, r, req, commsauthz.PhaseStaging, countries[i])
		if err != nil {
			return set, err
		}
		// Asked as staging so it answers what staging will; cleared because
		// nothing here is recorded as a staging decision.
		d.Phase = ""
		d.Mode = ModeFor(modes, d.Resolved)
		d.Requested = req.Context
		if d.SupportedAlternatives, err = g.supportedAlternatives(ctx, tx, r, req, d); err != nil {
			return set, err
		}
		if d.ConsentPurpose, err = consentPurposeTx(ctx, tx, d); err != nil {
			return set, err
		}
		d.AsksCountry = countryCouldChangeTheAnswer(d, countries[i], messagingrules.AnyOptOut())
		set.Decisions = append(set.Decisions, d)
	}
	return withSubjectLabels(set, countries, req.Subject), nil
}

// switchableClaims are the reasons a sender may switch to in one press. Each
// rests on what the contact asked for, which the record can show.
var switchableClaims = []commsauthz.Category{
	commsauthz.CategoryRequestedFollowup,
	commsauthz.CategoryActiveDealFollowup,
	commsauthz.CategoryPrecontractQuote,
}

// supportedAlternatives asks the same engine what this recipient's message
// would be under each other switchable reason, when the claimed one did not
// allow it. A reason counts only when the claim itself carries the send, so
// a stop or a missing deal that refuses every reason offers none. A marketing
// claim is offered none: a message its sender calls marketing is not made a
// follow-up by a press.
//
// It decides inside the preview's transaction, which rolls back, so the
// grounds the other reasons would record are never written.
func (g *Gate) supportedAlternatives(ctx context.Context, tx pgx.Tx, r connector.Recipient, req commsauthz.Request, d commsauthz.Decision) ([]commsauthz.Category, error) {
	if req.Context == "" || req.Context == commsauthz.CategoryMarketing || d.Verdict == commsauthz.VerdictAllow {
		return nil, nil
	}
	var out []commsauthz.Category
	for _, claim := range switchableClaims {
		if claim == req.Context {
			continue
		}
		asked := req
		asked.Context = claim
		alt, err := g.decideOne(ctx, tx, r, asked, commsauthz.PhaseStaging)
		if err != nil {
			return nil, err
		}
		if alt.Verdict == commsauthz.VerdictAllow && alt.Resolved == claim {
			out = append(out, claim)
		}
	}
	return out, nil
}

// errPreviewComplete unwinds Preview's transaction once it has its answer.
//
// Sentinel rather than a bare errors.New at the call site so nothing can
// mistake it for a fault: it never leaves this file's function, and a reader
// who greps it finds exactly one producer and one consumer.
var errPreviewComplete = errors.New("consent: preview complete")
