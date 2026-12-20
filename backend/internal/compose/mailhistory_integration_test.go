// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestMailHistoryUsesOriginalDeliveryOrder(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	at := time.Date(2021, 1, 4, 9, 0, 0, 0, time.UTC)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	ctx := principal.WithActor(reader, principal.Principal{Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: e.Rep1, OnBehalfOf: e.Rep1, Permissions: integration.AdminPerms})
	exec := func(query string, args pgx.StrictNamedArgs) {
		t.Helper()
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, query, args)
			if err == nil && tag.RowsAffected() != 1 {
				return fmt.Errorf("fixture affected %d rows", tag.RowsAffected())
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	const address = "rep@ourco.test"
	exec(`INSERT INTO capture_connection (user_id,provider,status,mail_posture,credential_ref,account_label,account_bound_at)
 VALUES (@seat,'gmail','connected','shared','vault:test',@address,@bound)`, pgx.StrictNamedArgs{"seat": e.Rep1, "address": address, "bound": at.Add(-time.Hour)})
	ingest := func(name string, sent, received time.Time) ids.UUID {
		t.Helper()
		raw := []byte(fmt.Sprintf("Message-ID: <%s@customer.test>\r\nReferences: <root@customer.test>\r\nDate: %s\r\nFrom: buyer@customer.test\r\nTo: %s\r\nSubject: Review\r\n\r\n%s", name, sent.Format(time.RFC1123Z), address, name))
		msg, err := mailmap.Parse(raw, address)
		if err != nil {
			t.Fatal(err)
		}
		rec := msg.ToRecord("gmail", raw)
		rec.ProviderReceivedAt = received
		rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: "customer.test"}
		ref, err := capture.NewSink(e.DB()).Upsert(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE capture_import SET verdict_status='cleared' WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": ref.ID})
		return ref.ID
	}
	current := ingest("Approved", at, at)
	earlier := ingest("Proposal", at.Add(-time.Hour), at.Add(-time.Hour))
	ingest("Backdated", at.Add(-2*time.Hour), at.Add(time.Hour))
	ingest("Undated", at.Add(-3*time.Hour), time.Time{})
	expected := "Proposal"
	read := func(want int) {
		t.Helper()
		snap, err := e.Activities.MailSnapshot(reader, current)
		if err != nil {
			t.Fatal(err)
		}
		got := snap.Evidence
		if got.Role.Role != "direct" || len(got.Prior) != want || want > 0 && got.Prior[0].Text != expected {
			t.Fatalf("role %s, prior %+v, want %d", got.Role.Role, got.Prior, want)
		}
	}
	read(1)
	teammate := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	if _, err := e.Activities.GetActivityContent(teammate, ids.From[ids.ActivityKind](current), storekit.LiveOnly); err != nil {
		t.Fatalf("teammate cannot read the shared message: %v", err)
	}
	if _, err := e.Activities.MailSnapshot(teammate, current); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("snapshot without a mailbox import: got %v, want not found", err)
	}
	args := pgx.StrictNamedArgs{"id": earlier}
	exec(`UPDATE activity SET audience='participants' WHERE id=@id`, args)
	if _, err := e.Activities.MailSnapshot(reader, earlier); err != nil {
		t.Fatalf("owner lost access to private mail: %v", err)
	}
	read(0)
	exec(`UPDATE activity SET audience='workspace' WHERE id=@id`, args)
	read(1)
	exec(`UPDATE activity SET capture_label='other',capture_labeled_at=now() WHERE id=@id`, args)
	read(1)
	exec(`UPDATE activity SET body=body WHERE id=@id`, args)
	read(1)
	exec(`UPDATE capture_import SET source_occurred_at=source_occurred_at+interval '1 day' WHERE activity_id=@id`, args)
	read(0)
	exec(`UPDATE capture_import SET source_occurred_at=source_occurred_at-interval '1 day' WHERE activity_id=@id`, args)
	read(1)
	exec(`UPDATE capture_import SET delivered_by=array_append(delivered_by,'other:1') WHERE activity_id=@id`, args)
	read(0)
	exec(`UPDATE capture_import SET delivered_by=array_remove(delivered_by,'other:1') WHERE activity_id=@id`, args)
	read(1)
	exec(`UPDATE activity SET body='Revised' WHERE id=@id`, args)
	read(0)
	exec(`UPDATE activity SET body='Proposal',original_mail_context=true WHERE id=@id`, args)
	read(0)

	expected = "Second"
	ingest("Second", at.Add(-4*time.Hour), at.Add(-4*time.Hour))
	read(1)
	exec(`UPDATE activity SET subject='Changed' WHERE id=@id`, pgx.StrictNamedArgs{"id": current})
	read(0)
}

