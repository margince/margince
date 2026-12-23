// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package qualifytasks_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/qualifytasks"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestLeadReplyEvidenceCorrectsTheScoreAndItsSourcesTogether(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.Contacts.WithLeadReview(sellerday.LeadReviewTx, sellerday.LeadOrderTx)
	ctx := principal.SystemActing(e.Admin(), "system:datatask-test")
	now := clocktest.Now(t)
	task := qualifytasks.LeadReplyEvidenceDataTask(func() time.Time { return now })
	step := task.Steps[0]
	bounce := legacyReply(ctx, t, e, now, "bounce", "Undeliverable: Scope")
	absence := legacyReply(ctx, t, e, now, "absence", "Automatic reply: Scope")
	if _, err := e.Contacts.UpdateLead(e.Admin(), absence, contacts.UpdateLeadInput{Score: new(77), ScoreOverrideReason: new("Confirmed by phone")}); err != nil {
		t.Fatal(err)
	}
	// The old reply still explains a score that has since rounded to zero.
	rounded := legacyReply(ctx, t, e, now, "rounded", "Automatic reply: Pricing")
	e.WsExec(t, `UPDATE lead SET score=0 WHERE id=@id`, pgx.NamedArgs{"id": rounded.UUID})
	legacyReply(ctx, t, e, now, "copied", "Scope")
	rollback := errors.New("abort the correction")
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: 2, Cursor: []byte("bad")}); err == nil {
			t.Fatal("bad cursor accepted")
		}
		out, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: 2})
		if err != nil {
			return err
		}
		if out.Done || out.Changed != 2 || out.Scanned != 2 {
			t.Fatalf("unbounded or incomplete page: %+v", out)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE status='engaged'`) != 4 {
		t.Fatal("rolled back status change escaped")
	}
	e.RunDataTask(ctx, t, task)
	rows, _, err := e.Contacts.ListLeads(e.Admin(), contacts.ListLeadsInput{})
	if err != nil || len(rows) != 4 {
		t.Fatalf("list after repair: %d rows, %v", len(rows), err)
	}
	for _, row := range rows {
		id := ids.From[ids.LeadKind](ids.UUID(row.Id))
		want := 0
		if id == absence {
			want = 77
			if row.ScoreComputed == nil || *row.ScoreComputed != 0 || row.ScoreOverrideReason == nil {
				t.Fatal("lost human override or retained the old computed score")
			}
		}
		detail, err := e.Contacts.GetLead(e.Admin(), id, storekit.LiveOnly)
		if err != nil || row.Score != want || detail.Score != want || row.ScoreReason != nil || detail.ScoreReason != nil || row.Status != "new" || detail.Status != "new" {
			t.Fatalf("lead %s still has reply evidence: list=%d/%s, detail=%d/%s, err=%v", id, row.Score, row.Status, detail.Score, detail.Status, err)
		}
		score, err := e.Contacts.ExplainLeadScore(e.Admin(), id, contacts.ExplainLeadScoreInput{})
		if err != nil || score.Current == nil || score.Current.ScoreComputed != 0 || score.Current.Score != want || score.Current.Factors != nil && len(*score.Current.Factors) > 0 {
			t.Fatalf("explanation for %s: %+v, %v", id, score.Current, err)
		}
	}
	if e.WsCount(t, `SELECT count(*) FROM activity_link l JOIN activity a ON a.id=l.activity_id WHERE a.archived_at IS NULL AND l.lead_id=@id AND a.kind='email'`, pgx.NamedArgs{"id": bounce.UUID}) != 1 {
		t.Fatal("repair removed the bounce from the timeline")
	}
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		out, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: step.Limit})
		if out.Changed != 0 {
			t.Errorf("replay changed %d leads", out.Changed)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func legacyReply(ctx context.Context, t *testing.T, e *contactenv.Env, now time.Time, name, subject string) ids.LeadID {
	t.Helper()
	email := "contact-" + name + "@buyer.test"
	row, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{FullName: &name, Email: &email, Status: "new", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.From[ids.LeadKind](ids.UUID(row.Id))
	days := map[string]int{"bounce": 65, "absence": 32, "rounded": 112, "copied": 32}
	when := now.AddDate(0, 0, -days[name])
	mail, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{Kind: "email", Source: "manual", EmailFrom: email, Direction: new("inbound"), Subject: new("Scope"), OccurredAt: &when, Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id.UUID}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Contacts.RecomputeLeadScore(ctx, id, when); err != nil {
		t.Fatal(err)
	}
	if err := e.Contacts.RecomputeLeadScore(ctx, id, now); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Contacts.AdvanceLeadStatus(ctx, id, contacts.LeadStatusEngaged, now); err != nil {
		t.Fatal(err)
	}
	before, err := e.Contacts.GetLead(e.Admin(), id, storekit.LiveOnly)
	if err != nil || before.Score != 20 || before.ScoreReason == nil || *before.ScoreReason != "inbound_message" {
		t.Fatalf("ordinary reply earned no points: %d, %v", before.Score, err)
	}
	// Keep the writer's explanation and restore the original notice it once counted.
	if name == "copied" {
		e.WsExec(t, `UPDATE activity_participant SET address='sender@buyer.test' WHERE activity_id=@id AND role='from'`, pgx.NamedArgs{"id": mail.Id})
		e.WsExec(t, `INSERT INTO activity_participant (activity_id,role,address) VALUES (@id,'cc',@email)`, pgx.NamedArgs{"id": mail.Id, "email": email})
		email = "sender@buyer.test"
	}
	if name == "bounce" {
		email = "postmaster@buyer.test"
	}
	e.WsExec(t, `UPDATE activity SET subject=@subject,counterparty_email=@sender WHERE id=@id`, pgx.NamedArgs{"id": mail.Id, "subject": subject, "sender": email})
	return id
}
