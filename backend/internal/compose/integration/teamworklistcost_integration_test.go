// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// addTeamMember seats a new colleague on the team with a connected mailbox, one
// inbound mail waiting on them and one open task.
func addTeamMember(t *testing.T, e *Env, n int, at time.Time) {
	t.Helper()
	seat := ids.NewV7()
	address := fmt.Sprintf("member%d@authz.test", n)
	e.WsExec(t, `INSERT INTO app_user (id, email, display_name, email_domain_folded) VALUES ($1, $2, 'Member', $3)`,
		seat, address, owndomain.StoredOfAddress(address))
	e.WsExec(t, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, e.Team1, seat)
	e.WsExec(t, `INSERT INTO capture_connection (user_id, provider, mail_posture, account_label) VALUES ($1, 'gmail', 'shared', $2)`, seat, address)

	contact := e.SeedContact(t, fmt.Sprintf("Buyer %d", n), nil)
	subject, inbound := fmt.Sprintf("Question %d", n), "inbound"
	received := at.Add(-time.Duration(n+1) * time.Hour)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &inbound, OccurredAt: &received, Source: "manual",
		ThreadKey: fmt.Sprintf("team-thread-%d", n), CounterpartyEmail: "buyer@customer.test", EmailFrom: "buyer@customer.test",
		EmailTo: []string{address}, Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	}); err != nil {
		t.Fatalf("logging the mail for member %d: %v", n, err)
	}
	task, due, assignee := fmt.Sprintf("Follow up %d", n), at.Add(time.Hour), ids.From[ids.UserKind](seat)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &task, DueAt: &due, AssigneeID: &assignee, Source: "manual",
	}); err != nil {
		t.Fatalf("logging the task for member %d: %v", n, err)
	}
}

// planReadStatements is what the plan stage sends for each roster member. It is
// the plan store's lead check, the week, the plan with its commitments, and the
// member's time zone. Each member's plan is its own read through that check.
const planReadStatements = 4

// A manager's team Worklist asks the database the same questions however many
// colleagues the team has and however much mail and work they hold. The plan
// stage is the exception: it reads each member's plan once. A read made once
// per mail or task would grow with the team.
func TestTheTeamWorklistCostDoesNotGrowWithItsMembersMailAndTasks(t *testing.T) {
	e := Setup(t)
	at := clocktest.Now(t).UTC()
	service, _ := meteredAttention(t, e, at)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	read := func() map[attention.StageKey]int64 {
		t.Helper()
		delta, _ := meterRead(reader, t, func(ctx context.Context) error {
			_, err := service.Worklist(ctx, "team", "all", ids.UUID{}, 100, "")
			return err
		})
		return delta.byKey
	}
	const added = 5
	addTeamMember(t, e, 1, at)
	read()
	one := read()
	for n := 2; n <= 1+added; n++ {
		addTeamMember(t, e, n, at)
	}
	read()
	six := read()
	plan := attention.StageKey{Read: attention.ReadWorklist, Stage: "plan"}
	for stage, count := range six {
		allowed := one[stage]
		if stage == plan {
			allowed += added * planReadStatements
		}
		if count != allowed {
			t.Errorf("the %s stage sent %d statements with one member's work and %d with six members'; want %d",
				stage.Stage, one[stage], count, allowed)
		}
	}
}