func serviceMailbox(t *testing.T) (*integration.Env, context.Context, context.Context, string, time.Time) {
	t.Helper()
	e := integration.Setup(t)
	at := time.Date(2025, 6, 2, 9, 0, 0, 0, time.UTC)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	ctx := principal.WithActor(reader, principal.Principal{Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: e.Rep1, OnBehalfOf: e.Rep1, Permissions: integration.AdminPerms})
	const address = "rep@ourco.test"
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(e.Admin(), `INSERT INTO capture_connection (user_id,provider,status,mail_posture,credential_ref,account_label,account_bound_at)
 VALUES (@seat,'gmail','connected','shared','vault:test',@address,@bound)`, pgx.StrictNamedArgs{"seat": e.Rep1, "address": address, "bound": at.Add(-time.Hour)})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return e, reader, ctx, address, at
}

func TestMailServiceAssignmentSurvivesCaptureAndRespectsCorrection(t *testing.T) {
	t.Parallel()
	e, reader, ctx, address, at := serviceMailbox(t)
	raw := []byte("Message-ID: <sign@example.test>\r\nFrom: noreply@docusign.net\r\nTo: " + address + "\r\nDate: " + at.Format(time.RFC1123Z) + "\r\nSubject: Complete with Docusign: Order\r\n\r\nHello Reader,\r\nCustomer has sent you a new Docusign document to view and sign. Please review.\r\nReview Document\r\nhttps://na1.docusign.net/Signing/EmailStart.aspx?example")
	msg, err := mailmap.Parse(raw, address)
	if err != nil {
		t.Fatal(err)
	}
	rec := msg.ToRecord("gmail", raw)
	rec.ProviderReceivedAt = at
	rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: "docusign.net"}
	ref, err := capture.NewSink(e.DB()).Upsert(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	read := func() activities.MailSnapshot {
		t.Helper()
		snap, err := e.Activities.MailSnapshot(reader, ref.ID)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	if activityAudience(t, e, ref.ID) != "participants" {
		t.Fatal("shared a signing invitation")
	}

	snap := read()
	result := localMail(snap, at)
	if result.Stop != mailLocal || result.Assessment.Work != "work" || result.Assessment.Suggestions.Requests != 1 {
		t.Fatalf("assignment: stop %s role %s origin %s suggestions %+v", result.Stop, snap.Evidence.Role.Role, snap.Evidence.Origin, result.Assessment.Suggestions)
	}
	key := activities.MailDecisionKey{Digest: snap.Evidence.Digest, Version: snap.Version}
	if err := e.Activities.SaveMailPrediction(reader, ref.ID, key, result.Assessment); err != nil {
		t.Fatal(err)
	}
	saved := read()
	if saved.Decision.Suggestions.Requests != 1 || saved.ExistingWork {
		t.Fatal("lost the request or created a task")
	}
	key.Version = saved.Version
	if err := e.Activities.CorrectMailWork(reader, ref.ID, key, new("automation")); err != nil {
		t.Fatal(err)
	}
	corrected := localMail(read(), at)
	if corrected.Assessment.Work != "automation" || corrected.Assessment.Suggestions.Requests != 0 {
		t.Fatal("ignored reader correction")
	}
}

func TestMailReceiptKeepsOriginalProofOnlyThroughInitialFileStorage(t *testing.T) {
	t.Parallel()
	e, reader, ctx, address, at := serviceMailbox(t)
	raw := []byte("Message-ID: <receipt@example.test>\r\nFrom: noreply@docusign.net\r\nTo: " + address + "\r\nDate: " + at.Format(time.RFC1123Z) +
		"\r\nSubject: Completed: Order\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=files\r\n\r\n" +
		"--files\r\nContent-Type: text/plain\r\n\r\nAll parties have completed the envelope.\r\n" +
		"--files\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=order.pdf\r\n\r\n%PDF-1.4\r\n%%EOF\r\n--files--\r\n")
	msg, err := mailmap.Parse(raw, address)
	if err != nil {
		t.Fatal(err)
	}
	rec := msg.ToRecord("gmail", raw)
	rec.ProviderReceivedAt = at
	rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: "docusign.net"}
	sink := capture.NewSink(e.DB()).WithFileKeeper(fileKeeper(e.DB(), blobstore.NewMemory()))
	ref, err := sink.Upsert(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		snap, err := e.Activities.MailSnapshot(reader, ref.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := snap.LocalAssessment(at)
		if snap.Evidence.DocumentState != "unread" || got.Work != want || got.Suggestions != (activities.MailSuggestions{}) {
			t.Fatalf("document %s, wanted %s, got %+v", snap.Evidence.DocumentState, want, got)
		}
	}
	check("work")
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(e.Admin(), `UPDATE activity SET raw_capture_id=NULL WHERE id=@id AND raw_capture_id IS NOT NULL`, pgx.StrictNamedArgs{"id": ref.ID})
		if err == nil && tag.RowsAffected() != 1 {
			return errors.New("missing original link")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check("unresolved")
}

func queuedReview(t *testing.T) (*integration.Env, context.Context, ids.UUID, time.Time) {
	t.Helper()
	e, reader, ctx, address, at := serviceMailbox(t)
	e.GrantRole(t, e.Rep1, "rep")
	raw := []byte("Message-ID: <review@example.test>\r\nFrom: editor@example.test\r\nTo: " + address + "\r\nDate: " + at.Format(time.RFC1123Z) + "\r\nSubject: Scheduling\r\n\r\nPlease approve the revised schedule.")
	msg, err := mailmap.Parse(raw, address)
	if err != nil {
		t.Fatal(err)
	}
	rec := msg.ToRecord("gmail", raw)
	rec.ProviderReceivedAt = at
	rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: "example.test"}
	ref, err := capture.NewSink(e.DB()).Upsert(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	return e, reader, ref.ID, at
}

func idleMailPool(*database.DB) bool { return false }

func TestOwnerMailMissingUsage(t *testing.T) {
	t.Parallel()
	e, _, id, _ := queuedReview(t)
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	db := InstallationDB(e.Pool)
	args := pgx.StrictNamedArgs{"id": id}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, args)
	provider := &ownerFixture{id: id, missingUsage: true}
	if err := drainOwnerMail(ctx, db, provider, idleMailPool); err != nil {
		t.Fatal(err)
	}
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at>now() AND mail_review_digest IS NOT NULL AND NOT EXISTS (SELECT FROM activity_mail_assessment WHERE activity_id=@id)`, args) != 1 || provider.calls != 1 {
		t.Fatalf("expected a deferred review, calls=%d", provider.calls)
	}
}

func TestOwnerMailRequiresOriginal(t *testing.T) {
	t.Parallel()
	e, _, id, _ := queuedReview(t)
	args := pgx.StrictNamedArgs{"id": id}
	e.WsExec(t, `UPDATE activity SET original_mail_context=false WHERE id=@id`, args)
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, args)
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	provider := &ownerFixture{id: id}
	if err := drainOwnerMail(ctx, InstallationDB(e.Pool), provider, idleMailPool); err != nil {
		t.Fatal(err)
	}
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at IS NULL AND mail_review_digest IS NULL`, args) != 1 || provider.calls != 0 {
		t.Fatal("mail without original proof should finish without review")
	}
}

