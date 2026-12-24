// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/accountdraft"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/leaddraft"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestDraftGreetingComesFromTheReadersOwnNewestMail(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	f.now = time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	opening := "Guten Tag Frau Dr. Client,"
	f.mail(t, "own-opening", f.seatAddr, f.contactAddr, "", 3, "Content-Type: text/plain; charset=utf-8", "", opening, "", "Bitte bestätigen Sie den Umfang.")
	f.mail(t, "their-opening", f.contactAddr, f.seatAddr, "", 2, "Content-Type: text/plain; charset=utf-8", "", "Hallo Anna,", "", "Hier ist meine Antwort.")
	reader := f.e.As(f.seat, []ids.UUID{f.e.Team1}, integration.AdminPerms)
	to := draftfloor.GreetingRecipient{RecordType: "contact", ID: f.contact, Name: "Anna Client"}
	resolver := draftEnvelope(f.e.Pool, slog.New(slog.DiscardHandler)).SetClock(func() time.Time { return f.now })
	got := resolver.Resolve(reader, draftfloor.Written{Chosen: textlang.German, Recipient: to}, convstate.State{})
	if got.GreetingTo("Anna", "Client", 0) != opening {
		t.Fatalf("own greeting = %q", got.LearnedGreeting)
	}
	if got.GreetingTo("Anna", "Client", 1) == opening {
		t.Fatal("individual greeting used for a group")
	}
	colleague := f.e.As(f.e.Rep2, []ids.UUID{f.e.Team1}, integration.AdminPerms)
	got = resolver.Resolve(colleague, draftfloor.Written{Chosen: textlang.German, Recipient: to}, convstate.State{})
	if got.LearnedGreeting != "" {
		t.Fatalf("colleague borrowed a greeting: %q", got.LearnedGreeting)
	}
	got = resolver.Resolve(reader, draftfloor.Written{Chosen: textlang.English, Recipient: to}, convstate.State{})
	if got.LearnedGreeting != "" {
		t.Fatalf("foreign greeting = %q", got.LearnedGreeting)
	}
	f.mail(t, "newest-wrong-name", f.seatAddr, f.contactAddr, "", 1, "Content-Type: text/plain; charset=utf-8", "", "Guten Tag Herr Andere,", "", "Bitte bestätigen Sie.")
	got = resolver.Resolve(reader, draftfloor.Written{Chosen: textlang.German, Recipient: to}, convstate.State{})
	if got.LearnedGreeting != "" {
		t.Fatalf("wrong addressee reused: %q", got.LearnedGreeting)
	}
}

