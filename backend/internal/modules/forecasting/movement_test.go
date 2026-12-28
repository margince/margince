// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package forecasting

import (
	"math/rand"
	"slices"
	"testing"
	"time"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
)

// open builds a contribution that is in the open pipeline at a base amount.
func open(id string, base int64) Contribution {
	return Contribution{
		DealID: id, AmountMinor: &base, Currency: "EUR", BaseMinor: &base,
		Source: SourceStage, StageProbability: 50, WeightedMinor: base / 2,
		InOpen: true, InEvidence: true,
	}
}

func side(version string, rows ...Contribution) snapshotSide {
	return snapshotSide{DefinitionVersion: version, Contributions: rows}
}

// bucketOf answers which bucket a deal landed in, and fails if it landed in
// none or in several — "exactly once" is the rule the identity rests on.
func bucketOf(t *testing.T, m Movement, dealID string) DealDelta {
	t.Helper()
	var found []DealDelta
	for _, d := range m.Deals {
		if d.DealID == dealID {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("deal %s appears in %d deltas, want exactly 1 — a deal counted twice "+
			"doubles its money and breaks the waterfall's identity", dealID, len(found))
	}
	return found[0]
}

// reconciles is the property every case below also asserts: opening plus every
// bucket equals closing, exactly. Both sides are sums of stored integers, so
// this is an identity and not an approximation.
func reconciles(t *testing.T, m Movement) {
	t.Helper()
	total := m.OpeningMinor
	for _, b := range m.Buckets {
		total += b.AmountMinor
	}
	if total != m.ClosingMinor {
		t.Errorf("opening %d plus the buckets is %d, and closing is %d — a waterfall whose "+
			"bars do not reach the closing bar is a picture that has to be explained away",
			m.OpeningMinor, total, m.ClosingMinor)
	}
}

func TestEachBucketInIsolation(t *testing.T) {
	t.Parallel()
	const v = DefinitionVersion

	for _, tc := range []struct {
		name       string
		from, to   snapshotSide
		dealID     string
		wantBucket string
		// Which reading the change is asserted on. Zero value means open.
		reading Reading
	}{
		{
			name: "a deal that was not there before",
			from: side(v), to: side(v, open("d1", 10_000)),
			dealID: "d1", wantBucket: BucketNew,
		},
		{
			name: "a repricing",
			from: side(v, open("d1", 10_000)), to: side(v, open("d1", 15_000)),
			dealID: "d1", wantBucket: BucketAmount,
		},
		{
			// Asserted on the Likely reading, where it moves money: a deal a
			// colleague set below the threshold leaves the Likely total.
			name: "a probability set below Likely, on the reading it moves",
			from: side(v, open("d1", 10_000)),
			to: side(v, withoutEvidence(
				withProbabilitySet(open("d1", 10_000), SourceHuman),
			)),
			dealID: "d1", wantBucket: BucketPushedOut, reading: ReadingEvidence,
		},
		{
			name: "a probability set on the deal, on the weighted reading",
			from: side(v, open("d1", 10_000)),
			to: side(v, func() Contribution {
				c := withProbabilitySet(open("d1", 10_000), SourceHuman)
				c.StageProbability, c.WeightedMinor = 80, 8_000
				return c
			}()),
			dealID: "d1", wantBucket: BucketCategory, reading: ReadingWeighted,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reading := tc.reading
			if reading == "" {
				reading = ReadingOpen
			}
			m := Classify(reading, tc.from, tc.to)
			if got := bucketOf(t, m, tc.dealID).Bucket; got != tc.wantBucket {
				t.Errorf("deal landed in %q, want %q", got, tc.wantBucket)
			}
			reconciles(t, m)
		})
	}
}

// A stage's probability moving is a WEIGHTED-reading event. It changes no open
// pipeline at all, which is why the bucket has to be tested on the reading it
// actually moves.
func TestAStageWeightChangeMovesTheWeightedReading(t *testing.T) {
	t.Parallel()
	was := open("d1", 10_000)
	now := open("d1", 10_000)
	now.StageProbability = 80
	now.WeightedMinor = 8_000

	m := Classify(ReadingWeighted, side(DefinitionVersion, was), side(DefinitionVersion, now))
	if got := bucketOf(t, m, "d1").Bucket; got != BucketStageWeight {
		t.Errorf("a probability change landed in %q, want %q", got, BucketStageWeight)
	}
	reconciles(t, m)
}

