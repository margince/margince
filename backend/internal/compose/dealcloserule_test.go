// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

var closeRuleNow = time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)

// closeRuleCase is a deal the customer has left silent for 150 days, which
// closes unless the case changes something.
type closeRuleCase struct {
	subject assurance.Subject
	facts   closeFacts
	rules   closeRules
}

func silentDealCase() *closeRuleCase {
	spoke := closeRuleNow.AddDate(0, 0, -150)
	return &closeRuleCase{
		subject: assurance.Subject{
			DealID: ids.NewV7().String(), Owner: ids.NewV7().String(),
			Viability: &assurance.SubjectViability{Reasons: []viability.Reason{viability.ReasonCustomerSilent}, SilentDays: 150},
		},
		facts: closeFacts{switchedOn: true, mailRead: true, anyProgressAt: &spoke, sharedProgressAt: &spoke},
		rules: closeRules{threshold: 120, now: closeRuleNow, zone: time.UTC},
	}
}

func (c *closeRuleCase) quiet(days int) {
	spoke := closeRuleNow.AddDate(0, 0, -days)
	c.facts.anyProgressAt, c.facts.sharedProgressAt = &spoke, &spoke
	c.subject.Viability.SilentDays = days
}

func (c *closeRuleCase) refused(daysAgo int) {
	at := closeRuleNow.AddDate(0, 0, -daysAgo)
	c.facts.refusalAt = &at
	c.subject.Viability.Reasons = []viability.Reason{viability.ReasonCustomerDeclined}
}

func TestTheCloseRuleNamesWhatItDecided(t *testing.T) {
	t.Parallel()
	later := closeRuleNow.AddDate(0, 0, 7)
	for _, tc := range []struct {
		name   string
		change func(*closeRuleCase)
		want   closeReason
		on     string
	}{
		{"silent past the limit", func(*closeRuleCase) {}, closeDue, ""},
		{"the customer refused", func(c *closeRuleCase) { c.quiet(3); c.refused(1) }, closeDue, ""},
		{"a refusal does not wait for the mail backfill", func(c *closeRuleCase) { c.rules.silenceHeld = true; c.quiet(3); c.refused(1) }, closeDue, ""},
		{"no owner", func(c *closeRuleCase) { c.subject.Owner = "" }, closeNoOwner, ""},
		{"an owner who left", func(c *closeRuleCase) { c.facts.ownerGone = true }, closeNoOwner, ""},
		{"a legal hold", func(c *closeRuleCase) { c.facts.legalHold = true }, closeLegalHold, ""},
		{"updates paused", func(c *closeRuleCase) { c.rules.paused = true }, closeUpdatesPaused, ""},
		{"the switch is off", func(c *closeRuleCase) { c.facts.switchedOn = false }, closeSwitchedOff, ""},
		{"no lost stage", func(c *closeRuleCase) { c.facts.noLostStage = true }, closeNoLostStage, ""},
		{"a mailbox not read", func(c *closeRuleCase) { c.facts.mailRead = false }, closeMailUnread, ""},
		{"coverage unknown", func(c *closeRuleCase) {
			c.subject.Viability.Reasons = []viability.Reason{viability.ReasonCoverageUnknown}
		}, closeMailUnread, ""},
		{"no assessment", func(c *closeRuleCase) { c.subject.Viability = nil }, closeMailUnread, ""},
		{"a wait", func(c *closeRuleCase) { c.facts.waitUntil = &later }, closeCustomerWaiting, "2027-03-17"},
		{"a meeting ahead", func(c *closeRuleCase) { c.facts.meetingAhead, c.facts.meetingAt = true, &later }, closeMeetingAhead, "2027-03-17"},
		{"a reply we owe", func(c *closeRuleCase) { c.facts.replyOwed = true }, closeReplyOwed, ""},
		{"contact since the refusal", func(c *closeRuleCase) { c.quiet(3); c.refused(20) }, closeContactSinceNo, ""},
		{"an earlier answer still holds", func(c *closeRuleCase) {
			c.subject.Viability.Reasons, c.subject.Viability.AnsweredUntil = nil, &later
		}, closeAnsweredEarlier, "2027-03-17"},
		{"the backfill is still filing", func(c *closeRuleCase) { c.rules.silenceHeld = true }, closeMailStillFiling, ""},
		{"not silent long enough", func(c *closeRuleCase) { c.quiet(100) }, closeSilenceTooShort, "2027-03-31"},
		{"a colleague worked it after an Undo", func(c *closeRuleCase) {
			undone, worked := closeRuleNow.AddDate(0, 0, -20), closeRuleNow.AddDate(0, 0, -10)
			c.facts.undoneAt, c.facts.workedAt = &undone, &worked
		}, closeSilenceTooShort, "2027-06-29"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := silentDealCase()
			tc.change(c)
			decision, standing := decideClose(c.subject, c.facts, c.rules)
			on := ""
			if standing.on != nil {
				on = standing.on.Format(time.DateOnly)
			}
			if standing.reason != tc.want || on != tc.on {
				t.Errorf("standing = %s %q, want %s %q", standing.reason, on, tc.want, tc.on)
			}
			if (decision != closeDecision{}) != (tc.want == closeDue) {
				t.Errorf("decision = %+v for reason %s, want one only for a close", decision, standing.reason)
			}
		})
	}
}

func TestAColleaguesAnswerPlacesAMessageFiledOnNoOtherDeal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		facts dealScopeFacts
		want  bool
	}{
		{"nobody answered", dealScopeFacts{Relevance: "relevant", Others: []competingDeal{{}}}, false},
		{"answered for this deal", dealScopeFacts{Claimed: true, Others: []competingDeal{{}}}, true},
		{"also filed on another deal", dealScopeFacts{Claimed: true, Others: []competingDeal{{Filed: true}}}, false},
	} {
		if got := tc.facts.colleagueSaidThisDeal(); got != tc.want {
			t.Errorf("%s: placed = %t, want %t", tc.name, got, tc.want)
		}
	}
}
