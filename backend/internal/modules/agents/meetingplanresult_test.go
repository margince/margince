// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Citations carries the whole plan, and this is what says so.
//
// The evidence list names what a tool call reached. A plan field Citations
// does not walk is records read without evidence, so this walks the struct.
func TestCitationsReachesEveryFieldThatCanCarryEvidence(t *testing.T) {
	// One citation planted in every place the struct can hold one, each with
	// its own record id, so a field Citations skips is an id that never arrives.
	var planted []ids.UUID
	var plan MeetingPlanResult
	plantCitations(reflect.ValueOf(&plan).Elem(), func() []MeetingBriefCite {
		id := ids.NewV7()
		planted = append(planted, id)
		return []MeetingBriefCite{{RecordType: "activity", RecordID: id}}
	})
	if len(planted) < 12 {
		t.Fatalf("planted %d citations; the walk no longer reaches the plan's fields", len(planted))
	}

	got := map[ids.UUID]bool{}
	for _, cited := range plan.Citations() {
		got[cited.RecordID] = true
	}
	for i, want := range planted {
		if !got[want] {
			t.Errorf("Citations did not report planted citation %d; "+
				"a field it does not walk is records an agent reads without being charged", i)
		}
	}
}

var citeList = reflect.TypeFor[[]MeetingBriefCite]()

// plantCitations fills every evidence list reachable from value, allocating
// pointers and one-element slices on the way, so a new field is planted too.
func plantCitations(value reflect.Value, cite func() []MeetingBriefCite) {
	switch {
	case value.Type() == citeList:
		value.Set(reflect.ValueOf(cite()))
	case value.Kind() == reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		plantCitations(value.Elem(), cite)
	case value.Kind() == reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		plantCitations(value.Index(0), cite)
	case value.Kind() == reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() {
				plantCitations(value.Field(i), cite)
			}
		}
	}
}