// A chance that moves while the deal stays in its stage is the record moving.
// So is a risk effect that moves on its own.
func TestAChanceMovedWithoutAStageMoveIsARecordChange(t *testing.T) {
	t.Parallel()
	was := open("d1", 10_000)
	was.StageID = "s1"
	moved := was
	moved.StageProbability, moved.WeightedMinor = 62, 6_200
	half := 0.5
	risky := was
	risky.Effect, risky.WeightedMinor = &half, 3_300
	for name, now := range map[string]Contribution{"chance": moved, "effect": risky} {
		m := Classify(ReadingWeighted, side(DefinitionVersion, was), side(DefinitionVersion, now))
		row := bucketOf(t, m, "d1")
		if row.Bucket != BucketRecordChanged || !slices.Contains(row.Causes, BucketRecordChanged) {
			t.Errorf("%s: bucket %q causes %v, want %q", name, row.Bucket, row.Causes, BucketRecordChanged)
		}
		reconciles(t, m)
	}
	staged := moved
	staged.StageID = "s2"
	m := Classify(ReadingWeighted, side(DefinitionVersion, was), side(DefinitionVersion, staged))
	if got := bucketOf(t, m, "d1").Bucket; got != BucketStageWeight {
		t.Errorf("a stage move landed in %q, want %q", got, BucketStageWeight)
	}
}

// The escape cases. Each one silently breaks the identity if it is not handled,
// which is why they are planted rather than left to a generator to stumble on.

func TestADealArchivedBetweenSnapshotsLeavesThroughABucket(t *testing.T) {
	t.Parallel()
	// Absent from the closing snapshot entirely: archived, or moved out of the
	// caller's scope. Without a bucket its money vanishes and the waterfall
	// stops reconciling with no row to explain where it went.
	m := Classify(ReadingOpen, side(DefinitionVersion, open("d1", 10_000)), side(DefinitionVersion))
	delta := bucketOf(t, m, "d1")
	if delta.Bucket != BucketArchived {
		t.Errorf("a vanished deal landed in %q, want %q", delta.Bucket, BucketArchived)
	}
	if delta.AmountMinor != -10_000 {
		t.Errorf("it took %d out, want -10000 — its whole prior contribution", delta.AmountMinor)
	}
	reconciles(t, m)
}

func TestADealThatBecameUnpricedLeavesThroughAmount(t *testing.T) {
	t.Parallel()
	// Still eligible, still in the period, contributing nothing. Its full prior
	// value has to leave through a bucket a reader can see, not through an
	// exclusion nobody drew.
	now := open("d1", 10_000)
	now.AmountMinor = nil
	now.BaseMinor = nil
	now.WeightedMinor = 0
	now.ExclusionReason = ExcludedUnpriced

	m := Classify(ReadingOpen, side(DefinitionVersion, open("d1", 10_000)), side(DefinitionVersion, now))
	delta := bucketOf(t, m, "d1")
	if delta.Bucket != BucketAmount {
		t.Errorf("a deal that lost its price landed in %q, want %q", delta.Bucket, BucketAmount)
	}
	if delta.AmountMinor != -10_000 {
		t.Errorf("it took %d out, want -10000", delta.AmountMinor)
	}
	reconciles(t, m)
}

func TestADealCreatedAndWonBetweenSnapshotsAppearsOnce(t *testing.T) {
	t.Parallel()
	// Both "new" and "won" are true of it. Counted in both, its money doubles.
	won := open("d1", 10_000)
	won.InOpen, won.InEvidence = false, false
	won.InWon = true

	m := Classify(ReadingOpen, side(DefinitionVersion), side(DefinitionVersion, won))
	// bucketOf fails the test if it appears twice, which is the assertion.
	if len(m.Deals) > 1 {
		t.Errorf("a deal created and won between two snapshots produced %d deltas", len(m.Deals))
	}
	reconciles(t, m)
}

