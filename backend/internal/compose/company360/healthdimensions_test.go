// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"os"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// The health card's named dimensions (PO-AC-N-10..12, ADR-0095/A146).
//
// The rule under all of them: a dimension that cannot be READ is absent, never
// rated. Absence is a fact about the reading; a rating is a claim about the
// account, and the two must not render alike.

// commercialStrip builds the state strip's commercial half — the only part
// these ratings read. Built by assigning fields rather than by a composite
// literal: the generated type is an anonymous struct, so restating its shape
// here would be a copy that drifts the moment the contract gains a field.
func commercialStrip(open, stalled int) *companiesapi.Company360StateStrip {
	strip := &companiesapi.Company360StateStrip{}
	strip.Commercial = new(struct {
		BaseCurrency          *string             `json:"base_currency,omitempty"`
		ConvertedCount        int                 `json:"converted_count" minimum:"0"`
		FxAsOf                *openapi_types.Date `json:"fx_as_of,omitempty"`
		NextCloseOn           *openapi_types.Date `json:"next_close_on,omitempty"`
		OpenCount             int                 `json:"open_count" minimum:"0"`
		OpenPipelineMinorBase *int                `json:"open_pipeline_minor_base,omitempty"`
		PricedCount           int                 `json:"priced_count" minimum:"0"`
		StalledCount          int                 `json:"stalled_count" minimum:"0"`
	})
	strip.Commercial.OpenCount = open
	strip.Commercial.StalledCount = stalled
	return strip
}

func TestRelationshipIsAbsentOnAnAccountNobodyHasReached(t *testing.T) {
	health := companiesapi.Company360Health{ActiveContacts: new(0)}
	rateHealthDimensions(&health, nil, relstrength.ReadInTouch(nil, nil, nil, healthNow, time.UTC))

	// Not "at risk": an unstarted relationship is not a failing one, and rating
	// it would put a verdict on something that has not begun.
	if health.Relationship != nil {
		t.Fatalf("relationship = %+v, want absent on an account with no contact", health.Relationship)
	}
}

// healthNow is the instant every relationship case states its dates against.
var healthNow = time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC)

// instantAt is an instant activity at at; nil is none.
func instantAt(at *time.Time) *occurredday.Moment {
	if at == nil {
		return nil
	}
	return &occurredday.Moment{At: *at}
}

func healthDaysAgo(n int) *time.Time {
	at := healthNow.AddDate(0, 0, -n)
	return &at
}

// The relationship rating reads messages from them AND meetings with them,
// held or booked ahead, through the one in-touch rule relstrength holds.
func TestRelationshipReadsWhetherWeAreInTouch(t *testing.T) {
	cases := []struct {
		name           string
		activeContacts int
		lastInbound    *time.Time
		lastMeeting    *time.Time
		nextMeeting    *time.Time
		singleThreaded bool
		want           companiesapi.HealthDimensionRating
		code           companiesapi.HealthDimensionReasonCode
		reasonHas      string
	}{
		{
			name: "no message and no meeting, ever", activeContacts: 2,
			want: companiesapi.HealthDimensionRatingAtRisk, code: companiesapi.HealthDimensionReasonCodeNeverWritten,
			reasonHas: "No message from them",
		},
		{
			name: "old message and no meeting", activeContacts: 2, lastInbound: healthDaysAgo(77),
			want: companiesapi.HealthDimensionRatingAtRisk, code: companiesapi.HealthDimensionReasonCodeQuiet,
			reasonHas: "no meeting for 77 days",
		},
		{
			name: "old message and a meeting held too long ago", activeContacts: 2,
			lastInbound: healthDaysAgo(77), lastMeeting: healthDaysAgo(40),
			want: companiesapi.HealthDimensionRatingAtRisk, code: companiesapi.HealthDimensionReasonCodeQuiet,
			reasonHas: "no meeting for 40 days",
		},
		{
			name: "old message but a meeting three weeks ago", activeContacts: 2,
			lastInbound: healthDaysAgo(77), lastMeeting: healthDaysAgo(21),
			want: companiesapi.HealthDimensionRatingStrong, code: companiesapi.HealthDimensionReasonCodeLastMet,
			reasonHas: "Last met them 21 days ago",
		},
		{
			name: "old message but a meeting booked ahead", activeContacts: 2,
			lastInbound: healthDaysAgo(77), nextMeeting: healthDaysAgo(-2),
			want: companiesapi.HealthDimensionRatingGood, code: companiesapi.HealthDimensionReasonCodeMeetingBooked,
			reasonHas: "is booked",
		},
		{
			name: "only meetings, never a message", activeContacts: 2, lastMeeting: healthDaysAgo(5),
			want: companiesapi.HealthDimensionRatingStrong, code: companiesapi.HealthDimensionReasonCodeLastMet,
			reasonHas: "Last met",
		},
		{
			name: "met recently, but one contact carries it", activeContacts: 1, lastMeeting: healthDaysAgo(21),
			singleThreaded: true,
			want:           companiesapi.HealthDimensionRatingGood, code: companiesapi.HealthDimensionReasonCodeLastMet,
			reasonHas: "Last met them 21 days ago",
		},
		{
			name: "in touch, but one contact carries it", activeContacts: 1, lastInbound: healthDaysAgo(3),
			singleThreaded: true,
			want:           companiesapi.HealthDimensionRatingGood, code: companiesapi.HealthDimensionReasonCodeSingleThreaded,
			reasonHas: "one contact",
		},
		{
			name: "in touch, but a threshold of two calls two contacts too few", activeContacts: 2, lastInbound: healthDaysAgo(3),
			singleThreaded: true,
			want:           companiesapi.HealthDimensionRatingGood, code: companiesapi.HealthDimensionReasonCodeSingleThreaded,
			reasonHas: "only 2 contacts",
		},
		{
			name: "several contacts, recently", activeContacts: 3, lastInbound: healthDaysAgo(3),
			want: companiesapi.HealthDimensionRatingStrong, code: companiesapi.HealthDimensionReasonCodeSeveralContacts,
			reasonHas: "3 contacts",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			health := companiesapi.Company360Health{
				ActiveContacts: new(tc.activeContacts),
				SingleThreaded: new(tc.singleThreaded),
			}
			touch := relstrength.ReadInTouch(instantAt(tc.lastInbound), instantAt(tc.lastMeeting), instantAt(tc.nextMeeting), healthNow, time.UTC)
			rateHealthDimensions(&health, nil, touch)

			got := health.Relationship
			if got == nil {
				t.Fatal("relationship is absent on an account with contacts")
			}
			if got.Rating != tc.want {
				t.Fatalf("rating = %q (%s), want %q", got.Rating, got.Reason, tc.want)
			}
			if got.ReasonCode == nil || *got.ReasonCode != tc.code {
				t.Fatalf("reason code = %v, want %q — without it the reader sees the English sentence in every language",
					got.ReasonCode, tc.code)
			}
			if !strings.Contains(got.Reason, tc.reasonHas) {
				t.Fatalf("reason = %q, want it to name %q — a rating with no sentence behind it is the unexplainable score this model replaced",
					got.Reason, tc.reasonHas)
			}
		})
	}
}

