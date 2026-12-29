// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/briefs"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// withheldFromTheTool names each persisted brief field the agent surface does
// NOT serve, and why.
//
// It is a map rather than an omission because the two are indistinguishable
// from the outside: a field left behind on purpose and one left behind by
// accident both produce a well-formed brief with a reason missing.
var withheldFromTheTool = gatekit.Waive(map[string]string{
	"UserID": "the run is the caller's own — naming them back to themselves adds nothing",

	"RevenueNormMinor": "the workspace-wide base the revenue FACTOR was divided by; the factor is " +
		"served already normalized, so the base explains nothing an agent can act on",
	"RevenueNormCurrency": "what that base is in, withheld with it — a currency qualifying a figure " +
		"this surface does not serve names nothing",

	"Narrative": "the agent's OWN sentence about the night, withheld from the agent. It is the " +
		"only field here the tool's caller wrote rather than read, and handing it back is how a " +
		"loop reads its own output as new information — a second pass would summarize the " +
		"summary. The reader reads it on Home, which is who it was written for",
	"AnnotatedAt": "the stamp on the agent's own write, withheld for the same reason as Narrative: " +
		"it answers 'has a pass run', and the only caller asking is the pass",

	"Finding": "the agent's own prose about this item, withheld on the same ground as Narrative — " +
		"a pass that read back last night's finding would treat it as evidence for tonight's",
})

// Every persisted field of a brief run reaches the tool, or is named as
// withheld.
//
// The mapping is hand-written and the persisted run carries more than the tool
// serves, so the risk is not a wrong value — it is a field quietly left behind,
// which reads as a complete brief with one of its reasons missing. The check is
// derived from the persisted structs, so a field added tomorrow is covered
// without anyone remembering to cover it, and it asserts the VALUE rather than
// the field name: the two shapes deliberately name things differently.
func TestEveryPersistedBriefFieldIsServedOrNamedAsWithheld(t *testing.T) {
	runID, userID, itemID, dealID, evidence := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	generated := time.Date(2026, 8, 8, 6, 11, 0, 0, time.UTC)
	asOf := time.Date(2026, 8, 8, 5, 22, 0, 0, time.UTC)
	stateAt := time.Date(2026, 8, 8, 7, 33, 0, 0, time.UTC)
	snoozedUntil := time.Date(2026, 8, 9, 8, 44, 0, 0, time.UTC)
	meetingID := ids.NewV7()
	annotatedAt := time.Date(2026, 8, 8, 6, 12, 0, 0, time.UTC)
	previousRank := 5
	run := briefs.BriefRun{
		ID: runID, UserID: userID, GeneratedAt: generated, AsOf: asOf,
		LocalDay:       time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
		CandidateCount: 17, RevenueNormMinor: 918_273, RevenueNormCurrency: "CHF",
		FactorsOmitted: []string{"warmth"},
		Narrative:      "Two replies overnight, one deal went quiet.",
		AnnotatedAt:    &annotatedAt,
		PreviousDay:    time.Date(2026, 8, 7, 0, 0, 0, 0, time.UTC),
		Items: []briefs.BriefRunItem{{
			ID: itemID, DealID: dealID, Rank: 3, Composite: 0.815,
			Features: briefs.BriefFeatureVector{
				Winnability: 0.11, Revenue: 0.22, Timing: 0.33, Momentum: 0.44, Warmth: 0.55,
			},
			EvidenceIDs: []ids.UUID{evidence}, State: "snoozed",
			StateAt: &stateAt, SnoozedUntil: &snoozedUntil,
			SnoozedIntent: &commonapi.IntentTime{WallClock: "2026-08-09T10:44:00", Timezone: "Europe/Zurich"},
			ReopenOn:      values.ReopenOnMeeting, ReopenRef: &meetingID,
			Finding:      "He asked about the delivery date yesterday.",
			PreviousRank: &previousRank,
			Lineage: &briefs.ItemLineage{
				DismissedOn:  time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC),
				ReturnedWith: time.Date(2026, 8, 7, 9, 15, 0, 0, time.UTC),
			},
		}},
	}

	served, err := json.Marshal(briefRunToTool(run))
	if err != nil {
		t.Fatalf("marshalling the served run: %v", err)
	}

	// A SERVED field's probe is a wire fragment — key and value together — not
	// a bare value. A served brief is full of uuids, and a uuid is 32 hex
	// digits: a probe of `3` or `17` is found inside one by chance, so an
	// assertion written that way passes with the field dropped.
	//
	// A WITHHELD field's probe is the bare value instead, and deliberately: it
	// is what a LEAK would look like, and a leak need not carry the key this
	// surface would have given it.
	//
	// That makes each of them a collision risk, and the two below are not equal
	// on it. `CHF` is upper case, which no uuid (lower-case hex) or timestamp
	// can contain, so it cannot collide at all. `918273` is six hex digits and
	// COULD appear inside a random uuid — improbably, but the guarantee is
	// probabilistic rather than structural. A future bare-value probe should be
	// chosen the way CHF was, not the way 918273 was.
	assertEveryFieldSurvives(t, "BriefRun", reflect.TypeOf(run), map[string]string{
		"ID": `"brief_id":"` + runID.String(), "UserID": userID.String(),
		"GeneratedAt":    `"generated_at":"2026-08-08T06:11:00Z"`,
		"AsOf":           `"as_of":"2026-08-08T05:22:00Z"`,
		"LocalDay":       `"local_day":"2026-08-08"`,
		"CandidateCount": `"candidate_count":17`,
		"PreviousDay":    `"previous_local_day":"2026-08-07"`,
		"Narrative":      "Two replies overnight, one deal went quiet.",
		"AnnotatedAt":    "2026-08-08T06:12:00Z",
		// Withheld — so the probe is what a LEAK would look like: the value
		// itself, which must appear nowhere in what the tool served.
		"RevenueNormMinor": "918273",
		// Upper case, so no uuid or timestamp in the served document can contain
		// it — the structural version of the guarantee the digits above only
		// have by probability.
		"RevenueNormCurrency": "CHF",
		// Served, not withheld: it says the ORDER the agent is reading is not
		// the order, which no other field on the run can say.
		"FactorsOmitted": `"factors_omitted":["warmth"]`,
		// The items are covered field by field below; what this row asserts is
		// that the list itself arrived.
		"Items": `"deal_id":"` + dealID.String(),
	}, string(served))
	assertEveryFieldSurvives(t, "BriefRunItem", reflect.TypeOf(run.Items[0]), map[string]string{
		"ID": `"item_id":"` + itemID.String(), "DealID": `"deal_id":"` + dealID.String(),
		"Rank": `"rank":3`, "Composite": `"composite":0.815`, "Features": `"momentum":0.44`,
		"PreviousRank": `"previous_rank":5`,
		"EvidenceIDs":  `"evidence_ids":["` + evidence.String(), "State": `"state":"snoozed"`,
		"StateAt": `"state_at":"2026-08-08T07:33:00Z"`, "SnoozedUntil": `"snoozed_until":"2026-08-09T08:44:00Z"`,
		// Served: the reader's chosen clock, so an agent repeats the snooze it was given.
		"SnoozedIntent": `"snoozed_intent":{"timezone":"Europe/Zurich","wall_clock":"2026-08-09T10:44:00"}`,
		// Served, not withheld: without the condition a snooze carrying no
		// moment reads to an agent as one that never lifts, and it would report
		// a deal as abandoned when the contact is waiting for a reply.
		"ReopenOn": `"reopen_on":"meeting"`, "ReopenRef": `"reopen_ref":"` + meetingID.String(),
		"Finding": "He asked about the delivery date yesterday.",
		"Lineage": `"dismissed_on":"2026-08-05"`,
	}, string(served))
	// An entry no field reached names something that is gone, which reads as a
	// deliberate omission while certifying nothing.
	withheldFromTheTool.AssertAllMatched(t)
}

