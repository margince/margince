// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

func TestCurrentMailSuggestions(t *testing.T) {
	at := time.Date(2026, 2, 10, 1, 0, 0, 0, time.UTC)
	e := MailEvidence{Digest: "a", At: at, Role: storekit.MailRoleProof{Role: "author", Since: at}, Authored: "Attached. Can you review? I will call. I will send the draft.", BodyState: "complete", Origin: "human"}
	w := MailWorkWindow{AsOf: at.Add(time.Hour), Digest: "a", OwnerVisible: true, LifecycleKnown: true, Admission: CommitmentAdmissionEvidence{OccurredAt: at, ContextAssessed: true}}
	promise := MailAct{Kind: "promise", Actor: "owner", Target: "counterparty", Clause: "I will call.", Condition: "unconditional", State: "open"}
	other := promise
	other.Clause = "I will send the draft."
	proposals := []MailAct{promise, other, promise, {State: "delivered"}, {Kind: "request", Target: "third_party"}, {Kind: "offer"}}
	if got := CurrentMailSuggestions(e, proposals, w); got != (MailSuggestions{Promises: 2, Duplicates: 1}) {
		t.Fatalf("mixed delivery: %+v", got)
	}
	for _, state := range []string{"fulfilled", "dismissed", "settled", "reassigned", "edited", "completed"} {
		w.Later = []MailFollowup{{At: at.Add(time.Minute), Digest: "a", Clause: promise.Clause, State: state}}
		if got := CurrentMailSuggestions(e, proposals, w); got != (MailSuggestions{Promises: 1, Duplicates: 1, Withdrawn: 1}) {
			t.Errorf("%s: %+v", state, got)
		}
	}
	w.Later = nil
	ask := MailAct{Kind: "request", Actor: "counterparty", Target: "owner", Clause: "Can you review?", State: "open", Condition: "unconditional"}
	for _, role := range []string{"copy", "shared", "delegate", "multiple", "unknown", "author", "direct"} {
		e.Role.Role = role
		if got := CurrentMailSuggestions(e, []MailAct{ask}, w); (got.Requests == 1) != (role == "direct") {
			t.Errorf("%s: %+v", role, got)
		}
	}
	for _, change := range []func(*MailAct){
		func(a *MailAct) { a.Condition = "conditional" }, func(a *MailAct) { a.Clause = "quoted" }, func(a *MailAct) { a.State = "recurring" },
	} {
		modified := ask
		change(&modified)
		if got := CurrentMailSuggestions(e, []MailAct{modified}, w); got.Unresolved != 1 {
			t.Errorf("unsupported: %+v", got)
		}
	}
	e.DocumentState = "unread"
	if got := CurrentMailSuggestions(e, []MailAct{ask}, w); got != (MailSuggestions{Unresolved: 1}) {
		t.Errorf("unread attachment: %+v", got)
	}
	e.DocumentState = mailNoFiles
	w.Admission.UnreadLater = true
	if got := CurrentMailSuggestions(e, []MailAct{ask}, w); got.Unresolved != 1 {
		t.Errorf("unread: %+v", got)
	}
}

func TestMailLocalSelection(t *testing.T) {
	for _, tc := range []struct{ body, role string }{
		{"I will send the contract tomorrow.", "author"},
		{"I will send the contract if approved.", "author"},
		{"I have attached the contract. Can you review it?", "author"},
		{"Please review the offer.", "direct"},
		{"Please review the offer.", "copy"},
		{"Please review the offer every Monday.", "direct"},
		{"I will send no further documents.", "author"},
		{"Please sign nothing until legal clears it.", "direct"},
		{"Please review the contract.", "author"},
		{"I will send the draft.", "direct"},
	} {
		s := MailSnapshot{Evidence: MailEvidence{Role: storekit.MailRoleProof{Role: tc.role}, Authored: tc.body, BodyState: mailComplete, DocumentState: mailNoFiles, Origin: OriginHuman}, Owed: OwedVerdictAsksUs}
		if got := s.LocalAssessment(time.Time{}); got.Work != mailUnresolved || got.Suggestions != (MailSuggestions{}) {
			t.Errorf("inferred from text or a machine verdict: %s: %+v", tc.body, got)
		}
		s.ReviewedOwed = true
		if got := s.LocalAssessment(time.Time{}); got.Work != mailWork || got.Suggestions != (MailSuggestions{}) || s.ProposalsAllowed() {
			t.Errorf("lost reader verdict: %s: %+v", tc.body, got)
		}
	}
}

