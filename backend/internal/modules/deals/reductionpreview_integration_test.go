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
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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

// asPreviewReader may read deals and activities.
func (e *configEnv) asPreviewReader() context.Context {
	return e.withObjects(map[string]principal.ObjectGrant{
		"deal": {Read: true, Update: true}, "activity": {Read: true},
	})
}

// seedBuyerMail is an authenticated mail on the deal from one of its stakeholders.
func seedBuyerMail(t *testing.T, e *configEnv, deal ids.DealID) ids.UUID {
	t.Helper()
	contact := ids.NewV7()
	e.execOwner(t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Blake Buyer', 'manual', 'human:x')`, contact)
	e.execOwner(t, `INSERT INTO relationship (kind, contact_id, deal_id, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'manual', 'human:x')`, contact, deal)
	id := seedSupplierMail(t, e, deal)
	e.execOwner(t, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'from')`, id, contact)
	return id
}

func (e *configEnv) execOwner(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

// seedSupplierMail is an authenticated mail on the deal from nobody on it.
func seedSupplierMail(t *testing.T, e *configEnv, deal ids.DealID) ids.UUID {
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

	groups, err := e.store.PreviewRepeatedReductions(e.asPreviewReader())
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

	groups, err := e.store.PreviewRepeatedReductions(e.asPreviewReader())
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

func TestTheLaterCountTakesOnlyStakeholderMailThatStandsForTheDeal(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	deal, _, _ := seedOwnedDeal(t, e)
	message := seedBuyerMail(t, e, deal)
	first := 40
	lowerChance(t, e, deal, message, new(50), first)
	lowerChance(t, e, deal, message, &first, 30)
	seedSupplierMail(t, e, deal)
	unrelated := seedBuyerMail(t, e, deal)
	e.execOwner(t, `UPDATE activity_link SET deal_relevance = 'unrelated', relevance_source = 'human' WHERE activity_id = $1`, unrelated)

	groups, err := e.store.PreviewRepeatedReductions(e.asPreviewReader())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].LaterEvidence != 0 {
		t.Errorf("groups = %+v, want neither the supplier's mail nor the unrelated one counted", groups)
	}
}

func TestAMessageTheCallerMayNotReadIsNotNamed(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	deal, _, _ := seedOwnedDeal(t, e)
	message := seedBuyerMail(t, e, deal)
	first := 40
	lowerChance(t, e, deal, message, new(50), first)
	lowerChance(t, e, deal, message, &first, 30)

	if _, err := e.store.PreviewRepeatedReductions(e.asDealWriter()); err == nil {
		t.Error("a caller without the activity grant read the later evidence")
	}
	e.execOwner(t, `UPDATE activity SET hidden_at = now() WHERE id = $1`, message)
	groups, err := e.store.PreviewRepeatedReductions(e.asPreviewReader())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].Reductions) != 2 || len(groups[0].MessageIDs) != 0 {
		t.Errorf("groups = %+v, want the two reductions and no message id", groups)
	}
}
