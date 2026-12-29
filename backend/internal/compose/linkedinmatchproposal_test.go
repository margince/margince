// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// What a staged LinkedIn match is allowed to say.
//
// The payload is read by whoever can decide the proposal, so what it carries is
// a disclosure decision rather than a mapping. These need no database: they are
// claims about the shape, and a test that had to seed a workspace to check a
// field list would be testing the seeding.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/diffhash"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestTheProposalCarriesTheExportsSpellingAndNotTheFoldedForms(t *testing.T) {
	// A human judges "is this the same contact" on what LinkedIn actually said.
	// The folded strings the matcher compared on — lowercased, unaccented,
	// legal-suffix stripped — cannot be judged by anybody and must not travel:
	// nobody can decide "andreas muller · simio".
	company, edge := ids.NewV7(), ids.NewV7()
	m := contacts.PendingLinkedInMatch{
		ConnectionID: ids.NewV7(), OwnerUserID: ids.NewV7(), ContactID: ids.NewV7(),
		ConnectionName: "André Schultewolter", ConnectionCompany: "SIMIO GmbH & Co. KG",
		ContactName: "Andre Schultewolter",
		Fields: contacts.LinkedInMatchFields{
			Position: "Head of Sales", ContactTitle: "Sales", EmployerCompanyID: &company, EmployerRelationshipID: &edge,
		},
	}
	payload, _, err := diffhash.Object(linkedInMatchPayload(m))
	if err != nil {
		t.Fatalf("canonicalizing the proposal: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatalf("unreadable proposal: %v", err)
	}
	// owner_user_id is on the wire and is not a ghost's detail. It names the
	// member whose network produced the pair, and the apply binds on it so a
	// payload cannot land on somebody else's connection. The position is
	// the export's own string, like the company beside it. The two ids are
	// records the stager could read, and the card names no company itself.
	want := []string{
		"connection_id", "owner_user_id", "contact_id",
		"connection_name", "connection_company", "contact_name",
		"connection_position", "contact_title", "employer_company_id", "employer_relationship_id",
		"use_as_title", "use_as_employer",
	}
	for _, key := range want {
		if _, ok := fields[key]; !ok {
			t.Errorf("the proposal omits %s — the inbox cannot render the question without it", key)
		}
	}
	if len(fields) != len(want) {
		t.Errorf("the proposal carries %d fields (%v), want exactly %v — a ghost's other "+
			"details are nobody's business who is only deciding an identity", len(fields), fields, want)
	}
	if strings.Contains(string(payload), "andré schultewolter") ||
		strings.Contains(string(payload), "simio gmbh") {
		t.Errorf("the proposal carries a folded form: %s", payload)
	}
}

func TestANewPositionInTheExportGivesTheCardANewHash(t *testing.T) {
	// JoinPending supersedes a pending card only when its diff moved. A
	// position left out of the hash would keep a card offering the old one.
	m := contacts.PendingLinkedInMatch{
		ConnectionID: ids.NewV7(), OwnerUserID: ids.NewV7(), ContactID: ids.NewV7(),
		ConnectionName: "Jane Doe", ContactName: "Jane Doe",
		Fields: contacts.LinkedInMatchFields{Position: "Account Executive", UseAsTitle: true},
	}
	_, before, err := diffhash.Object(linkedInMatchPayload(m))
	if err != nil {
		t.Fatal(err)
	}
	m.Fields.Position = "Head of Sales"
	_, after, err := diffhash.Object(linkedInMatchPayload(m))
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Error("a new position left the card's hash unchanged, so the pending card keeps offering the old one")
	}
}

func TestTheStagedBoxesReadBackAsTheChoiceTheApplyMakes(t *testing.T) {
	company := ids.NewV7()
	m := contacts.PendingLinkedInMatch{
		ConnectionID: ids.NewV7(), OwnerUserID: ids.NewV7(), ContactID: ids.NewV7(),
		Fields: contacts.LinkedInMatchFields{Position: "CTO", EmployerCompanyID: &company, UseAsTitle: true},
	}
	payload, _, err := diffhash.Object(linkedInMatchPayload(m))
	if err != nil {
		t.Fatal(err)
	}
	var p linkedInMatchProposal
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatal(err)
	}
	got := p.fields()
	if got.Position != "CTO" || got.ContactTitle != "" || !got.UseAsTitle || got.UseAsEmployer ||
		got.EmployerCompanyID == nil || *got.EmployerCompanyID != company || got.EmployerRelationshipID != nil {
		t.Errorf("the staged card reads back as %+v, want the position, the company and only the title box", got)
	}
	var legacy linkedInMatchProposal
	if err := json.Unmarshal([]byte(`{"connection_id":"`+m.ConnectionID.String()+`"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if f := legacy.fields(); f.UseAsTitle || f.UseAsEmployer {
		t.Errorf("a card staged before the boxes existed reads as %+v, want neither box ticked", f)
	}
}

func TestAConnectionWithNoEmployerStillReadsAsASentence(t *testing.T) {
	// LinkedIn's company field is member-edited and often empty. A summary
	// reading "Andreas Müller at  looks like Andreas Müller" is the kind of
	// thing that makes a queue feel broken.
	for _, lang := range textlang.Shipped {
		said := approvalSummaryByLang[lang]
		if got := employerOrPlaceholder(said, ""); got == "" || strings.TrimSpace(got) == "" {
			t.Errorf("%s: an empty employer renders as %q, leaving a hole in the summary", lang, got)
		}
		if got := employerOrPlaceholder(said, "Acme GmbH"); got != "Acme GmbH" {
			t.Errorf("%s: a real employer was rewritten to %q", lang, got)
		}
	}
}

func TestStagingRefusesAContextWithNoHumanBehindIt(t *testing.T) {
	// The proposal records WHOSE export raised the question, and that record is
	// what the audit trail answers "who asked" with. A context carrying no
	// human cannot stage: writing the proposal anyway would put a question in
	// somebody's inbox that no trail attributes to anyone.
	if _, _, err := withGhostOwnerAsSubject(context.Background()); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("staging without an actor answered %v, want a permission refusal", err)
	}

	// With a member bound, the subject IS that member.
	me := ids.NewV7()
	ctx, subject, err := withGhostOwnerAsSubject(principal.WithActor(context.Background(),
		principal.Principal{Type: principal.PrincipalHuman, UserID: me}))
	if err != nil {
		t.Fatalf("staging as a member: %v", err)
	}
	if subject != me {
		t.Errorf("the staging subject is %v, want the acting member %s", subject, me)
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.OnBehalfOf != me {
		t.Errorf("the context's own actor is %v, want the acting member %s", actor.OnBehalfOf, me)
	}
}