func TestOwnerMailWorkerStoresOnlyPrivateEvidenceAndReusesIt(t *testing.T) {
	t.Parallel()
	e, reader, id, at := queuedReview(t)
	audience := activityAudience(t, e, id)
	fixture := &ownerFixture{id: id}
	lease := capture.MailLease{Activity: id, Reader: e.Rep1, Until: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=@until WHERE activity_id=@id AND user_id=@reader`, pgx.StrictNamedArgs{"id": id, "until": lease.Until, "reader": lease.Reader})
	before, err := e.Activities.MailSnapshot(reader, id)
	if err != nil || localMail(before, at).Stop != mailDisabled {
		t.Fatalf("expected mail needing review, err %v", err)
	}
	cancelled, cancel := context.WithCancel(reader)
	defer cancel()
	fixture.refuse = cancel
	if _, err := reviewOwnerMail(cancelled, e.DB(), e.Activities, fixture, lease, before, at); !errors.Is(err, ai.ErrMailNotAttempted) {
		t.Fatalf("refusal: %v", err)
	}
	fixture.refuse = nil
	if got, err := reviewOwnerMail(reader, e.DB(), e.Activities, fixture, lease, before, at); err != nil || got != mailAccepted {
		t.Fatalf("review %q, err %v", got, err)
	}
	if err := e.DB().Tx(reader, func(tx pgx.Tx) error {
		s, err := e.Activities.MailSnapshot(reader, id)
		if err != nil {
			return err
		}
		lost := lease
		lost.Until = at
		if _, err := lost.ReserveReview(reader, tx, s.Evidence.Digest); !errors.Is(err, apperrors.ErrConflict) {
			return errors.New("expected a lost lease")
		}
		reserved, err := lease.ReserveReview(reader, tx, s.Evidence.Digest)
		if reserved {
			return errors.New("allowed another paid pass for the same evidence")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now(), mail_review_digest=NULL, mail_review_lease=NULL WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
	if err := drainOwnerMail(ctx, InstallationDB(e.Pool), fixture, idleMailPool); err != nil {
		t.Fatal(err)
	}
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at IS NULL AND mail_review_digest IS NULL`, pgx.StrictNamedArgs{"id": id}) != 1 {
		t.Fatal("expected reuse without a review reservation")
	}
	s, err := e.Activities.MailSnapshot(reader, id)
	if err != nil {
		t.Fatal(err)
	}
	if fixture.calls != 2 || s.Decision.Work != "work" || !s.Decision.Fresh || s.ExistingWork || activityAudience(t, e, id) != audience {
		t.Fatalf("calls %d, decision %+v, existing task %t", fixture.calls, s.Decision, s.ExistingWork)
	}
}
