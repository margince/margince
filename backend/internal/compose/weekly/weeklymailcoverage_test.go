// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package weekly

// What the weekly message says about a figure its source never measured. The
// Home panel says "Not recorded" for these, and a message printing 0 beside it
// would tell the rep their week was empty on no evidence.

import (
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

func coverageOf(status crmcontracts.WeeklyFigureCoverageStatus, since *time.Time) *crmcontracts.WeeklyFigureCoverage {
	return &crmcontracts.WeeklyFigureCoverage{Status: status, RecordedSince: since}
}

// coveredFixture is mailFixture frozen with coverage, in a zone east of UTC so
// a date read without the zone lands on the wrong day.
func coveredFixture(set crmcontracts.WeeklyFigureCoverageSet) Review {
	review := mailFixture()
	review.NumericSummary = &crmcontracts.WeeklyNumericSummary{
		Timezone: "Europe/Berlin", BookingsCoverage: readBookings, FigureCoverage: &set,
	}
	return review
}

// readBookings is a bookings read that saw everything, so Won is a measurement.
var readBookings = crmcontracts.ReportingCoverage{Status: crmcontracts.ReportingStatusOk}

func everyFamilyNotRecorded(since time.Time) crmcontracts.WeeklyFigureCoverageSet {
	notRecorded := coverageOf(crmcontracts.WeeklyFigureCoverageStatusNotRecorded, &since)
	return crmcontracts.WeeklyFigureCoverageSet{
		Deals: notRecorded, Tasks: notRecorded, Meetings: notRecorded, Leads: notRecorded, Commitments: notRecorded,
	}
}

// rowOf is the body line a tally label opens. A missing row fails the test, so
// no assertion on a row can pass because the row is gone.
func rowOf(t *testing.T, body, label string) string {
	t.Helper()
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, label) {
			return line
		}
	}
	t.Fatalf("the message has no %q row:\n%s", label, body)
	return ""
}

// 22:30 UTC on the 14th is the 15th in Berlin, which is the date the panel
// prints for a Berlin installation.
var firstRecord = time.Date(2026, 6, 14, 22, 30, 0, 0, time.UTC)

func TestAWeekBeforeEverySourceSaysSoAndPrintsNoZero(t *testing.T) {
	body := MailBody(coveredFixture(everyFamilyNotRecorded(firstRecord)), "", english)

	for _, want := range []string{
		"No records this far back",
		"Not recorded · Recorded from 15 Jun 2026",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the message does not say %q:\n%s", want, body)
		}
	}
	for _, label := range []string{"Due tasks completed:", "Deals won:", "Open at week’s end:"} {
		if row := rowOf(t, body, label); !strings.HasSuffix(row, "Not recorded · Recorded from 15 Jun 2026") {
			t.Errorf("the %q row prints a figure its source never measured: %q", label, row)
		}
	}
	// Internal proposal counters do not become customer results.
	if strings.Contains(body, "4 yes · 2 no") {
		t.Errorf("the message exposed internal approval counters:\n%s", body)
	}
}

// A family the review states nothing about counts as measured, as on the panel.
// A seat without lead read is never told its week predates the records.
func TestAWeekWithAnUnstatedFamilyIsNotCalledBeforeHistory(t *testing.T) {
	set := everyFamilyNotRecorded(firstRecord)
	set.Leads = nil

	body := MailBody(coveredFixture(set), "", english)

	if strings.Contains(body, "falls before the first records") {
		t.Errorf("an unstated family still produced the before-history line:\n%s", body)
	}
	if !strings.Contains(body, "Not recorded") {
		t.Errorf("the unrecorded figures lost their own statement:\n%s", body)
	}
}

// A scope with no record of any source dates no start. The panel reads its
// week as quiet, never as a week before the records.
func TestAQuietWeekWithNoRecordsIsNotCalledBeforeHistory(t *testing.T) {
	empty := coverageOf(crmcontracts.WeeklyFigureCoverageStatusNotRecorded, nil)
	set := crmcontracts.WeeklyFigureCoverageSet{
		Deals: empty, Tasks: empty, Meetings: empty, Leads: empty, Commitments: empty,
	}

	body := MailBody(coveredFixture(set), "", english)

	if strings.Contains(body, "falls before the first records") {
		t.Errorf("a scope with no records produced the before-history line:\n%s", body)
	}
	if !strings.Contains(body, "Not recorded · No information recorded for this part of the report") {
		t.Errorf("the undated figures lost their own statement:\n%s", body)
	}
}

func TestAPartialWeekKeepsItsCountAndSaysWhenCountingBegan(t *testing.T) {
	recorded := coverageOf(crmcontracts.WeeklyFigureCoverageStatusRecorded, &firstRecord)
	partial := coverageOf(crmcontracts.WeeklyFigureCoverageStatusPartial, &firstRecord)

	body := MailBody(coveredFixture(crmcontracts.WeeklyFigureCoverageSet{Deals: partial, Tasks: recorded}), "", english)

	if row := rowOf(t, body, "Deals won:"); !strings.HasSuffix(row, "1 · Figures cover the period from 15 Jun 2026 only") {
		t.Errorf("the partial deals figure is not qualified with its start: %q", row)
	}
	if row := rowOf(t, body, "Due tasks completed:"); !strings.HasSuffix(row, " 7 of 9") {
		t.Errorf("a fully recorded figure gained a qualifier: %q", row)
	}
}

