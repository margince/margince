// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"errors"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	bulkapi "github.com/margince/margince/backend/internal/contracts/bulk"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestEachVerbNamesItsOneParameterAndNoOther(t *testing.T) {
	tag, owner, list, stage := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	note := "why"
	longNote, okNote := strings.Repeat("n", 501), strings.Repeat("é", 500)
	task := &bulkapi.BulkTask{Subject: "Call back"}
	blank := &bulkapi.BulkTask{Subject: "  "}
	one := []bulkapi.BulkItem{{Id: openapi_types.UUID(ids.NewV7()), Version: 1}}
	for name, tc := range map[string]struct {
		change bulkChange
		field  string
	}{
		"add_tag without a tag":                 {bulkChange{verb: bulkapi.BulkVerbAddTag, items: one}, "tag_id"},
		"remove_tag with an owner":              {bulkChange{verb: bulkapi.BulkVerbRemoveTag, items: one, tagID: &tag, ownerID: &owner}, "owner_id"},
		"add_tag with a note":                   {bulkChange{verb: bulkapi.BulkVerbAddTag, items: one, tagID: &tag, note: &note}, "note"},
		"create_task without a task":            {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one}, "task"},
		"create_task with a blank one":          {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one, task: blank}, "task.subject"},
		"create_task with an invisible one":     {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one, task: &bulkapi.BulkTask{Subject: "\u200b"}}, "task.subject"},
		"create_task past 500 characters":       {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one, task: &bulkapi.BulkTask{Subject: strings.Repeat("a", 501)}}, "task.subject"},
		"create_task at 500 wide characters":    {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one, task: &bulkapi.BulkTask{Subject: strings.Repeat("é", 500)}}, ""},
		"a list verb with a 501-character note": {bulkChange{verb: bulkapi.BulkVerbAddToList, items: one, listID: &list, note: &longNote}, "note"},
		"a list verb with a 500-character note": {bulkChange{verb: bulkapi.BulkVerbAddToList, items: one, listID: &list, note: &okNote}, ""},
		"archive with a Shortlist":              {bulkChange{verb: bulkapi.BulkVerbArchive, items: one, listID: &list}, "list_id"},
		"reassign with a task":                  {bulkChange{verb: bulkapi.BulkVerbReassignOwner, items: one, ownerID: &owner, task: task}, "task"},
		"a list verb with its note":             {bulkChange{verb: bulkapi.BulkVerbAddToList, items: one, listID: &list, note: &note}, ""},
		"a well-formed tag change":              {bulkChange{verb: bulkapi.BulkVerbAddTag, items: one, tagID: &tag}, ""},
		"a well-formed task change":             {bulkChange{verb: bulkapi.BulkVerbCreateTask, items: one, task: task}, ""},
		"complete with a tag":                   {bulkChange{verb: bulkapi.BulkVerbComplete, items: one, tagID: &tag}, "tag_id"},
		"a well-formed completion":              {bulkChange{verb: bulkapi.BulkVerbComplete, items: one}, ""},
		"move_stage without a stage":            {bulkChange{verb: bulkapi.BulkVerbMoveStage, items: one}, "stage_id"},
		"archive with a stage":                  {bulkChange{verb: bulkapi.BulkVerbArchive, items: one, stageID: &stage}, "stage_id"},
		"move_stage with an owner":              {bulkChange{verb: bulkapi.BulkVerbMoveStage, items: one, stageID: &stage, ownerID: &owner}, "owner_id"},
		"a well-formed stage move":              {bulkChange{verb: bulkapi.BulkVerbMoveStage, items: one, stageID: &stage}, ""},
	} {
		err := validateBulkChange(tc.change)
		var refused *httperr.DetailedError
		switch {
		case tc.field == "" && err != nil:
			t.Errorf("%s: refused with %v", name, err)
		case tc.field != "" && (!errors.As(err, &refused) || refused.Fields[0].Field != tc.field):
			t.Errorf("%s: %v, want a refusal naming %s", name, err, tc.field)
		}
	}
}

// A Worklist item takes complete and nothing else, and no record type takes
// complete: a verb named for the wrong kind is refused before any row is tried.
func TestCompleteIsAWorklistItemsVerbAlone(t *testing.T) {
	worklist, contact := worklistBulkTarget{}, contactBulkTarget{}
	for name, tc := range map[string]struct {
		target  bulkTarget
		verb    bulkapi.BulkVerb
		refused bool
	}{
		"complete on a worklist item": {worklist, bulkapi.BulkVerbComplete, false},
		"archive on a worklist item":  {worklist, bulkapi.BulkVerbArchive, true},
		"reassign on a worklist item": {worklist, bulkapi.BulkVerbReassignOwner, true},
		"complete on a contact":       {contact, bulkapi.BulkVerbComplete, true},
		"archive on a contact":        {contact, bulkapi.BulkVerbArchive, false},
		"move_stage on a contact":     {contact, bulkapi.BulkVerbMoveStage, true},
		"move_stage on a deal":        {dealBulkTarget{}, bulkapi.BulkVerbMoveStage, false},
	} {
		err := admitKind(tc.target, bulkChange{verb: tc.verb})
		var refused *httperr.DetailedError
		switch {
		case !tc.refused && err != nil:
			t.Errorf("%s: refused with %v", name, err)
		case tc.refused && (!errors.As(err, &refused) || refused.Fields[0].Code != "verb_not_for_record_type"):
			t.Errorf("%s: %v, want verb_not_for_record_type", name, err)
		}
	}
}