// The values a translated reason renders travel with the code, or the
// translation has nothing to say.
func TestRelationshipReasonCarriesTheValuesItNames(t *testing.T) {
	health := companiesapi.Company360Health{ActiveContacts: new(2), SingleThreaded: new(false)}
	rateHealthDimensions(&health, nil, relstrength.ReadInTouch(instantAt(healthDaysAgo(77)), nil, instantAt(healthDaysAgo(-2)), healthNow, time.UTC))

	params := health.Relationship.ReasonParams
	if params == nil || params.At == nil || !params.At.Equal(*healthDaysAgo(-2)) {
		t.Fatalf("reason params = %+v, want the booked meeting's start, as an instant", params)
	}
	if params.AtPrecision == nil || *params.AtPrecision != commonapi.OccurredPrecisionOccurredPrecisionInstant {
		t.Errorf("at_precision = %v, want instant", params.AtPrecision)
	}
}

// A quiet account names the exchange its count starts from: the later of their
// last message and our last meeting. A timeline beside it then reads as the
// same count.
func TestAQuietRelationshipNamesTheDayItCountsFrom(t *testing.T) {
	health := companiesapi.Company360Health{ActiveContacts: new(2), SingleThreaded: new(false)}
	rateHealthDimensions(&health, nil, relstrength.ReadInTouch(instantAt(healthDaysAgo(77)), instantAt(healthDaysAgo(40)), nil, healthNow, time.UTC))

	params := health.Relationship.ReasonParams
	if params == nil || params.Days == nil || *params.Days != 40 {
		t.Fatalf("reason params = %+v, want 40 days", params)
	}
	if params.At == nil || !params.At.Equal(*healthDaysAgo(40)) {
		t.Fatalf("at = %v, want the last meeting, the later exchange", params.At)
	}
	if params.AtPrecision == nil || *params.AtPrecision != commonapi.OccurredPrecisionOccurredPrecisionInstant {
		t.Errorf("at_precision = %v, want instant", params.AtPrecision)
	}
}

// A day meeting booked ahead is named by its date: the precision travels with
// its stored noon.
func TestABookedDayMeetingCarriesItsPrecision(t *testing.T) {
	health := companiesapi.Company360Health{ActiveContacts: new(2), SingleThreaded: new(false)}
	booked := &occurredday.Moment{At: occurredday.Anchor(healthNow.AddDate(0, 0, 2)), DateOnly: true}
	rateHealthDimensions(&health, nil, relstrength.ReadInTouch(instantAt(healthDaysAgo(77)), nil, booked, healthNow, time.UTC))

	params := health.Relationship.ReasonParams
	if params == nil || params.AtPrecision == nil || *params.AtPrecision != commonapi.OccurredPrecisionOccurredPrecisionDay {
		t.Fatalf("reason params = %+v, want the day meeting's date with precision day", params)
	}
}