func TestAReviewFrozenBeforeCoverageReadsAsItAlwaysDid(t *testing.T) {
	review := mailFixture()
	review.NumericSummary = &crmcontracts.WeeklyNumericSummary{Timezone: "Europe/Berlin", BookingsCoverage: readBookings}

	if got, want := MailBody(review, "", english), MailBody(mailFixture(), "", english); got != want {
		t.Errorf("a review with no coverage renders differently:\n%s\nwant:\n%s", got, want)
	}
}

func TestTheCoverageWordsAreTheInstallationsLanguage(t *testing.T) {
	body := MailBody(coveredFixture(everyFamilyNotRecorded(firstRecord)), "", mailcopy.For(string(mailcopy.German)))

	for _, want := range []string{
		"Für diese Woche gibt es keine Daten.",
		"Nicht erfasst · Erfasst ab 15.06.2026",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the German message does not say %q:\n%s", want, body)
		}
	}
}

func TestWonReadsUnavailableWhenItsBookingsWereNotRead(t *testing.T) {
	for name, bookings := range map[string]crmcontracts.ReportingCoverage{
		"withheld":    {Status: crmcontracts.ReportingStatusOk, Withheld: true},
		"unsupported": {Status: crmcontracts.ReportingStatusUnsupported},
	} {
		t.Run(name, func(t *testing.T) {
			review := coveredFixture(crmcontracts.WeeklyFigureCoverageSet{})
			review.NumericSummary.BookingsCoverage = bookings

			body := MailBody(review, "", english)

			if row := rowOf(t, body, "Deals won:"); !strings.HasSuffix(row, " Unavailable") {
				t.Errorf("Won prints a count its bookings read never saw: %q", row)
			}
		})
	}
}

// A partial bookings read marks Won itself; lost and moved, counted from the
// deals alone, stay as they are.
func TestAPartialBookingsReadMarksWonAlone(t *testing.T) {
	review := coveredFixture(crmcontracts.WeeklyFigureCoverageSet{})
	review.NumericSummary.BookingsCoverage = crmcontracts.ReportingCoverage{Status: crmcontracts.ReportingStatusPartial}

	body := MailBody(review, "", english)

	if row := rowOf(t, body, "Deals won:"); !strings.HasSuffix(row, " 1 (partial)") {
		t.Errorf("a partial bookings read did not mark Won: %q", row)
	}
}

// A deals family that has not begun outranks the bookings read, as on the
// panel. The week predating the source is why nothing could be read.
func TestNotRecordedOutranksUnavailable(t *testing.T) {
	review := coveredFixture(everyFamilyNotRecorded(firstRecord))
	review.NumericSummary.BookingsCoverage = crmcontracts.ReportingCoverage{Status: crmcontracts.ReportingStatusUnavailable}

	row := rowOf(t, MailBody(review, "", english), "Deals won:")
	if !strings.HasSuffix(row, "Not recorded · Recorded from 15 Jun 2026") {
		t.Errorf("an unrecorded week does not read as unrecorded: %q", row)
	}
}

// A source with no record at all has no date to give, which is every new seat.
func TestASourceWithNoRecordSaysSoWithoutADate(t *testing.T) {
	never := coverageOf(crmcontracts.WeeklyFigureCoverageStatusNotRecorded, nil)

	body := MailBody(coveredFixture(crmcontracts.WeeklyFigureCoverageSet{Deals: never}), "", english)

	if row := rowOf(t, body, "Deals won:"); !strings.HasSuffix(row, "Not recorded · No information recorded for this part of the report") {
		t.Errorf("a source with no record is not stated as such: %q", row)
	}
}

func TestAnUnknownZoneDatesInUTCAndSaysSo(t *testing.T) {
	review := coveredFixture(everyFamilyNotRecorded(firstRecord))
	review.NumericSummary.Timezone = "Not/AZone"

	if row := rowOf(t, MailBody(review, "", english), "Due tasks completed:"); !strings.HasSuffix(row, "Recorded from 14 Jun 2026 UTC") {
		t.Errorf("an unknown zone did not fall back to a labelled UTC date: %q", row)
	}
}

func TestAnUnreadFigureStaysOutOfTheHeadline(t *testing.T) {
	facts := []emailview.Fact{{Label: english.WeeklyDealsWon, Value: english.WeeklyUnavailable}, {Label: english.WeeklyTasksDelivered, Value: "4"}}

	headline, rest := mailHeadline(facts, english)

	if len(headline) != 1 || headline[0].Value != "4" {
		t.Fatalf("headline = %+v, want only the delivered count", headline)
	}
	if len(rest) != 1 || rest[0].Value != english.WeeklyUnavailable {
		t.Fatalf("an unread figure must stay a plain fact row: %+v", rest)
	}
}
