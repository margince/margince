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
		func(s *MailSource) { s.Prior = []EarlierMail{{At: now.Add(-time.Minute), Revision: "a"}} },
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
	for _, note := range []string{"Don't approve the amounts.", "Stop"} {
		source.Body = "Alex shared a document with you. https://docs.google.com/document/d/demo" + "\u00a0" + note
		if e := project(source); e.Authored != note || e.deterministicWork() != "" {
			t.Fatalf("changed note: %q", e.Authored)
		}
	}
	source.Body = "Approved.\n\n> A file was shared with you."
	if e := project(source); !e.HasContext || e.Authored != "Approved." || e.deterministicWork() != "" {
		t.Fatalf("lost decision: %+v", e)
	}
	source.Prior = []EarlierMail{{At: now, Revision: "x"}}
	if _, err := ProjectMail(source); err == nil {
		t.Error("concurrent context accepted")
	}
}

func TestMailAttentionAndTaskLifecycleAreIndependent(t *testing.T) {
	for _, s := range []MailSnapshot{{SetAside: true}, {Settled: true}, {ExistingWork: true}, {HumanLink: true}, {HumanReply: true}, {ReviewedOwed: true}} {
		s.Evidence = MailEvidence{BodyState: "complete", DocumentState: "none", Origin: "machine", Wrapper: "automation"}
		if s.ProposalsAllowed() || s.LocalAssessment(time.Time{}).Work != "automation" {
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
		{"Can you check the amounts?", "machine", "automation", "", "", "", "unresolved"},
		{"Please review my salary offer.", "human", "", "", OwedVerdictAsksUs, ReasonManual, "work"},
		{"Approved.", "human", "", "Proposal", "", "", "unresolved"},
		{"Dentist at three.", "human", "", "", "", "", "unresolved"},
		{"", "machine", "marketing", "", "", "", "marketing"},
	} {
		snapshot := MailSnapshot{Evidence: MailEvidence{BodyState: "complete", DocumentState: "none", Origin: row.origin, Wrapper: row.wrapper, Authored: row.body}, Owed: row.owed, ReviewedOwed: row.owed != "", Hold: row.hold}
		if row.prior != "" {
			snapshot.Evidence.Prior = []MailTurn{{Text: row.prior}}
		}
		if got := snapshot.LocalAssessment(time.Time{}); got.Work != row.want || got.Suggestions.Requests != 0 {
			t.Errorf("%q: %+v", row.body, got)
		}
	}
}

func TestMailProjectionSeparatesForwardedRequests(t *testing.T) {
	source := MailSource{
		Activity: "a", Seat: "owner", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), OwnerRevision: "one", ParticipantRevision: "one", SourceRevision: "one", Subject: "Fwd: Vendor", BodyState: mailComplete, DocumentState: mailNoFiles,
		Body: "Please approve the estimate.\n\n---------- Forwarded message ---------\nFrom: Vendor <vendor@example.test>\nDate: Monday\nSubject: Estimate\n\nPlease pay me.",
	}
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
	s := MailSource{
		Activity: "a", Seat: "owner", At: now, OwnerRevision: "one", ParticipantRevision: "one", SourceRevision: "one", BodyState: mailComplete, DocumentState: mailNoFiles,
		Body:  strings.Repeat("Terms ", 500) + "Can you approve by Friday?\n\n-- \nCompany signature\n> Send the salary file.",
		Prior: []EarlierMail{{At: now.Add(-time.Hour), Revision: "earlier", Body: "Noted.\n> Send the salary file."}},
		Tasks: []EarlierTask{{AsOf: now.Add(-2 * time.Hour), Revision: "task", Task: MailTaskFact{Subject: "Send proposal"}}},
	}
	e, err := ProjectMail(s)
	if err != nil || !strings.Contains(e.Authored, "approve by Friday?") || strings.Contains(e.Authored, "signature") || len(e.Prior) != 1 || strings.Contains(e.Authored+e.Prior[0].Text, "salary") || len(e.Tasks) != 1 || !e.Excerpt {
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

func TestEarlierTurnsCannotSupplyCurrentWords(t *testing.T) {
	now := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	s := MailSource{Activity: "message", Seat: "reader", At: now, OwnerRevision: "1", ParticipantRevision: "1", SourceRevision: "1", BodyState: mailComplete, DocumentState: mailNoFiles, Body: "Thanks!"}
	for i := 0; i <= maxEarlierTurns; i++ {
		s.Prior = append(s.Prior, EarlierMail{At: now.Add(-time.Duration(i+1) * time.Hour), Direction: "inbound", Revision: "r", Body: "Send the proposal.\n> A quote."})
	}
	s.Prior[0].Body = "Noted."
	s.Prior[0].Direction = "outbound"
	s.Prior[maxEarlierTurns].Body = "Oldest"
	e, err := ProjectMail(s)
	if err != nil || len(e.Prior) != maxEarlierTurns || !e.ContextCut || e.Authored != "Thanks!" || e.Prior[0].Direction != "outbound" || e.Prior[0].Text != "Noted." || e.Prior[1].Text != "Send the proposal." || e.Prior[len(e.Prior)-1].Text == "Oldest" {
		t.Fatalf("turns %v %+v", err, e)
	}
	s.Prior[1].Revision = "updated"
	if changed, err := ProjectMail(s); err != nil || changed.Digest == e.Digest {
		t.Fatal("missed an older revision")
	}
	s.Prior = append(s.Prior, s.Prior[len(s.Prior)-1])
	if _, err := ProjectMail(s); err == nil {
		t.Fatal("accepted an unbounded conversation")
	}
	s.Prior = s.Prior[:maxEarlierTurns]
	if exact, err := ProjectMail(s); err != nil || exact.ContextCut || len(exact.Prior) != maxEarlierTurns {
		t.Fatal("marked a complete history as cut")
	}
	for _, body := range []string{"", strings.Repeat("long ", 200)} {
		s.Prior[1].Body = body
		if cut, err := ProjectMail(s); err != nil || !cut.ContextCut {
			t.Fatal("missing context cut")
		}
	}
	s.Prior[1].Direction = "unknown"
	if _, err := ProjectMail(s); err == nil {
		t.Fatal("accepted a made-up direction")
	}
	s.Prior[1].Direction = "inbound"
	s.Prior[1].At = now.Add(-time.Minute)
	if _, err := ProjectMail(s); err == nil {
		t.Fatal("accepted history in the wrong order")
	}
}

func TestAbsenceOfVisibleMailDoesNotProveNoise(t *testing.T) {
	s := MailSnapshot{Evidence: MailEvidence{Origin: OriginHuman, BodyState: mailComplete, DocumentState: mailNoFiles, Authored: "Thanks!"}}
	if s.LocalAssessment(time.Time{}).Work != "unresolved" {
		t.Fatal("unseen conversation treated as an empty one")
	}
}

func TestMailApprovalKeepsTaskCutInEvidenceWithoutGuessingIntent(t *testing.T) {
	at := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	source := MailSource{
		Activity: "message", Seat: "reader", At: at, SourceRevision: "one", OwnerRevision: "one", ParticipantRevision: "one", BodyState: mailComplete, DocumentState: mailNoFiles, Origin: OriginHuman, Body: "Approved",
		Prior: []EarlierMail{{At: at.Add(-time.Hour), Body: "Confirm the draft?", Revision: "proposal"}},
	}
	task := EarlierTask{AsOf: at.Add(-time.Hour), Revision: "proposal", Task: MailTaskFact{Subject: strings.Repeat("ü", 120)}}
	for range maxEarlierTasks {
		source.Tasks = append(source.Tasks, task)
	}
	check := func(cut bool) string {
		t.Helper()
		e, err := ProjectMail(source)
		if err != nil || len(e.Tasks) != maxEarlierTasks || e.ContextCut != cut || e.Tasks[0].Subject != task.Task.Subject {
			t.Fatalf("task projection: cut %t count %d error %v", e.ContextCut, len(e.Tasks), err)
		}
		d := (MailSnapshot{Evidence: e}).LocalAssessment(at)
		if d.Work != mailUnresolved {
			t.Fatalf("cut %t classified as %s", cut, d.Work)
		}
		return e.Digest
	}
	whole := check(false)
	source.Tasks[0].Task.Subject += "?"
	if check(true) == whole {
		t.Fatal("shortened task reused complete decision")
	}
	source.Tasks[0] = task
	source.Tasks = append(source.Tasks, EarlierTask{Revision: "done", AsOf: task.AsOf, Task: MailTaskFact{Done: true, Subject: "omitted"}})
	overflow := check(true)
	if overflow == whole {
		t.Fatal("omitted task reused complete decision")
	}
	source.Tasks[maxEarlierTasks].Revision = "later"
	if check(true) != overflow {
		t.Fatal("hidden task revision changed the decision key")
	}
	source.Tasks = append(source.Tasks, task)
	if _, err := ProjectMail(source); err == nil {
		t.Fatal("accepted more than one overflow row")
	}
}

func TestBusinessCorrespondenceDoesNotEstablishAnObligation(t *testing.T) {
	e := MailEvidence{Digest: "revision", Subject: "Contract renewal", Authored: "Please review the terms.", BodyState: mailComplete, DocumentState: mailNoFiles, Origin: OriginHuman}
	e.Role.Role = "direct"
	check := func(e MailEvidence, want string) {
		t.Helper()
		got := (MailSnapshot{Evidence: e}).LocalAssessment(time.Time{})
		if got.Work != want || got.Suggestions.Requests != 0 || got.Suggestions.Promises != 0 || want == mailWork && got.Suggestions.Unresolved != 1 {
			t.Fatalf("wanted %s without an assignment, got %+v", want, got)
		}
	}
	check(e, mailUnresolved)
	for _, change := range []func(*MailEvidence){
		func(m *MailEvidence) { m.Role.Role = "copy" },
		func(m *MailEvidence) { m.Origin = mailUnknown },
		func(m *MailEvidence) { m.Forwarded = true },
		func(m *MailEvidence) { m.BodyState = "incomplete" },
		func(m *MailEvidence) { m.Subject = "Newsletter about contracts" },
		func(m *MailEvidence) { m.Authored = "Please review the terms. Unsubscribe here." },
		func(m *MailEvidence) { m.Authored = "Hello" },
		func(m *MailEvidence) { m.Subject = "Weekend plans" },
	} {
		other := e
		change(&other)
		check(other, mailUnresolved)
	}
	e.Subject, e.Authored, e.DocumentState = "Báo giá", "Xin chào", "unread"
	check(e, mailUnresolved)
	e.businessFile = true
	check(e, mailUnresolved)
	e.Role.Role, e.Delivery.Original, e.Delivery.Sent = mailAuthor, true, true
	e.Subject = "Re: " + e.Subject
	check(e, mailWork)
}

// Captured mail keeps its From/To preamble and the sender's blank lines; the
// owner models must still see the history quoted below the reply.
func TestCapturedMailKeepsTheHistoryQuotedBelowTheReply(t *testing.T) {
	history := "On Mon, 5 Jan 2026, Ada wrote:\n> Could you send the offer by Friday?"
	two := "Thanks!\nSee you soon."
	for name, c := range map[string]struct{ body, authored, quoted string }{
		"bare reply":           {"Thanks!\n\n" + history, "Thanks!", history},
		"capture preamble":     {"From: ada@acre.test\nTo: rep@ourco.test\n\nThanks!\n\n" + history, "Thanks!", history},
		"two paragraphs":       {"Thanks!\n\nSee you soon.\n\n" + history, two, history},
		"preamble, CRLF lines": {"From: ada@acre.test\nTo: rep@ourco.test\n\nThanks!\r\n\r\nSee you soon.\r\n\r\n" + strings.ReplaceAll(history, "\n", "\r\n"), two, history},
		"lone CR lines":        {"Thanks!\r\r" + strings.ReplaceAll(history, "\n", "\r"), "Thanks!", history},
		"indented quote":       {"Thanks!\n  > Could you send the offer by Friday?", "Thanks!", "> Could you send the offer by Friday?"},
	} {
		e, err := ProjectMail(MailSource{
			Seat: "one", Activity: "a", At: time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC), SourceRevision: "1", ParticipantRevision: "1", OwnerRevision: "1",
			BodyState: "complete", DocumentState: "none", Origin: "human", Subject: "Re: Offer", Body: c.body,
		})
		if err != nil {
			t.Fatal(err)
		}
		if e.Authored != c.authored || e.Quoted != c.quoted {
			t.Errorf("%s: authored %q, quoted %q", name, e.Authored, e.Quoted)
		}
	}
}
