// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

func TestServiceRequestsRequireAnAuthenticatedAssignment(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	const sign = "Hello Reader,\nExample Ltd has sent you a new Docusign document to view and sign. Review Document\nhttps://na1.docusign.net/Signing/EmailStart.aspx?demo"
	const assign = "Alex (alex@example.test) assigned you an action item in the following\ndocument\nOrder (https://docs.google.com/document/d/example/edit)\n_Assigned to you_"
	const review = "Example (alex@example.test) has requested a signature\nReview and sign:\nhttps://app.hellosign.com/t/demo"
	for _, tc := range []struct {
		domain, text string
		want         bool
	}{
		{"docs.google.com", assign, true},
		{"docusign.net", sign, true},
		{"mail.hellosign.com", review, true},
		{"mail.hellosign.com", "You have successfully signed your document", false},
		{"mail.hellosign.com", strings.Replace(review, ".com/", ".com.example/", 1), false},
		{"docusign.net", "All parties have completed the envelope. " + sign, false},
		{"docusign.net", strings.Replace(sign, ".net/", ".net.example/", 1), false},
		{"docs.google.com", strings.Replace(assign, "_Assigned to you_", "", 1), false},
		{"docs.google.com", assign + "\n_Marked as resolved_", false},
		{"docs.google.com", "Alex mentioned you in a comment in the following document\n" + assign, false},
		{"docs.google.com", "Alex shared an item with you", false},
		{"docs.google.com.example", assign, false},
		{"another.example", review, false},
	} {
		sender := mailSenderFacts{address: "notify@" + tc.domain, intact: true, machine: true, authenticated: true}
		envelope := storekit.MailEnvelope{From: []string{sender.address}, To: []string{"reader@example.test"}}
		s := MailSource{Body: tc.text, Subject: "Complete with Docusign: Test", At: at, BodyState: mailComplete, Role: storekit.MailRoleProof{Role: "direct", Since: at}}
		if (sender.serviceEvent(s, envelope) == serviceAssignment) != tc.want {
			t.Errorf("incorrect assignment for %s %q", tc.domain, tc.text)
		}
		if !tc.want {
			continue
		}
		for _, change := range []func(*mailSenderFacts, *MailSource, *storekit.MailEnvelope){
			func(f *mailSenderFacts, _ *MailSource, _ *storekit.MailEnvelope) { f.authenticated = false },
			func(f *mailSenderFacts, _ *MailSource, _ *storekit.MailEnvelope) { f.intact = false },
			func(_ *mailSenderFacts, x *MailSource, _ *storekit.MailEnvelope) { x.Subject = "Fwd: " + x.Subject },
			func(_ *mailSenderFacts, x *MailSource, _ *storekit.MailEnvelope) { x.Subject = "Re: " + x.Subject },
			func(_ *mailSenderFacts, x *MailSource, _ *storekit.MailEnvelope) { x.Role.Role = "copy" },
			func(_ *mailSenderFacts, x *MailSource, _ *storekit.MailEnvelope) { x.Role.Since = at.Add(time.Minute) },
			func(_ *mailSenderFacts, x *MailSource, _ *storekit.MailEnvelope) { x.BodyState = "incomplete" },
			func(_ *mailSenderFacts, _ *MailSource, x *storekit.MailEnvelope) { x.From = nil },
			func(_ *mailSenderFacts, _ *MailSource, x *storekit.MailEnvelope) { x.Shared = true },
		} {
			f, x, e := sender, s, envelope
			change(&f, &x, &e)
			if f.serviceEvent(x, e) != "" {
				t.Errorf("trusted insufficient evidence for %s", tc.domain)
			}
		}
	}
}

func TestServiceRequestExpiresAndNeverOverridesExistingWork(t *testing.T) {
	at := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	s := MailSnapshot{Evidence: MailEvidence{serviceEvent: serviceAssignment, At: at, DocumentState: "unread"}, Admission: CommitmentAdmissionEvidence{OccurredAt: at, ContextAssessed: true}}
	if got := s.LocalAssessment(at); got.Work != mailWork || got.Suggestions.Requests != 1 {
		t.Fatalf("lost assignment %+v", got)
	}
	if got := s.LocalAssessment(at.AddDate(1, 0, 0)); got.Suggestions.Requests != 0 {
		t.Fatal("historical action")
	}
	s.Settled = true
	if got := s.LocalAssessment(at); got.Suggestions.Requests != 0 {
		t.Fatal("settled action")
	}
	s.Settled = false
	s.Admission.UnreadLater = true
	if got := s.LocalAssessment(at); got.Suggestions.Requests != 0 {
		t.Fatal("unread later mail")
	}
}

