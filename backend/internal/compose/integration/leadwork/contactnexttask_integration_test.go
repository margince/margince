// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package leadwork

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// contactTaskCard is what a contact row says about its open tasks.
type contactTaskCard struct {
	open    int
	subject string
}

func logContactTask(t *testing.T, e *recordfixture.Env, contact ids.UUID, subject string, due *time.Time) ids.ActivityID {
	t.Helper()
	task, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: due, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(task.Id))
}

// A task its reader may not open changes neither the contact row nor the list
// order. One reader's row names a task that the other cannot open.
func TestAContactRowNamesOnlyTheNextTaskItsReaderMayOpen(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	now := clocktest.Now(t)
	day := func(n int) *time.Time { return new(now.AddDate(0, 0, n)) }

	both := e.SeedContact(t, "Has a limited task", nil)
	logContactTask(t, e, both, "Call back", day(3))
	logContactTask(t, e, both, "Someday", nil)
	limited := logContactTask(t, e, both, "Send the private pricing", day(1))
	if _, err := e.Activities.SetAudience(e.Admin(), limited, activities.SetAudienceInput{
		Audience: "selected", Members: []activities.AudienceMember{{SubjectType: "user", SubjectID: e.Rep2}},
	}); err != nil {
		t.Fatal(err)
	}
	plain := e.SeedContact(t, "Has an open task", nil)
	logContactTask(t, e, plain, "Send the offer", day(2))
	idle := e.SeedContact(t, "Has no task", nil)

	perms := principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			"contact": {Read: true}, "activity": {Read: true}, "relationship": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	}
	for _, tc := range []struct {
		name      string
		reader    ids.UUID
		wantCards map[ids.UUID]contactTaskCard
		wantOrder []ids.UUID
	}{
		{
			"outside the limited audience", e.Rep1,
			map[ids.UUID]contactTaskCard{both: {open: 2, subject: "Call back"}, plain: {1, "Send the offer"}, idle: {0, ""}},
			[]ids.UUID{plain, both, idle},
		},
		{
			"inside the limited audience", e.Rep2,
			map[ids.UUID]contactTaskCard{both: {3, "Send the private pricing"}, plain: {1, "Send the offer"}, idle: {0, ""}},
			[]ids.UUID{both, plain, idle},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := e.As(tc.reader, []ids.UUID{e.Team1}, perms)
			rows, _, err := e.Contacts.ListContacts(ctx, contacts.ListContactsInput{Sort: new("next_task_due_at")})
			if err != nil {
				t.Fatal(err)
			}
			var order []ids.UUID
			for _, row := range rows {
				want, ours := tc.wantCards[ids.UUID(row.Id)]
				if !ours {
					continue
				}
				order = append(order, ids.UUID(row.Id))
				if got := cardOf(row); got != want {
					t.Errorf("%s: %+v, want %+v", row.FullName, got, want)
				}
			}
			if !slices.Equal(order, tc.wantOrder) {
				t.Errorf("sorted by next_task_due_at: %v, want %v", order, tc.wantOrder)
			}
		})
	}
}

// The order holds across pages, and the unsorted list prints the same cards. A
// system reader has no contact scope clause and can sort too.
func TestTheNextTaskSortPagesAndServesAnUnboundedReader(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	later, sooner, idle := e.SeedContact(t, "Later", nil), e.SeedContact(t, "Sooner", nil), e.SeedContact(t, "Idle", nil)
	logContactTask(t, e, later, "Send the offer", new(clocktest.Now(t).AddDate(0, 0, 2)))
	logContactTask(t, e, sooner, "Call back", new(clocktest.Now(t).AddDate(0, 0, 1)))
	want := []ids.UUID{sooner, later, idle}

	for name, ctx := range map[string]context.Context{
		"admin": e.Admin(), "system": principal.SystemActing(e.Admin(), "system:contact-sort-test"),
	} {
		var order []ids.UUID
		sorted := map[ids.UUID]contactTaskCard{}
		in := contacts.ListContactsInput{Sort: new("next_task_due_at"), Limit: new(1)}
		for range 20 {
			rows, page, err := e.Contacts.ListContacts(ctx, in)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for _, row := range rows {
				if id := ids.UUID(row.Id); slices.Contains(want, id) {
					order = append(order, id)
					sorted[id] = cardOf(row)
				}
			}
			if !page.HasMore {
				break
			}
			in.Cursor = new(page.NextCursor)
		}
		if !slices.Equal(order, want) {
			t.Errorf("%s: one row a page gives %v, want %v", name, order, want)
		}
		rows, _, err := e.Contacts.ListContacts(ctx, contacts.ListContactsInput{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, row := range rows {
			if id := ids.UUID(row.Id); slices.Contains(want, id) && cardOf(row) != sorted[id] {
				t.Errorf("%s: %s unsorted %+v, sorted %+v", name, row.FullName, cardOf(row), sorted[id])
			}
		}
	}
}

func cardOf(row crmcontracts.Contact) contactTaskCard {
	var got contactTaskCard
	if row.OpenTaskCount != nil {
		got.open = *row.OpenTaskCount
	}
	if row.NextTaskSubject != nil {
		got.subject = *row.NextTaskSubject
	}
	return got
}

func TestAContactRowCarriesNoTaskFieldsWithoutTheActivityGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	contact := e.SeedContact(t, "Has a task", nil)
	logContactTask(t, e, contact, "Call back", new(clocktest.Now(t).AddDate(0, 0, 1)))
	limited := logContactTask(t, e, contact, "Private pricing", new(clocktest.Now(t)))
	if _, err := e.Activities.SetAudience(e.Admin(), limited, activities.SetAudienceInput{
		Audience: "selected", Members: []activities.AudienceMember{{SubjectType: "user", SubjectID: e.Rep1}},
	}); err != nil {
		t.Fatal(err)
	}

	perms := principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"contact": {Read: true}, "relationship": {Read: true}},
		RowScope: principal.RowScopeAll,
	}
	rows, _, err := e.Contacts.ListContacts(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), contacts.ListContactsInput{Sort: new("next_task_due_at")})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.OpenTaskCount != nil || row.NextTaskSubject != nil || row.NextTaskDueAt != nil ||
			row.NextTaskDueHasTime != nil || row.NextTaskDueIntent != nil {
			t.Errorf("%s carries task fields without the activity grant: %+v", row.FullName, row)
		}
	}
}
