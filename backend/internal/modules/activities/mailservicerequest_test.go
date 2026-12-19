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
		if sender.assignedRequest(s, envelope) != tc.want {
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
			if f.assignedRequest(x, e) {
				t.Errorf("trusted insufficient evidence for %s", tc.domain)
			}
		}
	}
}

func TestServiceRequestExpiresAndNeverOverridesExistingWork(t *testing.T) {
	at := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	s := MailSnapshot{Evidence: MailEvidence{serviceRequest: true, At: at, DocumentState: "unread"}, Admission: CommitmentAdmissionEvidence{OccurredAt: at, ContextAssessed: true}}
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