func TestMailSigningCompletionIsWorkWithoutAnAssignment(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ domain, subject, body string }{
		{"docusign.net", "Completed: Order", "All parties have completed the envelope. https://na1.docusign.net/Signing/EmailStart.aspx?demo"},
		{"mail.hellosign.com", "Order signed", "You have successfully signed the order."},
	} {
		sender := mailSenderFacts{address: "notify@" + tc.domain, intact: true, machine: true, authenticated: true}
		envelope := storekit.MailEnvelope{From: []string{sender.address}, To: []string{"reader@example.test"}}
		s := MailSource{Activity: "order", Seat: "buyer", SourceRevision: "1", ParticipantRevision: "1", OwnerRevision: "1", Body: tc.body, Subject: tc.subject, At: at, BodyState: mailComplete, DocumentState: "unread", Role: storekit.MailRoleProof{Role: "direct", Since: at}}
		s.serviceEvent = sender.serviceEvent(s, envelope)
		e, err := ProjectMail(s)
		if err != nil {
			t.Fatal(err)
		}
		snap := MailSnapshot{Evidence: e, Admission: CommitmentAdmissionEvidence{OccurredAt: at, ContextAssessed: true}}
		if d := snap.LocalAssessment(at); d.Work != mailWork || d.Suggestions.Requests != 0 || d.Suggestions.Promises != 0 {
			t.Errorf("completed document on %s: %+v", tc.domain, d)
		}
		sender.authenticated = false
		if sender.serviceEvent(s, envelope) != "" {
			t.Error("unverified completion")
		}
	}
}

func TestSigningReceiptRequiresCorroboration(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	sender := mailSenderFacts{address: "notice@docusign.net", intact: true, machine: true, authenticated: true}
	envelope := storekit.MailEnvelope{From: []string{sender.address}, To: []string{"buyer@example.test"}}
	source := MailSource{At: at, Subject: "Completed: Contract", Body: "All parties have signed the contract.", BodyState: mailComplete, DocumentState: "unread", Role: storekit.MailRoleProof{Role: "direct", Since: at}}
	if sender.serviceEvent(source, envelope) != "" {
		t.Error("uncorroborated completion")
	}
	source.BusinessFile = true
	if got := sender.serviceEvent(source, envelope); got != serviceCompletion {
		t.Fatalf("document receipt gave %q", got)
	}
	sender.authenticated = false
	if sender.serviceEvent(source, envelope) != "" {
		t.Fatal("unauthenticated receipt")
	}
}

func TestServiceNoteRequiresIndependentDeliveryProof(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	const body = "Jörg Müller shared a document with you.\r\n\r\nhttps://docs.google.com/document/d/demo\r\n"
	const ask = "Can you check the amounts?"
	for _, tc := range []struct {
		name   string
		change func(*MailSource, *mailSenderFacts, *storekit.MailEnvelope)
		want   bool
	}{
		{"direct", nil, true},
		{"foreign link", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) {
			s.Body = "Alex shared a document with you. https://docs.google.com.example/item " + ask
		}, false},
		{"second link", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) {
			s.Body += " https://docs.google.com/second"
		}, false},
		{"unknown service", func(_ *MailSource, f *mailSenderFacts, m *storekit.MailEnvelope) {
			f.address = "no-reply@docs.google.com.example"
			m.From = []string{f.address}
		}, false},
		{"unverified", func(_ *MailSource, f *mailSenderFacts, _ *storekit.MailEnvelope) { f.authenticated = false }, false},
		{"copy", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) { s.Role.Role = "copy" }, false},
		{"second recipient", func(_ *MailSource, _ *mailSenderFacts, m *storekit.MailEnvelope) {
			m.To = append(m.To, "two@example.test")
		}, false},
		{"edited", func(_ *MailSource, f *mailSenderFacts, _ *storekit.MailEnvelope) { f.intact = false }, false},
		{"forward", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) { s.Subject = "Fwd: file" }, false},
		{"reply", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) { s.Subject = "Re: file" }, false},
		{"quoted", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) { s.Body = body + "> " + ask }, false},
		{"file", func(s *MailSource, _ *mailSenderFacts, _ *storekit.MailEnvelope) { s.DocumentState = mailUnread }, false},
		{"list", func(_ *MailSource, _ *mailSenderFacts, m *storekit.MailEnvelope) { m.List = true }, false},
	} {
		s := MailSource{Activity: "a", Seat: "reader", SourceRevision: "1", OwnerRevision: "1", ParticipantRevision: "1", Origin: mailMachine, Body: body + ask, BodyState: mailComplete, DocumentState: mailNoFiles, At: at, Role: storekit.MailRoleProof{Role: mailDirect, Since: at}}
		f := mailSenderFacts{address: "noreply@docs.google.com", intact: true, machine: true, authenticated: true}
		m := storekit.MailEnvelope{From: []string{f.address}, To: []string{"one@example.test"}}
		if tc.change != nil {
			tc.change(&s, &f, &m)
		}
		s.serviceEvent = f.serviceEvent(s, m)
		s.Delivery.Authenticated, s.Delivery.Original = f.authenticated, f.intact
		e, err := ProjectMail(s)
		if err != nil || e.CanCiteRequest() != tc.want || tc.want && e.Authored != ask {
			t.Errorf("%s: eligible %v, context %v, err %v", tc.name, e.CanCiteRequest(), e.HasContext, err)
		}
	}
}

