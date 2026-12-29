// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// The page-fact gate's contract — the no-guess rules restated over
// snippet citations: closed vocabulary, the value's name in the cited
// passage, contacts published-only, entities only from shallow legal
// pages, and every refusal recorded with its reason.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
)

func pageFixture(kind companiesapi.SiteReadPageKind, url, text string) (crawlPage, pageMenu, snippetIndex) {
	page := crawlPage{URL: url, Kind: kind, Text: text}
	menu, ok := menuForKind(kind)
	if !ok {
		panic("fixture kind has no menu")
	}
	excerpt, _ := pageFactsExcerpt(page)
	return page, menu, newSnippetIndex(excerpt)
}

func dropReasons(dropped []droppedFinding) map[string]string {
	out := map[string]string{}
	for _, d := range dropped {
		out[d.Field] = d.Reason
	}
	return out
}

func TestFactFieldNamesAreGloballyUniqueAcrossCategories(t *testing.T) {
	// The compact reply names no category — the field implies it, which
	// only works while no field name appears in two categories.
	seen := map[string]string{}
	for category, fields := range contacts.CompanyFactFields {
		for _, field := range fields {
			if prior, dup := seen[field]; dup {
				t.Fatalf("fact field %q lives in both %s and %s — the category inference breaks", field, prior, category)
			}
			seen[field] = category
		}
	}
}

func TestMenuForKindRoutesFactBearingKindsOnly(t *testing.T) {
	if _, ok := menuForKind(companiesapi.SiteReadPageKindOther); ok {
		t.Fatal("unclassified pages must make no call")
	}
	menu, ok := menuForKind(companiesapi.SiteReadPageKindImpressum)
	if !ok || !menu.entities || !menu.contacts {
		t.Fatalf("impressum menu = %+v, want company fields + entities + contacts", menu)
	}
	menu, ok = menuForKind(companiesapi.SiteReadPageKindServices)
	if !ok || menu.entities || menu.contacts {
		t.Fatalf("services menu = %+v, want offering fields only", menu)
	}
	found := false
	for _, f := range menu.factFields {
		if f == "technology" {
			found = true
		}
	}
	if !found {
		t.Fatal("catalog pages must be allowed to name technologies")
	}
	for _, expected := range []string{contacts.FactService, contacts.FactProduct, contacts.FactServedIndustry} {
		if !slices.Contains(menu.factFields, expected) {
			t.Fatalf("catalog menu must include %q: %+v", expected, menu.factFields)
		}
	}
	home, ok := menuForKind(companiesapi.SiteReadPageKindHome)
	if !ok || !slices.Contains(home.factFields, contacts.FactProduct) || !slices.Contains(home.factFields, contacts.FactCompanySize) {
		t.Fatalf("home pages must capture headline offers and markets: %+v", home)
	}
}

// Every passage in this prompt is the page's own words, and so is the URL
// beside it — a crawl path can carry a readable sentence. The only thing
// keeping any of it out of the instruction region is a marker minted for
// THIS call and named in THIS call's system prompt.
func TestPageFactsRequestFencesThePageUnderTheMarkerItDeclares(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindServices, seedURL+"/services",
		"Cloud Cost Audit\nA line-by-line review of cloud spend identifying waste across compute and storage budgets.")

	req := pageFactsRequest(menu, idx)

	marker, declared := promptfence.MarkerIn(req.System)
	if !declared {
		t.Fatalf("the page-facts system prompt declares no data boundary: %q", req.System)
	}
	if len(req.Messages) != 1 {
		t.Fatalf("got %d messages, want the single user turn", len(req.Messages))
	}
	// Containment is not a question of membership: a prompt that keeps the
	// fence and ALSO repeats the text beside it puts that copy in the
	// instruction region while "is it inside?" stays true. So the assertion
	// is on what the prompt says in its OWN voice.
	instructions := outsideEverySpan(req.Messages[0].Content, marker)
	for _, ref := range idx.refs {
		if strings.Contains(instructions, ref.passage) {
			t.Errorf("passage %q reaches the instruction region:\n%s", ref.passage, instructions)
		}
	}
	if strings.Contains(instructions, page.URL) {
		t.Errorf("the page URL %q reaches the instruction region:\n%s", page.URL, instructions)
	}
}

