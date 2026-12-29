// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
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
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestMailHistoryUsesOriginalDeliveryOrder(t *testing.T) {
	t.Parallel()
	e, reader, ctx, address, at := serviceMailbox(t)
	exec := func(query string, args pgx.StrictNamedArgs) { t.Helper(); e.WsExec(t, query, args) }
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
		got := reviewSnapshot(reader, t, e, current).Evidence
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
	reviewSnapshot(reader, t, e, earlier)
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
	e.WsExec(t, `INSERT INTO capture_connection (user_id,provider,status,mail_posture,credential_ref,account_label,account_bound_at)
 VALUES (@seat,'gmail','connected','shared','vault:test',@address,@bound)`, pgx.StrictNamedArgs{"seat": e.Rep1, "address": address, "bound": at.Add(-time.Hour)})
	return e, reader, ctx, address, at
}

func TestMailServiceAssignmentSurvivesCaptureAndRespectsCorrection(t *testing.T) {
	t.Parallel()
	e, reader, id, at := savedAssignment(t)
	saved := reviewSnapshot(reader, t, e, id)
	key := activities.MailDecisionKey{Digest: saved.Evidence.Digest, Version: saved.Version}
	if saved.Decision.Suggestions.Requests != 1 || saved.ExistingWork {
		t.Fatal("lost the request or created a task")
	}
	if err := e.Activities.CorrectMailWork(reader, id, key, new("automation")); err != nil {
		t.Fatal(err)
	}
	corrected := localMail(reviewSnapshot(reader, t, e, id), at)
	if corrected.Assessment.Work != "automation" || corrected.Assessment.Suggestions.Requests != 0 {
		t.Fatal("ignored reader correction")
	}
}

func TestMailReceiptKeepsOriginalProofOnlyThroughInitialFileStorage(t *testing.T) {
	t.Parallel()
	e, reader, id, at := importedReview(t, "noreply@docusign.net", "Completed: Order", "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=files\r\n",
		"--files\r\nContent-Type: text/plain\r\n\r\nAll parties have completed the envelope.\r\n"+
			"--files\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=order.pdf\r\n\r\n%PDF-1.4\r\n%%EOF\r\n--files--\r\n")
	check := func(want string) {
		t.Helper()
		snap := reviewSnapshot(reader, t, e, id)
		got := snap.LocalAssessment(at)
		if snap.Evidence.DocumentState != "unread" || got.Work != want || got.Suggestions != (activities.MailSuggestions{}) {
			t.Fatalf("document %s, wanted %s, got %+v", snap.Evidence.DocumentState, want, got)
		}
	}
	check("work")
	e.WsExec(t, `UPDATE activity SET raw_capture_id=NULL WHERE id=@id`, pgx.StrictNamedArgs{"id": id})
	check("unresolved")
}

