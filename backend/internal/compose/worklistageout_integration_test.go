// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// An open task more than a month overdue leaves the Worklist, its count and
// the team board's overdue figure, unless a pin the reader holds in effect keeps
// it. The task stays open on its contact.
func TestATaskMoreThanAMonthOverdueLeavesTheWorklistUnlessPinned(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	now := time.Now().UTC()
	contact, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Mara Lindqvist"})
	if err != nil {
		t.Fatalf("creating the contact: %v", err)
	}
	contactID := ids.UUID(contact.Id)
	logOn := func(subject string, overdueDays int) string {
		due := now.AddDate(0, 0, -overdueDays)
		row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "task", Subject: &subject, DueAt: &due, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](e.AdminUser)),
			Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contactID}},
		})
		if err != nil {
			t.Fatalf("logging task %q: %v", subject, err)
		}
		return ids.UUID(row.Id).String()
	}
	agedOut := logOn("Send the revised quote", 31)
	recent := logOn("Confirm the workshop date", 29)
	boundary := logOn("Book the kickoff room", 30)
	pinned := logOn("Chase the signed contract", 31)
	pushedOut := logOn("Return the signed NDA", 31)
	pin := func(rowID string) {
		if err := e.Activities.PinWorklistRow(e.Admin(), activities.WorklistRowRef{
			Source: string(briefapi.WorklistItemSourceTask), RowID: rowID,
		}); err != nil {
			t.Fatalf("pinning %s: %v", rowID, err)
		}
	}
	// The oldest pin, then 49 newer ones and the kept task's: a reader keeps
	// their 50 newest pins in effect, so pushedOut's pin is the 51st and holds
	// nothing on the Worklist.
	pin(pushedOut)
	for range 49 {
		pin(ids.NewV7().String())
	}
	pin(pinned)

	day := assembleFeed(e.Admin(), t, e, now)
	kept := sorted(recent, boundary, pinned)
	if got := taskIDsOn(day.Planned); !slices.Equal(got, kept) {
		t.Errorf("the planned lane carries %v, want the 29-day, exactly-30-day and pinned tasks %v", got, kept)
	}
	if day.Counts.Planned != len(kept) {
		t.Errorf("the planned count is %d, want 3: the badge must drop what the page drops", day.Counts.Planned)
	}

	feed := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	page, err := feed.Worklist(e.Admin(), "mine", "all", ids.Nil, 100, "")
	if err != nil {
		t.Fatalf("reading the Worklist: %v", err)
	}
	var queued []string
	for _, row := range page.Queue {
		if row.Source == briefapi.WorklistItemSourceTask {
			queued = append(queued, row.Id)
		}
	}
	slices.Sort(queued)
	if !slices.Equal(queued, kept) {
		t.Errorf("the Worklist queue carries tasks %v, want %v", queued, kept)
	}

	load, err := e.Activities.OverdueLoadByAssignee(e.Admin(), now)
	if err != nil {
		t.Fatalf("reading the team board's overdue load: %v", err)
	}
	boardCount := 0
	for _, row := range load {
		if row.OwnerID == e.AdminUser {
			boardCount = row.Overdue
		}
	}
	if boardCount != len(kept) {
		t.Errorf("the team board counts %d overdue, want the 3 the rep's own day shows", boardCount)
	}

	entity, kind := "contact", "task"
	onContact, _, err := e.Activities.ListActivities(e.Admin(), activities.ListActivitiesInput{
		EntityType: &entity, EntityID: &contactID, Kind: &kind,
	})
	if err != nil {
		t.Fatalf("listing the contact's tasks: %v", err)
	}
	if !slices.ContainsFunc(onContact, func(a commonapi.Activity) bool {
		return ids.UUID(a.Id).String() == agedOut && a.IsDone != nil && !*a.IsDone
	}) {
		t.Errorf("the aged-out task %s is gone from its contact, want it still open there", agedOut)
	}
}

func taskIDsOn(items []briefapi.AttentionItem) []string {
	var out []string
	for _, item := range items {
		if item.Source == "task" {
			out = append(out, item.Id)
		}
	}
	slices.Sort(out)
	return out
}

func sorted(values ...string) []string {
	slices.Sort(values)
	return values
}

func TestAHumanReopenedOldTaskStaysOnTheWorklist(t *testing.T) {
	t.Parallel()
	for _, imported := range []bool{false, true} {
		t.Run(map[bool]string{false: "human reopen", true: "import reopen"}[imported], func(t *testing.T) {
			e := integration.Setup(t)
			now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
			due := now.AddDate(0, 0, -60)
			title := "Send the revised pricing"
			row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{Kind: "task", Subject: &title, DueAt: &due, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](e.AdminUser))})
			if err != nil {
				t.Fatal(err)
			}
			id := ids.From[ids.ActivityKind](ids.UUID(row.Id))
			reopenContext := e.Admin()
			if imported {
				runContext := e.As(e.AdminUser, nil, principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"import_run": {Create: true, Read: true, Update: true, Delete: true}}})
				run, err := migration.NewRunStore(e.DB()).Create(runContext, migration.CreateRunInput{Connector: "csv", SourceRef: "tasks.csv"})
				if err != nil {
					t.Fatal(err)
				}
				reopenContext = storekit.WithBatch(storekit.WithImportRun(reopenContext, run.ID), run.ID)
			}
			for _, done := range []bool{true, false} {
				if _, err := e.Activities.UpdateActivity(reopenContext, id, activities.UpdateActivityInput{IsDone: &done}); err != nil {
					t.Fatal(err)
				}
			}
			feed := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
			page, err := feed.Worklist(e.Admin(), "mine", "all", ids.Nil, 100, "")
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, item := range page.Queue {
				if item.Source == briefapi.WorklistItemSourceTask && item.Id == id.String() {
					found = true
				}
			}
			if found == imported {
				t.Fatalf("visible=%v, imported=%v: only a direct human reopen adopts old work", found, imported)
			}
		})
	}
}