func TestComposedDraftServicesPreserveOwnGreetingsAndKeepGroupsSeparate(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	f.now = time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	reader := f.e.As(f.seat, []ids.UUID{f.e.Team1}, integration.AdminPerms)
	log := slog.New(slog.DiscardHandler)
	resolver := draftEnvelope(f.e.Pool, log).SetClock(func() time.Time { return f.now })
	server := &Server{contact360Svc: f.contactPages(), company360Svc: f.companyPages(), contactsStore: f.e.Contacts, log: log}
	opening := "Guten Tag Frau Dr. Client,"
	f.mail(t, "composed-opening", f.seatAddr, f.contactAddr, "", 1, "Content-Type: text/plain; charset=utf-8", "", opening, "", "Bitte bestätigen Sie den Umfang.")
	contact := ids.From[ids.ContactKind](f.contact)
	draft, _, err := server.contactDraft(f.e.Pool, nil).WithEnvelope(resolver).Draft(reader, contact, contactdraft.Request{Language: textlang.German})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(draft.Body, opening+"\n\n") {
		t.Fatalf("contact opening = %q", draft.Body)
	}
	draft, _, err = server.accountDraft(f.e.Pool, nil).WithEnvelope(resolver).Draft(reader, ids.From[ids.CompanyKind](f.company), accountdraft.Request{ContactID: f.contact.String(), Language: textlang.German})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(draft.Body, opening+"\n\n") {
		t.Fatalf("account opening = %q", draft.Body)
	}
	other, err := f.e.Contacts.CreateContact(f.e.Admin(), contacts.CreateContactInput{FullName: "Max Muster", Source: "manual", Emails: []contacts.ContactEmailInput{{Email: "max@greetings.test", EmailType: "work", IsPrimary: true}}})
	if err != nil {
		t.Fatal(err)
	}
	draft, _, err = server.contactDraft(f.e.Pool, nil).WithEnvelope(resolver).Draft(reader, contact, contactdraft.Request{Language: textlang.German, AlsoTo: []ids.ContactID{ids.From[ids.ContactKind](ids.UUID(other.Id))}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(draft.Body, draftfloor.GroupGreeting(textlang.German)+"\n\n") || strings.HasPrefix(draft.Body, opening) {
		t.Fatalf("group opening = %q", draft.Body)
	}
	lead, _, err := f.e.Contacts.CreateLead(f.e.Admin(), contacts.CreateLeadInput{FullName: new("Eva Lead"), Email: new("eva@greetings.test"), Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	leadOpening := "Guten Tag Frau Dr. Lead,"
	at := f.now.Add(-24 * time.Hour)
	_, _, err = f.e.Activities.LogActivity(reader, activities.LogActivityInput{Kind: "email", Direction: new("outbound"), Subject: new("Scope"), Body: new(leadOpening + "\n\nBitte bestätigen Sie den Umfang."), OccurredAt: &at, Source: "manual", CounterpartyEmail: "eva@greetings.test", CounterpartyOutboundAttested: true, Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: ids.UUID(lead.Id)}}})
	if err != nil {
		t.Fatal(err)
	}
	draft, _, err = server.leadDraft(f.e.Pool, nil).WithEnvelope(resolver).Draft(reader, ids.From[ids.LeadKind](ids.UUID(lead.Id)), leaddraft.Request{Language: textlang.German})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(draft.Body, leadOpening+"\n\n") {
		t.Fatalf("lead opening = %q", draft.Body)
	}
}

func TestChangedSavedChoicesOverrideTheSendersEarlierOpening(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	f.now = time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	opening := "Guten Tag Frau Dr. Client,"
	f.mail(t, "saved-opening", f.seatAddr, f.contactAddr, "", 1, "Content-Type: text/plain; charset=utf-8", "", opening, "", "Bitte bestätigen Sie den Umfang.")
	reader := f.e.As(f.seat, []ids.UUID{f.e.Team1}, integration.AdminPerms)
	log := slog.New(slog.DiscardHandler)
	server := &Server{contact360Svc: f.contactPages(), company360Svc: f.companyPages(), contactsStore: f.e.Contacts, log: log}
	service := server.contactDraft(f.e.Pool, nil).WithEnvelope(draftEnvelope(f.e.Pool, log).SetClock(func() time.Time { return f.now }))
	id := ids.From[ids.ContactKind](f.contact)
	for _, tc := range []struct {
		register greetingregister.Register
		choice   commonapi.Salutation
		want     string
	}{
		{greetingregister.Formal, "ms", opening},
		{greetingregister.Formal, "mr", "Sehr geehrter Herr Dr. Client,"},
		{greetingregister.Familiar, "mr", "Hallo Anna,"},
		{greetingregister.Formal, "none", "Guten Tag Dr. Anna Client,"},
	} {
		if _, err := f.e.Contacts.UpdateContact(reader, id, contacts.UpdateContactInput{GreetingRegister: &tc.register, Salutation: &tc.choice}); err != nil {
			t.Fatal(err)
		}
		draft, _, err := service.Draft(reader, id, contactdraft.Request{Language: textlang.German})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(draft.Body, tc.want+"\n\n") {
			t.Fatalf("%s/%s opening = %q, want %q", tc.register, tc.choice, draft.Body, tc.want)
		}
	}
}