func reviewSnapshot(reader context.Context, t *testing.T, e *integration.Env, id ids.UUID) activities.MailSnapshot {
	t.Helper()
	s, err := e.Activities.MailSnapshot(reader, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func queuedReview(t *testing.T) (*integration.Env, context.Context, ids.UUID, time.Time) {
	t.Helper()
	return importedReview(t, "editor@example.test", "Scheduling", "", "Please approve the revised schedule.")
}

func importedReview(t *testing.T, from, subject, headers, body string) (*integration.Env, context.Context, ids.UUID, time.Time) {
	t.Helper()
	e, reader, ctx, address, at := serviceMailbox(t)
	e.GrantRole(t, e.Rep1, "rep")
	_, domain, _ := strings.Cut(from, "@")
	raw := []byte(fmt.Sprintf("Message-ID: <review@example.test>\r\nFrom: %s\r\nTo: %s\r\nDate: %s\r\n%sSubject: %s\r\n\r\n%s", from, address, at.Format(time.RFC1123Z), headers, subject, body))
	return e, reader, deliverReview(ctx, t, e, at, raw, address, domain, headers != ""), at
}

func deliverReview(ctx context.Context, t *testing.T, e *integration.Env, at time.Time, raw []byte, address, domain string, files bool) ids.UUID {
	t.Helper()
	msg, err := mailmap.Parse(raw, address)
	if err != nil {
		t.Fatal(err)
	}
	rec := msg.ToRecord("gmail", raw)
	rec.ProviderReceivedAt = at
	rec.SenderAuthentication = connector.SenderAuthentication{Server: connector.GmailAuthServer, DMARCPassDomain: domain}
	sink := capture.NewSink(e.DB())
	if files {
		sink = sink.WithFileKeeper(fileKeeper(e.DB(), blobstore.NewMemory()))
	}
	ref, err := sink.Upsert(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	return ref.ID
}

func TestImportedMeetingNotesReachTheModelAndAssignNothing(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"short": "Please approve the release.",
		"long":  strings.Repeat("The buyer asked for a lower price on the second order. ", 80),
	} {
		t.Run(name, func(t *testing.T) {
			e, reader, id, at := importedReview(t, "gemini-notes@google.com", "Notes: “Release”", "", body)
			s := reviewSnapshot(reader, t, e, id)
			if got := localMail(s, at); got.Stop != mailDisabled || got.Assessment.Work != mailUnresolved || !s.Evidence.MeetingNotes() || s.Evidence.PartialMail() != (name == "long") {
				t.Fatalf("notes settled without a model: %+v, partial %t", got, s.Evidence.PartialMail())
			}
			provider := &ownerFixture{id: id}
			got, err := runOwnerAssessmentFor(reader, provider, s, id, at, func() error { return nil }, nil)
			if err != nil || got.Assessment.Work != ownerWorkLabel || got.Assessment.Suggestions != (activities.MailSuggestions{}) || provider.calls != 1 {
				t.Fatalf("notes: %+v calls=%d err=%v", got, provider.calls, err)
			}
		})
	}
}

func TestMailShareSeparatesTheNote(t *testing.T) {
	t.Parallel()
	const share = "J. Smith shared a document with you.\r\n\r\nhttps://docs.google.com/document/d/1aB2cd34EFghIJ5klMNopq6RS7TuVwxYZ_8aB9DE0123/edit?usp=sharing"
	for _, note := range []string{"", "Can you check the amounts?"} {
		e, reader, id, at := importedReview(t, "noreply@docs.google.com", "Shared document", "", share+"\r\n"+note)
		s := reviewSnapshot(reader, t, e, id)
		if s.Evidence.Authored != note {
			t.Fatalf("note %q", s.Evidence.Authored)
		}
		r := localMail(s, at)
		if note == "" {
			if r.Stop != mailLocal || r.Assessment.Work != mailAutomation {
				t.Fatalf("notice %+v, context=%t origin=%s wrapper=%s body=%s files=%s", r, s.Evidence.HasContext, s.Evidence.Origin, s.Evidence.Wrapper, s.Evidence.BodyState, s.Evidence.DocumentState)
			}
			continue
		}
		provider := &ownerFixture{id: id}
		r, err := runOwnerAssessmentFor(reader, provider, s, id, at, func() error { return nil }, nil)
		if err != nil || r.Assessment.Suggestions.Requests != 1 || provider.calls != 2 {
			t.Fatalf("note %+v calls=%d err=%v role=%s origin=%s eligible=%t", r, provider.calls, err, s.Evidence.Role.Role, s.Evidence.Origin, s.Evidence.CanCiteRequest())
		}
	}
}

func idleMailPool(*database.DB) bool { return false }

func TestOwnerMailDispatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                   string
		original, missingUsage bool
		calls                  int
	}{
		{"missing usage", true, true, 1}, {"missing original", false, false, 0}, {"reviewed", true, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, id, _ := queuedReview(t)
			args := pgx.StrictNamedArgs{"id": id}
			if !tc.original {
				e.WsExec(t, `UPDATE activity SET original_mail_context=false WHERE id=@id`, args)
			}
			e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, args)
			ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
			provider := &ownerFixture{id: id, missingUsage: tc.missingUsage}
			if err := drainOwnerMail(ctx, InstallationDB(e.Pool), provider, idleMailPool); err != nil || provider.calls != tc.calls {
				t.Fatalf("calls %d, err %v", provider.calls, err)
			}
			switch {
			case tc.missingUsage:
				if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at>now() AND mail_review_digest IS NOT NULL AND NOT EXISTS (SELECT FROM activity_mail_assessment WHERE activity_id=@id)`, args) != 1 {
					t.Fatal("expected deferred review")
				}
			case !tc.original:
				if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at IS NULL AND mail_review_digest IS NULL`, args) != 1 {
					t.Fatal("expected no reservation")
				}
			default:
				batch, _ := principal.CorrelationID(ctx)
				args["trace"] = provider.trace.String()
				if provider.trace.IsZero() || provider.trace == batch || e.WsCount(t, `SELECT count(*) FROM audit_log a JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}'=a.id::text JOIN capture_import i ON a.entity_id=i.id WHERE i.activity_id=@id AND a.entity_type='activity_mail_assessment' AND o.envelope #>> '{trace,correlation_id}'=@trace::text`, args) != 1 {
					t.Fatal("expected one audit trace for this review")
				}
			}
		})
	}
}

