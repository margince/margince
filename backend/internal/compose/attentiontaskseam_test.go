// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What survives the crossing from a stored activity to a queue task.
//
// The seam's failure mode is silent by construction: a field it stops copying
// costs no rows and raises no error, so the lane still returns the right NUMBER
// of tasks and each one is quietly missing a fact. The assignee is the case
// that made this worth a test — dropped, every held task reaches the reader
// labelled as one nobody has taken, which is the opposite of true and reads as
// an invitation to pick up a colleague's work.

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func storedTask(assignee *ids.UUID, links *[]commonapi.ActivityLink) commonapi.Activity {
	subject := "Send the retrofit quote"
	due := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	row := commonapi.Activity{
		Id:      openapi_types.UUID(ids.NewV7()),
		Subject: &subject,
		DueAt:   &due,
		Links:   links,
	}
	if assignee != nil {
		held := openapi_types.UUID(*assignee)
		row.AssigneeId = &held
	}
	return row
}

// The holder crosses. Two of the lane's three scopes put somebody else's task
// in front of the reader, so who owns it is not decoration.
func TestTheHolderOfATaskCrossesTheSeam(t *testing.T) {
	holder := ids.NewV7()
	task := taskFromActivity(storedTask(&holder, nil), ids.UUID{}, time.Time{})

	if task.AssigneeID == nil {
		t.Fatal("the stored assignee did not reach the queue task — every held task then " +
			"reaches the reader labelled as one nobody has taken")
	}
	if *task.AssigneeID != holder {
		t.Fatalf("the task names %v as its holder, want %v", *task.AssigneeID, holder)
	}
}

// An unheld task crosses as unheld rather than as a zero id, which is a value a
// client would try to resolve to a contact who does not exist.
func TestAnUnheldTaskCrossesTheSeamCarryingNoHolder(t *testing.T) {
	if task := taskFromActivity(storedTask(nil, nil), ids.UUID{}, time.Time{}); task.AssigneeID != nil {
		t.Fatalf("an unheld task crossed naming %v as its holder", *task.AssigneeID)
	}
}

// The rest of the crossing, asserted beside the assignee so a future edit that
// drops one of these is caught by the same test rather than by nothing.
func TestATaskCrossesTheSeamWithTheFactsTheRowNeeds(t *testing.T) {
	deal := ids.NewV7()
	row := storedTask(nil, &[]commonapi.ActivityLink{
		{EntityType: entityDeal, EntityId: openapi_types.UUID(deal)},
	})
	row.TaskType = new(commonapi.TaskTypeReply)

	task := taskFromActivity(row, ids.UUID{}, time.Time{})

	if task.ID != ids.UUID(row.Id) {
		t.Errorf("the task's id is %v, want the activity's %v", task.ID, row.Id)
	}
	if task.Subject != "Send the retrofit quote" {
		t.Errorf("the task's subject is %q, want the activity's", task.Subject)
	}
	if task.DueAt == nil || !task.DueAt.Equal(*row.DueAt) {
		t.Errorf("the task is due %v, want the activity's %v", task.DueAt, row.DueAt)
	}
	// The type names the work on the queue's card without a read per row.
	if task.TaskType == nil || *task.TaskType != commonapi.TaskTypeReply {
		t.Errorf("the task's type is %v, want the activity's reply", task.TaskType)
	}
	// The record the task is FOR. Without it the row is a sentence the reader
	// cannot act on, and the lane knew which deal it meant all along.
	if task.LinkType != string(entityDeal) || task.LinkID != deal {
		t.Errorf("the task is filed under %s/%v, want the deal %v", task.LinkType, task.LinkID, deal)
	}
}

// A due reminder crosses only for the reader the seam names, its assignee.
func TestADueReminderCrossesTheSeamOnlyForItsAssignee(t *testing.T) {
	assignee := ids.NewV7()
	row := storedTask(&assignee, nil)
	row.Kind = commonapi.ActivityKindTask
	asOf := time.Date(2026, 6, 18, 9, 0, 0, 0, time.UTC)
	row.RemindAt = new(asOf.Add(-time.Minute))

	if task := taskFromActivity(row, assignee, asOf); !task.ReminderDue {
		t.Error("the assignee's due reminder did not reach the queue task")
	}
	if task := taskFromActivity(row, ids.NewV7(), asOf); task.ReminderDue {
		t.Error("another reader's queue task carries the assignee's reminder")
	}
	if task := taskFromActivity(row, ids.UUID{}, asOf); task.ReminderDue {
		t.Error("a scope with no reminder reader carries a reminder")
	}
	row.ContentState = new(commonapi.ActivityContentStateWithheld)
	if task := taskFromActivity(row, assignee, asOf); task.ReminderDue {
		t.Error("a task whose content is withheld from the assignee is raised as their reminder")
	}
}

func TestATaskDroppedFromAPageLeavesTheOthersTheirOwnPositions(t *testing.T) {
	kept, dropped, last := storedTask(nil, nil), storedTask(nil, nil), storedTask(nil, nil)
	rows := []commonapi.Activity{kept, dropped, last}
	tasks := []attention.Task{{ID: ids.UUID(kept.Id)}, {ID: ids.UUID(last.Id)}}
	got := positionedTasks(rows, []string{"p1", "p2", "p3"}, tasks)
	if len(got) != 2 || got[0].After != "p1" || got[1].After != "p3" {
		t.Fatalf("positions = %+v, want p1 and p3", got)
	}
}

func TestPersonalWorkRequiresReadableSourceAndAssignee(t *testing.T) {
	holder := ids.NewV7()
	for _, source := range []string{"commitment", "email_request"} {
		row := storedTask(&holder, &[]commonapi.ActivityLink{{EntityType: entityDeal, EntityId: openapi_types.UUID(ids.NewV7())}})
		row.SourceSystem = &source
		row.SourceActivityId = new(openapi_types.UUID(ids.NewV7()))
		if got := taskFromActivity(row, holder, time.Time{}).PersonalSource; got == nil || *got != source || taskFromActivity(row, ids.NewV7(), time.Time{}).PersonalSource != nil {
			t.Fatalf("%s must follow its holder", source)
		}
		row.ContentState = new(commonapi.ActivityContentStateWithheld)
		if taskFromActivity(row, holder, time.Time{}).PersonalSource != nil {
			t.Fatalf("withheld %s promoted", source)
		}
		row.ContentState, row.Links = nil, nil
		if got := taskFromActivity(row, holder, time.Time{}).PersonalSource; (got != nil) != (source == "commitment") {
			t.Fatalf("%s without a deal: personal source %v", source, got)
		}
	}
}
