// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// undecidedCase is one deal as the decision reads it, with what the close rule
// made of it.
type undecidedCase struct {
	*closeRuleCase
	decision undecidedFacts
	// doubtful is contact nobody judged to be about this deal.
	doubtful bool
	// privateRefusal is a refusal not every member may read.
	privateRefusal bool
}

// neverAnswered is a deal no customer ever wrote or met about, days old.
func (c *undecidedCase) neverAnswered(days int) {
	c.facts.anyProgressAt, c.facts.sharedProgressAt = nil, nil
	c.subject.Viability.SilentDays = days
	c.subject.Viability.Reasons = []viability.Reason{viability.ReasonNeverContacted}
}

// undone is a close taken back, with a colleague's note logged days ago.
func (c *undecidedCase) undone(noted int) {
	undoneAt, workedAt := closeRuleNow.AddDate(0, 0, -noted-1), closeRuleNow.AddDate(0, 0, -noted)
	c.facts.undoneAt, c.facts.workedAt = &undoneAt, &workedAt
}

// offer is a latest offer that ran out days ago.
func (c *undecidedCase) offer(days int) {
	at := closeRuleNow.AddDate(0, 0, -days)
	c.decision.offerExpired = &at
}

func (c *undecidedCase) decide() assurance.Undecided {
	if !c.doubtful {
		c.decision.affirmedAt = c.facts.anyProgressAt
	}
	if !c.privateRefusal {
		c.decision.sharedRefusalAt = c.facts.refusalAt
	}
	_, standing := decideClose(c.subject, c.facts, c.rules)
	return decideUndecided(c.subject, closeAssessment{standing: standing, facts: c.facts}, c.decision, c.rules)
}

func TestTheInputCheckNamesWhyNoRuleSettlesADeal(t *testing.T) {
	t.Parallel()
	later, earlier := closeRuleNow.AddDate(0, 0, 7), closeRuleNow.AddDate(0, 0, -10)
	const (
		none    = assurance.UndecidedReason("")
		refused = assurance.UndecidedRefusedThenContact
		cold    = assurance.UndecidedColdOutreach
		expired = assurance.UndecidedExpiredOffer
		off     = assurance.UndecidedSilentCloseOff
		asked   = assurance.UndecidedUnansweredRequest
	)
	for _, tc := range []struct {
		name   string
		change func(*undecidedCase)
		want   assurance.UndecidedReason
		days   int
	}{
		{"the close will settle it", func(*undecidedCase) {}, none, 0},
		{"silent with the switch off", func(c *undecidedCase) { c.facts.switchedOn = false }, off, 150},
		{"silent 120 days with the switch off", func(c *undecidedCase) { c.facts.switchedOn = false; c.quiet(120) }, none, 0},
		{"silent 121 days with the switch off", func(c *undecidedCase) { c.facts.switchedOn = false; c.quiet(121) }, off, 121},
		{"under a longer limit", func(c *undecidedCase) { c.facts.switchedOn, c.rules.threshold = false, 200 }, none, 0},
		{"past a longer limit", func(c *undecidedCase) { c.facts.switchedOn, c.rules.threshold = false, 200; c.quiet(201) }, off, 201},
		{"under a shorter limit", func(c *undecidedCase) { c.facts.switchedOn, c.rules.threshold = false, 90; c.quiet(91) }, off, 91},
		{"a private date is not counted out", func(c *undecidedCase) {
			c.facts.switchedOn = false
			c.quiet(130)
			shared := closeRuleNow.AddDate(0, 0, -300)
			c.facts.sharedProgressAt = &shared
		}, off, 120},
		{"cold for 60 days", func(c *undecidedCase) { c.neverAnswered(60) }, none, 0},
		{"cold for 61 days", func(c *undecidedCase) { c.neverAnswered(61) }, cold, 61},
		{"cold and past the limit is closed instead", func(c *undecidedCase) { c.neverAnswered(121) }, none, 0},
		{"cold past the limit with the switch off", func(c *undecidedCase) { c.facts.switchedOn = false; c.neverAnswered(121) }, cold, 121},
		{"cold but just returned to the first stage", func(c *undecidedCase) { c.neverAnswered(90); c.decision.returnedAt = &earlier }, none, 0},
		{"an offer expired 60 days ago", func(c *undecidedCase) { c.quiet(90); c.offer(60) }, none, 0},
		{"an offer expired 61 days ago", func(c *undecidedCase) { c.quiet(90); c.offer(61) }, expired, 0},
		{"progress since the offer expired", func(c *undecidedCase) { c.quiet(20); c.offer(61) }, none, 0},
		{"cold comes before an expired offer", func(c *undecidedCase) { c.neverAnswered(100); c.offer(70) }, cold, 100},
		{"an expired offer comes before the switch", func(c *undecidedCase) { c.facts.switchedOn = false; c.offer(70) }, expired, 0},
		{"contact since the refusal", func(c *undecidedCase) { c.quiet(3); c.refused(20) }, refused, 0},
		{"a refusal nothing answered is closed", func(c *undecidedCase) { c.quiet(30); c.refused(1) }, none, 0},
		{"only doubtful contact since the refusal", func(c *undecidedCase) { c.quiet(3); c.refused(20); c.doubtful = true }, none, 0},
		{"a refusal not everyone may read", func(c *undecidedCase) { c.quiet(3); c.refused(20); c.privateRefusal = true }, none, 0},
		{"cold with a colleague's newer note", func(c *undecidedCase) { c.neverAnswered(100); c.undone(70) }, cold, 60},
		{"returned with an expired offer", func(c *undecidedCase) { c.quiet(90); c.offer(70); c.decision.returnedAt = &earlier }, none, 0},
		{"returned with the switch off", func(c *undecidedCase) { c.facts.switchedOn = false; c.decision.returnedAt = &earlier }, none, 0},
		{"changes turned off for everyone", func(c *undecidedCase) { c.facts.switchedOn, c.rules.autoOff = false, true }, none, 0},
		{"a legal hold", func(c *undecidedCase) { c.quiet(3); c.refused(20); c.facts.legalHold = true }, none, 0},
		{"a wait", func(c *undecidedCase) { c.facts.switchedOn = false; c.facts.waitUntil = &later }, none, 0},
		{"a meeting ahead", func(c *undecidedCase) { c.neverAnswered(90); c.facts.meetingAhead = true }, none, 0},
		{"a reply we owe", func(c *undecidedCase) { c.neverAnswered(90); c.facts.replyOwed = true }, none, 0},
		{"a request never answered", func(c *undecidedCase) { c.facts.unanswered = true }, asked, 0},
		{"a request never answered under the limit", func(c *undecidedCase) { c.facts.unanswered = true; c.quiet(90) }, none, 0},
		{"a request never answered with the switch off", func(c *undecidedCase) { c.facts.switchedOn, c.facts.unanswered = false, true }, asked, 0},
		{"an earlier answer holds", func(c *undecidedCase) { c.neverAnswered(90); c.subject.Viability.AnsweredUntil = &later }, none, 0},
		{"nothing but a low win chance", func(c *undecidedCase) { c.quiet(30); c.subject.WinProbability = 1 }, none, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := &undecidedCase{closeRuleCase: silentDealCase()}
			tc.change(c)
			got := c.decide()
			if got.Reason != tc.want || got.Days != tc.days || got.Held {
				t.Errorf("decided %q after %d days, held %t; want %q after %d", got.Reason, got.Days, got.Held, tc.want, tc.days)
			}
		})
	}
}