func TestMovementAcrossTheOpenOnlyCoverageCountsIsADefinitionChange(t *testing.T) {
	t.Parallel()
	m := Classify(ReadingOpen,
		side("forecast_v5", open("d1", 10_000)),
		side(DefinitionVersion, open("d1", 12_000)))
	if len(m.Buckets) != 1 || m.Buckets[0].Name != BucketDefinition {
		t.Fatalf("a snapshot frozen under forecast_v5 against %s gave buckets %v, want only %q",
			DefinitionVersion, m.Buckets, BucketDefinition)
	}
}

func TestMovementAcrossTheSignalRulesChangeIsADefinitionChange(t *testing.T) {
	t.Parallel()
	// forecast_v3 learned risk effects under the v1 signal rules, so its weights
	// are not comparable with this build's.
	m := Classify(ReadingOpen,
		side("forecast_v3", open("d1", 10_000)),
		side(DefinitionVersion, open("d1", 12_000)))
	if len(m.Buckets) != 1 || m.Buckets[0].Name != BucketDefinition {
		t.Fatalf("a snapshot frozen under forecast_v3 against %s gave buckets %v, want only %q",
			DefinitionVersion, m.Buckets, BucketDefinition)
	}
	reconciles(t, m)
}

func TestADifferentDefinitionVersionTakesTheWholeDifference(t *testing.T) {
	t.Parallel()
	// A rules change moves numbers without the business moving. Spread across
	// the business buckets it would be reported as sales activity, which is the
	// one thing a manager reading a waterfall must never be told.
	m := Classify(ReadingOpen,
		side("forecast_v1", open("d1", 10_000)),
		side("forecast_v2", open("d1", 15_000)))

	if len(m.Buckets) != 1 || m.Buckets[0].Name != BucketDefinition {
		t.Fatalf("a definition change produced buckets %v, want only %q", m.Buckets, BucketDefinition)
	}
	if m.Buckets[0].AmountMinor != 5_000 {
		t.Errorf("the definition bucket took %d, want the whole 5000 difference", m.Buckets[0].AmountMinor)
	}
	reconciles(t, m)
}

// The property, over random populations. Every case above is one shape; this is
// the claim that holds for shapes nobody wrote down.
func TestTheBucketsAlwaysReachTheClosingTotal(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(20260903))

	for run := range 300 {
		var before, after []Contribution
		for i := range rng.Intn(8) + 1 {
			id := string(rune('a' + i))
			base := int64(rng.Intn(100_000))
			was := open(id, base)

			switch rng.Intn(6) {
			case 0: // unchanged
				before, after = append(before, was), append(after, was)
			case 1: // repriced
				now := open(id, base+int64(rng.Intn(50_000)))
				before, after = append(before, was), append(after, now)
			case 2: // vanished
				before = append(before, was)
			case 3: // arrived
				after = append(after, was)
			case 4: // won
				now := was
				now.InOpen, now.InEvidence = false, false
				now.InWon = true
				before, after = append(before, was), append(after, now)
			case 5: // became unpriced
				now := was
				now.AmountMinor, now.BaseMinor, now.WeightedMinor = nil, nil, 0
				now.ExclusionReason = ExcludedUnpriced
				before, after = append(before, was), append(after, now)
			}
		}
		for _, reading := range []Reading{ReadingOpen, ReadingWeighted, ReadingEvidence} {
			m := Classify(reading, side(DefinitionVersion, before...), side(DefinitionVersion, after...))
			total := m.OpeningMinor
			for _, b := range m.Buckets {
				total += b.AmountMinor
			}
			if total != m.ClosingMinor {
				t.Fatalf("run %d, reading %s: opening %d plus buckets is %d, closing is %d",
					run, reading, m.OpeningMinor, total, m.ClosingMinor)
			}
		}
	}
}

func withProbabilitySet(c Contribution, source ProbabilitySource) Contribution {
	c.Source = source
	return c
}

// withoutEvidence is what a drop below the Likely threshold does: the deal
// stays open pipeline and leaves the reading that claims confirmed support.
func withoutEvidence(c Contribution) Contribution {
	c.InEvidence = false
	return c
}

