// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The contact brief credits a claim to the contact only when the contact wrote
// the conversation it was read from. A claim read from a colleague's note says
// a colleague noted it.
func TestTheContactBriefCreditsOnlyTheContactsOwnWords(t *testing.T) {
	f := newRelationshipFixture(t)
	ctx := f.e.Admin()
	contactID := ids.ContactID{UUID: f.contact}
	theirMail := f.mail(t, "go-live-timing", f.contactAddr, f.seatAddr, "", 3,
		"Content-Type: text/plain; charset=utf-8", "", "We must be live before the fourth quarter.", "")
	quote := "Legal will not sign while the analytics vendor is listed."
	note, _, err := f.e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Subject: new("Call notes"), Body: &quote, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, claim := range []contacts.ClaimInput{
		{Kind: "priority", Body: "go-live before the fourth quarter", ActivityID: theirMail, Quote: "We must be live before the fourth quarter."},
		{Kind: "objection", Body: "the analytics vendor on the sub-processor list", ActivityID: ids.UUID(note.Id), Quote: quote},
	} {
		claim.ContactID, claim.Source = contactID, "manual"
		if _, err := f.e.Contacts.RecordConversationClaim(ctx, claim); err != nil {
			t.Fatal(err)
		}
	}

	brief, err := contactbrief.NewService(f.e.Pool, f.contactPages(), nil, func() string { return "test" },
		func() time.Time { return f.now }).Get(ctx, contactID, true)
	if err != nil {
		t.Fatal(err)
	}
	if brief.GeneratedBy != crmcontracts.WrittenByDeterministic {
		t.Fatalf("with no lane the brief is written by %q, want the floor", brief.GeneratedBy)
	}
	prose := briefProse(brief.Sentences)
	for _, want := range []string{
		"Anna Client is focused on go-live before the fourth quarter.",
		"Your colleague noted that Anna Client has the analytics vendor on the sub-processor list still unresolved.",
	} {
		if !strings.Contains(prose, want) {
			t.Errorf("the contact brief does not say %q:\n%s", want, prose)
		}
	}
}

func briefProse(sentences []crmcontracts.CompanyBriefSentence) string {
	texts := make([]string, 0, len(sentences))
	for _, sentence := range sentences {
		texts = append(texts, sentence.Text)
	}
	return strings.Join(texts, "\n")
}
