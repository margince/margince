// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package redrivecensus

// Every automation says whether running it twice repeats something.
//
// `workflow.Handler.Apply` is documented "idempotent on IdempotencyKey(ev)",
// and nothing enforces it: no Apply in the tree reads that key. The promise
// costs nothing while every run happens once, and becomes load-bearing the
// moment anything re-drives one — a retry then means "the row lands where it
// already was" for one handler and "the customer is told a second time" for
// another, and the caller cannot tell which.
//
// The answer lives on the handler because the handler owns Apply. Keying it on
// the ACTION KIND instead reads as tidier and is wrong: leadRouting plans
// assign_owner and applies it through RouteLead, while the engine's own
// handlers plan the same kind and apply it through applyAssignOwner. One
// vocabulary, two writes.

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// judged names every handler whose re-drive question has been ANSWERED on
// purpose, with the reason, and says what the answer is.
//
// A handler absent from here fails the census below rather than defaulting
// quietly: the zero value of Spec.RedrivableWithoutDuplicating is false, which
// is the safe answer, and a safe answer nobody chose is still nobody's answer.
// The map is what turns "false because unconsidered" into "false because of
// this".
var judged = map[string]struct {
	redrivable bool
	because    string
}{
	// The three clock reminders and the two stage-change starters mint ONE
	// create_task and nothing else (taskeffect.go), applied through
	// ApplyActions, whose create arm claims (handler, occurrence_key,
	// fingerprint) before writing. A second pass loses the claim and folds.
	"no_activity_reminder":     {true, "one claimed create_task; a repeat folds on the effect claim"},
	"check_in_cadence":         {true, "one claimed create_task"},
	"renewal_reminder":         {true, "one claimed create_task"},
	"stage_change_create_task": {true, "one claimed create_task"},
	"route_lead":               {true, "one claimed create_task"},
	"website_inquiry":          {true, "the accepted submission keeps one effect claim and its frozen assignment; replay reuses its task"},
	"chat_conversation":        {true, "hands out only an open reply task nobody holds; a repeat finds it held and writes nothing"},

	// These two plan a side effect nothing folds.
	"stage_change_notify": {false, "plans notify; applyNotify calls the transport unconditionally, so a repeat tells somebody twice"},

	// A retry re-reads the list check's event, which names the list rather than
	// the record the failed firing was about, so the list rules decline one.
	"list_membership_task":      {false, "a retry would replay the list check, not the one record that failed"},
	"list_membership_notify":    {false, "a retry would replay the list check, not the one record that failed"},
	"list_membership_shortlist": {false, "a retry would replay the list check, not the one record that failed"},
	"post_meeting_recap":        {false, "plans draft_email; a repeat composes a second draft and stages a second send behind it"},

	// The contacts and activities handlers bypass ApplyActions entirely and write
	// through their own stores, so the engine's effect claim does not reach
	// them. Each needs its own answer, and only one has been established.
	"recompute_lead_score":           {true, "recomputes a score FROM the records it reads; a second pass over unchanged records lands on the same number"},
	"recompute_lead_score_on_update": {true, "the same recompute on a different trigger"},

	// These write through their own stores, and each was read to the statement
	// that makes a repeat a no-op. The guard is structural in every case — a
	// row lock plus a condition that a completed first pass has already made
	// false — rather than a claim the store happens to hold today.
	"assign_lead_owner":                      {true, "RouteLead returns already_owned and writes nothing once the lead has an owner, under a row lock inside the workspace routing lock"},
	"lead_first_response":                    {true, "stamps only an EARLIER first response; a later-or-equal stamp on an answered lead returns without writing"},
	"lead_call_correction":                   {true, "reads the call and the lead as they stand and puts the stamp where the calls put it; a second pass finds it there"},
	"lead_status_ladder":                     {true, "the ladder only climbs: AdvanceLeadStatus returns unless the current status Advances to the target"},
	"follow_up_auto_resolve_on_sent_proof":   {true, "completes only open tasks; audit evidence preserves an undone completion on replay"},
	"follow_up_auto_resolve":                 {true, "completes only tasks still is_done=false, so a second pass finds none open"},
	"meeting_answers_task":                   {true, "closes only open tasks and reopens only done tasks this meeting answered last, so a second pass finds nothing to change"},
	"meeting_answers_task_on_change":         {true, "the same close and reopen on a different trigger"},
	"follow_up_auto_resolve_on_promoted":     {true, "the same resolve on a different trigger"},
	"follow_up_auto_resolve_on_disqualified": {true, "the same resolve on a different trigger"},
	"follow_up_owner_reconcile":              {true, "reconciles to the owner NOW, selecting on assignee_id IS DISTINCT FROM it, so an aligned task is not selected twice"},
}

