// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"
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
		if s.ProposalsAllowed() || s.LocalAssessmentAt(time.Time{}).Work != "automation" {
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
		snapshot := MailSnapshot{Evidence: MailEvidence{BodyState: "complete", DocumentState: "none", Origin: row.origin, Wrapper: row.wrapper, Authored: row.body, Prior: row.prior}, Owed: row.owed, Hold: row.hold}
		if got := snapshot.LocalAssessmentAt(time.Time{}); got.Work != row.want || got.Suggestions.Requests != 0 {
			t.Errorf("%q: %+v", row.body, got)
		}
	}
}
