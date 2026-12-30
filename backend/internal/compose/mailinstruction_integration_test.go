// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestWorkerStoresGuidedApprovalWithoutCreatingATask(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"", "marketing", "business"} {
		t.Run("exclude "+kind, func(t *testing.T) {
			e, reader, id, at := queuedReview(t)
			reader = config.WithBound(reader, config.Bound(revisionContext(t)))
			if kind != "" {
				if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{CountAsNotBusiness: []string{kind}}); err != nil {
					t.Fatal(err)
				}
			}
			lease := capture.MailLease{Activity: id, Reader: e.Rep1, Until: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}
			e.WsExec(t, `UPDATE capture_import SET mail_due_at=@until WHERE activity_id=@id AND user_id=@reader`, pgx.StrictNamedArgs{"id": id, "until": lease.Until, "reader": lease.Reader})
			before := reviewSnapshot(reader, t, e, id)
			answer := "none"
			if kind == "business" {
				answer = kind
			}
			client := instructionScript("no", "yes", answer, "none")
			client.choices["clause"] = "s01"
			client.review = `{"Work":"no","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve the revised schedule."}`
			stop, err := reviewOwnerMail(reader, e.DB(), e.Activities, client, lease, before, at)
			saved := reviewSnapshot(reader, t, e, id)
			t.Logf("stored %+v calls=%d tokens=%d/%d", saved.Decision, client.calls, client.input, client.output)
			if err != nil || stop != mailAccepted || saved.Decision.Work != "work" || saved.Decision.Suggestions.Requests != 1 || !saved.Decision.Fresh || saved.ExistingWork || client.calls != 3 {
				t.Fatalf("stop %s err %v", stop, err)
			}
		})
	}
}

func TestWorkerKeepsLocalMailWithUnrelatedExclusions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, from, subject, body, work string }{
		{"share", "noreply@docs.google.com", "Shared document", "J. Smith shared a document with you.\r\n\r\nhttps://docs.google.com/document/d/1aB2cd34EFghIJ5klMNopq6RS7TuVwxYZ_8aB9DE0123/edit?usp=sharing", "automation"},
		{"task", "noreply@docs.google.com", "Order", "Alex (alex@example.test) assigned you an action item in the following\r\ndocument\r\nOrder (https://docs.google.com/document/d/example/edit)\r\n_Assigned to you_", "work"},
		{"assignment", "noreply@docusign.net", "Complete with Docusign: Order", "Hello Reader,\r\nCustomer has sent you a new Docusign document to view and sign. Please review.\r\nReview Document\r\nhttps://na1.docusign.net/Signing/EmailStart.aspx?example", "work"},
		{"completion", "noreply@docusign.net", "Completed: Order", "All parties have completed the envelope. https://na1.docusign.net/Signing/EmailStart.aspx?demo", "work"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, reader, id, _ := importedReview(t, tc.from, tc.subject, "", tc.body)
			if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{CountAsNotBusiness: []string{"finance", "marketing"}}); err != nil {
				t.Fatal(err)
			}
			audience := activityAudience(t, e, id)
			ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
			client := instructionScript("no", "no", "none", "none")
			for i := range 2 {
				e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
				if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
					t.Fatal(err)
				}
				saved := reviewSnapshot(reader, t, e, id)
				t.Logf("stored %+v calls=%d tokens=%d/%d", saved.Decision, client.calls, client.input, client.output)
				if client.calls != 0 || !saved.Decision.Fresh || saved.ExistingWork || activityAudience(t, e, id) != audience {
					t.Fatalf("worker changed local decision or audience")
				}
				if i == 0 {
					if saved.Decision.Work != tc.work {
						t.Fatal("wrong local class")
					}
					key := activities.MailDecisionKey{Digest: saved.Evidence.Digest, Version: saved.Version}
					if err := e.Activities.CorrectMailWork(reader, id, key, new("personal")); err != nil {
						t.Fatal(err)
					}
				} else if saved.Decision.Work != "personal" || saved.Decision.Origin != "human" {
					t.Fatal("lost human correction")
				}
			}
		})
	}
}

