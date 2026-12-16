// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// noteOverruled reads the deal's History as ctx and answers the
// change_overruled flag of the note the verdict pass wrote.
func (v *dealVerdictEnv) noteOverruled(ctx context.Context, t *testing.T) bool {
	t.Helper()
	entity := "deal"
	rows, _, err := v.Activities.ListActivities(ctx, activities.ListActivitiesInput{EntityType: &entity, EntityID: &v.deal})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Subject != nil && *row.Subject == "Margince updated this deal" {
			return row.ChangeOverruled != nil && *row.ChangeOverruled
		}
	}
	t.Fatal("the Margince note is not in the deal's History")
	return false
}

func (v *dealVerdictEnv) setAmount(t *testing.T, minor int64) {
	t.Helper()
	if _, err := v.Deals.UpdateDeal(v.Admin(), ids.From[ids.DealKind](v.deal), deals.UpdateDealInput{AmountMinor: &minor}); err != nil {
		t.Fatal(err)
	}
}

func TestANoteWhoseChangesStandIsNotFlaggedAndAnAcceptedOneStill(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	if v.noteOverruled(v.Admin(), t) {
		t.Fatal("a note whose changes all stand was flagged overruled")
	}
	change, err := ids.Parse(v.WsScalar(t, `SELECT audit_log_id::text FROM deal_correction WHERE deal_id = $1 AND correction = $2`,
		v.deal, deals.VerdictProbabilityCorrection))
	if err != nil {
		t.Fatal(err)
	}
	review, err := v.Deals.AppliedChangeReview(v.Admin(), ids.From[ids.DealKind](v.deal), change)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Deals.AcceptAppliedChange(v.Admin(), ids.From[ids.DealKind](v.deal), change, review.Version); err != nil {
		t.Fatal(err)
	}
	if v.noteOverruled(v.Admin(), t) {
		t.Fatal("a note whose change was only accepted was flagged overruled")
	}
}

func TestANoteIsFlaggedWhenOneOfItsChangesIsUndone(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	v.undo(t, deals.VerdictProbabilityCorrection)
	if !v.noteOverruled(v.Admin(), t) {
		t.Fatal("a note reporting an undone change was not flagged")
	}
}

func TestANoteIsFlaggedWhenAnyoneWritesOneOfItsFieldsLater(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	v.setAmount(t, 3_000_000)
	if !v.noteOverruled(v.Admin(), t) {
		t.Fatal("a note whose amount was changed afterwards was not flagged")
	}
}

func TestANoteIsFlaggedWhenAFieldIsEditedAwayAndBack(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	v.setAmount(t, 3_000_000)
	v.setAmount(t, 4_500_000)
	if got := v.field(t, "amount_minor"); got != "4500000" {
		t.Fatalf("amount = %s, want it back at Margince's value", got)
	}
	if !v.noteOverruled(v.Admin(), t) {
		t.Fatal("a field written away and back left the note unflagged")
	}
}

func TestAReaderWhoMayNotEditTheDealSeesTheSameFlag(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	v.setAmount(t, 3_000_000)
	reader := v.As(v.Rep2, nil, principal.Permissions{
		RoleKeys: []string{"viewer"}, RowScope: principal.RowScopeAll,
		Objects: map[string]principal.ObjectGrant{"deal": {Read: true}, "activity": {Read: true}},
	})
	if !v.noteOverruled(reader, t) {
		t.Fatal("a read-only colleague saw a different answer than the owner")
	}
}

func TestANoteIsFlaggedWhenTheCurrencyItReportedIsRestated(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	usd, same := "USD", int64(4_500_000)
	if _, err := v.Deals.UpdateDeal(v.Admin(), ids.From[ids.DealKind](v.deal), deals.UpdateDealInput{Currency: &usd, AmountMinor: &same}); err != nil {
		t.Fatal(err)
	}
	if !v.noteOverruled(v.Admin(), t) {
		t.Fatal("the note still stands though the deal now says 45,000 USD")
	}
}

func TestEveryListPathFlagsAnOverruledNote(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	v.setAmount(t, 3_000_000)
	entity := "deal"
	for name, in := range map[string]activities.ListActivitiesInput{
		"facts only":        {EntityType: &entity, EntityID: &v.deal, FactsOnly: true},
		"linked facts only": {EntityType: &entity, EntityID: &v.deal, LinkedFactsOnly: true},
	} {
		rows, _, err := v.Activities.ListActivities(v.Admin(), in)
		if err != nil {
			t.Fatal(err)
		}
		flagged := 0
		for _, row := range rows {
			if row.ChangeOverruled != nil && *row.ChangeOverruled {
				flagged++
			}
		}
		if flagged != 1 {
			t.Errorf("%s: flagged rows = %d, want the one overruled note", name, flagged)
		}
	}
}
