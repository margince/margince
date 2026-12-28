// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The 0052 search linguistics against the real migrated Postgres:
// accent folding (Muller finds Müller), the trigram quick-find (a name
// fragment finds the record without full-token match), and per-language
// stemming on activity free text (Vertrag finds Verträge on a row
// captured as German).

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestSearchFoldsAccentsAndStemsByLanguage(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()

	mueller, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Jürgen Müller", Source: "manual",
	})
	if err != nil {
		t.Fatalf("create contact: %v", err)
	}

	// Accent folding: the unaccented spelling must find the umlaut row.
	searchStore := search.NewStore(e.DB())
	page, err := searchStore.Search(admin, search.Input{Query: "Muller", Types: []string{"contact"}})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !hasHit(page, ids.UUID(mueller.Id)) {
		t.Error("search for 'Muller' did not find 'Müller' — accent folding is broken")
	}

	// Quick-find: a name fragment (no full token) must hit via trigram.
	contacts, _, err := e.Contacts.ListContacts(admin, contacts.ListContactsInput{Query: new("Müll")})
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	found := false
	for _, p := range contacts {
		if p.Id == mueller.Id {
			found = true
		}
	}
	if !found {
		t.Error("list q='Müll' did not quick-find 'Jürgen Müller' — the trigram path is broken")
	}

	// German stemming: an activity captured as language=de matches the
	// singular query against its plural body.
	activityID := ids.NewV7()
	e.WsExec(t, `INSERT INTO activity (id, kind, subject, body, language, occurred_at, source, captured_by)
		VALUES ($1, 'note', 'Unterlagen', 'Bitte die Verträge prüfen', 'de', now(), 'manual', 'human:x')`,
		activityID)
	page, err = searchStore.Search(admin, search.Input{Query: "Vertrag", Types: []string{"activity"}})
	if err != nil {
		t.Fatalf("search activities: %v", err)
	}
	if !hasHit(page, activityID) {
		t.Error("search for 'Vertrag' did not find the German activity carrying 'Verträge' — language stemming is broken")
	}
}

func TestSearchFoldsApostrophesInNames(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()

	// The typographic apostrophe (U+2019) — what pasted text actually
	// carries; f_unaccent folds it to ASCII ' before the strip.
	oreilly, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Tim O’Reilly", Source: "manual",
	})
	if err != nil {
		t.Fatalf("create contact: %v", err)
	}

	// Global search: the collapsed spelling, the apostrophe spelling,
	// and the bare surname must all find the row.
	searchStore := search.NewStore(e.DB())
	for _, q := range []string{"oreilly", "o'reilly", "o’reilly", "reilly"} {
		page, err := searchStore.Search(admin, search.Input{Query: q, Types: []string{"contact"}})
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		if !hasHit(page, ids.UUID(oreilly.Id)) {
			t.Errorf("search for %q did not find 'Tim O’Reilly' — apostrophe folding is broken", q)
		}
	}

	// List quick-find: the trigram contains-match must fold the same way.
	contacts, _, err := e.Contacts.ListContacts(admin, contacts.ListContactsInput{Query: new("oreil")})
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	found := false
	for _, p := range contacts {
		if p.Id == oreilly.Id {
			found = true
		}
	}
	if !found {
		t.Error("list q='oreil' did not quick-find 'Tim O’Reilly' — the folded trigram path is broken")
	}
}

func hasHit(page search.Page, id ids.UUID) bool {
	for _, hit := range page.Hits {
		if hit.ID == id {
			return true
		}
	}
	return false
}

// A project hit carries `key · company` as its excerpt, so a reader can tell
// two accounts' "Phase 2" apart without opening each. A project with no key
// shows the company alone rather than a dangling separator.
func TestProjectSearchHitsCarryTheKeyAndTheCompanyAsTheSnippet(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()
	company := e.SeedCompany(t, "Acme Tooling", &e.Rep1)
	keyed, err := e.Projects.CreateProject(admin, projects.CreateProjectInput{
		Name: "Cutover rehearsal", CompanyID: companyIDOf(company), Source: "manual",
	})
	if err != nil {
		t.Fatalf("create keyed project: %v", err)
	}
	if keyed.Key == nil {
		t.Fatal("the server minted no key, so the snippet assertion below proves nothing")
	}
	key := *keyed.Key
	keyless, err := e.Projects.CreateProject(admin, projects.CreateProjectInput{
		Name: "Cutover planning", CompanyID: companyIDOf(company), Source: "manual",
	})
	if err != nil {
		t.Fatalf("create keyless project: %v", err)
	}
	// Every project the store opens now carries a minted key, so the keyless
	// case — a row from before the server minted them — is made by clearing
	// the column directly.
	e.WsExec(t, `UPDATE project SET key = NULL WHERE id = $1`, ids.UUID(keyless.Id))

	page, err := search.NewStore(e.DB()).Search(admin, search.Input{Query: "Cutover", Types: []string{"project"}})
	if err != nil {
		t.Fatalf("search projects: %v", err)
	}
	snippets := map[ids.UUID]string{}
	for _, hit := range page.Hits {
		snippets[hit.ID] = hit.Snippet
	}
	if want := key + " · Acme Tooling"; snippets[ids.UUID(keyed.Id)] != want {
		t.Errorf("keyed project snippet = %q, want %q", snippets[ids.UUID(keyed.Id)], want)
	}
	if got := snippets[ids.UUID(keyless.Id)]; got != "Acme Tooling" {
		t.Errorf("keyless project snippet = %q, want the company alone", got)
	}
}

