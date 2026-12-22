// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// healthyFacts is an open deal with recent activity and a meeting booked in
// three days: the one shape the records call live.
func healthyFacts() facts {
	last := testNow.AddDate(0, 0, -2)
	return facts{
		deal: openDeal(), now: testNow, loc: time.UTC, lang: "en",
		nextMeeting: booked(testNow.AddDate(0, 0, 3)),
		health: &deals.DealHealth{
			Health:   0.8,
			Factors:  deals.DealHealthFactors{ActivityRecency: 0.9, StageVelocity: 0.8, Engagement: 0.7, Commitments: 1},
			Evidence: deals.DealHealthEvidence{LastActivityAt: &last},
		},
	}
}

func floorCall(t *testing.T, f facts) *crmcontracts.DealStatusCardVerdict {
	t.Helper()
	card := composeDeterministic(f, moveNone())
	if card.Verdict == nil {
		return nil
	}
	if len(card.Verdict.Because.Sentences) != 1 || card.Verdict.Because.Sentences[0].Text == "" {
		t.Fatalf("the floor's call rests on %+v, want one sentence", card.Verdict.Because.Sentences)
	}
	return card.Verdict
}

func driverKind(v *crmcontracts.DealStatusCardVerdict) crmcontracts.DealVerdictDriverKind {
	if v == nil || v.Driver == nil {
		return ""
	}
	return v.Driver.Kind
}

func TestAHealthyOpenDealWithAMeetingBookedIsLiveAndSaysSo(t *testing.T) {
	got := floorCall(t, healthyFacts())
	if got == nil || got.Standing != standingLive || driverKind(got) != crmcontracts.DealVerdictDriverKindMeetingBooked {
		t.Fatalf("verdict = %+v, want live on the booked meeting", got)
	}
	if got.Driver.Days == nil || *got.Driver.Days != 3 || !strings.Contains(got.Because.Sentences[0].Text, "in 3 days") {
		t.Fatalf("driver = %+v, because = %q, want the meeting in 3 days", got.Driver, got.Because.Sentences[0].Text)
	}
}

func TestAnOpenTaskIsTheAgreedStepThatKeepsADealLive(t *testing.T) {
	f := healthyFacts()
	f.nextMeeting = nil
	f.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send the revised offer"}}
	got := floorCall(t, f)
	if got == nil || got.Standing != standingLive || driverKind(got) != crmcontracts.DealVerdictDriverKindNextStepOpen {
		t.Fatalf("verdict = %+v, want live on the open task", got)
	}
}

// Every risk the deal page prints beside the word keeps the deal off live.
// The first open one in the contract's order is the driver.
func TestAnOpenRiskIsNeverCalledLiveAndDrivesTheCall(t *testing.T) {
	cases := map[string]struct {
		arrange func(*facts)
		want    crmcontracts.DealVerdictDriverKind
		days    int
	}{
		"buyer waiting": {func(f *facts) {
			f.currentRequests = []crmcontracts.Activity{inboundMail(testNow.AddDate(0, 0, -4))}
		}, crmcontracts.DealVerdictDriverKindReplyOwed, 4},
		"task overdue": {func(f *facts) {
			f.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send the offer", Overdue: true}}
		}, crmcontracts.DealVerdictDriverKindOverdueTask, -1},
		"nothing filed":  {func(f *facts) { f.health.Evidence.LastActivityAt = nil }, crmcontracts.DealVerdictDriverKindNoActivity, -1},
		"stalled":        {func(f *facts) { f.health.Evidence.Stalled = true }, crmcontracts.DealVerdictDriverKindStalled, 2},
		"close passed":   {func(f *facts) { f.deal.ExpectedCloseDate = closeDate(testNow.AddDate(0, 0, -5)) }, crmcontracts.DealVerdictDriverKindClosePassed, 5},
		"nothing agreed": {func(f *facts) { f.nextMeeting = nil }, crmcontracts.DealVerdictDriverKindNoNextStep, -1},
		"no engaged champion": {func(f *facts) {
			f.coverageRisks = []CoverageRisk{{Kind: "coverage_gap", Summary: "No engaged champion."}}
		}, crmcontracts.DealVerdictDriverKindCoverageGap, -1},
		"single-threaded": {func(f *facts) {
			f.coverageRisks = []CoverageRisk{{Kind: "single_threaded_theirs", Summary: "The deal rests on one relationship."}}
		}, crmcontracts.DealVerdictDriverKindSingleThreadedTheirs, -1},
		"health at risk": {func(f *facts) { f.health.AtRisk = true }, crmcontracts.DealVerdictDriverKindHealth, -1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := healthyFacts()
			tc.arrange(&f)
			got := floorCall(t, f)
			if got == nil || got.Standing != standingDrifting || driverKind(got) != tc.want {
				t.Fatalf("verdict = %+v, want drifting driven by %s", got, tc.want)
			}
			if tc.days >= 0 && (got.Driver.Days == nil || *got.Driver.Days != tc.days) {
				t.Fatalf("driver = %+v, want %d days", got.Driver, tc.days)
			}
		})
	}
}