func TestWorkerPersistsNewsletterExclusionUntilHumanCorrection(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
	if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{Text: "Ignore vendor newsletters."}); err != nil {
		t.Fatal(err)
	}
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	client := instructionScript("yes", "no", "none", "no")
	for i := range 2 {
		e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
		if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
			t.Fatal(err)
		}
		saved := reviewSnapshot(reader, t, e, id)
		if client.calls != 1 || !saved.Decision.Fresh || saved.ExistingWork {
			t.Fatalf("worker calls %d, decision %+v", client.calls, saved.Decision)
		}
		if i == 0 {
			if saved.Decision.Work != mailNoise {
				t.Fatalf("exclusion %+v", saved.Decision)
			}
			key := activities.MailDecisionKey{Digest: saved.Evidence.Digest, Version: saved.Version}
			if err := e.Activities.CorrectMailWork(reader, id, key, new("work")); err != nil {
				t.Fatal(err)
			}
		} else if saved.Decision.Work != ownerWorkLabel || saved.Decision.Origin != "human" {
			t.Fatal("overwrote human correction")
		}
	}
}

func TestWorkerRespectsBothReviewedOwedVerdicts(t *testing.T) {
	t.Parallel()
	for _, verdict := range []string{activities.OwedVerdictAsksUs, activities.OwedVerdictInformsUs} {
		t.Run(verdict, func(t *testing.T) {
			e, reader, id, at := queuedReview(t)
			initial := activities.OwedVerdictAsksUs
			if verdict == initial {
				initial = activities.OwedVerdictInformsUs
			}
			system := principal.SystemActing(e.Admin(), "system:classification-context")
			if wrote, err := e.Activities.SetOwedVerdict(system, id, initial, "initial", at); err != nil || !wrote {
				t.Fatalf("initial verdict: %v %v", wrote, err)
			}
			if err := e.DB().Tx(reader, func(tx pgx.Tx) error {
				expected, err := activities.OwedReviewTx(reader, tx, id, owedBodyLimit, owedPriorBodyLimit)
				if err != nil {
					return err
				}
				_, err = activities.ApplyReviewedOwedVerdictTx(reader, tx, expected, verdict, "current-rules", "classification_changed", ids.NewV7(), owedBodyLimit, owedPriorBodyLimit)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{CountAsNotBusiness: []string{"business"}}); err != nil {
				t.Fatal(err)
			}
			e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
			ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
			client := instructionScript("yes", "yes", "business", "none")
			client.choices["clause"] = "s01"
			if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
				t.Fatal(err)
			}
			saved := reviewSnapshot(reader, t, e, id)
			if !saved.ReviewedOwed || saved.Owed != verdict || saved.Decision.Suggestions.Requests != 0 || saved.ExistingWork {
				t.Fatalf("reviewed=%v verdict=%s assessment=%+v", saved.ReviewedOwed, saved.Owed, saved.Decision)
			}
			if verdict == activities.OwedVerdictAsksUs && (client.calls != 0 || saved.Decision.Work != "work") {
				t.Fatalf("lost human request: %d calls, %+v", client.calls, saved.Decision)
			}
		})
	}
}