// assertEveryFieldSurvives walks a persisted struct's exported fields and
// requires each one's probe value to appear in what the tool served — unless
// the field is named as withheld, in which case it must NOT appear.
//
// It takes the TYPE rather than a value because that is all it reads: the
// values it checks for are the probes, which the caller wrote and this cannot
// re-derive.
func assertEveryFieldSurvives(t *testing.T, shape string, fields reflect.Type, probes map[string]string, served string) {
	t.Helper()
	for field := range fields.Fields() {
		name := field.Name
		probe, described := probes[name]
		if !described {
			t.Fatalf("%s.%s was added and this test has no probe for it, so nothing here says whether "+
				"the tool serves it or drops it", shape, name)
		}
		// Both directions check the VALUE, never the field name. The two
		// shapes tag their JSON differently from their Go fields, so a check
		// for `"UserID"` in the served bytes would pass over a leak spelled
		// `user_id` — an absence assertion that cannot fail is worse than none.
		if withheldFromTheTool.Waived(t, name) {
			if strings.Contains(served, probe) {
				t.Errorf("%s.%s is ratified as withheld and its value %q is in the served brief anyway:\n%s",
					shape, name, probe, served)
			}
			continue
		}
		if !strings.Contains(served, probe) {
			t.Errorf("%s.%s does not reach the served brief: %q is nowhere in\n%s", shape, name, probe, served)
		}
	}
}

// An item with no evidence still carries an empty list rather than null. The
// two are different facts on the wire, and an agent reading `null` has to guess
// which one it is looking at.
func TestABriefItemCarriesAnEmptyEvidenceListRatherThanNull(t *testing.T) {
	served := briefRunToTool(briefs.BriefRun{
		Items: []briefs.BriefRunItem{{ID: ids.NewV7(), DealID: ids.NewV7(), Rank: 1}},
	})

	raw, err := json.Marshal(served)
	if err != nil {
		t.Fatalf("marshalling the served run: %v", err)
	}
	if !strings.Contains(string(raw), `"evidence_ids":[]`) {
		t.Errorf("an item with no evidence serves null:\n%s", raw)
	}
}