func TestServiceOwnerNotices(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	const drive = "drive-shares-dm-noreply@google.com"
	const share = "Share request for Order"
	const request = "reader@example.test requests access to an item:\nOrder https://docs.google.com/document/d/demo You are the owner of this document. To give this user access, click the link above and add them as a collaborator or viewer."
	const controls = "Assigned controls need attention"
	const notice = "The following controls you've been assigned need attention as of Monday. View control (https://app.vanta.com/demo) You are receiving this email because you were assigned as an owner of a control."
	for _, tc := range []struct {
		from, subject, body string
		want                bool
	}{
		{drive, share, request, true},
		{"notify@google.com", share, request, false},
		{drive, "Re: " + share, request, false},
		{drive, share, strings.Replace(request, ".com/", ".com.example/", 1), false},
		{"notify@vanta.com", controls, notice, true},
		{"notify@vanta.com.example", controls, notice, false},
		{"notify@vanta.com", controls, strings.Replace(notice, "an owner", "a viewer", 1), false},
	} {
		sender := mailSenderFacts{address: tc.from, intact: true, machine: true, authenticated: true}
		envelope := storekit.MailEnvelope{From: []string{tc.from}, To: []string{"owner@example.test"}}
		s := MailSource{Body: tc.body, Subject: tc.subject, At: at, BodyState: mailComplete, Role: storekit.MailRoleProof{Role: mailDirect, Since: at}}
		if (sender.serviceEvent(s, envelope) == serviceAssignment) != tc.want {
			t.Errorf("assignment for %s %s, want %t", tc.from, tc.subject, tc.want)
		}
		sender.authenticated = false
		if sender.serviceEvent(s, envelope) != "" {
			t.Errorf("unverified assignment from %s", tc.from)
		}
	}
}

func TestMeetingNotesKeepTheirTextWithoutAssigningItToTheReader(t *testing.T) {
	at := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	const senderAddress = "gemini-notes@google.com"
	for _, tc := range []struct {
		name, from, subject        string
		edited, unverified, notice bool
	}{
		{"notes", senderAddress, "Notes: “Release”", false, false, true},
		{"translated", senderAddress, "Notizen: „Planung“", false, false, true},
		{"reply", senderAddress, "Re: Notes: “Release”", false, false, false},
		{"forward", senderAddress, "Fwd: Notes: “Release”", false, false, false},
		{"other", senderAddress, "Please respond", false, false, false},
		{"lookalike", senderAddress + ".example", "Notes: “Release”", false, false, false},
		{"edited", senderAddress, "Notes: “Release”", true, false, false},
		{"unsigned", senderAddress, "Notes: “Release”", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender := mailSenderFacts{address: tc.from, authenticated: !tc.unverified, intact: !tc.edited}
			envelope := storekit.MailEnvelope{From: []string{tc.from}, To: []string{"reader@example.test"}}
			s := MailSource{Activity: "mail", Seat: "reader", SourceRevision: "1", OwnerRevision: "1", ParticipantRevision: "1", At: at, Role: storekit.MailRoleProof{Role: mailDirect, Since: at}, Delivery: MailDelivery{Direction: directionInbound}, Subject: tc.subject, Body: "Please approve the release.", BodyState: mailComplete, DocumentState: mailUnread}
			s.serviceEvent = sender.serviceEvent(s, envelope)
			e, err := ProjectMail(s)
			if err != nil {
				t.Fatal(err)
			}
			snap := MailSnapshot{Evidence: e}
			got := snap.LocalAssessment(at)
			if (got.Work == mailAutomation) != tc.notice || e.ProviderNotice != tc.notice || got.Suggestions != (MailSuggestions{}) {
				t.Fatalf("got %+v", got)
			}
			if tc.notice && e.Authored != s.Body {
				t.Fatal("lost meeting evidence")
			}
			snap.ReviewedOwed, snap.Owed = true, OwedVerdictAsksUs
			if snap.LocalAssessment(at).Work != mailWork {
				t.Fatal("lost the reader's request")
			}
		})
	}
}

func TestVerifiedMeetingSummaryIsWorkWithoutAPersonalAssignment(t *testing.T) {
	const body = "Minutes\nQuick Notes\nThe client approved the revised delivery plan and asked the team to confirm the release date.\nSuggested next steps\nPlease send the plan."
	for _, tc := range []struct {
		body  string
		event mailServiceEvent
		work  bool
	}{
		{body, serviceMeetingNotes, true},
		{"Minutes\nQuick Notes\nThe family discussed the next visit and the time for a medical appointment next month.\nSuggested next steps\nCall the doctor.", serviceMeetingNotes, false},
		{body, "", false},
		{"Minutes\nQuick Notes\nOpen the file.\nSuggested next steps\nSend the plan.", serviceMeetingNotes, false},
	} {
		e := MailEvidence{ProviderNotice: true, serviceEvent: tc.event, Authored: tc.body, BodyState: mailComplete}
		got := (MailSnapshot{Evidence: e}).LocalAssessment(time.Time{})
		if (got.Work == mailWork) != tc.work || got.Suggestions != (MailSuggestions{}) {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}