// TestEveryAutomationAnswersWhetherItMayRunTwice derives its corpus from the
// constructors compose actually registers, so a handler added to the wiring and
// not here fails on arrival.
func TestEveryAutomationAnswersWhetherItMayRunTwice(t *testing.T) {
	t.Parallel()
	handlers := everyRegisteredHandler()
	if len(handlers) == 0 {
		t.Fatal("no handlers were built, so this census would pass over nothing")
	}
	seen := map[string]bool{}
	for _, h := range handlers {
		spec := h.Spec()
		seen[spec.Name] = true
		answer, ok := judged[spec.Name]
		if !ok {
			t.Errorf("%q has not been judged: decide whether applying its effect a second "+
				"time repeats anything, and say so in `judged` with the reason", spec.Name)
			continue
		}
		if spec.RedrivableWithoutDuplicating != answer.redrivable {
			t.Errorf("%q declares redrivable=%v and the census says %v (%s) — the two have "+
				"to agree, or a caller reads one and a reviewer reads the other",
				spec.Name, spec.RedrivableWithoutDuplicating, answer.redrivable, answer.because)
		}
	}
	// And nothing lingers: a handler removed from the wiring must not keep a
	// judgement here, which would read as coverage of something that is gone.
	for name := range judged {
		if !seen[name] {
			t.Errorf("the census judges %q, which compose no longer registers", name)
		}
	}
}

// A judgement carries a reason, because "false" alone cannot be told from
// "nobody looked" — which is the exact confusion this whole file removes.
func TestEveryJudgementSaysWhy(t *testing.T) {
	t.Parallel()
	for name, answer := range judged {
		if answer.because == "" {
			t.Errorf("%q is judged with no reason, so the next reader cannot tell a decision "+
				"from a default", name)
		}
	}
}

// everyRegisteredHandler builds the handlers compose wires, from the same
// constructors. Nil stores are safe: Spec() reads none of them, and this census
// asks only what each handler DECLARES.
func everyRegisteredHandler() []workflow.Handler {
	handlers := automation.StarterWorkflows(automation.Executors{})
	handlers = append(handlers, contacts.LeadRoutingWorkflow(nil))
	handlers = append(handlers, contacts.LeadScoreWorkflows(nil)...)
	handlers = append(handlers, contacts.LeadSLAWorkflows(nil)...)
	handlers = append(handlers, activities.FollowUpWorkflows(nil)...)
	return append(handlers, activities.OwnershipWorkflows(nil)...)
}

// replaysAfterFailedApply names the handlers whose Apply may run again after a
// failed first Apply. stage_change_notify qualifies because its notice's dedupe
// key is the handler's idempotency key.
// A handler creating records through the effect claim must never join.
// Its replay folds on the earlier firing's unconfirmed claim and loses the record.
var replaysAfterFailedApply = []string{"stage_change_notify"}

func TestOnlyKeyedHandlersReplayAfterAFailedApply(t *testing.T) {
	t.Parallel()
	for _, h := range everyRegisteredHandler() {
		spec := h.Spec()
		allowed := slices.Contains(replaysAfterFailedApply, spec.Name)
		if spec.ReplaysAfterFailedApply != allowed {
			t.Errorf("%q declares ReplaysAfterFailedApply=%v; replaysAfterFailedApply says %v",
				spec.Name, spec.ReplaysAfterFailedApply, allowed)
		}
	}
}