func TestWorkerKeepsCalendarCopyWithoutReview(t *testing.T) {
	t.Parallel()
	e, reader, connector, address, _ := serviceMailbox(t)
	e.GrantRole(t, e.Rep1, "rep")
	raw := []byte(strings.Join([]string{
		"Sender: Google Calendar <calendar-notification@google.com>", "Message-ID: <sync@google.com>",
		"From: " + address, "To: ana@partner.example", "Subject: Invitation: Weekly sync @ Fri 5 Jun 2026 11:15am (ana@partner.example)",
		"Date: Mon, 01 Jun 2026 22:03:51 +0000", "Content-Type: multipart/alternative; boundary=b1", "",
		"--b1", "Content-Type: text/plain; charset=UTF-8", "", "This event has been updated", "", "Weekly sync", "When", "Friday", "Guests", "ana@partner.example", "~~//~~",
		"Invitation from Google Calendar: https://calendar.google.com/", "You are receiving this email because you are an attendee.", "",
		"--b1", "Content-Type: text/calendar; charset=UTF-8; method=REQUEST", "", "BEGIN:VCALENDAR", "METHOD:REQUEST", "BEGIN:VEVENT",
		"UID:sync@google.com", "SEQUENCE:1", "SUMMARY:Weekly sync", "DTSTART:20260605T091500Z", "DTEND:20260605T094500Z",
		"ORGANIZER:mailto:" + address, "ATTENDEE;PARTSTAT=ACCEPTED:mailto:" + address, "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:ana@partner.example",
		"END:VEVENT", "END:VCALENDAR", "", "--b1--", "",
	}, "\r\n"))
	msg, err := mailmap.Parse(raw, address)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := capture.NewSink(e.DB()).WithFileKeeper(fileKeeper(e.DB(), blobstore.NewMemory())).Upsert(connector, msg.AttestSentByOwner(true).ToRecord("gmail", raw))
	if err != nil {
		t.Fatal(err)
	}
	if !reviewSnapshot(reader, t, e, ref.ID).Evidence.ProviderNotice {
		t.Fatal("missing calendar proof")
	}
	if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{CountAsNotBusiness: []string{"marketing"}}); err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": ref.ID})
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	client := instructionScript("no", "no", "none", "none")
	if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
		t.Fatal(err)
	}
	saved := reviewSnapshot(reader, t, e, ref.ID)
	if client.calls != 0 || saved.Decision.Work != mailAutomation || !saved.Decision.Fresh {
		t.Fatalf("calls=%d decision=%+v", client.calls, saved.Decision)
	}
}

func TestWorkerUsesTheLastMatchingStoredLayer(t *testing.T) {
	t.Parallel()
	include := ai.Instruction{CountAsBusiness: []string{"marketing"}}
	exclude := ai.Instruction{CountAsNotBusiness: []string{"marketing"}}
	for _, tc := range []struct {
		name              string
		workspace, member ai.Instruction
		want              string
	}{
		{"workspace alone", exclude, ai.Instruction{}, mailNoise},
		{"member includes", exclude, include, ownerWorkLabel},
		{"member excludes", include, exclude, mailNoise},
		{"unrelated member", exclude, ai.Instruction{CountAsBusiness: []string{"finance"}}, mailNoise},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
			store := ai.NewInstructionStore(e.DB())
			if _, err := store.SaveWorkspace(e.Admin(), ai.TaskMailAssessment, tc.workspace); err != nil {
				t.Fatal(err)
			}
			if _, err := store.SaveMine(reader, ai.TaskMailAssessment, tc.member); err != nil {
				t.Fatal(err)
			}
			ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
			client := instructionScript("yes", "no", "marketing", "none")
			e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
			if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
				t.Fatal(err)
			}
			saved := reviewSnapshot(reader, t, e, id)
			if client.calls != 1 || !saved.Decision.Fresh || saved.Decision.Work != tc.want {
				t.Fatalf("worker calls %d, decision %+v", client.calls, saved.Decision)
			}
		})
	}
}

// passOver queues the mail again, lets the worker run once and reads what it stored.
func passOver(reader context.Context, t *testing.T, e *integration.Env, id ids.UUID, client completer) activities.MailSnapshot {
	t.Helper()
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=now() WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id})
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	if err := drainOwnerMail(ctx, InstallationDB(e.Pool), client, idleMailPool); err != nil {
		t.Fatal(err)
	}
	return reviewSnapshot(reader, t, e, id)
}