func TestOwnerMailWorkerStoresOnlyPrivateEvidenceAndReusesIt(t *testing.T) {
	t.Parallel()
	e, reader, id, at := queuedReview(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	audience := activityAudience(t, e, id)
	fixture := &ownerFixture{id: id}
	lease := capture.MailLease{Activity: id, Reader: e.Rep1, Until: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=@until WHERE activity_id=@id AND user_id=@reader`, pgx.StrictNamedArgs{"id": id, "until": lease.Until, "reader": lease.Reader})
	before := reviewSnapshot(reader, t, e, id)
	if localMail(before, at).Stop != mailDisabled {
		t.Fatal("expected mail needing review")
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
	shared, err := testdb.OwnPool(ctx, testdb.For(t).AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	shared.Close()
	worker := captureClassifyWorker{pool: e.Pool, classifier: NewCaptureClassifier(shared, &scriptedClassifyBrain{}, slog.Default()), assessment: fixture}
	if err := worker.classifyWorkspace(ctx, ids.NewV7()); err == nil {
		t.Fatal("lost the shared classifier error")
	}
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at IS NULL AND mail_review_digest IS NULL`, pgx.StrictNamedArgs{"id": id}) != 1 {
		t.Fatal("expected reuse without a review reservation")
	}
	s := reviewSnapshot(reader, t, e, id)
	if fixture.calls != 2 || s.Decision.Work != "work" || !s.Decision.Fresh || s.ExistingWork || activityAudience(t, e, id) != audience {
		t.Fatalf("calls %d, decision %+v, existing task %t", fixture.calls, s.Decision, s.ExistingWork)
	}
}

func savedAssignment(t *testing.T) (*integration.Env, context.Context, ids.UUID, time.Time) {
	t.Helper()
	e, reader, id, at := importedReview(t, "noreply@docusign.net", "Complete with Docusign: Order", "", "Hello Reader,\r\nCustomer has sent you a new Docusign document to view and sign. Please review.\r\nReview Document\r\nhttps://na1.docusign.net/Signing/EmailStart.aspx?example")
	if activityAudience(t, e, id) != "participants" {
		t.Fatal("shared a signing invitation")
	}

	snap := reviewSnapshot(reader, t, e, id)
	result := localMail(snap, at)
	if result.Stop != mailLocal || result.Assessment.Work != "work" || result.Assessment.Suggestions.Requests != 1 {
		t.Fatalf("assignment: stop %s role %s origin %s suggestions %+v", result.Stop, snap.Evidence.Role.Role, snap.Evidence.Origin, result.Assessment.Suggestions)
	}
	key := activities.MailDecisionKey{Digest: snap.Evidence.Digest, Version: snap.Version}
	if err := e.Activities.SaveMailPrediction(reader, id, key, result.Assessment); err != nil {
		t.Fatal(err)
	}
	return e, reader, id, at
}

func TestMailControlsSharedMessage(t *testing.T) {
	t.Parallel()
	e, reader, first, address, at := serviceMailbox(t)
	reader = config.WithBound(reader, config.Bound(revisionContext(t)))
	e.GrantRole(t, e.Rep1, "rep")
	e.GrantRole(t, e.AdminUser, "admin")
	controls := MailControls{DB: e.DB()}
	off, err := controls.Preview(reader, MailChange{Step: PrivateAssessment})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controls.Confirm(reader, off); err != nil {
		t.Fatal(err)
	}
	const secondAddress = "buyer-team@ourco.test"
	e.WsExec(t, `INSERT INTO capture_connection(user_id,provider,status,mail_posture,credential_ref,account_label,account_bound_at)
 VALUES (@seat,'gmail','connected','shared','vault:two',@address,@bound)`, pgx.StrictNamedArgs{"seat": e.AdminUser, "address": secondAddress, "bound": at.Add(-time.Hour)})
	second := principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: e.AdminUser, OnBehalfOf: e.AdminUser, Permissions: integration.AdminPerms})
	raw := []byte(fmt.Sprintf("Message-ID: <both@example.test>\r\nFrom: editor@example.test\r\nTo: %s, %s\r\nDate: %s\r\nSubject: Scheduling\r\n\r\nPlease approve the revised schedule.", address, secondAddress, at.Format(time.RFC1123Z)))
	id := deliverReview(first, t, e, at, raw, address, "example.test", false)
	other := deliverReview(second, t, e, at, raw, secondAddress, "example.test", false)
	if other != id {
		t.Fatal("expected one shared message")
	}
	result := passOver(e.Admin(), t, e, other, &ownerFixture{id: other})
	if !result.Decision.Fresh || reviewSnapshot(reader, t, e, id).Decision.Fresh {
		t.Fatal("one reader's choice affected the other reader")
	}
}
