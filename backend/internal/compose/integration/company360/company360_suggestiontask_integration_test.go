// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/companyscan"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// acceptTask writes the prepared body through the task writer, unchanged.
func acceptTask(rep context.Context, t *testing.T, e *recordfixture.Env, from companiesapi.Company360Suggestion) {
	t.Helper()
	if from.Task == nil {
		t.Fatalf("the %s suggestion prepared no task", from.Kind)
	}
	in, err := activities.TaskInputFrom(*from.Task)
	if err != nil {
		t.Fatalf("the %s task is not one the writer takes: %v", from.Kind, err)
	}
	written, _, err := e.Activities.LogActivity(rep, in)
	if err != nil {
		t.Fatalf("writing the %s task: %v", from.Kind, err)
	}
	if written.Subject == nil || *written.Subject != from.Task.Subject {
		t.Errorf("the %s task is called %v, want %q", from.Kind, written.Subject, from.Task.Subject)
	}
	if written.TaskType == nil || from.Task.TaskType == nil || *written.TaskType != *from.Task.TaskType {
		t.Errorf("the %s task is a %v, want %v", from.Kind, written.TaskType, from.Task.TaskType)
	}
}

func TestARuleSuggestionWithNoTaskActionIsAcceptedAsATask(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	seedUnansweredOutbound(t, e, company.UUID)
	rep := testworkspace.OnSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), principal.SeatFull)

	page, err := company360Service(e).Assemble(rep, company)
	if err != nil || page.Suggestions == nil {
		t.Fatalf("assembling the page: %v, suggestions %v", err, page.Suggestions)
	}
	chased := false
	for _, suggestion := range *page.Suggestions {
		if suggestion.Kind == companiesapi.Company360SuggestionKindNoReply {
			chased = true
			acceptTask(rep, t, e, suggestion)
		}
	}
	if !chased {
		t.Fatalf("no no_reply suggestion to accept: %+v", *page.Suggestions)
	}
	after, err := company360Service(e).Assemble(rep, company)
	if err != nil {
		t.Fatalf("assembling the page again: %v", err)
	}
	if len(after.NextSteps.Data) != 1 {
		t.Errorf("the company lists %d open tasks, want the accepted one", len(after.NextSteps.Data))
	}
}

func TestAScanFindingIsATaskOnlyWhileItsMessageIsReadable(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Nordlicht", &e.Rep1))
	message := seedInboundAsk(t, e, company.UUID, "workspace", databaseNow(t, e))
	lane := &quotingLane{messageID: message.String(), quote: "wants to see a sample of the driver reports"}
	var queued []companyscan.Queued
	svc := scanClocked(e, lane, &queued, databaseClock(t))
	rep := testworkspace.OnSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), principal.SeatFull)

	acceptTask(rep, t, e, readFindingOf(t, readOnce(rep, t, svc, company, &queued)))

	onReadSeat, err := svc.Get(testworkspace.OnSeat(rep, principal.SeatRead), company)
	if err != nil {
		t.Fatalf("reading the scan on a read seat: %v", err)
	}
	if task := readFindingOf(t, onReadSeat).Task; task != nil {
		t.Errorf("a reader who may not create a task is given %+v", task)
	}

	e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, message)
	after, err := svc.Get(rep, company)
	if err != nil {
		t.Fatalf("reading the scan after the narrowing: %v", err)
	}
	if task := readFindingOf(t, after).Task; task != nil {
		t.Errorf("a finding about a message closed to this reader still prepares %+v", task)
	}
}

func readFindingOf(t *testing.T, scan companiesapi.CompanyScan) companiesapi.Company360Suggestion {
	t.Helper()
	for _, finding := range scan.Findings {
		if finding.Kind == companiesapi.Company360SuggestionKindQuestionUnanswered {
			return finding
		}
	}
	t.Fatalf("the scan serves no finding: %+v", scan.Findings)
	return companiesapi.Company360Suggestion{}
}