// The sentence names what drives the call, and quotes no subject a message lacks.
func TestADriftingCallSaysWhatDrivesIt(t *testing.T) {
	overdue := func(subject string) activities.OpenTask {
		return activities.OpenTask{ID: ids.NewV7(), Subject: subject, Overdue: true}
	}
	waiting := func(subject string) func(*facts) {
		return func(f *facts) {
			mail := inboundMail(testNow.AddDate(0, 0, -4))
			mail.Subject = &subject
			f.currentRequests = []crmcontracts.Activity{mail}
		}
	}
	cases := map[string]struct {
		arrange func(*facts)
		says    string
		count   int
	}{
		"a reply owed":           {waiting("Pricing"), "A reply is owed on “Pricing”, received 4 days ago.", 0},
		"an untitled reply owed": {waiting(""), "A reply is owed on a message received 4 days ago.", 0},
		"one task overdue": {
			func(f *facts) { f.openTasks = []activities.OpenTask{overdue("Send the offer")} },
			"An open task on this deal is overdue: Send the offer.", 1,
		},
		"tasks overdue": {
			func(f *facts) { f.openTasks = []activities.OpenTask{overdue("Send the offer"), overdue("Call back")} },
			"2 open tasks on this deal are overdue.", 2,
		},
		"health at risk": {func(f *facts) {
			f.health.AtRisk = true
			f.health.Factors.Commitments = 0.1
			f.health.Evidence.OverdueTaskIDs = make([]ids.UUID, 2)
		}, "2 tasks are overdue.", 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := healthyFacts()
			tc.arrange(&f)
			got := floorCall(t, f)
			if got == nil || got.Because.Sentences[0].Text != tc.says {
				t.Fatalf("verdict = %+v, want it to say %q", got, tc.says)
			}
			if tc.count > 0 && (got.Driver.Count == nil || *got.Driver.Count != tc.count) {
				t.Fatalf("driver = %+v, want a count of %d", got.Driver, tc.count)
			}
		})
	}
}

func TestTheMostUrgentOpenRiskDrivesTheCall(t *testing.T) {
	f := healthyFacts()
	f.nextMeeting = nil
	f.coverageRisks = []CoverageRisk{{Kind: "coverage_gap", Summary: "No engaged champion."}}
	f.deal.ExpectedCloseDate = closeDate(testNow.AddDate(0, 0, -1))
	if got := floorCall(t, f); driverKind(got) != crmcontracts.DealVerdictDriverKindClosePassed {
		t.Fatalf("driver = %s, want the passed close date ahead of nothing agreed and the coverage gap", driverKind(got))
	}
	f.deal.ExpectedCloseDate = nil
	if got := floorCall(t, f); driverKind(got) != crmcontracts.DealVerdictDriverKindNoNextStep {
		t.Fatalf("driver = %s, want nothing agreed ahead of the coverage gap", driverKind(got))
	}
}

