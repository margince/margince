// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contactmoments

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAnUnrelatedLaterEmailDoesNotSuggestTheTaskWasCompleted(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	const address = "anna@kunde.example"
	contact := integration.SeedLinkedContact(t, e, address)
	contactID := ids.From[ids.ContactKind](contact)
	task := logTaskFor(t, e, contact, "Send revised installation plan", new(time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)))
	filed := ReadTask(t, e, task).OccurredAt
	svc := PageAsOf(e, filed.Add(3*time.Hour))
	before := MomentOf(e.Admin(), t, svc, contactID)
	for _, delay := range []time.Duration{time.Hour, 2 * time.Hour} {
		sent := LogEmailFor(e.Admin(), t, e, contact, address, "outbound", true, filed.Add(delay))
		got := MomentOf(e.Admin(), t, svc, contactID)
		if got.MayBeDone != nil || got.ClaimKey != before.ClaimKey || got.Headline != before.Headline {
			t.Fatalf("an unrelated email changed the task into completion advice: %+v", got)
		}
		for _, evidence := range got.Evidence {
			if evidence.Id != nil && ids.UUID(*evidence.Id) == sent {
				t.Fatal("task evidence cites unrelated correspondence")
			}
		}
	}
	if done := ReadTask(t, e, task).IsDone; done != nil && *done {
		t.Fatal("the task was completed without its own completion action")
	}
}

func TestAnEmailNeverMakesAColleaguesTaskTheReadersToComplete(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	perms := principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"contact":  {Read: true, Update: true},
			"activity": {Create: true, Read: true, Update: true},
		},
		RowScope: principal.RowScopeAll,
	}
	author := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)
	colleague := e.As(e.Rep3, []ids.UUID{e.Team2}, perms)
	const address = "carla@kunde.example"
	contact := integration.SeedLinkedContact(t, e, address)
	task := logTaskFor(t, e, contact, "Send the pricing sheet", new(time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)))
	filed := ReadTask(t, e, task).OccurredAt
	sent := LogEmailFor(author, t, e, contact, address, "outbound", true, filed.Add(time.Hour))
	if _, err := e.Activities.SetAudience(author, ids.From[ids.ActivityKind](sent), activities.SetAudienceInput{Audience: "participants"}); err != nil {
		t.Fatalf("limiting the email to its participants: %v", err)
	}
	svc := PageAsOf(e, filed.Add(3*time.Hour))
	teamReader := e.As(e.Rep3, []ids.UUID{e.Team2}, integration.AccountRepPerms)
	for _, reader := range []context.Context{author, colleague, teamReader} {
		got := MomentOf(reader, t, svc, ids.From[ids.ContactKind](contact))
		if got.MayBeDone != nil {
			t.Fatalf("a later email generated completion advice: %+v", got)
		}
		for _, evidence := range got.Evidence {
			if evidence.Id != nil && ids.UUID(*evidence.Id) == task {
				t.Fatalf("a reader was shown the contact owner's task as theirs: %s", got.Headline)
			}
		}
	}
}