// BOTH halves of this call are the page kind's: the prompt asks for the lanes
// that kind carries, and the schema's field enum offers exactly the fields it
// may answer with. A pinned prompt or a pinned schema would ask a catalog page
// for a legal entity, and would offer a legal notice none of the fields it is
// actually there to state.
func TestPageFactsRequestAsksOnlyWhatThisPageKindsMenuOffers(t *testing.T) {
	_, legalMenu, legalIdx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Impressum. Acme Robotics GmbH, Werkstrasse 1, 70435 Stuttgart. Telefon 0711 123456. HRB 123456.")
	_, catalogMenu, catalogIdx := pageFixture(companiesapi.SiteReadPageKindServices, seedURL+"/services",
		"Cloud Cost Audit\nA line-by-line review of cloud spend identifying waste across compute and storage budgets.")

	legal := pageFactsRequest(legalMenu, legalIdx)
	catalog := pageFactsRequest(catalogMenu, catalogIdx)

	if !strings.Contains(legal.System, `"entities"`) {
		t.Errorf("a legal notice must be asked for its entities: %q", legal.System)
	}
	if strings.Contains(catalog.System, `"entities"`) {
		t.Errorf("a catalog page must not be asked for entities: %q", catalog.System)
	}
	for _, tc := range []struct {
		name    string
		schema  string
		offered string
		absent  string
	}{
		{name: "legal notice", schema: string(legal.ResponseSchema), offered: contacts.FactPhone, absent: contacts.FactService},
		{name: "catalog page", schema: string(catalog.ResponseSchema), offered: contacts.FactService, absent: contacts.FactPhone},
	} {
		if !strings.Contains(tc.schema, `"`+tc.offered+`"`) {
			t.Errorf("the %s schema does not offer %q, which its menu carries: %s", tc.name, tc.offered, tc.schema)
		}
		if strings.Contains(tc.schema, `"`+tc.absent+`"`) {
			t.Errorf("the %s schema offers %q, which its menu never carries: %s", tc.name, tc.absent, tc.schema)
		}
	}
	if !strings.Contains(string(legal.ResponseSchema), `"entities"`) {
		t.Errorf("the legal notice schema carries no entities lane: %s", legal.ResponseSchema)
	}
	if strings.Contains(string(catalog.ResponseSchema), `"entities"`) {
		t.Errorf("the catalog schema carries an entities lane its menu never asks for: %s", catalog.ResponseSchema)
	}
}

// A fence's scope is one call. A marker a previous page was shown is a marker
// whoever publishes that page can spell, so reusing one would give away the
// only thing they cannot forge.
func TestPageFactsRequestMintsAFreshMarkerPerCall(t *testing.T) {
	_, menu, idx := pageFixture(companiesapi.SiteReadPageKindServices, seedURL+"/services",
		"Cloud Cost Audit\nA line-by-line review of cloud spend identifying waste across compute and storage budgets.")

	first, declared := promptfence.MarkerIn(pageFactsRequest(menu, idx).System)
	if !declared {
		t.Fatal("the first page-facts system prompt declares no data boundary")
	}
	second, declared := promptfence.MarkerIn(pageFactsRequest(menu, idx).System)
	if !declared {
		t.Fatal("the second page-facts system prompt declares no data boundary")
	}
	if first == second {
		t.Errorf("two page-facts requests share the boundary %q", first)
	}
}

