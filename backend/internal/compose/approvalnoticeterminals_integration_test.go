// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/approvalexpiry"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestNoticeReconciliationRetractsDecidedExpiredAndSupersededProposals(t *testing.T) {
	t.Parallel()
	for _, terminal := range []string{"decided", "expired", "superseded"} {
		t.Run(terminal, func(t *testing.T) {
			a := newApprovalNotifyEnv(t)
			a.grantRole(t, a.e.AdminUser)
			id, staged := a.stageCorrection(t)
			a.deliver(t, staged)
			switch terminal {
			case "decided":
				if _, err := a.svc.Decide(a.e.Admin(), id, false, nil); err != nil {
					t.Fatal(err)
				}
			case "expired":
				a.e.WsExec(t, `UPDATE approval SET expires_at = TIMESTAMPTZ '2000-01-01' WHERE id = @id`, pgx.StrictNamedArgs{"id": id})
				expired, err := a.svc.ExpireDue(approvalexpiry.ExpiryCtx())
				if err != nil || len(expired) != 1 || expired[0].ID != id {
					t.Fatalf("expiry pass=%v err=%v", expired, err)
				}
			case "superseded":
				stageRevisedNoticeCorrection(t, a)
			}
			ctx := principal.SystemActing(a.e.Admin(), approvalNoticeRetractActor)
			_, changed, err := newApprovalNoticeReconcileWorker(a.e.Pool).reconcilePage(ctx, ids.Nil)
			if err != nil || changed != 1 {
				t.Fatalf("terminal notice reconciliation changed=%d err=%v", changed, err)
			}
			assertReconciledHomeNotices(t, a, 0)
			if got := a.unreadFor(t, a.e.AdminUser); got != 0 {
				t.Fatalf("terminal proposal has %d unread notices", got)
			}
		})
	}
}

func stageRevisedNoticeCorrection(t *testing.T, a approvalNotifyEnv) {
	t.Helper()
	proposal, err := json.Marshal(deals.CloseDateCorrection{
		DealID: ids.From[ids.DealKind](a.deal), ExpectedCloseDate: closeDateAhead(t), Basis: "The buyer confirmed a later date",
	})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := json.Marshal(map[string]string{"deal_id": a.deal.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.Stage(a.proposerCtx(ids.Nil), approvals.StageInput{
		Kind: deals.CloseDateCorrectionKind, ProposedChange: proposal, DiffHash: "revised-date",
		TargetType: "deal", TargetID: a.deal, JoinPending: true, Identity: identity,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNoticeReconciliationDoesNotRestoreErasedProposalEvidence(t *testing.T) {
	t.Parallel()
	a := newApprovalNotifyEnv(t)
	a.grantRole(t, a.e.AdminUser)
	a.e.WsExec(t, `UPDATE role SET permissions = jsonb_set(permissions, '{objects,activity}', '{"read":true}'::jsonb) WHERE key = @key`, pgx.StrictNamedArgs{"key": "notifydecider-" + a.e.AdminUser.String()})
	subject, activity, _ := transcriptSubject(t, a.e)
	_, staged := a.stage(a.proposerCtx(ids.Nil), t, approvals.StageInput{
		Kind: deals.CloseDateCorrectionKind, TargetType: "deal", TargetID: a.deal,
		ProposedChange: json.RawMessage(`{"deal_id":"` + a.deal.String() + `","expected_close_date":"` + closeDateAhead(t) + `","basis":"The buyer confirmed a later date"}`),
		DiffHash:       "private-quote", Summary: quotedTranscriptLine,
		Evidence: []approvals.Evidence{{Snippet: quotedTranscriptLine, SourceType: transcriptTargetType, SourceID: activity}},
	})
	a.deliver(t, staged)
	assertReconciledHomeNotices(t, a, 0)
	ctx := principal.SystemActing(a.e.Admin(), approvalNoticeRetractActor)
	if err := eraserWithGraph(a.db).EraseContact(a.e.Admin(), subject.UUID, "Subject requested erasure"); err != nil {
		t.Fatal(err)
	}
	_, changed, err := newApprovalNoticeReconcileWorker(a.e.Pool).reconcilePage(ctx, ids.Nil)
	if err != nil || changed != 0 {
		t.Fatalf("erased proposal reconciliation changed=%d err=%v", changed, err)
	}
	if got := a.unreadFor(t, a.e.AdminUser); got != 0 {
		t.Fatalf("erased proposal has %d unread notices", got)
	}
	a.deliver(t, staged)
	assertReconciledHomeNotices(t, a, 0)
	assertErasedNoticeTombstonedOnce(t, a)
	if quoted := a.e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = @admin AND (subject = @quoted OR body <> '')`,
		pgx.StrictNamedArgs{"admin": a.e.AdminUser, "quoted": quotedTranscriptLine}); quoted != 0 {
		t.Fatalf("erased text survives on %d notice(s)", quoted)
	}
	if got := countQuoting(t, a.e, quotedTranscriptLine); got != 0 {
		t.Fatalf("reconciliation restored evidence to %d proposals", got)
	}
}

func TestRepeatedSubjectErasureRecordsEachNoticeOnce(t *testing.T) {
	t.Parallel()
	a := newApprovalNotifyEnv(t)
	a.grantRole(t, a.e.AdminUser)
	a.e.WsExec(t, `UPDATE role SET permissions = jsonb_set(permissions, '{objects,contact}', '{"read":true,"update":true}'::jsonb) WHERE key = @key`, pgx.StrictNamedArgs{"key": "notifydecider-" + a.e.AdminUser.String()})
	subject := a.e.SeedContact(t, "Dana Buyer", &a.e.AdminUser)
	_, staged := a.stage(a.proposerCtx(ids.Nil), t, approvals.StageInput{
		Kind: "update_record", TargetType: "contact", TargetID: subject,
		ProposedChange: json.RawMessage(`{"why":"A test asks for this change.","record_type":"contact","id":"` + subject.String() + `","fields":{"title":"Buyer"}}`),
		DiffHash:       "contact-title", Summary: "Update contact title",
	})
	a.deliver(t, staged)
	assertReconciledHomeNotices(t, a, 0)
	for range 2 {
		if err := eraserWithGraph(a.db).EraseContact(a.e.Admin(), subject, "Subject requested erasure"); err != nil {
			t.Fatal(err)
		}
	}
	assertErasedNoticeTombstonedOnce(t, a)
}

// assertErasedNoticeTombstonedOnce holds that the admin's one approval notice
// carries one erase tombstone and, being taken back, is gone from their centre.
func assertErasedNoticeTombstonedOnce(t *testing.T, a approvalNotifyEnv) {
	t.Helper()
	page, err := notices.NewStore(a.db).ListFor(a.e.Admin(), 10, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("the erased proposal's notice is still listed: %+v, %v", page.Items, err)
	}
	held := pgx.StrictNamedArgs{"admin": a.e.AdminUser}
	if total := a.e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = @admin`, held); total != 1 {
		t.Fatalf("the admin holds %d notice(s), want the 1 approval notice", total)
	}
	if once := a.e.WsCount(t, `SELECT count(*) FROM notice n WHERE n.recipient_user_id = @admin
		AND (SELECT count(*) FROM audit_log l WHERE l.entity_type = 'notice' AND l.entity_id = n.id AND l.action = 'erase') = 1`, held); once != 1 {
		t.Fatal("the admin's approval notice does not carry one erase tombstone")
	}
}