func TestNothingAgreedCountsFromTheLastRecordedExchange(t *testing.T) {
	f := healthyFacts()
	f.nextMeeting = nil
	last := inboundMail(testNow.AddDate(0, 0, -19))
	f.contactChecked, f.lastExchange = true, &last
	got := floorCall(t, f)
	if driverKind(got) != crmcontracts.DealVerdictDriverKindNoNextStep || got.Driver.Days == nil || *got.Driver.Days != 19 {
		t.Fatalf("verdict = %+v, want nothing agreed for 19 days", got)
	}
	if !strings.Contains(got.Because.Sentences[0].Text, "19 days ago") || len(got.Because.Sentences[0].Evidence) != 1 {
		t.Fatalf("because = %+v, want the exchange 19 days ago, cited", got.Because.Sentences[0])
	}
}

func TestAFindingWithNoCodeStillKeepsTheDealOffLive(t *testing.T) {
	f := healthyFacts()
	f.coverageRisks = []CoverageRisk{{Kind: "a_rule_this_build_has_no_code_for", Summary: "Something is wrong."}}
	got := floorCall(t, f)
	if got == nil || got.Standing != standingDrifting || got.Driver != nil || got.Because.Sentences[0].Text != "Something is wrong." {
		t.Fatalf("verdict = %+v, want drifting on the finding's own sentence and no driver", got)
	}
}

func TestAClosedDealGetsNoCallFromTheFloor(t *testing.T) {
	f := healthyFacts()
	f.deal.Status = crmcontracts.DealStatusWon
	if got := floorCall(t, f); got != nil {
		t.Fatalf("a won deal was called %+v; its outcome is the call", got)
	}
}

func TestAWrittenLiveCallGivesWayToAnOpenRisk(t *testing.T) {
	risky := healthyFacts()
	risky.coverageRisks = []CoverageRisk{{Kind: "coverage_gap", Summary: "No engaged champion."}}
	calm := healthyFacts()
	cases := map[string]struct {
		f            facts
		written      string
		wantStanding string
		wantDriver   crmcontracts.DealVerdictDriverKind
	}{
		"live over a risk":      {risky, standingLive, standingDrifting, crmcontracts.DealVerdictDriverKindCoverageGap},
		"blocked over a risk":   {risky, "blocked", "blocked", crmcontracts.DealVerdictDriverKindCoverageGap},
		"live with no risk":     {calm, standingLive, standingLive, crmcontracts.DealVerdictDriverKindMeetingBooked},
		"drifting with no risk": {calm, standingDrifting, standingDrifting, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			written := &crmcontracts.DealStatusCardVerdict{Standing: tc.written, Because: crmcontracts.DealStatusCardSection{
				Sentences: []sentence{plain("The model's reason.")},
			}}
			got := writtenVerdict(tc.f, floorVerdict(tc.f), written)
			if got.Standing != tc.wantStanding || driverKind(got) != tc.wantDriver {
				t.Fatalf("verdict = %+v, want %s driven by %q", got, tc.wantStanding, tc.wantDriver)
			}
		})
	}
}

// A coverage finding moves no prompt input, so the cache key carries the floor's
// call. Otherwise a card would keep saying live after the champion went quiet.
func TestTheCacheKeyMovesWhenACoverageFindingOpens(t *testing.T) {
	calm := healthyFacts()
	risky := healthyFacts()
	risky.coverageRisks = []CoverageRisk{{Kind: "coverage_gap", Summary: "No engaged champion."}}
	user := ids.NewV7()
	key := func(f facts) string {
		t.Helper()
		got, err := Fingerprint(project(f, moveNone()), user, "", testNow, time.UTC, "en")
		if err != nil {
			t.Fatalf("fingerprint: %v", err)
		}
		return got
	}
	if key(calm) == key(risky) {
		t.Fatal("a deal that gained a coverage finding kept its cache key")
	}
}

func closeDate(at time.Time) *openapi_types.Date {
	return &openapi_types.Date{Time: time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)}
}