// Naming the company behind a project is a read of the company row. A
// searcher outside that row's scope — here a capture-private company another
// rep owns — is shown the key alone, and a searcher with no company grant
// at all likewise; the project hit itself still answers.
func TestProjectSearchSnippetNamesTheCompanyOnlyToACallerWhoMayReadIt(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	company := e.SeedCompany(t, "Acme Tooling", &e.Rep1)
	project, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{
		Name: "Cutover rehearsal", CompanyID: companyIDOf(company), Source: "manual",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if project.Key == nil {
		t.Fatal("the server minted no key, so the snippet assertions below prove nothing")
	}
	key := *project.Key
	// Owner-private AFTER the project exists: creating one is a read of the
	// company, and a private company is out of even the admin's scope.
	e.MakeCapturePrivate(t, "company", company, e.Rep1)
	snippetFor := func(ctx context.Context) string {
		t.Helper()
		page, err := search.NewStore(e.DB()).Search(ctx, search.Input{Query: "Cutover", Types: []string{"project"}})
		if err != nil {
			t.Fatalf("search projects: %v", err)
		}
		for _, hit := range page.Hits {
			if hit.ID == ids.UUID(project.Id) {
				return hit.Snippet
			}
		}
		t.Fatal("the project hit is missing, so the snippet assertion proves nothing")
		return ""
	}

	if got := snippetFor(e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.TeamGrants)); got != key+" · Acme Tooling" {
		t.Errorf("owner's snippet = %q, want the company named", got)
	}
	if got := snippetFor(e.As(e.Rep3, []ids.UUID{e.Team2}, viewfixture.TeamGrants)); got != key {
		t.Errorf("another rep's snippet = %q, want the key alone — the company is capture-private to Rep1", got)
	}
	if got := snippetFor(e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.WithoutGrant(viewfixture.TeamGrants, "company"))); got != key {
		t.Errorf("snippet without the company grant = %q, want the key alone", got)
	}
}

// A lead's excerpt names its linked company only to a caller who may read that
// company. The rest get the name typed on the lead, the lead's own field, and
// never the company's display name.
func TestALeadsSearchExcerptNamesTheCompanyOnlyToACallerWhoMayReadIt(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	company := e.SeedCompany(t, "Nordwind Holding SE", &e.Rep3)
	lead := ids.NewV7()
	e.WsExec(t, `INSERT INTO lead (id, owner_id, full_name, company_name, company_id, source, captured_by)
		VALUES ($1, $2, 'Clara Vogt', 'Nordwind GmbH', $3, 'manual', 'human:x')`, lead, e.Rep3, company)
	withLeads := withGrant(viewfixture.TeamGrants, "lead", principal.ObjectGrant{Read: true})
	excerptFor := func(ctx context.Context) string {
		t.Helper()
		page, err := search.NewStore(e.DB()).Search(ctx, search.Input{Query: "Clara Vogt", Types: []string{"lead"}})
		if err != nil {
			t.Fatalf("search leads: %v", err)
		}
		for _, hit := range page.Hits {
			if hit.ID == lead {
				return hit.Snippet
			}
		}
		t.Fatal("the lead hit is missing, so the excerpt assertion proves nothing")
		return ""
	}

	if got := excerptFor(e.As(e.Rep3, []ids.UUID{e.Team2}, withLeads)); got != "Nordwind Holding SE" {
		t.Errorf("a reader of the company sees %q, want its own name", got)
	}
	if got := excerptFor(e.As(e.Rep3, []ids.UUID{e.Team2}, viewfixture.WithoutGrant(withLeads, "company"))); got != "Nordwind GmbH" {
		t.Errorf("without the company grant the excerpt reads %q, want the typed name", got)
	}
	e.MakeCapturePrivate(t, "company", company, e.Rep1)
	if got := excerptFor(e.As(e.Rep3, []ids.UUID{e.Team2}, withLeads)); got != "Nordwind GmbH" {
		t.Errorf("outside the company's scope the excerpt reads %q, want the typed name", got)
	}
}
