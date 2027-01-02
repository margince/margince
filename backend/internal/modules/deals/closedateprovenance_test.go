// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"slices"
	"testing"
	"time"
)

func TestOnlyTheSweepsOwnStandingGuessIsAMachineEstimate(t *testing.T) {
	t.Parallel()
	on := time.Date(2028, 3, 6, 0, 0, 0, 0, time.UTC)
	same, other := "2028-03-06", "2027-01-01"
	by := func(kind string, date *string) dateWriter { return dateWriter{kind: &kind, date: date} }
	for name, tc := range map[string]struct {
		provisional bool
		written     dateWriter
		want        DateProvenance
	}{
		"the sweep's guess":                     {true, by(dateWriterSweep, &same), CloseDateMachineEstimated},
		"the sweep wrote only the mark":         {true, by(dateWriterSweep, nil), CloseDateProvenanceUnknown},
		"the sweep's guess since changed":       {true, by(dateWriterSweep, &other), CloseDateProvenanceUnknown},
		"an older sweep cleared its own mark":   {false, by(dateWriterSweep, &same), CloseDateProvenanceUnknown},
		"the buyer named it":                    {false, by(dateWriterBuyer, &same), CloseDateBuyerConfirmed},
		"a person wrote it":                     {false, by(dateWriterPerson, &same), CloseDateHumanEntered},
		"a person put a guess back":             {true, by(dateWriterUndo, &same), CloseDateHumanEntered},
		"a person accepted a proposed date":     {true, by(dateWriterPerson, &same), CloseDateProvenanceUnknown},
		"nothing recorded, confirmed":           {false, dateWriter{}, CloseDateHumanEntered},
		"nothing recorded, marked":              {true, dateWriter{}, CloseDateProvenanceUnknown},
		"another writer left it marked":         {true, by(dateWriterOther, &same), CloseDateProvenanceUnknown},
		"another writer left it without a mark": {false, by(dateWriterOther, &same), CloseDateHumanEntered},
	} {
		if got := closeDateProvenance(tc.provisional, &on, tc.written); got != tc.want {
			t.Errorf("%s = %q, want %q", name, got, tc.want)
		}
	}
}

func TestAnEstimateIsJudgedByWhoStandsBehindTheDate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)
	today := dateAt(now, time.UTC)
	deal := func(who DateProvenance, inDays int) CloseDateInput {
		expected, touched := today.AddDate(0, 0, inDays), now.AddDate(0, 0, -2)
		return CloseDateInput{
			Status: string(DealOpen), ExpectedClose: &expected, CreatedAt: now.AddDate(0, 0, -30),
			LastActivityAt: &touched, RemainingOpenStages: 4, StageVelocityDays: 92,
			EstimateHorizonDays: 120, Provenance: who,
		}
	}

	far := CloseDateAssessment(deal(CloseDateMachineEstimated, 900), now, time.UTC)
	if !slices.Contains(far.Flags, CloseDateBeyondHorizon) || !far.Provisional ||
		!far.ProposedClose.Equal(today.AddDate(0, 0, 120)) {
		t.Errorf("a machine guess 900 days out = %+v, want it replaced at the horizon", far)
	}
	again := deal(CloseDateMachineEstimated, 120)
	if got := CloseDateAssessment(again, now, time.UTC); got.Flagged {
		t.Errorf("the repaired date is flagged again: %+v", got)
	}
	for _, who := range []DateProvenance{CloseDateHumanEntered, CloseDateBuyerConfirmed, CloseDateProvenanceUnknown} {
		if got := CloseDateAssessment(deal(who, 900), now, time.UTC); got.Flagged {
			t.Errorf("%q 900 days out = %+v, want it left alone", who, got)
		}
	}

	missed := CloseDateAssessment(deal(CloseDateMachineEstimated, -1), now, time.UTC)
	if !missed.MissedEstimate || missed.Action != CloseDateActionDowngradeAndReview ||
		!missed.ProposedClose.Equal(today.AddDate(0, 0, -1)) {
		t.Errorf("an expired guess = %+v, want a review and no new date", missed)
	}
	moved := deal(CloseDateMachineEstimated, -1)
	moved.CustomerMoved = true
	if got := CloseDateAssessment(moved, now, time.UTC); got.MissedEstimate || !got.Provisional || !got.OnCustomerProgress {
		t.Errorf("after the customer moved = %+v, want a fresh estimate", got)
	}
	if got := CloseDateAssessment(deal(CloseDateHumanEntered, -1), now, time.UTC); got.MissedEstimate {
		t.Errorf("a person's expired date = %+v, want a first estimate", got)
	}
}