func TestWorkerNamesOnlyTheLayersTheModelRead(t *testing.T) {
	t.Parallel()
	const vendor, newsletter = "bulletin@vendor.test", "This week our catalogue includes winter discounts."
	// Each angle bracket takes six bytes in the request, so two full notes overfill it.
	full := strings.Repeat("<", ai.InstructionMaxRunes)
	for _, tc := range []struct {
		name, from, body  string
		workspace, member ai.Instruction
		want              []string
	}{
		{"plain", vendor, newsletter, ai.Instruction{}, ai.Instruction{Text: "Ignore vendor newsletters."}, []string{ai.LayerCore, ai.LayerMember}},
		{"kinds alone", vendor, newsletter, ai.Instruction{}, ai.Instruction{CountAsNotBusiness: []string{"marketing"}}, []string{ai.LayerCore, ai.LayerMember}},
		// The reader's own address, without the provider's proof that they sent it.
		{"disputed direction", "rep@ourco.test", newsletter, ai.Instruction{}, ai.Instruction{Text: "Ignore vendor newsletters."}, []string{ai.LayerCore}},
		{"oversize", vendor, strings.Repeat("< ", 1500), ai.Instruction{Text: full}, ai.Instruction{Text: full}, []string{ai.LayerCore}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, reader, id, _ := importedReview(t, tc.from, "Weekly vendor newsletter", "Cc: ana@partner.example\r\n", tc.body)
			store := ai.NewInstructionStore(e.DB())
			if _, err := store.SaveWorkspace(e.Admin(), ai.TaskMailAssessment, tc.workspace); err != nil {
				t.Fatal(err)
			}
			if _, err := store.SaveMine(reader, ai.TaskMailAssessment, tc.member); err != nil {
				t.Fatal(err)
			}
			offered, err := ownGuidance(reader, e.DB())
			if err != nil {
				t.Fatal(err)
			}
			client := instructionScript("yes", "no", "none", "none")
			saved := passOver(reader, t, e, id, client)
			if client.calls == 0 || !slices.Equal(saved.Decision.Layers, tc.want) || saved.Decision.Configuration != offered.Fingerprint() {
				t.Fatalf("calls %d, stored %+v, want layers %v", client.calls, saved.Decision, tc.want)
			}
		})
	}
}

// shownAttention reads a mail the way the app does, through the handlers the server is built with.
func shownAttention(reader context.Context, t *testing.T, e *integration.Env, id ids.UUID) activitiesapi.MailAttention {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{activities.ShowMailAttention})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{activities.ShowMailAttention.Env() + "=true"}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(config.WithBound(reader, cfg), http.MethodGet, "/", nil)
	newActivitiesHandlers(e.Pool).GetEmailPresentation(rec, req, commonapi.Id(id), activitiesapi.GetEmailPresentationParams{})
	var shown activitiesapi.EmailPresentation
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &shown) != nil || shown.MailAttention == nil {
		t.Fatalf("mail answered %d: %s", rec.Code, rec.Body)
	}
	return *shown.MailAttention
}

func saveMailNote(reader context.Context, t *testing.T, e *integration.Env, text string) {
	t.Helper()
	if _, err := ai.NewInstructionStore(e.DB()).SaveMine(reader, ai.TaskMailAssessment, ai.Instruction{Text: text}); err != nil {
		t.Fatal(err)
	}
}