func TestGatePageFactsDemandsTheNameInTheCitedPassage(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindServices, seedURL+"/services",
		"Cloud Cost Audit\nA line-by-line review of cloud spend identifying waste across compute, storage and networking budgets.")
	reply := `{"facts":[
		{"f":"service","v":"Cloud Cost Audit — line-by-line review","e":"s0"},
		{"f":"service","v":"Phishing Simulation — never on this page","e":"s0"},
		{"f":"founded_year","v":"1998","e":"s0"},
		{"f":"service","v":"","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.facts) != 1 || factName(res.facts[0].Value) != "Cloud Cost Audit" {
		t.Fatalf("only the cited-and-named service may survive: %+v", res.facts)
	}
	// The stored evidence is the resolved passage and carries the name
	// (the adjacent-join recovery has its own proof in sitesnippet_test).
	if !strings.Contains(res.facts[0].EvidenceSnippet, "Cloud Cost Audit") {
		t.Fatalf("evidence must carry the item name: %q", res.facts[0].EvidenceSnippet)
	}
	if res.facts[0].Confidence != gatedConfidence {
		t.Fatalf("reference-evidence facts carry the fixed gate confidence, got %v", res.facts[0].Confidence)
	}
	byReason := map[string]int{}
	for _, d := range dropped {
		byReason[d.Reason]++
	}
	if byReason[dropValueNotInSnippet] != 1 || byReason[dropEmptyValue] != 1 || byReason[dropUnknownField] != 1 {
		t.Fatalf("drops = %+v, want one uncited service, one empty value, one off-menu field", dropped)
	}
}

func TestGatePageFactsContactsStayPublishedOnly(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindTeam, seedURL+"/team",
		"Anna Muster is our Chief Executive Officer and founded the automation practice. Reach her at anna@acme.example for partnership topics.")
	reply := `{"facts":[],"contacts":[
		{"n":"Anna Muster","r":"Chief Executive Officer","q":"Anna Muster is our Chief Executive Officer","m":"anna@acme.example","l":"https://linkedin.com/in/anna","e":"s0"},
		{"n":"Carla Invented","r":"CTO","q":"Carla Invented, CTO","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("only the published contact may survive: %+v", res.contacts)
	}
	if res.contacts[0].PublishedEmail != "anna@acme.example" || res.contacts[0].LinkedinURL != "" {
		t.Fatalf("printed email kept, unprinted linkedin stripped: %+v", res.contacts[0])
	}
	if reasons := dropReasons(dropped); reasons["Carla Invented"] != dropValueNotInSnippet {
		t.Fatalf("the invented contact must drop: %+v", dropped)
	}
}

func TestGatePageFactsEntitiesOnlyFromShallowLegalPages(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Impressum. Acme Robotics GmbH, Werkstr. 1, 70435 Stuttgart. Registergericht Stuttgart HRB 12345, USt-ID DE123456789.")
	reply := `{"facts":[],"entities":[
		{"n":"Acme Robotics GmbH","e":"s0"},
		{"n":"Hallucinated Holding AG","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.entities) != 1 || res.entities[0].Name != "Acme Robotics GmbH" {
		t.Fatalf("only the named entity may pass the census: %+v", res.entities)
	}
	if reasons := dropReasons(dropped); reasons["Hallucinated Holding AG"] != dropValueNotInSnippet {
		t.Fatalf("a hallucinated entity must drop: %+v", dropped)
	}

	// A deep legal path never testifies, whatever it names.
	deepPage := crawlPage{
		URL: seedURL + "/customers/other/legal", Kind: companiesapi.SiteReadPageKindImpressum,
		Text: "Other Co AG imprint for a customer project hosted under a deep path with plenty of text.",
	}
	deepExcerpt, _ := pageFactsExcerpt(deepPage)
	deepIdx := newSnippetIndex(deepExcerpt)
	res, dropped = gatePageFacts(`{"facts":[],"entities":[{"n":"Other Co AG","e":"s0"}]}`, deepPage, menu, deepIdx)
	if len(res.entities) != 0 {
		t.Fatalf("a deep legal page testified: %+v", res.entities)
	}
	if reasons := dropReasons(dropped); reasons["Other Co AG"] != dropLegalNotFromLegalPage {
		t.Fatalf("want legal_field_not_from_legal_page: %+v", dropped)
	}
}

func TestGatePageFactsValueKeysAndDuplicates(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindHome, seedURL,
		"Offices in Stuttgart and Hanoi serve industrial customers across Europe and Asia with automation projects.")
	reply := `{"facts":[
		{"f":"location","v":"Stuttgart","e":"s0"},
		{"f":"location","v":"Hanoi","e":"s0"},
		{"f":"location","v":"Stuttgart","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.facts) != 2 {
		t.Fatalf("two distinct locations survive, the repeat drops: %+v", res.facts)
	}
	for _, f := range res.facts {
		if f.ValueKey == "" {
			t.Fatalf("multi-value fact without value_key: %+v", f)
		}
	}
	dupSeen := false
	for _, d := range dropped {
		if d.Reason == dropDuplicate {
			dupSeen = true
		}
	}
	if !dupSeen {
		t.Fatalf("the repeated location left no duplicate drop: %+v", dropped)
	}
}

func TestGatePageFactsDropsZeroedStats(t *testing.T) {
	// Sites animate headline numbers up from zero, so the fetched DOM
	// states "0 B + GMV enabled" where a visitor reads "$10B+". The
	// citation gate cannot catch it — the passage really does say that —
	// and recording it would publish a claim the company never made.
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindHome, seedURL,
		"Delivery at scale: $ 0 B + GMV enabled 0 M + tasks automated monthly and 97% client satisfaction across deployments.")
	reply := `{"facts":[
		{"f":"quantified_outcome","v":"0 B + GMV enabled","e":"s0"},
		{"f":"quantified_outcome","v":"0 M + tasks automated monthly","e":"s0"},
		{"f":"quantified_outcome","v":"97% client satisfaction","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.facts) != 1 || res.facts[0].Value != "97% client satisfaction" {
		t.Fatalf("only the real measurement survives: %+v", res.facts)
	}
	zeroed := 0
	for _, d := range dropped {
		if d.Reason == dropZeroedStat {
			zeroed++
		}
	}
	if zeroed != 2 {
		t.Fatalf("both zeroed counters must drop as %s: %+v", dropZeroedStat, dropped)
	}
}

func TestZeroedStatOnlyJudgesMeasurements(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		value string
		want  bool
	}{
		{"animated counter", "quantified_outcome", "0 B + GMV enabled", true},
		{"real measurement", "quantified_outcome", "$10B+ GMV enabled", false},
		{"zero inside a real number", "quantified_outcome", "20 million tasks monthly", false},
		{"claim with no number", "quantified_outcome", "market leading uptime", false},
		{"a zero belongs in other fields", "product", "Product 0", false},
	} {
		if got := zeroedStat(tc.field, tc.value); got != tc.want {
			t.Errorf("%s: zeroedStat(%q, %q) = %v, want %v", tc.name, tc.field, tc.value, got, tc.want)
		}
	}
}

// A legal notice states one block per entity. Everything printed inside
// that block — the address, the register number — is what the confirm
// step later offers as a choice, so it carries the same no-guess rule as
// every other value: on the page, or absent.
func TestGatePageEntitiesKeepsThePrintedBlock(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/imprint",
		"Imprint. Acme Robotics GmbH, Deliusstrasse 7, 24114 Kiel, Germany. Registergericht HRB 12345. "+
			"Acme Pte. Ltd., 77 High Street, Singapore (179433). Business Profile: 201629357M.")
	reply := `{"facts":[],"entities":[
		{"n":"Acme Robotics GmbH","a":"Deliusstrasse 7, 24114 Kiel, Germany","r":"HRB 12345","e":"s0"},
		{"n":"Acme Pte. Ltd.","a":"77 High Street, Singapore 179433","r":"201629357M","e":"s0"}]}`
	res, _ := gatePageEntities2(t, reply, page, menu, idx)
	if len(res) != 2 {
		t.Fatalf("both entities must survive: %+v", res)
	}
	if res[0].RegisteredAddress != "Deliusstrasse 7, 24114 Kiel, Germany" || res[0].RegisterNumber != "HRB 12345" {
		t.Errorf("the first block lost its details: %+v", res[0])
	}
	// The page prints "Singapore (179433)" and the model answered
	// "Singapore 179433": the same address with its punctuation
	// rearranged, which must not cost the human the field.
	if res[1].RegisteredAddress != "77 High Street, Singapore 179433" {
		t.Errorf("punctuation drift dropped a printed address: %+v", res[1])
	}
}

func TestGatePageEntitiesRefusesDetailsThePageNeverPrinted(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/imprint",
		"Imprint. Acme Robotics GmbH, Kiel, Germany. This notice states no register number at all.")
	reply := `{"facts":[],"entities":[
		{"n":"Acme Robotics GmbH","a":"Baker Street 221B, London","r":"HRB 99999","v":"DE999999999","e":"s0"}]}`
	res, dropped := gatePageEntities2(t, reply, page, menu, idx)
	if len(res) != 1 {
		t.Fatalf("the entity itself is printed and must survive: %+v", res)
	}
	if res[0].RegisteredAddress != "" || res[0].RegisterNumber != "" || res[0].VatNumber != "" {
		t.Errorf("an invented address or number reached the block: %+v", res[0])
	}
	// Each invention is reported under the field it would have filled, so a
	// lane systematically losing register entries cannot read as one losing
	// VAT IDs.
	reasons := dropReasons(dropped)
	if reasons[fieldRegisteredAddress] != dropValueNotInSnippet ||
		reasons[fieldRegisterNumber] != dropValueNotInSnippet ||
		reasons[fieldRegisterVat] != dropValueNotInSnippet {
		t.Errorf("every invention must be REPORTED, not dropped in silence: %+v", dropped)
	}
}

// gatePageEntities2 runs the entity lane and returns its drops.
func gatePageEntities2(t *testing.T, reply string, page crawlPage, menu pageMenu, idx snippetIndex) ([]corpusLegalEntity, []droppedFinding) {
	t.Helper()
	res, dropped := gatePageFacts(reply, page, menu, idx)
	return res.entities, dropped
}

// A register number is a legal identity. A model that answers with part of
// one — or with a number printed for a DIFFERENT company on the same
// notice — must not have it accepted: the value would be offered as the
// selected entity's identifier and confirmed into the CRM as fact.
func TestGroundedDetailRefusesPartialAndForeignIdentifiers(t *testing.T) {
	block := normalizeEvidence("Acme GmbH, Deliusstrasse 7, 24114 Kiel. Registergericht HRB 123456.")
	for _, tc := range []struct {
		name  string
		value string
		want  string
	}{
		{"printed verbatim", "HRB 123456", "HRB 123456"},
		{"punctuation rearranged", "Deliusstrasse 7 24114 Kiel", "Deliusstrasse 7 24114 Kiel"},
		{"truncated identifier", "1234", ""},
		{"identifier with an extra digit", "HRB 1234567", ""},
		{"a street the block never printed", "Baker Street 221B, Kiel", ""},
		// Both tokens ARE in the block — "24114" from the postcode, "HRB"
		// from the register line — but never together. A set test would
		// vouch for this invented identifier.
		{"recombined from unrelated tokens", "HRB 24114", ""},
		{"printed tokens in the wrong order", "123456 HRB", ""},
		{"nothing claimed", "", ""},
	} {
		if got := groundedDetail(block, tc.value); got != tc.want {
			t.Errorf("%s: groundedDetail(%q) = %q, want %q", tc.name, tc.value, got, tc.want)
		}
	}
}

// Details are judged against the cited block, so a sibling company's
// address elsewhere on the same legal page cannot attach to this entity.
// The blocks below are long enough that the passage packer keeps them
// apart — which is exactly the condition under which this scoping can
// protect anything, and the honest limit of it.
func TestGatePageEntitiesRefusesASiblingBlocksAddress(t *testing.T) {
	german := "Acme GmbH, Deliusstrasse 7, 24114 Kiel, Germany. " + strings.Repeat("Vertreten durch die Geschaeftsfuehrung. ", 8)
	singapore := "Acme Pte. Ltd., 77 High Street, Singapore. " + strings.Repeat("Business registration details follow here. ", 8)
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/imprint",
		german+"\n"+singapore)
	if len(idx.refs) < 2 {
		t.Fatalf("fixture must split into separate blocks, got %d", len(idx.refs))
	}
	// s0 is the German block; the Singapore address belongs to another.
	reply := `{"facts":[],"entities":[{"n":"Acme GmbH","a":"77 High Street, Singapore","r":"","e":"s0"}]}`
	res, dropped := gatePageEntities2(t, reply, page, menu, idx)
	if len(res) != 1 {
		t.Fatalf("the entity is printed and survives: %+v", res)
	}
	if res[0].RegisteredAddress != "" {
		t.Errorf("a sibling block's address must not become this entity's: %+v", res[0])
	}
	if dropReasons(dropped)[fieldRegisteredAddress] != dropValueNotInSnippet {
		t.Errorf("the cross-block grab must be reported: %+v", dropped)
	}
}

func TestGatePageEntitiesJoinsALegalBlockContinuation(t *testing.T) {
	first := "Acme GmbH, Deliusstrasse 7, 24114 Kiel, Germany. " + strings.Repeat("Represented by management. ", 9)
	continuation := "Commercial register Amtsgericht Kiel, HRB 123456. VAT ID DE123456789. " + strings.Repeat("Legal notice detail. ", 7)
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/imprint", first+"\n"+continuation)
	if len(idx.refs) < 2 {
		t.Fatalf("fixture must create a name and continuation passage: %d", len(idx.refs))
	}
	reply := `{"facts":[],"entities":[{"n":"Acme GmbH","a":"Deliusstrasse 7, 24114 Kiel, Germany","r":"HRB 123456","e":"s0"}]}`
	res, _ := gatePageEntities2(t, reply, page, menu, idx)
	if len(res) != 1 || res[0].RegisterNumber != "HRB 123456" {
		t.Fatalf("a legal block's adjacent register line must survive: %+v", res)
	}
}

func TestATestimonialDoesNotBecomeALead(t *testing.T) {
	// A home page's "what our clients say" wall names contacts who work
	// ELSEWHERE, and filing them as contacts at the company whose site it is
	// contradicts their own quoted job title on the same line.
	//
	// The published-email floor is what separates them from the founders and
	// staff on the same pages, which are worth having: a company prints an
	// address for the contact you should talk to, and never for the customer
	// it is quoting.
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindHome, seedURL,
		"What our clients say: Marc Costea, CEO at Qilin.Cloud, calls it amazing. "+
			"Our founder Anna Muster runs the practice, anna@acme.example.")
	if !menu.contacts {
		t.Fatal("a home page still asks for contacts — its founders are worth having")
	}
	reply := `{"facts":[],"contacts":[
		{"n":"Marc Costea","r":"CEO","q":"Marc Costea, CEO at Qilin.Cloud","e":"s0"},
		{"n":"Anna Muster","r":"founder","q":"Our founder Anna Muster","m":"anna@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("only the company's own contactable contact survives: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Marc Costea"] != dropNoPublishedEmail {
		t.Fatalf("the quoted customer must drop: %+v", dropped)
	}
}

func TestAContactWithNoPublishedEmailIsNotProposed(t *testing.T) {
	// A lead nobody can contact is not a lead: the proposal would ask a human
	// to confirm a name they then have no way to act on.
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindTeam, seedURL+"/team",
		"Bernd Beispiel leads sales as Head of Sales. Anna Muster is our Chief Executive Officer, anna@acme.example.")
	reply := `{"facts":[],"contacts":[
		{"n":"Anna Muster","r":"Chief Executive Officer","q":"Anna Muster is our Chief Executive Officer","m":"anna@acme.example","e":"s0"},
		{"n":"Bernd Beispiel","r":"Head of Sales","q":"Bernd Beispiel leads sales as Head of Sales","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("only the contactable contact may be proposed: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Bernd Beispiel"] != dropNoPublishedEmail {
		t.Fatalf("Bernd must drop for having no published address: %+v", dropped)
	}
}

func TestTheImprintIsReadForContactsBecauseGermanLawPutsTheBoardOnIt(t *testing.T) {
	// §5 TMG requires a company to name its Vertretungsberechtigte on the
	// imprint, so for a large German firm that page is often the only place
	// anyone is named: adesso.de publishes no team directory the crawl
	// reaches, and its imprint names five board members plus the
	// supervisory board chair.
	menu, ok := menuForKind(companiesapi.SiteReadPageKindImpressum)
	if !ok {
		t.Fatal("the imprint must make a call")
	}
	if !menu.contacts {
		t.Error("the imprint carries no contacts lane, so a board nobody else " +
			"publishes is never read")
	}
	if !menu.entities {
		t.Error("the imprint still owes the entity census its vote")
	}
}

// A role stated ONCE over a list of officers belongs to every one of them.
// §35a GmbHG prints exactly that, and billiger.de's imprint is the live case:
// "Vertretungsberechtigte Geschäftsführer: Dr. Thilo Gans Bernd Vermaaten".
func TestOneRoleLabelServesEveryOfficerListedUnderIt(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Vertretungsberechtigte Geschaeftsfuehrer: Dr. Thilo Gans Bernd Vermaaten "+
			"Registergericht Amtsgericht Mannheim, gans@acme.example vermaaten@acme.example.")
	reply := `{"facts":[],"contacts":[
		{"n":"Thilo Gans","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer: Dr. Thilo Gans","m":"gans@acme.example","e":"s0"},
		{"n":"Bernd Vermaaten","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer: Dr. Thilo Gans Bernd Vermaaten","w":"Thilo Gans","m":"vermaaten@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	got := make([]string, 0, len(res.contacts))
	for _, p := range res.contacts {
		got = append(got, p.Name)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"Bernd Vermaaten", "Thilo Gans"}) {
		t.Fatalf("both officers under one label must survive: got %v, dropped %+v", got, dropped)
	}
}

// The case every proximity rule got wrong. Both contacts are named in one
// passage under their own titles, so "near" cannot separate them: Prokurist
// is as close to Anna Muster as her own title is. Only the words between the
// two decide it, which is what the attribution quote carries.
func TestANameCannotTakeTheTitlePrintedForSomebodyElse(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Geschaeftsfuehrer Anna Muster anna@acme.example Prokurist Bernd Beispiel bernd@acme.example")
	// The only verbatim quote joining "Anna Muster" to "Prokurist" has to
	// reach across Bernd, who holds that title.
	reply := `{"facts":[],"contacts":[
		{"n":"Anna Muster","r":"Prokurist","q":"Anna Muster anna@acme.example Prokurist Bernd Beispiel","m":"anna@acme.example","e":"s0"},
		{"n":"Bernd Beispiel","r":"Prokurist","q":"Prokurist Bernd Beispiel","m":"bernd@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	for _, p := range res.contacts {
		if p.Name == "Anna Muster" {
			t.Fatalf("Anna holds Geschaeftsfuehrer, not Bernd's title: %+v", p)
		}
	}
	if len(res.contacts) != 1 || res.contacts[0].Name != "Bernd Beispiel" {
		t.Fatalf("the real Prokurist must still survive: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Anna Muster"] != dropNameRoleUnlinked {
		t.Fatalf("Anna must drop as unlinked: %+v", dropped)
	}
}

// The quote is checked against the page, so a role the page never ties to the
// name cannot be smuggled in by writing a convincing sentence.
func TestAnInventedAttributionQuoteIsRefused(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindTeam, seedURL+"/team",
		"Anna Muster joined in 2019 and works from Berlin. Write to anna@acme.example for anything.")
	for _, tc := range []struct{ name, quote string }{
		{"fabricated outright", "Anna Muster, Chief Executive Officer"},
		{"real words, invented join", "Anna Muster joined in 2019 as Chief Executive Officer"},
		{"empty", ""},
	} {
		reply := fmt.Sprintf(
			`{"facts":[],"contacts":[{"n":"Anna Muster","r":"Chief Executive Officer","q":%q,"m":"anna@acme.example","e":"s0"}]}`,
			tc.quote)
		res, dropped := gatePageFacts(reply, page, menu, idx)
		if len(res.contacts) != 0 {
			t.Fatalf("%s: a quote the page does not carry must be refused: %+v", tc.name, res.contacts)
		}
		if reasons := dropReasons(dropped); reasons["Anna Muster"] != dropNameRoleUnlinked {
			t.Fatalf("%s: want %s, got %+v", tc.name, dropNameRoleUnlinked, dropped)
		}
	}
}

// The prompt asks for the WHOLE printed title, and this pins that the ask is
// there. It is not a gate: adsmasters.de prints its team as an unpunctuated
// run ("…Senior Amazon Account-Manager Anh Dinh Creative Amazon Designer…"),
// so the word after any complete title is the next contact's first name and no
// text rule can tell that from a title continuing. Asking the model, which can
// see the layout, is the check that works — a truncated role costs a wrong
// title, never a wrong contact.
func TestThePromptAsksForTheWholePrintedTitle(t *testing.T) {
	menu, ok := menuForKind(companiesapi.SiteReadPageKindTeam)
	if !ok || !menu.contacts {
		t.Fatal("a team page must carry the contacts lane")
	}
	system := pageFactsSystem(menu, promptfence.New())
	if !strings.Contains(system, "WHOLE title") {
		t.Fatalf("the contacts lane must ask for the whole printed title: %q", system)
	}
}

// The co-holder exemption must not run backwards. "Geschäftsführer Anna
// Muster … Prokurist Bernd Beispiel" prints Bernd AFTER the Geschäftsführer
// label too, so a rule that only asks "is this contact after the label?" hands
// him Anna's title. Anna standing between the label and Bernd is what ends
// the list it heads.
//
// The claimed roles are identical here on purpose: a reply that gives
// everybody the same wrong role leaves no second role to detect, so the
// boundary cannot be read off the reply and has to come from the quote.
func TestALaterContactCannotTakeAnEarlierContactsTitle(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Geschaeftsfuehrer Anna Muster anna@acme.example Prokurist Bernd Beispiel bernd@acme.example")
	reply := `{"facts":[],"contacts":[
		{"n":"Bernd Beispiel","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer Anna Muster anna@acme.example Prokurist Bernd Beispiel","m":"bernd@acme.example","e":"s0"},
		{"n":"Anna Muster","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer Anna Muster","m":"anna@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	for _, p := range res.contacts {
		if p.Name == "Bernd Beispiel" {
			t.Fatalf("Bernd is Prokurist; Anna's title is not his to take: %+v", p)
		}
	}
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("the officer the label does head must survive: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Bernd Beispiel"] != dropNameRoleUnlinked {
		t.Fatalf("want %s, got %+v", dropNameRoleUnlinked, dropped)
	}
}

// The declaration is checked against the rest of the reply, so buying another
// contact's title costs a self-contradiction: to hand Bernd the
// "Geschaeftsfuehrer" label the reply must declare Anna Muster under it, and
// the same reply then cannot report her real role or Bernd's own Prokurist
// title.
//
// What this does NOT stop is a reply that mislabels Anna to match — declaring
// her AND reporting her as Geschaeftsfuehrer. That reply is internally
// consistent and the gate accepts Bernd. It is not reachable by a text rule:
// on the page, "Geschaeftsfuehrer Anna … Prokurist Bernd" and an officer run
// like "Geschaeftsfuehrer: Gans Vermaaten" are the same shape, and every
// separator tried (punctuation, company suffixes, passage distance, repeated
// words, quote length, companion order) accepted one only by refusing the
// other — costing Vermaaten, the officer this gate exists to keep. Closing it
// needs the model asked directly whether the page attributes the role, which
// is a second call this lane does not make today.
func TestDeclaringACompanionCostsAContradiction(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindImpressum, seedURL+"/impressum",
		"Geschaeftsfuehrer Anna Muster anna@acme.example Prokurist Bernd Beispiel bernd@acme.example")
	reply := `{"facts":[],"contacts":[
		{"n":"Bernd Beispiel","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer Anna Muster anna@acme.example Prokurist Bernd Beispiel","w":"Anna Muster","m":"bernd@acme.example","e":"s0"},
		{"n":"Anna Muster","r":"Geschaeftsfuehrer","q":"Geschaeftsfuehrer Anna Muster","m":"anna@acme.example","e":"s0"},
		{"n":"Bernd Beispiel","r":"Prokurist","q":"Prokurist Bernd Beispiel","m":"bernd@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	for _, p := range res.contacts {
		if p.Name == "Bernd Beispiel" && p.Role == "Geschaeftsfuehrer" {
			t.Fatalf("reporting Bernd's own title must sink the borrowed one: %+v", p)
		}
	}
	if reasons := dropReasons(dropped); reasons["Bernd Beispiel"] == "" {
		t.Fatalf("the borrowed-title claim must be recorded as dropped: %+v", dropped)
	}
}

// A TESTIMONIAL THAT PRINTS AN ADDRESS IS STILL A TESTIMONIAL.
//
// The published-email floor proves CONTACTABILITY, not affiliation. A wall that
// prints the quoted contact's own address clears it and still yields a lead
// filed as a contact at the quoting company — which their own job title
// disproves on the same line, and which then propagates into whatever the
// account page says.
func TestAQuotedCustomerWhoPrintsTheirOwnAddressIsStillNotALead(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindHome, seedURL,
		"What our clients say: Marc Costea, CEO at Qilin.Cloud, marc@qilin.example, calls it amazing. "+
			"Our founder Anna Muster runs the practice, anna@acme.example.")
	reply := `{"facts":[],"contacts":[
		{"n":"Marc Costea","r":"CEO","q":"Marc Costea, CEO at Qilin.Cloud","m":"marc@qilin.example","e":"s0"},
		{"n":"Anna Muster","r":"founder","q":"Our founder Anna Muster","m":"anna@acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("only the site's own contact may be proposed: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Marc Costea"] != dropEmailOffSiteDomain {
		t.Fatalf("the quoted customer must drop for the domain, not by luck: %+v", dropped)
	}
}

// AND THE SITE'S OWN CONTACTS ARE NOT DROPPED WITH THEM, across the subdomains a
// site actually uses: the comparison is registrable domains, which is the same
// "same site" test the crawler's own off-domain gate applies.
func TestAnAddressOnASubdomainOfTheSiteIsStillTheSiteS(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindTeam, "https://www.acme.example/team",
		"Anna Muster is our Chief Executive Officer, anna@mail.acme.example.")
	reply := `{"facts":[],"contacts":[
		{"n":"Anna Muster","r":"Chief Executive Officer","q":"Anna Muster is our Chief Executive Officer","m":"anna@mail.acme.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 1 || res.contacts[0].Name != "Anna Muster" {
		t.Fatalf("a www page and a mail subdomain are one site: %+v contacts=%+v", dropped, res.contacts)
	}
}

// THE COST OF THE RULE, stated as a test so it is a decision rather than a
// surprise: a member of staff who publishes a personal address becomes
// unproposable, and the drop census says which rule took them.
func TestAStaffMemberWithAPersonalAddressIsUnproposableAndSaysSo(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindTeam, seedURL+"/team",
		"Bernd Beispiel leads sales as Head of Sales, bernd.beispiel@gmail.example.")
	reply := `{"facts":[],"contacts":[
		{"n":"Bernd Beispiel","r":"Head of Sales","q":"Bernd Beispiel leads sales as Head of Sales","m":"bernd.beispiel@gmail.example","e":"s0"}]}`
	res, dropped := gatePageFacts(reply, page, menu, idx)
	if len(res.contacts) != 0 {
		t.Fatalf("a personal address cannot vouch for the affiliation: %+v", res.contacts)
	}
	if reasons := dropReasons(dropped); reasons["Bernd Beispiel"] != dropEmailOffSiteDomain {
		t.Fatalf("the drop must name the rule that took him: %+v", dropped)
	}
}

// AN ADDRESS THAT NAMES NOBODY IS NOT AN ADDRESS.
//
// A bare "@acme.example", or a run of words ending in one, carries the site's
// domain after the last @ and would vouch for the affiliation while naming
// nobody reachable — the proposal would ask a human to confirm a lead whose
// only contact detail cannot be sent to. So the address is parsed, not split.
func TestAnAddressWithNobodyInFrontOfItIsRefused(t *testing.T) {
	for name, address := range map[string]string{
		"no local part":    "@acme.example",
		"words then an at": "not an email@acme.example",
		"nothing at all":   "acme.example",
		"a trailing at":    "anna@",
		"two at signs":     "anna@muster@acme.example",
	} {
		t.Run(name, func(t *testing.T) {
			if addressOnSiteDomain(address, seedURL) {
				t.Errorf("%q vouched for the site's own domain while naming nobody reachable", address)
			}
		})
	}
}

// AND A REAL ONE ON THE SITE STILL PASSES, so the check above is not refusing
// everything.
func TestAnOrdinaryAddressOnTheSitePasses(t *testing.T) {
	if !addressOnSiteDomain("anna@acme.example", seedURL) {
		t.Error("the site's own address was refused, so the parse is rejecting more than malformed input")
	}
}

// THE DOMAIN IS WHAT FOLLOWS THE LAST @, because a quoted local part may
// contain one.
//
// Its own case rather than a row in the malformed table above: this address is
// perfectly well formed and names a reachable mailbox — at other.example. What
// refuses it is the site-domain rule, and a failure here means the domain was
// read from the wrong @ rather than that the address named nobody.
//
// mail.ParseAddress reads it as the single address `x@acme.example/@other.example`,
// so cutting at the FIRST @ hands "acme.example/@other.example" to a URL parse
// that reads its host as acme.example — an address on other.example vouching
// for an acme page, through the check that exists to stop exactly that.
func TestTheDomainIsReadFromTheLastAtInTheAddress(t *testing.T) {
	const address = `"x@acme.example/"@other.example`
	if addressOnSiteDomain(address, seedURL) {
		t.Errorf("%s vouched for the acme page: its domain is other.example, and reading it from "+
			"the first @ finds acme.example in the local part instead", address)
	}
	// And the same shape ON the site still passes, so the rule above is about
	// which @ is read rather than about refusing quoted local parts.
	if !addressOnSiteDomain(`"x@other.example/"@acme.example`, seedURL) {
		t.Error("a quoted local part on the site's own domain was refused; the rule is which @ is " +
			"read, not whether the local part is quoted")
	}
}

// The value that cost a whole read: `"Capital One — "`, a multi-value fact
// whose description the model left empty.
//
// It is not dropped and it is not a failure — it is an ordinary fact whose key
// the normalizer now derives from the same string the value is stored as. What
// this proves is that the pair AGREE, because the write refuses them when they
// do not and one refusal discarded twelve crawled pages and sixty good facts.
func TestAValueEndingOnTheSeparatorStillLandsAndKeysToItsName(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindHome, seedURL+"/customers",
		"Capital One is one of the banks we serve alongside other financial institutions.")
	reply := `{"facts":[{"f":"named_customer","v":"Capital One — ","e":"s0"}]}`

	res, dropped := gatePageFacts(reply, page, menu, idx)

	if len(res.facts) != 1 {
		t.Fatalf("the fact was dropped rather than landed: facts=%+v dropped=%+v", res.facts, dropped)
	}
	got := res.facts[0]
	if got.Value != "Capital One —" {
		t.Errorf("stored value = %q, want the trimmed value", got.Value)
	}
	// The assertion the failure was: the key the producer stores must be the
	// one the row check re-derives from the value beside it.
	if want := contacts.NormalizeFactValueKey(got.Value); got.ValueKey != want {
		t.Errorf("value_key = %q but the value %q normalizes to %q — the write refuses this fact, and "+
			"refusing one discards the whole read", got.ValueKey, got.Value, want)
	}
	if got.ValueKey != "capital one" {
		t.Errorf("value_key = %q, want %q — a value with an empty description names the same customer a "+
			"well-formed re-read describes", got.ValueKey, "capital one")
	}
}

// And the class, not just the case: a fact the accept path would refuse is
// dropped where it costs one fact, with its reason, and the good ones beside it
// still land.
//
// validDeepReadFact returns on its first bad fact and the accept propagates it,
// so before this a single unusable value cost the whole read — and `internal`
// failures are not retried, so the company simply stayed unenriched.
func TestAnUnusableFactCostsOneFactAndNotTheRead(t *testing.T) {
	page, menu, idx := pageFixture(companiesapi.SiteReadPageKindServices, seedURL+"/services",
		"Cloud Cost Audit\nA line-by-line review of cloud spend.\nDatabase Tuning\nIndex and query work.")
	// The second names a field the vocabulary carries, is cited, and is still
	// unusable: an evidence snippet of whitespace is what validDeepReadFact
	// refuses, and it must not take the first one with it.
	reply := `{"facts":[
		{"f":"service","v":"Cloud Cost Audit — line-by-line review","e":"s0"},
		{"f":"service","v":"Database Tuning — index and query work","e":"   "}]}`

	res, dropped := gatePageFacts(reply, page, menu, idx)

	if len(res.facts) != 1 || factName(res.facts[0].Value) != "Cloud Cost Audit" {
		t.Fatalf("the usable fact did not survive beside the unusable one: %+v", res.facts)
	}
	if len(dropped) == 0 {
		t.Fatal("the unusable fact was dropped without a breadcrumb — an omission nothing records is " +
			"indistinguishable from a fact the model never returned")
	}
}
