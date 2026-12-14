// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestRecipientWorklistOffersKnownCompanyRecipientsOnlyToTheirMailboxOwner(t *testing.T) {
	t.Parallel()
	e, sink, anchor := suggestionScanFixture(t)
	if _, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "Buyer", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: "buyer.test", IsPrimary: true}}}); err != nil {
		t.Fatal(err)
	}
	known := captureSuggestionCopy(t, e, sink, "bob@buyer.test")
	unknown := captureSuggestionCopy(t, e, sink, "new@unknown.test")
	read := attentionRecipientSuggestions(e.Pool)
	items, _, err := read(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Id != known.String() || items[0].ConversationSuggestions == nil || len(*items[0].ConversationSuggestions) != 1 || (*items[0].ConversationSuggestions)[0].Address != "bob@buyer.test" {
		t.Fatalf("owner suggestions = %+v", items)
	}
	colleague := e.As(e.Rep3, []ids.UUID{e.Team2}, integration.AdminPerms)
	other, _, err := read(colleague)
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("a colleague got the mailbox owner's item: %+v", other)
	}
	record, err := sink.ConversationSuggestions(e.Admin(), anchor)
	if err != nil {
		t.Fatal(err)
	}
	foundUnknown := false
	for _, recipient := range record.Data {
		if recipient.Activity == unknown && recipient.Address == "new@unknown.test" {
			foundUnknown = true
		}
	}
	if !foundUnknown {
		t.Fatal("an unknown company disappeared from the record offer")
	}
	if _, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Bob Buyer", Source: "manual", Emails: []contacts.ContactEmailInput{{Email: "bob@buyer.test", EmailType: "work", IsPrimary: true}}}); err != nil {
		t.Fatal(err)
	}
	after, _, err := read(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 0 {
		t.Fatalf("added recipients still offered: %+v", after)
	}
}

func TestRecipientDoneHidesOneMailAndLaterMailCanOfferTheRecipientAgain(t *testing.T) {
	t.Parallel()
	e, sink, _ := suggestionScanFixture(t)
	if _, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "Buyer", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: "buyer.test", IsPrimary: true}}}); err != nil {
		t.Fatal(err)
	}
	first := captureSuggestionCopy(t, e, sink, "bob@buyer.test")
	service := NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
	if err := service.MarkRowsDone(e.Admin(), []attention.RowRef{{Source: "recipient_suggestion", RowID: first.String()}}); err != nil {
		t.Fatal(err)
	}
	second := captureSuggestionCopy(t, e, sink, "bob@buyer.test")
	page, err := service.Worklist(e.Admin(), "", "", ids.UUID{}, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	foundSecond := false
	for _, row := range page.Queue {
		if row.Source != "recipient_suggestion" {
			continue
		}
		if row.Id == first.String() {
			t.Fatal("Done did not hide its mail")
		}
		if row.Id == second.String() {
			foundSecond = true
		}
	}
	if !foundSecond {
		t.Fatal("a later mail's suggestion was hidden by an earlier mail's Done")
	}
}

func TestDoneRecipientMailsDoNotFillTheSuggestionLimit(t *testing.T) {
	t.Parallel()
	e, sink, _ := suggestionScanFixture(t)
	if _, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "Buyer", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: "buyer.test", IsPrimary: true}}}); err != nil {
		t.Fatal(err)
	}
	oldest := captureSuggestionCopy(t, e, sink, "older@buyer.test")
	service := NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
	refs := make([]attention.RowRef, 0, 25)
	for index := range 25 {
		id := captureSuggestionCopy(t, e, sink, fmt.Sprintf("recipient%d@buyer.test", index))
		refs = append(refs, attention.RowRef{Source: "recipient_suggestion", RowID: id.String()})
	}
	if err := service.MarkRowsDone(e.Admin(), refs); err != nil {
		t.Fatal(err)
	}
	items, _, err := attentionRecipientSuggestions(e.Pool)(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Id != oldest.String() {
		t.Fatalf("older unhandled suggestion was starved: %+v", items)
	}
}

func TestRecipientSuggestionsWithholdCompaniesOutsideTheReadersScope(t *testing.T) {
	t.Parallel()
	e, sink, _ := suggestionScanFixture(t)
	owner := ids.From[ids.UserKind](e.Rep3)
	other := e.As(e.Rep3, nil, integration.AdminPerms)
	company, err := e.Contacts.CreateCompany(other, contacts.CreateCompanyInput{DisplayName: "Buyer", Source: "manual", OwnerID: &owner, Domains: []contacts.CompanyDomainInput{{Domain: "buyer.test", IsPrimary: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Contacts.UpdateCompany(other, ids.From[ids.CompanyKind](ids.UUID(company.Id)), contacts.UpdateCompanyInput{Visibility: new("owner")}); err != nil {
		t.Fatal(err)
	}
	captureSuggestionCopy(t, e, sink, "recipient@buyer.test")
	actor, ok := principal.Actor(e.Admin())
	if !ok {
		t.Fatal("fixture has no actor")
	}
	actor.Permissions.RowScope = principal.RowScopeOwn
	ctx := principal.WithActor(e.Admin(), actor)
	items, _, err := attentionRecipientSuggestions(e.Pool)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("unreadable company produced an offer: %+v", items)
	}
}