func TestCommercialIsAbsentWhenTheReaderHasNoDealGrant(t *testing.T) {
	health := companiesapi.Company360Health{ActiveContacts: new(2)}
	// A nil commercial half is the strip saying the READER cannot see deals.
	rateHealthDimensions(&health, &companiesapi.Company360StateStrip{}, relstrength.InTouch{})

	if health.Commercial != nil {
		t.Fatalf("commercial = %+v, want absent — a withheld section is not a claim about the account", health.Commercial)
	}
}

// An account with no pipeline gets no commercial verdict.
//
// "No open deal" is not a risk: a customer under contract who is not being sold
// to today is in the ordinary state of a customer. Rated at risk it put a red
// verdict on an account that had done nothing to earn one, and the worst-of
// rule then carried that verdict into the account's overall standing.
func TestCommercialIsUnratedWhenNothingIsOpen(t *testing.T) {
	health := companiesapi.Company360Health{}
	rateHealthDimensions(&health, commercialStrip(0, 0), relstrength.InTouch{})

	if health.Commercial != nil {
		t.Fatalf("commercial = %+v, want absent — there is no verdict to give on a pipeline that does not exist",
			health.Commercial)
	}
}

func TestCommercialReadsWhetherWorkIsMoving(t *testing.T) {
	cases := []struct {
		name      string
		open      int
		stalled   int
		want      companiesapi.HealthDimensionRating
		reasonHas string
	}{
		{"everything stalled", 2, 2, companiesapi.HealthDimensionRatingAtRisk, "All 2"},
		{"some stalled", 3, 1, companiesapi.HealthDimensionRatingGood, "1 of 3"},
		{"all moving", 2, 0, companiesapi.HealthDimensionRatingStrong, "none stalled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			health := companiesapi.Company360Health{}
			rateHealthDimensions(&health, commercialStrip(tc.open, tc.stalled), relstrength.InTouch{})

			if health.Commercial == nil {
				t.Fatal("commercial is absent where the strip carried a reading")
			}
			if health.Commercial.Rating != tc.want {
				t.Fatalf("rating = %q, want %q", health.Commercial.Rating, tc.want)
			}
			if !strings.Contains(health.Commercial.Reason, tc.reasonHas) {
				t.Fatalf("reason = %q, want it to name %q", health.Commercial.Reason, tc.reasonHas)
			}
		})
	}
}

// readHealth reads the state strip, so the strip must be assembled FIRST.
//
// The section list is an ordered literal inside `sections`, so this reads the
// source: reordering the two would leave commercial silently absent on every
// account, which renders as "nothing open" rather than as a bug. A comment
// could be ignored; this cannot.
func TestHealthIsAssembledAfterTheStateStripItReads(t *testing.T) {
	raw, err := os.ReadFile("assemble.go")
	if err != nil {
		t.Fatalf("read the assembler: %v", err)
	}
	source := string(raw)
	strip := strings.Index(source, "{sectionStateStrip, a.readStateStrip}")
	health := strings.Index(source, "{sectionHealth, a.readHealth}")
	if strip < 0 || health < 0 {
		t.Fatalf("state strip (%d) or health (%d) is no longer in the section list under that name", strip, health)
	}
	if strip > health {
		t.Fatal("health is assembled BEFORE the state strip it reads — commercial would be absent on every account, and absent renders as \"nothing open\"")
	}
}

// The last-met count follows the zone the dates are drawn in. East of UTC a
// meeting at 15:00 local the day before, read at 01:00 local, is one day ago
// while UTC still says zero. West of UTC the same UTC midnight makes a
// same-evening meeting read "1 day ago" instead of today.
func TestLastMetCountsDaysInTheInstallationZone(t *testing.T) {
	bangkok := time.FixedZone("UTC+7", 7*3600)
	winterNewYork := time.FixedZone("UTC-5", -5*3600)
	cases := []struct {
		name     string
		loc      *time.Location
		met, now time.Time
		days     int
		sentence string
	}{
		{
			name: "east: yesterday afternoon at 01:00 local", loc: bangkok,
			met: time.Date(2026, 10, 6, 8, 0, 0, 0, time.UTC), now: time.Date(2026, 10, 6, 18, 0, 0, 0, time.UTC),
			days: 1, sentence: "Last met them 1 days ago.",
		},
		{
			name: "the same pair counted in UTC", loc: time.UTC,
			met: time.Date(2026, 10, 6, 8, 0, 0, 0, time.UTC), now: time.Date(2026, 10, 6, 18, 0, 0, 0, time.UTC),
			days: 0, sentence: "Last met them today.",
		},
		{
			name: "west: this evening after the UTC midnight", loc: winterNewYork,
			met: time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC), now: time.Date(2026, 12, 6, 1, 0, 0, 0, time.UTC),
			days: 0, sentence: "Last met them today.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			touch := relstrength.ReadInTouch(nil, &occurredday.Moment{At: tc.met}, nil, tc.now, tc.loc)
			if touch.Days != tc.days {
				t.Fatalf("days = %d, want %d", touch.Days, tc.days)
			}
			got := rateRelationship(touch, 2, false)
			if got.Reason != tc.sentence {
				t.Fatalf("reason = %q, want %q", got.Reason, tc.sentence)
			}
		})
	}
}