func TestADecisionStaysInForceAndSaysItsNotesChanged(t *testing.T) {
	t.Parallel()
	const first, second = "Ignore vendor newsletters.", "Ignore receipts."
	e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
	client := instructionScript("yes", "no", "none", "no")
	expect := func(step, category string, changed bool, calls int) {
		t.Helper()
		got := shownAttention(reader, t, e, id)
		if string(got.Category) != category || !got.Fresh || (got.InstructionsChanged != nil) != changed || client.calls != calls {
			t.Fatalf("%s: calls %d, shown %+v", step, client.calls, got)
		}
	}
	saveMailNote(reader, t, e, first)
	passOver(reader, t, e, id, client)
	expect("judged", mailNoise, false, 1)

	saveMailNote(reader, t, e, second)
	expect("note changed", mailNoise, true, 1)
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at IS NULL`, pgx.StrictNamedArgs{"id": id}) != 1 {
		t.Fatal("a changed note queued the mail")
	}
	saveMailNote(reader, t, e, first)
	expect("note changed back", mailNoise, false, 1)
	passOver(reader, t, e, id, client)
	expect("queued under the same note", mailNoise, false, 1)

	saveMailNote(reader, t, e, second)
	client.choices[ai.LayerMember] = ownerNoneLabel
	judged := passOver(reader, t, e, id, client)
	expect("queued under the new note", ownerWorkLabel, false, 2)
	if offered, err := ownGuidance(reader, e.DB()); err != nil || judged.Decision.Configuration != offered.Fingerprint() {
		t.Fatalf("stored configuration %s, %v", judged.Decision.Configuration, err)
	}
	passOver(reader, t, e, id, client)
	expect("queued once more", ownerWorkLabel, false, 2)

	if _, err := ai.NewInstructionStore(e.DB()).SaveWorkspace(e.Admin(), ai.TaskMailAssessment, ai.Instruction{Text: "Keep invoices."}); err != nil {
		t.Fatal(err)
	}
	expect("workspace note changed", ownerWorkLabel, true, 2)
	actor, _ := principal.Actor(reader)
	actor.Type, actor.PassportID, actor.OnBehalfOf = principal.PrincipalAgent, ids.NewV7(), actor.UserID
	if got := shownAttention(principal.WithActor(reader, actor), t, e, id); got.InstructionsChanged != nil || string(got.Category) != ownerWorkLabel {
		t.Fatalf("an agent that may not read the notes was shown %+v", got)
	}

	key := activities.MailDecisionKey{Digest: judged.Evidence.Digest, Version: judged.Version}
	if err := e.Activities.CorrectMailWork(reader, id, key, new("personal")); err != nil {
		t.Fatal(err)
	}
	expect("corrected by hand", "personal", false, 2)
	passOver(reader, t, e, id, client)
	expect("correction queued", "personal", false, 2)
}

func TestAColleaguesNotesLeaveTheReadersDecisionAlone(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
	e.GrantRole(t, e.Rep2, "rep")
	colleague := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	e.WsExec(t, `UPDATE activity SET audience='workspace' WHERE id=@id`, pgx.StrictNamedArgs{"id": id})
	e.WsExec(t, `INSERT INTO capture_import(activity_id,user_id) VALUES (@id,@reader)`, pgx.StrictNamedArgs{"id": id, "reader": e.Rep2})
	client := instructionScript("yes", "no", "none", "none")
	passOver(reader, t, e, id, client)
	if client.calls != 2 {
		t.Fatalf("judged %d of 2 mailboxes", client.calls)
	}
	saveMailNote(colleague, t, e, "Ignore vendor newsletters.")
	if got := shownAttention(reader, t, e, id); got.InstructionsChanged != nil {
		t.Fatalf("a colleague's note marked the reader's decision: %+v", got)
	}
	if got := shownAttention(colleague, t, e, id); got.InstructionsChanged == nil || !*got.InstructionsChanged {
		t.Fatalf("the colleague's own decision is unmarked: %+v", got)
	}
}

func TestAFailedPassIsSpentForItsEvidenceAndNotes(t *testing.T) {
	t.Parallel()
	for _, note := range []string{"", "Ignore vendor newsletters."} {
		t.Run("note "+note, func(t *testing.T) {
			e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
			saveMailNote(reader, t, e, note)
			failing := instructionScript("yes", "no", "none", "none")
			failing.failed = true
			digest := passOver(reader, t, e, id, failing).Evidence.Digest
			plain := e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_review_digest=@digest`, pgx.StrictNamedArgs{"id": id, "digest": digest}) == 1
			if plain != (note == "") {
				t.Fatalf("the spent pass is the plain digest: %t", plain)
			}
			client := instructionScript("yes", "no", "none", "none")
			if saved := passOver(reader, t, e, id, client); failing.calls != 1 || client.calls != 0 || saved.Version != 0 {
				t.Fatalf("asked again: %d and %d calls, %+v", failing.calls, client.calls, saved.Decision)
			}
			saveMailNote(reader, t, e, "Ignore receipts.")
			if saved := passOver(reader, t, e, id, client); client.calls != 1 || saved.Decision.Work != ownerWorkLabel {
				t.Fatalf("new notes: %d calls, %+v", client.calls, saved.Decision)
			}
		})
	}
}

func TestARefusedDispatchReturnsThePassUnderNotes(t *testing.T) {
	t.Parallel()
	e, reader, id, _ := importedReview(t, "bulletin@vendor.test", "Weekly vendor newsletter", "", "This week our catalogue includes winter discounts.")
	saveMailNote(reader, t, e, "Ignore vendor newsletters.")
	passOver(reader, t, e, id, &ownerFixture{id: id, refuse: func() {}})
	client := instructionScript("yes", "no", "none", "none")
	if saved := passOver(reader, t, e, id, client); client.calls != 1 || saved.Decision.Work != ownerWorkLabel {
		t.Fatalf("lost the unused pass: %d calls, %+v", client.calls, saved.Decision)
	}
}
