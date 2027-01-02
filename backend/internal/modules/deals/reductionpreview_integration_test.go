// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// lowerChance writes a correction as rows from before one message moved a
// chance only once: through the ledger writer, past the guard.
func lowerChance(t *testing.T, e *configEnv, deal ids.DealID, message ids.UUID, before *int, after int) ids.UUID {
	t.Helper()
	ctx := e.asDealWriter()
	var correction ids.UUID
	err := e.store.Tx(ctx, func(tx pgx.Tx) error {
		lock, err := storekit.LockRow(ctx, tx, dealTable, deal.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		patch := storekit.NewPatch()
		held := string(SourceMargince)
		setWinProbability(patch, before, &held, &after, SourceMargince)
		correction, err = commitCorrection(ctx, tx, lock, correctionWrite{
			deal: deal, correction: VerdictProbabilityCorrection, patch: patch,
			auditEvidence: map[string]any{CitedActivitiesEvidenceKey: []string{message.String()}},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return correction
}

func seedBuyerMail(t *testing.T, e *configEnv, deal ids.DealID) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO activity
		(id, kind, direction, subject, occurred_at, source, captured_by, inbound_sender_authenticated)
		VALUES ($1, 'email', 'inbound', 'Budget', now(), 'manual', 'connector:gmail', true)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, id, deal); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAMessageThatLoweredAChanceTwiceIsListedWithBothValues(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	deal, _, _ := seedOwnedDeal(t, e)
	message := seedBuyerMail(t, e, deal)
	first, second := 40, 30
	older := lowerChance(t, e, deal, message, new(50), first)
	newer := lowerChance(t, e, deal, message, &first, second)
	seedBuyerMail(t, e, deal)

	groups, err := e.store.PreviewRepeatedReductions(e.asDealWriter())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Reductions) != 2 {
		t.Fatalf("groups = %+v, want one group of two reductions", groups)
	}
	got := groups[0]
	if got.Reductions[0].Before != 50 || got.Reductions[1].After != second || got.LaterEvidence != 1 {
		t.Errorf("group = %+v, want 50 down to %d and one later message", got, second)
	}
	if got.Reductions[0].Untouched || !got.Reductions[1].Untouched {
		t.Errorf("untouched = %+v, want only the newest reduction open to Undo", got.Reductions)
	}

	_, err = e.store.RevertCorrection(e.asDealWriter(), older, nil, nil)
	if _, refused := errors.AsType[*CorrectionReversalError](err); !refused {
		t.Errorf("Undo of the older reduction = %v, want it refused", err)
	}
	if _, err := e.store.RevertCorrection(e.asDealWriter(), newer, nil, nil); err != nil {
		t.Errorf("Undo of the newest reduction: %v", err)
	}
}

func TestOneReductionIsNotListed(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	deal, _, _ := seedOwnedDeal(t, e)
	lowerChance(t, e, deal, seedBuyerMail(t, e, deal), new(50), 40)

	groups, err := e.store.PreviewRepeatedReductions(e.asDealWriter())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 0 {
		t.Errorf("groups = %+v, want none for a message that moved the chance once", groups)
	}
	if _, err := e.store.PreviewRepeatedReductions(e.asDealless()); err == nil {
		t.Error("a caller without the deal grant read the preview")
	}
}
