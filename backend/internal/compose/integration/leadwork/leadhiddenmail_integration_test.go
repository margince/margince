// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package leadwork

import (
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mail logs an inbound mail of the lead on its own thread.
func (f *leadTaskFixture) mail(t *testing.T, lead ids.UUID, thread string) ids.ActivityID {
	t.Helper()
	mail, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new("Budget"), Body: new("Our budget is 40000."), Direction: new("inbound"),
		EmailFrom: "buyer@lead.test", EmailTo: []string{"rep@x.test"}, ThreadKey: thread, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(mail.Id))
}

func (f *leadTaskFixture) taskFrom(t *testing.T, lead ids.UUID, mail ids.ActivityID, subject string, due time.Time) ids.ActivityID {
	t.Helper()
	task, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, Source: "manual", SourceActivityID: &mail.UUID,
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(task.Id))
}

// renewedPromise makes task a promise given in given and repeated in renewed.
func (f *leadTaskFixture) renewedPromise(t *testing.T, task, given, renewed ids.ActivityID) {
	t.Helper()
	const locator = "the-budget"
	f.e.WsExec(t, `UPDATE activity SET source_system = $2, source_id = $3 WHERE id = $1`, task, activities.CommitmentTaskSource, locator)
	ctx := f.e.Admin()
	if err := database.WithTx(ctx, f.e.Pool, func(tx pgx.Tx) error {
		return activities.RecordCommitmentAdmissionTx(ctx, tx, given, commonapi.CommitmentAdmission{
			Locator: locator, Summary: "Send the offer", SourceQuote: "Our budget is 40000.", Outcome: "admitted",
			CurrentWork: true, RuleVersion: "test", EvidenceIds: []commonapi.Id{commonapi.Id(given.UUID)}, EvaluatedAt: f.now,
			Meaning:   &commonapi.CommitmentMeaning{State: "open", DeadlinePrecision: "none"},
			RenewedBy: new(commonapi.Id(renewed.UUID)), RenewedAt: &f.now,
		})
	}); err != nil {
		t.Fatal(err)
	}
}

// A lead names no task that quotes a hidden mail. It names the next one, and
// names the first again once the mail is back.
func TestALeadNamesNoTaskThatQuotesAHiddenMail(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	f := &leadTaskFixture{e: e, now: clocktest.Now(t), names: map[commonapi.Id]string{}}
	soon, later := f.now.AddDate(0, 0, 1), f.now.AddDate(0, 0, 3)

	made := f.lead(t, "Task made from a mail", e.Rep1)
	f.taskFrom(t, made, f.mail(t, made, "made"), "Offer for 40000", soon)
	f.task(t, made, "Call back", &later)

	promised := f.lead(t, "Promise repeated in a second mail", e.Rep1)
	given := f.mail(t, promised, "given")
	f.renewedPromise(t, f.taskFrom(t, promised, given, "Send the offer", soon), given, f.mail(t, promised, "repeated"))

	perms := testworkspace.AdminPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["data_task"] = principal.ObjectGrant{Read: true, Update: true}
	operator := testworkspace.OnSeat(e.As(e.AdminUser, nil, perms), principal.SeatFull)
	reader := e.As(e.Rep2, []ids.UUID{e.Team1}, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"lead": {Read: true}, "activity": {Read: true}},
		RowScope: principal.RowScopeAll,
	})
	whole := map[ids.UUID]leadTaskCard{
		made:     {open: 2, subject: "Offer for 40000", due: soon},
		promised: {open: 1, subject: "Send the offer", due: soon},
	}
	f.assertReads(reader, t, whole)

	for _, thread := range []string{"made", "repeated"} {
		if _, err := e.Activities.HideMailThread(operator, thread, ""); err != nil {
			t.Fatal(err)
		}
	}
	f.assertReads(reader, t, map[ids.UUID]leadTaskCard{
		made:     {open: 2, subject: "Call back", due: later},
		promised: {open: 1},
	})

	for _, thread := range []string{"made", "repeated"} {
		if _, err := e.Activities.RestoreMailThread(operator, thread); err != nil {
			t.Fatal(err)
		}
	}
	f.assertReads(reader, t, whole)
}
