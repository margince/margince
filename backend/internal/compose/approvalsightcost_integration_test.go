// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
)

// A page of decided approvals checks its reader against the records every
// plan touched in one read per record type. A longer page sends no more
// statements, so the done-for-you lane does not grow with the night's work.
func TestAPageOfDecidedPlansChecksItsReaderOncePerRecordType(t *testing.T) {
	s := newMailSight(t)
	decide := func(from, to int) {
		t.Helper()
		for n := from; n <= to; n++ {
			company := s.privateCompany(fmt.Sprintf("Account %d", n), s.e.Rep1)
			id := s.stageHiddenMail(company, approvals.StageInput{}, fmt.Sprintf("Renewal terms %d attached.", n))
			if _, err := s.svc.Decide(s.rep1(), id, true, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	listed := func(want int) int64 {
		t.Helper()
		ctx, meter := database.WithStatementMeter(s.rep1())
		rows, _, err := s.svc.ListWire(ctx, approvals.ListInput{})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != want {
			t.Fatalf("listed %d approvals, want %d", len(rows), want)
		}
		for _, row := range rows {
			if row.ProposedChange == nil {
				t.Fatalf("the decider lost a plan they can open: %+v", row)
			}
		}
		return meter.Cost().Statements
	}
	const few, many = 2, 6
	decide(1, few)
	listed(few)
	fewCost := listed(few)
	if fewCost == 0 {
		t.Fatal("the listing metered no statement, so this cost check reads nothing")
	}
	decide(few+1, many)
	listed(many)
	if manyCost := listed(many); manyCost != fewCost {
		t.Errorf("listing %d decided plans sent %d statements and %d sent %d; want the same",
			few, fewCost, many, manyCost)
	}
}
