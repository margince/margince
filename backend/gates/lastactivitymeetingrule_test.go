// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H2

package gates

// last_activity_at on deal, contact, company and project skips a task and a
// canceled or no-show meeting, and counts only what has happened. A past
// meeting counts whether or not anyone reported it held.
// relstrength.LastActivityCountsSQL spells all three.
//
// The last_activity_of_* SQL functions fold the column and cannot call Go, so
// their migration carries the rule's rendered text. This gate holds every arm
// to it, and holds the Go reads of the same question to the same call.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// gatekit:fixture the Go reads of a record's last touch that do not read
// last_activity_at, each with what it computes.
var meetingRuleReaders = map[string]string{
	"internal/modules/deals/health.go":               "deal health's recency evidence",
	"internal/modules/contacts/lead_read.go":         "a lead's last activity",
	"internal/compose/contact360/lasttouch.go":       "a contact's last inbound and outbound touch",
	"internal/modules/deals/quietfacts.go":           "a deal's last interaction each way, cited in the close-date review",
	"internal/modules/activities/lasttouch.go":       "the last genuine engagement that holds back a no-activity reminder",
	"internal/modules/deals/lastemail.go":            "the newest email on a deal's board card",
	"internal/modules/activities/projectcoverage.go": "the project page's last update",
}

func TestNoLastActivityClockCountsACalledOffMeeting(t *testing.T) {
	t.Parallel()
	bodies := currentRecencyBodies(t)
	rule := relstrength.LastActivityCountsSQL("a", "now()")
	// Every function a migration names last_activity_of_*, so a new clock is
	// held to the rule without joining a list (currentRecencyBodies).
	for _, name := range sortedKeys(bodies) {
		body := bodies[name]
		arms := activityArms(body)
		if len(arms) == 0 {
			t.Errorf("%s: no activity join found, so the gate cannot see this function's shape", name)
			continue
		}
		if missing := armsMissing(body, rule); len(missing) > 0 {
			t.Errorf("%s: activity arms %v of %d do not carry %q, so a task, a canceled or no-show meeting, "+
				"or one still ahead, can keep the record looking recently active. Replace the function in a "+
				"new migration with the rule's current text in every arm.", name, missing, len(arms), rule)
		}
	}
	spellings := ruleSpellings()
	for name, rendered := range spellings {
		if !strings.Contains(rendered, rule) {
			t.Errorf("relstrength.%s no longer renders %q, so a reader calling it can count a canceled meeting", name, rule)
		}
	}
	for file, what := range meetingRuleReaders {
		src, err := gatekit.ReadText(file)
		if err != nil {
			t.Errorf("%s (%s): %v", file, what, err)
			continue
		}
		if !callsARuleSpelling(src, spellings) {
			t.Errorf("%s no longer calls relstrength.LastActivityCountsSQL, so %s can count a canceled "+
				"meeting, or one still ahead, as a touch", file, what)
		}
	}
}

// ruleSpellings renders each relstrength call that carries the meeting rule.
// The loop above checks the rendering, so a name here proves nothing alone.
func ruleSpellings() map[string]string {
	return map[string]string{
		"LastActivityCountsSQL":     relstrength.LastActivityCountsSQL("a", "now()"),
		"ExternalActivityCountsSQL": relstrength.ExternalActivityCountsSQL("a", "now()"),
		"DirectionClockSQL":         relstrength.DirectionClockSQL("a", "now()"),
		"HeardFromSQL":              relstrength.HeardFromSQL("a", "now()", "true"),
	}
}

func callsARuleSpelling(src string, spellings map[string]string) bool {
	for name := range spellings {
		if strings.Contains(src, "relstrength."+name+"(") {
			return true
		}
	}
	return false
}

// armsMissing answers the 1-based activity arms of body that do not carry rule.
func armsMissing(body, rule string) []int {
	var missing []int
	for i, arm := range activityArms(body) {
		if !strings.Contains(arm, rule) {
			missing = append(missing, i+1)
		}
	}
	return missing
}

// TestTheClockGateSeesAMissingKindBound proves the arm check fails on a body
// that keeps the meeting and time halves of the rule and drops the kind half.
func TestTheClockGateSeesAMissingKindBound(t *testing.T) {
	t.Parallel()
	rule := relstrength.LastActivityCountsSQL("a", "now()")
	kind := relstrength.LastActivityKindSQL("a")
	if !strings.Contains(rule, kind) {
		t.Fatalf("LastActivityCountsSQL %q does not carry the kind bound %q", rule, kind)
	}
	stripped := strings.Replace(rule, kind+" AND ", "", 1)
	body := "SELECT max(a.occurred_at) FROM activity_link l JOIN activity a ON a.id = l.activity_id AND " + stripped
	if missing := armsMissing(body, rule); len(missing) != 1 {
		t.Fatalf("a body without the kind bound passed the arm check: %q", body)
	}
}

// activityArms splits a function body at UNION ALL and answers the parts that
// join activity; a function without a union is one arm. Each arm is checked on
// its own, so a rule written twice in one cannot cover its absence in another.
func activityArms(body string) []string {
	var arms []string
	for part := range strings.SplitSeq(body, "UNION ALL") {
		if strings.Contains(part, "activity a ON a.id = l.activity_id") {
			arms = append(arms, part)
		}
	}
	return arms
}