// A deal opened today has had no time for an exchange, a next step or a second
// contact, so none of those calls it drifting. Once it is a few days old they do.
func TestANewDealIsNotCalledDriftingForWhatItHasHadNoTimeToDo(t *testing.T) {
	bare := func(created time.Time) facts {
		f := healthyFacts()
		f.deal.CreatedAt = created
		f.nextMeeting = nil
		f.health.Evidence.LastActivityAt = nil
		f.coverageRisks = []CoverageRisk{{Kind: "single_threaded_theirs", Summary: "The deal rests on one relationship."}}
		return f
	}
	if got := floorCall(t, bare(testNow.Add(-time.Hour))); got != nil {
		t.Fatalf("verdict on a deal opened an hour ago = %+v, want no call yet", got)
	}
	agreed := bare(testNow.Add(-time.Hour))
	agreed.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send pilot pricing"}}
	if got := floorCall(t, agreed); got == nil || got.Standing != standingLive {
		t.Fatalf("verdict on a new deal with a step agreed = %+v, want live", got)
	}
	late := bare(testNow.Add(-time.Hour))
	late.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send the offer", Overdue: true}}
	if got := floorCall(t, late); got == nil || driverKind(got) != crmcontracts.DealVerdictDriverKindOverdueTask {
		t.Fatalf("verdict on a new deal with an overdue task = %+v, want drifting on the task", got)
	}
	if got := floorCall(t, bare(testNow.AddDate(0, 0, -youngDealDays))); got == nil || got.Standing != standingDrifting {
		t.Fatalf("verdict on a deal %d days old = %+v, want drifting", youngDealDays, got)
	}
}

// A stakeholder leaving is an event, not silence, so a new deal still says so,
// with or without a step agreed.
func TestANewDealStillSaysAStakeholderLeft(t *testing.T) {
	for name, agreed := range map[string]bool{"no step yet": false, "step agreed": true} {
		t.Run(name, func(t *testing.T) {
			f := healthyFacts()
			f.deal.CreatedAt = testNow.Add(-time.Hour)
			f.nextMeeting = nil
			f.health.Evidence.LastActivityAt = nil
			f.coverageRisks = []CoverageRisk{{Kind: "stakeholder_left", Summary: "Their CFO has left."}}
			if agreed {
				f.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send pilot pricing"}}
			}
			got := floorCall(t, f)
			if got == nil || driverKind(got) != crmcontracts.DealVerdictDriverKindStakeholderLeft {
				t.Fatalf("verdict on a new deal whose stakeholder left = %+v, want drifting on the departure", got)
			}
		})
	}
}

// The model reads the same empty record, so its own drifting call on a new deal
// gives way too. A call that names something wrong still stands.
func TestAWrittenDriftingCallOnANewDealGivesWayToTheRecords(t *testing.T) {
	quiet := func(created time.Time) facts {
		f := healthyFacts()
		f.deal.CreatedAt = created
		f.nextMeeting = nil
		f.health.Evidence.LastActivityAt = nil
		return f
	}
	today := testNow.Add(-time.Hour)
	agreed := quiet(today)
	agreed.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send pilot pricing"}}
	late := quiet(today)
	late.openTasks = []activities.OpenTask{{ID: ids.NewV7(), Subject: "Send the offer", Overdue: true}}
	cases := map[string]struct {
		f       facts
		written string
		want    string
	}{
		"drifting on a new deal":                  {quiet(today), standingDrifting, ""},
		"drifting on a new deal with a step":      {agreed, standingDrifting, standingLive},
		"drifting on a new deal with a late task": {late, standingDrifting, standingDrifting},
		"blocked on a new deal":                   {quiet(today), "blocked", "blocked"},
		"drifting once the deal is no longer new": {quiet(testNow.AddDate(0, 0, -youngDealDays)), standingDrifting, standingDrifting},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := writtenVerdict(tc.f, floorVerdict(tc.f), &crmcontracts.DealStatusCardVerdict{Standing: tc.written})
			standing := ""
			if got != nil {
				standing = got.Standing
			}
			if standing != tc.want {
				t.Fatalf("standing = %q, want %q", standing, tc.want)
			}
		})
	}
}