func TestMailActCannotDropAConditionOrQuotation(t *testing.T) {
	const negated = "Do not send the draft."
	if completeMailClause(negated, negated, mailRequest) {
		t.Fatal("negative instruction admitted as an action")
	}
	const reminder = "Please don't forget to sign."
	if !completeMailClause(reminder, reminder, mailRequest) {
		t.Fatal("lost an explicit reminder")
	}
	const conditional = "Please send the invoice if it arrived."
	if completeMailClause(conditional, conditional, mailRequest) {
		t.Fatal("conditional request accepted")
	}
	const bullet = "I will send it."
	if !completeMailClause("Next steps:\n- "+bullet, bullet, "promise") || !completeMailClause("• "+bullet, bullet, "promise") {
		t.Fatal("lost a standalone bullet")
	}
	const check = "Can you check if the invoice arrived?"
	if !completeMailClause(check, check, mailRequest) {
		t.Fatal("an indirect question is still a request")
	}
	for _, tc := range []struct{ body, clause string }{
		{"I will send it. As long as they pay.", "I will send it."},
		{"She wrote:\nI will send it.", "I will send it."},
		{"I will send it once approved.", "I will send it once approved."},
		{"I will send it. Unless they object.", "I will send it."},
		{"Ich werde es nicht schicken.", "Ich werde es nicht schicken."},
		{"If approved, I will send it.", "I will send it."},
		{"If approved,\nI will send it.", "I will send it."},
		{"Only if approved:\n- I will send it.", "I will send it."},
		{"I will send no further documents.", "I will send no further documents."},
		{"I will send nothing.", "I will send nothing."},
		{"Ich schicke keine Unterlagen.", "Ich schicke keine Unterlagen."},
		{"I will send it if approved.", "I will send it"},
		{"I will send it if approved.", "I will send it if approved."},
		{"Sie schrieb: Ich werde das prüfen.", "Ich werde das prüfen."},
		{"Ich werde das prüfen, falls nötig.", "Ich werde das prüfen, falls nötig."},
		{"I will not send it.", "I will not send it."},
	} {
		if completeMailClause(tc.body, tc.clause, "promise") {
			t.Errorf("accepted unsupported act %q", tc.clause)
		}
	}
}

func TestMailReviewDependsOnTheReaderAndNotTheLanguage(t *testing.T) {
	for _, text := range []string{"Please review the terms.", "Bitte prüfen Sie den Vertrag.", "Vui lòng kiểm tra hợp đồng.", "Veuillez vérifier les montants.", "Revisa el contrato.", "Verifique os valores.", "Controlla gli importi.", "Proszę sprawdzić kwoty.", "金額を確認してください。", "กรุณาตรวจสอบยอดเงิน"} {
		e := MailEvidence{Origin: OriginHuman, Authored: text, Subject: "Contract", BodyState: mailComplete, DocumentState: mailNoFiles, Digest: "one"}
		for _, role := range []string{"direct", "author", "copy", "list", "shared", "unknown"} {
			e.Role.Role = role
			if e.NeedsActReview() != (role == mailDirect || role == mailAuthor) {
				t.Errorf("review %s %q", role, text)
			}
			if got := (MailSnapshot{Evidence: e}).LocalAssessment(time.Time{}); got.Work != mailUnresolved || got.Suggestions != (MailSuggestions{}) {
				t.Errorf("decided %q as %+v", text, got)
			}
		}
	}
}

func TestOriginalMailClausePreservesTheSource(t *testing.T) {
	const clause = "Please\treview\r\nthe new terms."
	const text = "Résumé.\n" + clause + " Thanks."
	if got := OriginalMailClause(text, "Please review the new terms.", "request"); got != clause {
		t.Fatalf("source passage %q", got)
	}
	for _, source := range []string{
		text + " Please review the new terms.",
		"If approved,\n" + clause,
		"They wrote: " + clause,
		"Please review the old terms.",
		clause + " Unless we cancel.",
	} {
		if got := OriginalMailClause(source, "Please review the new terms.", "request"); got != "" {
			t.Fatalf("unsafe passage %q", got)
		}
	}
}

func TestRequestWithUnreadImages(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	const clause = "Can you call the supplier?"
	e := MailEvidence{At: at, Digest: "demo", Authored: clause, Origin: OriginHuman, BodyState: mailComplete, DocumentState: mailUnread, imagesOnly: true, Role: storekit.MailRoleProof{Role: mailDirect, Since: at}, Delivery: MailDelivery{Original: true, Direction: "inbound", Authenticated: true}}
	w := MailWorkWindow{AsOf: at.Add(time.Hour), Digest: e.Digest, OwnerVisible: true, LifecycleKnown: true, Admission: CommitmentAdmissionEvidence{OccurredAt: at, ContextAssessed: true}}
	ask := []MailAct{{Kind: "request", Actor: "counterparty", Target: "owner", Clause: clause, State: "open", Condition: "unconditional"}}
	if got := CurrentMailSuggestions(e, ask, w); got != (MailSuggestions{Requests: 1}) {
		t.Fatalf("standalone request: %+v", got)
	}
	for name, change := range map[string]func(*MailEvidence){
		"plural":             func(m *MailEvidence) { m.Authored += " See screenshots." },
		"German":             func(m *MailEvidence) { m.Subject = "Angehängte Bilder" },
		"German attachments": func(m *MailEvidence) { m.Authored += " Siehe Details in den Anhängen." },
		"German pictures":    func(m *MailEvidence) { m.Authored += " Wie auf den Bildern zu sehen." },
		"missing file":       func(m *MailEvidence) { m.imagesOnly = false },
		"document":           func(m *MailEvidence) { m.businessFile = true },
		"reference":          func(m *MailEvidence) { m.Authored += " See attached image." },
		"subject":            func(m *MailEvidence) { m.Subject = "Attached photo" },
		"forward":            func(m *MailEvidence) { m.Forwarded = true },
		"excerpt":            func(m *MailEvidence) { m.Excerpt = true },
		"unverified":         func(m *MailEvidence) { m.Delivery.Authenticated = false },
		"copy":               func(m *MailEvidence) { m.Role.Role = "copy" },
	} {
		m := e
		change(&m)
		if got := CurrentMailSuggestions(m, ask, w); got != (MailSuggestions{Unresolved: 1}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