var _ = time.Now

// Every bucket a classification can produce must be in the drawing order, or
// its money is silently dropped when the buckets are assembled — the totals
// would then disagree with the deltas that produced them, and the identity
// would fail only for the inputs that reach the missing name.
//
// Derived from the constants rather than written as a list: a bucket added to
// the classifier and forgotten here would otherwise be exactly the case this
// cannot see.
func TestEveryBucketNameIsDrawn(t *testing.T) {
	t.Parallel()
	drawn := map[string]bool{}
	for _, name := range bucketOrder {
		drawn[name] = true
	}
	for _, name := range []string{
		BucketNew, BucketPulledIn, BucketPushedOut, BucketAmount, BucketCategory,
		BucketStageWeight, BucketRecordChanged,
		BucketWon, BucketLost, BucketArchived, BucketFx, BucketDefinition, BucketModel,
	} {
		if !drawn[name] {
			t.Errorf("bucket %q exists and is never drawn — a deal classified into it "+
				"contributes to no bar, and the buckets stop reaching the closing total", name)
		}
	}
	if len(bucketOrder) != len(drawn) {
		t.Errorf("bucketOrder lists %d names and %d are distinct — a repeated name draws twice",
			len(bucketOrder), len(drawn))
	}
}

// A deal won in the opening and open again in the closing. Reopening is real —
// a deal marked won by mistake, or a renewal reversed — and it must not fall
// through the outcome chain into the model bucket, which would report a
// business event as a scoring change.
func TestAReopenedDealIsNotReportedAsAModelChange(t *testing.T) {
	t.Parallel()
	was := open("d1", 10_000)
	was.InOpen, was.InEvidence = false, false
	was.InWon = true

	m := Classify(ReadingOpen, side(DefinitionVersion, was), side(DefinitionVersion, open("d1", 10_000)))
	delta := bucketOf(t, m, "d1")
	if delta.Bucket == BucketModel {
		t.Errorf("a deal that reopened landed in %q — reopening is something the business "+
			"did, and the model bucket exists to hold what it did NOT do", delta.Bucket)
	}
	reconciles(t, m)
}

func TestADealThatWasLostBetweenSnapshotsLeavesAsLost(t *testing.T) {
	t.Parallel()
	lost := open("d1", 10_000)
	lost.InOpen, lost.InEvidence, lost.InLost = false, false, true

	m := Classify(ReadingOpen, side(DefinitionVersion, open("d1", 10_000)), side(DefinitionVersion, lost))
	if delta := bucketOf(t, m, "d1"); delta.Bucket != BucketLost || delta.AmountMinor != -10_000 {
		t.Errorf("a lost deal landed in %q moving %d, want %q moving -10000", delta.Bucket, delta.AmountMinor, BucketLost)
	}
	reconciles(t, m)
}

// A movement names the base currency its two snapshots converted to, so every
// amount in it can be read in that currency.
func TestAMovementNamesItsBaseCurrency(t *testing.T) {
	t.Parallel()
	from, to := side(DefinitionVersion, open("d1", 10_000)), side(DefinitionVersion, open("d1", 12_000))
	from.BaseCurrency, to.BaseCurrency = "EUR", "EUR"

	if got := Classify(ReadingWeighted, from, to).BaseCurrency; got != "EUR" {
		t.Errorf("the movement's base currency = %q, want EUR", got)
	}
}

func TestOnlyADeclaredQualifiedReadingAnswersAsItsBase(t *testing.T) {
	for sent, want := range map[reportsapi.GetForecastMovementParamsReading]Reading{
		"qualified_evidence": ReadingEvidence,
		"qualified_weighted": ReadingWeighted,
		"qualified_open":     "qualified_open",
		"evidence":           ReadingEvidence,
	} {
		if got := movementReading(&sent); got != want {
			t.Errorf("movementReading(%q) = %q, want %q", sent, got, want)
		}
	}
	if got := movementReading(nil); got != ReadingOpen {
		t.Errorf("no reading answered %q, want open", got)
	}
}
