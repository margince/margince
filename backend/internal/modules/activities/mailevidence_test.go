// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
)

func TestMailEvidence(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	source := MailSource{
		Seat: "one", Activity: "a", At: now, SourceRevision: "1", ParticipantRevision: "1", OwnerRevision: "1",
		BodyState: "complete", DocumentState: "none", Origin: "machine", Body: "A file was shared with you.",
	}
	project := func(s MailSource) MailEvidence {
		t.Helper()
		got, err := ProjectMail(s)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := project(source)
	if first.deterministicWork() != "automation" {
		t.Fatalf("notice: %+v", first)
	}
	for _, edit := range []func(*MailSource){
		func(s *MailSource) { s.SourceRevision = "2" }, func(s *MailSource) { s.ParticipantRevision = "2" },
		func(s *MailSource) { s.Role.Role = "copy" }, func(s *MailSource) { s.Seat = "two" }, func(s *MailSource) { s.OwnerRevision = "2" },
		func(s *MailSource) { s.BodyState = "partial" }, func(s *MailSource) { s.DocumentRevision = "2" },
		func(s *MailSource) { s.Prior = &EarlierMail{At: now.Add(-time.Minute), Revision: "a"} },
	} {
		changed := source
		edit(&changed)
		if project(changed).Digest == first.Digest {
			t.Fatal("changed evidence reused")
		}
	}
	source.Body += "\nBitte freigeben!"
	if e := project(source); e.deterministicWork() != "" || e.Authored != "Bitte freigeben!" {
		t.Fatalf("lost request: %+v", e)
	}
	source.Body = "Approved.\n\n> A file was shared with you."
	if e := project(source); !e.HasContext || e.Authored != "Approved." || e.deterministicWork() != "" {
		t.Fatalf("lost decision: %+v", e)
	}
	source.Prior = &EarlierMail{At: now, Revision: "x"}
	if _, err := ProjectMail(source); err == nil {
		t.Error("concurrent context accepted")
	}
}

func TestMailAttentionAndTaskLifecycleAreIndependent(t *testing.T) {
	for _, s := range []MailSnapshot{{SetAside: true}, {Settled: true}, {ExistingWork: true}, {HumanLink: true}, {HumanReply: true}, {ReviewedOwed: true}} {
		s.Evidence = MailEvidence{BodyState: "complete", DocumentState: "none", Origin: "machine", Wrapper: "automation"}
		if s.ProposalsAllowed() || s.LocalAssessment().Work != "automation" {
			t.Fatal("lifecycle changes the category or permits duplicate work")
		}
	}
	for _, status := range []string{"held_by_owner", "shared_by_owner"} {
		if privacyOrigin("", status) != "human" {
			t.Fatal("owner decision lost")
		}
	}
}

func TestMailSelectionKeepsTheReasonForAttentionSeparateFromSharing(t *testing.T) {
	for _, row := range []struct{ body, origin, wrapper, prior, owed, hold, want string }{
		{"", "machine", "automation", "", "", "", "automation"},
		{"Can you check the amounts?", "machine", "automation", "", "", "", "work"},
		{"Please review my salary offer.", "human", "", "", OwedVerdictAsksUs, ReasonManual, "work"},
		{"Approved.", "human", "", "Proposal", "", "", "work"},
		{"Dentist at three.", "human", "", "", "", "", "unresolved"},
		{"", "machine", "marketing", "", "", "", "marketing"},
	} {
		snapshot := MailSnapshot{Evidence: MailEvidence{BodyState: "complete", DocumentState: "none", Origin: row.origin, Wrapper: row.wrapper, Authored: row.body, Prior: row.prior}, Owed: row.owed, ReviewedOwed: row.owed != "", Hold: row.hold}
		if got := snapshot.LocalAssessment(); got.Work != row.want || got.Suggestions.Requests != 0 {
			t.Errorf("%q: %+v", row.body, got)
		}
	}
}

func TestMailProjectionSeparatesForwardedRequests(t *testing.T) {
	source := MailSource{Activity: "a", Seat: "owner", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), OwnerRevision: "one", ParticipantRevision: "one", SourceRevision: "one", Subject: "Fwd: Vendor", BodyState: mailComplete, DocumentState: mailNoFiles,
		Body: "Please approve the estimate.\n\n---------- Forwarded message ---------\nFrom: Vendor <vendor@example.test>\nDate: Monday\nSubject: Estimate\n\nPlease pay me."}
	e, err := ProjectMail(source)
	if err != nil || e.Forwarded || !e.HasContext || e.Authored != "Please approve the estimate." {
		t.Fatalf("note %+v %v", e, err)
	}
	source.Body = "Please pay me."
	if e, err = ProjectMail(source); err != nil || !e.Forwarded {
		t.Fatal("forward with unknown boundary")
	}
	source.Subject = "Contract"
	source.Body = strings.Repeat("a", 2401)
	if e, err = ProjectMail(source); err != nil || !e.Excerpt || e.BodyState == mailComplete {
		t.Fatal("unmarked excerpt")
	}
	source.BodyState = "partial"
	if e, err = ProjectMail(source); err != nil || e.Excerpt {
		t.Fatal("promoted incomplete source")
	}
}

func TestMailProviderCopyExpiresOnEdit(t *testing.T) {
	source := MailSource{Activity: "a", Seat: "owner", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), OwnerRevision: "one", ParticipantRevision: "one", SourceRevision: "one", Subject: "Accepted: Review", BodyState: mailComplete, DocumentState: "unread", Body: "Accepted"}
	source.NoticeDigest = calendarevent.CopyDigest(source.Subject, source.Body)
	e, err := ProjectMail(source)
	if err != nil || e.deterministicWork() != "automation" {
		t.Fatal("lost provider evidence")
	}
	source.Body += "\nSend me the contract."
	e, err = ProjectMail(source)
	if err != nil || e.deterministicWork() != "" {
		t.Fatal("classified edited body as stock")
	}
}

func TestMailHistoryCannotSupplyNewWork(t *testing.T) {
	now := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	s := MailSource{Activity: "a", Seat: "owner", At: now, OwnerRevision: "one", ParticipantRevision: "one", SourceRevision: "one", BodyState: mailComplete, DocumentState: mailNoFiles,
		Body:  strings.Repeat("Terms ", 500) + "Can you approve by Friday?\n\n-- \nCompany signature\n> Send the salary file.",
		Prior: &EarlierMail{At: now.Add(-time.Hour), Revision: "earlier", Body: "Noted.\n> Send the salary file."},
		Tasks: []EarlierTask{{AsOf: now.Add(-2 * time.Hour), Revision: "task", Task: MailTaskFact{Subject: "Send proposal"}}}}
	e, err := ProjectMail(s)
	if err != nil || !strings.Contains(e.Authored, "approve by Friday?") || strings.Contains(e.Authored, "signature") || strings.Contains(e.Authored+e.Prior, "salary") || len(e.Tasks) != 1 || !e.Excerpt {
		t.Fatalf("projection %v %+v", err, e)
	}
	s.Tasks[0].Task.Done = true
	changed, err := ProjectMail(s)
	if err != nil || changed.Digest == e.Digest {
		t.Fatal("task change reused a stale projection")
	}
	s.Tasks[0].AsOf = now
	if _, err := ProjectMail(s); err == nil {
		t.Fatal("accepted future task state")
	}
}