// The real assessment drops the refusal once the customer answers, and the
// decision must still name it.
func TestARefusalTheAssessmentDroppedIsStillNamed(t *testing.T) {
	t.Parallel()
	refusedAt, answered := closeRuleNow.AddDate(0, 0, -20), closeRuleNow.AddDate(0, 0, -3)
	got := deals.AssessViability(deals.ViabilityInput{
		CreatedAt: closeRuleNow.AddDate(-1, 0, 0), MailCovered: true,
		LastCustomerProgressAt: &answered, LastCustomerRefusalAt: &refusedAt,
	}, closeRuleNow, time.UTC)
	if slices.Contains(got.Reasons, viability.ReasonCustomerDeclined) {
		t.Fatalf("the assessment reads %v; this test needs it to have dropped the refusal", got.Reasons)
	}
	c := &undecidedCase{closeRuleCase: silentDealCase()}
	c.facts.anyProgressAt, c.facts.sharedProgressAt, c.facts.refusalAt = &answered, &answered, &refusedAt
	c.subject.Viability = &assurance.SubjectViability{Reasons: got.Reasons, SilentDays: got.SilentDays}
	if decided := c.decide(); decided.Reason != assurance.UndecidedRefusedThenContact {
		t.Errorf("decided %q, want %q", decided.Reason, assurance.UndecidedRefusedThenContact)
	}
}

func TestMailNobodyReadHoldsTheDecision(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*closeRuleCase){
		"a mailbox not read": func(c *closeRuleCase) { c.facts.mailRead = false },
		"coverage unknown": func(c *closeRuleCase) {
			c.subject.Viability.Reasons = []viability.Reason{viability.ReasonCoverageUnknown}
		},
		"mail still filing in": func(c *closeRuleCase) { c.rules.silenceHeld = true },
	} {
		c := &undecidedCase{closeRuleCase: silentDealCase()}
		c.facts.switchedOn = false
		change(c.closeRuleCase)
		if got := c.decide(); !got.Held || got.Reason != "" {
			t.Errorf("%s: decided %+v, want held with no reason", name, got)
		}
	}
}
