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

// A manager's team Worklist asks the database the same questions however many
// colleagues the team has and however much mail and work they hold. That holds
// for every stage, the plan stage included.
//
// The first count is taken with six members, not one. From a handful of tasks
// the task lane is cut and its backlog tail starts. That is a fixed step.
func TestTheTeamWorklistCostDoesNotGrowWithItsMembersMailAndTasks(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	at := clocktest.Now(t).UTC()
	service, pool, _ := meteredAttention(t, e, at)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	read := func() map[attention.StageKey]int64 {
		t.Helper()
		delta, _ := meterRead(reader, t, pool, func(ctx context.Context) error {
			_, err := service.Worklist(ctx, "team", "all", ids.UUID{}, 100, "")
			return err
		})
		return delta.byKey
	}
	const first, added = 6, 5
	for n := 1; n <= first; n++ {
		addTeamMember(t, e, n, at)
	}
	read()
	few := read()
	if len(few) == 0 {
		t.Fatal("the team worklist metered no stage, so this cost check reads nothing")
	}
	for n := first + 1; n <= first+added; n++ {
		addTeamMember(t, e, n, at)
	}
	read()
	many := read()
	for stage, count := range many {
		if count != few[stage] {
			t.Errorf("the %s stage sent %d statements with %d members' work and %d with %d members'; want the same",
				stage.Stage, few[stage], first, count, first+added)
		}
	}
	for stage := range few {
		if _, ok := many[stage]; !ok {
			t.Errorf("the %s stage ran with %d members and not with %d", stage.Stage, first, first+added)
		}
	}
}
