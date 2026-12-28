// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companybrief

// The rules that decide what a reader is shown, none of which need a
// database:
//
//   - the cache key changes when the ACCOUNT changes, and when the reader
//     changes, because a brief written for one reader is not true for
//     another;
//   - a sentence citing a record the input never carried is dropped, since
//     the citation is the only thing making the sentence checkable;
//   - a lane that fails produces the floor, not an error.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/compose/company360"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// briefCompanyID is the account every fixture here is about.
const briefCompanyID = "33333333-3333-4333-8333-333333333333"

func inputFixture() Input {
	return Input{
		ID: briefCompanyID, Name: "Brandt Automotive GmbH", Industry: "Automotive",
		Strength: 41, ContactCount: 2,
		OpenDeals: []DealIn{{
			ID: "11111111-1111-4111-8111-111111111111", Name: "Fleet retrofit",
			Stage: "Proposal", AmountMinor: 4_800_000, Currency: "EUR", Stalled: true,
		}},
		Recent: []ActIn{{
			ID: "22222222-2222-4222-8222-222222222222", Kind: "email",
			Subject: "Re: proposal", At: "2026-07-10T09:00:00Z",
		}},
		LastContact: &ActIn{
			ID: "22222222-2222-4222-8222-222222222222", Kind: "email",
			Subject: "Re: proposal", At: "2026-07-10T09:00:00Z",
		},
	}
}

func TestFingerprintTracksTheAccountNotTheRecordVersion(t *testing.T) {
	base := inputFixture()
	first, err := Fingerprint(base, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	again, err := Fingerprint(inputFixture(), "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if first != again {
		t.Error("the same account fingerprints differently twice — the cache would never hit")
	}

	// A deal moving stage touches no company row, which is exactly why
	// the key is the input rather than that row's version.
	moved := inputFixture()
	moved.OpenDeals[0].Stage = "Negotiation"
	changed, err := Fingerprint(moved, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if changed == first {
		t.Error("a deal changing stage left the fingerprint alone — the cached brief would describe the old pipeline")
	}

	// An open task's due date rides the fingerprint, so the answer that names
	// it is rewritten when it moves. It is also what proves the cache turns
	// over across the shape change that added the field: the same three tasks
	// hash differently once they carry their dates, so no reader is served an
	// answer written before the writer knew them.
	undated := inputFixture()
	undated.OpenTasks = []TaskIn{{ID: "77777777-7777-4777-8777-777777777777", Name: "Send the paperwork"}}
	dated := inputFixture()
	dated.OpenTasks = []TaskIn{{
		ID: "77777777-7777-4777-8777-777777777777", Name: "Send the paperwork",
		Due: "2026-07-21T09:00:00Z",
	}}
	withoutDue, err := Fingerprint(undated, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	withDue, err := Fingerprint(dated, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if withoutDue == withDue {
		t.Error("a task's due date left the fingerprint alone — the cached answer would name no date")
	}

	// Re-pointing the lane rewrites briefs rather than leaving text
	// attributed to a model that no longer writes it.
	rebound, err := Fingerprint(base, "routing-2", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if rebound == first {
		t.Error("re-pointing the model lane left the fingerprint alone")
	}
}

// Two readers of the same account with different grants must never share a
// cached brief: what one may read, the other may not.
func TestFingerprintSeparatesReadersWithDifferentGrants(t *testing.T) {
	full := inputFixture()
	restricted := inputFixture()
	restricted.OpenDeals = nil
	restricted.SectionsOmitted = []string{"deals"}

	a, err := Fingerprint(full, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	b, err := Fingerprint(restricted, "routing-1", string(textlang.English))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if a == b {
		t.Error("a reader who cannot see the deals shares a cache key with one who can")
	}
}

func TestParseBriefDropsSentencesCitingRecordsTheInputNeverCarried(t *testing.T) {
	in := inputFixture()
	reply := `{"sentences":[
	  {"text":"The retrofit deal has stalled.","evidence":[{"entity_type":"deal","entity_id":"11111111-1111-4111-8111-111111111111"}]},
	  {"text":"They are close to signing.","evidence":[{"entity_type":"deal","entity_id":"99999999-9999-4999-8999-999999999999"}]}
	]}`
	kept, err := parseCitedBrief(reply, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want only the grounded one", len(kept))
	}
	if !strings.Contains(kept[0].Text, "stalled") {
		t.Errorf("kept the wrong sentence: %q", kept[0].Text)
	}
}

// Some models wrap JSON in a ```json fence. Every other model-reply parser in
// the tree reduces through ai.Unfence first; this one must too, or a provider
// that fences loses the whole model lane to the deterministic floor and the
// reader never learns why.
func TestParseBriefReadsAFencedReply(t *testing.T) {
	in := inputFixture()
	fenced := "```json\n" +
		`{"sentences":[{"text":"The retrofit deal has stalled.","evidence":[{"entity_type":"deal","entity_id":"11111111-1111-4111-8111-111111111111"}]}]}` +
		"\n```"

	kept, err := parseCitedBrief(fenced, in)
	if err != nil {
		t.Fatalf("a fenced reply must parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want the one grounded sentence", len(kept))
	}
	if !strings.Contains(kept[0].Text, "stalled") {
		t.Errorf("kept the wrong sentence: %q", kept[0].Text)
	}
}

// The account itself is always citable: it is the record the brief is about.
func TestParseBriefKeepsASentenceCitingTheAccount(t *testing.T) {
	kept, err := parseCitedBrief(
		`{"sentences":[{"text":"An automotive supplier.","evidence":[{"entity_type":"company","entity_id":"`+briefCompanyID+`"}]}]}`, inputFixture())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want the one about the account", len(kept))
	}
}

// A record id in the prose is developer output, whatever the sentence says
// around it, and the whole sentence goes: the id sits mid-clause, so cutting it
// out leaves grammar the reader has to decode. The grounded sentence beside it
// survives, which is what makes this a filter rather than a kill switch.
func TestParseBriefDropsASentenceThatSpellsAnIDAtTheReader(t *testing.T) {
	in := inputFixture()
	dealID := in.OpenDeals[0].ID
	kept, err := parseCitedBrief(`{"sentences":[
	  {"text":"The retrofit deal (ID: `+dealID+`) has stalled.","evidence":[{"entity_type":"deal","entity_id":"`+dealID+`"}]},
	  {"text":"The retrofit deal has stalled.","evidence":[{"entity_type":"deal","entity_id":"`+dealID+`"}]}
	]}`, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want only the one written for a reader: %+v", len(kept), kept)
	}
	if strings.Contains(kept[0].Text, dealID) {
		t.Errorf("the surviving sentence spells the id: %q", kept[0].Text)
	}
}

// The same record cited twice renders as two identical chips that go to the
// same place. They collapse to one, in the order the reply cited them, so the
// citation the sentence leads with stays the one the reader sees first.
func TestParseBriefCollapsesRepeatedCitations(t *testing.T) {
	in := inputFixture()
	dealID, actID := in.OpenDeals[0].ID, in.Recent[0].ID
	kept, err := parseCitedBrief(`{"sentences":[{"text":"The retrofit stalled after the last mail.","evidence":[
	  {"entity_type":"deal","entity_id":"`+dealID+`"},
	  {"entity_type":"activity","entity_id":"`+actID+`"},
	  {"entity_type":"deal","entity_id":"`+dealID+`"}]}]}`, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want the one grounded sentence", len(kept))
	}
	want := []Evidence{
		{EntityType: citeDeal, EntityID: dealID},
		{EntityType: citeActivity, EntityID: actID},
	}
	if !slices.Equal(kept[0].Evidence, want) {
		t.Errorf("evidence = %+v, want the two distinct records in the order cited: %+v", kept[0].Evidence, want)
	}
}

type failingLane struct{}

func (failingLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{}, errors.New("budget exhausted")
}

// scriptedLane answers with whatever the case wrote for it.
type scriptedLane struct{ reply string }

func (l *scriptedLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: l.reply}, nil
}

type nonsenseLane struct{}

func (nonsenseLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: "I'm afraid I can't do that."}, nil
}

func TestWriteFallsBackRatherThanFailing(t *testing.T) {
	in := inputFixture()
	companyID := briefCompanyID

	for name, lane := range map[string]Completer{
		"no lane configured":   nil,
		"lane over budget":     failingLane{},
		"lane answering prose": nonsenseLane{},
	} {
		t.Run(name, func(t *testing.T) {
			sections, by, laneFailed := Write(context.Background(), lane, companyID, in, string(textlang.English))
			if laneFailed != (lane != nil) {
				t.Errorf("laneFailed = %v; only a configured lane that failed may keep its floor out of the cache", laneFailed)
			}
			if by != "deterministic" {
				t.Errorf("generated_by = %q, want deterministic — the reader must know which wrote it", by)
			}
			if len(sections) == 0 || len(sections[0].Sentences) == 0 {
				t.Fatal("no sections: the floor must always produce a brief")
			}
			// The floor cites too, so the card behaves identically either way.
			if len(sections[0].Sentences[0].Evidence) == 0 {
				t.Error("a deterministic sentence carries no evidence")
			}
		})
	}
}

// The deterministic floor states what is on the page and nothing else — no
// inferred cause, no suggested next move.
func TestDeterministicNamesTheStalledDealAndTheLastTouch(t *testing.T) {
	sentences := Deterministic(briefCompanyID, inputFixture(), "en")
	var all strings.Builder
	for _, sentence := range sentences {
		all.WriteString(sentence.Text)
		all.WriteString(" ")
	}
	text := all.String()
	if !strings.Contains(text, "Fleet retrofit") {
		t.Errorf("the stalled deal is not named: %q", text)
	}
	if !strings.Contains(text, "Re: proposal") {
		t.Errorf("the last contact is not named: %q", text)
	}
	if !strings.Contains(text, "41") || !strings.Contains(text, "2 known contact") {
		t.Errorf("the score is reported without the contact count it was taken over: %q", text)
	}
}

// A reply citing SOME company is not a reply citing THIS one: an id the
// reader never saw would render as a link into a record their scope may hide.
func TestParseBriefRefusesACitationToAnotherAccount(t *testing.T) {
	kept, err := parseCitedBrief(
		`{"sentences":[{"text":"A promising account.","evidence":[{"entity_type":"company","entity_id":"44444444-4444-4444-8444-444444444444"}]}]}`, inputFixture())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept a sentence citing a different account: %+v", kept)
	}
}

// A citation is a TYPE and an id, and both must match. Keying on the id alone
// accepted a real deal id cited as a contact, which routes the reader to the
// wrong screen — or to a record of a kind they were never shown.
func TestParseBriefRefusesARealIDUnderTheWrongType(t *testing.T) {
	in := inputFixture()
	dealID := in.OpenDeals[0].ID
	kept, err := parseCitedBrief(
		`{"sentences":[{"text":"Dana is the champion.","evidence":[{"entity_type":"contact","entity_id":"`+dealID+`"}]}]}`, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept a sentence citing a deal id as a contact: %+v", kept)
	}
}

// One invented citation drops the WHOLE sentence. A sentence resting partly
// on a record that does not exist is not made checkable by the half that
// does — keeping it with the good citation attached would present it as
// checked when it is not.
func TestParseBriefDropsASentenceWithAnyUngroundedCitation(t *testing.T) {
	in := inputFixture()
	kept, err := parseCitedBrief(
		`{"sentences":[{"text":"The retrofit stalled after the buyer left.","evidence":[
		  {"entity_type":"deal","entity_id":"`+in.OpenDeals[0].ID+`"},
		  {"entity_type":"contact","entity_id":"55555555-5555-4555-8555-555555555555"}]}]}`, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept a sentence resting on a record that does not exist: %+v", kept)
	}
}

// A contact or an open task can be written about, so both must be citable —
// the prompt invites a contact citation, and an input that could not ground one
// meant the sentence was silently dropped and the reader lost a true fact.
func TestParseBriefGroundsContactsAndTasks(t *testing.T) {
	in := inputFixture()
	in.Contacts = []NamedIn{{ID: "66666666-6666-4666-8666-666666666666", Name: "Dana Buyer"}}
	in.OpenTasks = []TaskIn{{ID: "77777777-7777-4777-8777-777777777777", Name: "Send the paperwork"}}

	kept, err := parseCitedBrief(
		`{"sentences":[
		  {"text":"Dana Buyer is your contact.","evidence":[{"entity_type":"contact","entity_id":"`+in.Contacts[0].ID+`"}]},
		  {"text":"One task is open.","evidence":[{"entity_type":"activity","entity_id":"`+in.OpenTasks[0].ID+`"}]}]}`, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 2 {
		t.Errorf("kept %d sentences, want both the contact and the task grounded", len(kept))
	}
}

// The brief answers two questions, in this order: where we stand with this
// account, and what the company is. The second half exists because the
// company page's profile card — sixteen scraped fields, every value a
// paragraph — is not something a rep reads before a call.

func TestDeterministicClosesWithWhatTheCompanyIs(t *testing.T) {
	in := Input{
		Name: "ScaleCommerce",
		Profile: []ProfileIn{
			{Field: "offer_summary", Value: "Managed hosting for e-commerce"},
			{Field: "icp", Value: "Shop operators and agencies"},
		},
	}
	sentences := Deterministic("company-1", in, "en")
	if len(sentences) < 3 {
		t.Fatalf("sentences = %+v, want the identity line plus both profile lines", sentences)
	}
	last := sentences[len(sentences)-2:]
	if !strings.Contains(last[0].Text, "Managed hosting for e-commerce") {
		t.Errorf("first profile line = %q, want the stored statement verbatim", last[0].Text)
	}
	if !strings.Contains(last[1].Text, "Shop operators and agencies") {
		t.Errorf("second profile line = %q, want the stored statement verbatim", last[1].Text)
	}
	// The company half is about the company, so it cites the company.
	for _, sentence := range last {
		if len(sentence.Evidence) != 1 || sentence.Evidence[0].EntityType != citeCompany {
			t.Errorf("profile line %q cites %+v, want the company", sentence.Text, sentence.Evidence)
		}
	}
}

// A profile the page has not gathered yet is not a gap to apologize for.
func TestDeterministicSaysNothingAboutACompanyItKnowsNothingAbout(t *testing.T) {
	for _, sentence := range Deterministic("company-1", Input{Name: "Acme"}, "en") {
		for _, label := range floor.ProfileLabels {
			if strings.Contains(sentence.Text, label.In(textlang.English)) {
				t.Errorf("sentence %q talks about the company with no profile to talk from", sentence.Text)
			}
		}
	}
}

// Eight statements is the profile card, which the reader can open underneath.
func TestDeterministicKeepsTheCompanyHalfShort(t *testing.T) {
	in := Input{Name: "Acme"}
	for _, field := range briefProfileFields {
		in.Profile = append(in.Profile, ProfileIn{Field: field, Value: "something about " + field})
	}
	var profileLines int
	for _, sentence := range Deterministic("company-1", in, "en") {
		if strings.HasPrefix(sentence.Text, "What ") ||
			strings.HasPrefix(sentence.Text, "Who ") ||
			strings.HasPrefix(sentence.Text, "How ") {
			profileLines++
		}
	}
	if profileLines > deterministicProfileLines {
		t.Errorf("profile lines = %d, want at most %d", profileLines, deterministicProfileLines)
	}
}

func TestFoldProfileTakesAFixedOrderAndDropsTheEmpty(t *testing.T) {
	var in Input
	in.foldProfile([]companiesapi.CompanyProfileField{
		{Field: "icp", Value: "Agencies"},
		{Field: "offer_summary", Value: "Hosting"},
		{Field: "usp", Value: "   "},
		// Not in the brief's subset: registry detail describes a legal
		// entity, not a business.
		{Field: "register_vat", Value: "DE123"},
	})
	if len(in.Profile) != 2 {
		t.Fatalf("profile = %+v, want the two business statements only", in.Profile)
	}
	// Fixed order, so the same account fingerprints the same way whatever
	// order the store returned its rows in.
	if in.Profile[0].Field != "offer_summary" || in.Profile[1].Field != "icp" {
		t.Errorf("profile order = %+v, want offer_summary then icp", in.Profile)
	}
}

func TestFoldProfileBoundsOneStatement(t *testing.T) {
	var in Input
	in.foldProfile([]companiesapi.CompanyProfileField{
		{Field: "offer_summary", Value: strings.Repeat("x", briefProfileValueMax*3)},
	})
	value := in.Profile[0].Value
	if got := utf8.RuneCountInString(value); got != briefProfileValueMax {
		t.Errorf("value = %d characters, want it bounded to %d", got, briefProfileValueMax)
	}
	// A cut statement says so, or it reads as an approved sentence that
	// happens to stop mid-thought.
	if !strings.HasSuffix(value, "…") {
		t.Errorf("value = %q, want the cut marked", value[len(value)-10:])
	}
}

// The model writes the relationship half; the company half is quoted from
// statements a human already accepted. Putting curated prose through a model
// buys nothing and risks a paraphrase nobody checked — so both writers close
// with the SAME sentences, and certification stays valid because the prompt
// never changed.
func TestModelBriefKeepsWhatItGroundsAndDropsWhatItDoesNot(t *testing.T) {
	in := inputFixture()
	in.Profile = []ProfileIn{{Field: "offer_summary", Value: "Managed hosting"}}
	lane := &scriptedLane{reply: cited(in, `{"sections":[
		{"kind":"snapshot","sentences":[
			{"text":"They sell managed hosting.","evidence":[{"entity_type":"company","entity_id":"`+briefCompanyID+`"}]}]},
		{"kind":"fit","sentences":[
			{"text":"Their hosting base is who we sell to.","nature":"assessment","evidence":[{"entity_type":"company","entity_id":"`+briefCompanyID+`"}]}]},
		{"kind":"snapshot","sentences":[
			{"text":"This account is a poor fit.","nature":"assessment","evidence":[{"entity_type":"company","entity_id":"`+briefCompanyID+`"}]}]}
	]}`)}

	written, by, laneFailed := Write(context.Background(), lane, briefCompanyID, in, string(textlang.English))
	if laneFailed {
		t.Fatal("a lane that answered was reported as failed")
	}
	if by != commonapi.WrittenByModel {
		t.Fatalf("generated_by = %q, want the model path", by)
	}
	byKind := map[string][]Sentence{}
	for _, section := range written {
		byKind[section.Kind] = section.Sentences
	}
	if len(byKind["snapshot"]) != 1 {
		t.Errorf("snapshot = %+v, want the one grounded FACT", byKind["snapshot"])
	}
	// An assessment in `snapshot` is dropped: that section says what the
	// company IS, and a judgment there would read as a stored fact.
	for _, sentence := range byKind["snapshot"] {
		if sentence.Nature != "fact" {
			t.Errorf("snapshot carries a %q sentence: %q", sentence.Nature, sentence.Text)
		}
	}
	if len(byKind["fit"]) != 1 || byKind["fit"][0].Nature != "assessment" {
		t.Errorf("fit = %+v, want the labelled assessment", byKind["fit"])
	}
	// Sections come back in reading order whatever order the model sent them.
	if written[0].Kind != "snapshot" || written[1].Kind != "fit" {
		t.Errorf("section order = %v, want snapshot then fit",
			[]string{written[0].Kind, written[1].Kind})
	}
}

// The two prompts want opposite things from the curated company prose, and the
// difference is what each is allowed to do.
//
// ASK restates facts and never judges, so the approved wording is quoted
// verbatim after the model runs rather than sent to it — a paraphrase nobody
// checked is worth less than the sentence a human already accepted.
//
// The BRIEF assesses. A fit assessment cannot be written without knowing what
// the company sells, so it receives the profile; what keeps that honest is the
// nature label on the sentence, not withholding the text.
func TestTheBriefReadsTheCompanyProfileAndAskDoesNot(t *testing.T) {
	in := inputFixture()
	in.Profile = []ProfileIn{{Field: "offer_summary", Value: "Managed hosting for shops"}}

	brief := BriefRequest(in, string(textlang.English)).Messages[0].Content
	if !strings.Contains(brief, "Managed hosting for shops") {
		t.Errorf("the brief cannot assess fit without the profile:\n%s", brief)
	}
	if !strings.Contains(brief, in.Name) {
		t.Errorf("the brief request lost the account itself:\n%s", brief)
	}

	ask := AskRequest(companiesapi.CompanyQuestionWhatsOpen, in, string(textlang.English)).Messages[0].Content
	if strings.Contains(ask, "Managed hosting for shops") {
		t.Errorf("Ask carries the approved company prose it should quote instead:\n%s", ask)
	}

	// And the caller's own copy is untouched either way.
	if len(in.Profile) != 1 {
		t.Errorf("building a request mutated its caller's input: %+v", in.Profile)
	}
}

func TestFoldProfileCutsAtACharacterNotAByte(t *testing.T) {
	// German prose: 400 bytes lands mid-umlaut, and a byte cut leaves a broken
	// sequence that reaches the reader as the replacement character.
	var in Input
	in.foldProfile([]companiesapi.CompanyProfileField{
		{Field: "offer_summary", Value: strings.Repeat("ä", briefProfileValueMax*2)},
	})
	value := in.Profile[0].Value
	if !utf8.ValidString(value) {
		t.Fatalf("value is not valid UTF-8: %q", value)
	}
	if got := utf8.RuneCountInString(value); got != briefProfileValueMax {
		t.Errorf("value = %d characters, want it bounded to %d", got, briefProfileValueMax)
	}
}

func TestQuotedCompanyLinesKeepTheAuthorsOwnTerminator(t *testing.T) {
	in := inputFixture()
	in.Profile = []ProfileIn{
		{Field: "offer_summary", Value: "Wer braucht das?"},
		{Field: "icp", Value: "Mittelstand"},
	}
	lines := profileLines(in, accountEvidence(briefCompanyID), companyPhrasesFor("en"))
	if len(lines) != 2 {
		t.Fatalf("lines = %+v, want both statements", lines)
	}
	if !strings.HasSuffix(lines[0].Text, "?") {
		t.Errorf("line = %q, want the approved question mark kept", lines[0].Text)
	}
	if !strings.HasSuffix(lines[1].Text, ".") {
		t.Errorf("line = %q, want a full stop added where the value had none", lines[1].Text)
	}
}

type fixedAssembler struct{ view companiesapi.Company360 }

func (f fixedAssembler) AssembleScoped(context.Context, ids.CompanyID, company360.AssembleOptions) (companiesapi.Company360, error) {
	return f.view, nil
}

type failingProfile struct{ err error }

func (f failingProfile) ListCompanyProfileFields(context.Context, ids.CompanyID) ([]companiesapi.CompanyProfileField, error) {
	return nil, f.err
}

// A profile read that BREAKS is not the same as a company with nothing on
// file. Treating them alike wrote a brief silently missing its second half and
// cached it, so the next reader saw the same gap with nothing to say it had
// ever been there.
func TestAssembleFailsRatherThanCachingABriefThatLostItsCompanyHalf(t *testing.T) {
	boom := errors.New("connection reset")
	s := &Service{
		view:    fixedAssembler{view: companiesapi.Company360{}},
		profile: failingProfile{err: boom},
	}
	if _, _, err := s.assemble(context.Background(), ids.CompanyID{}, true, nil, "en"); !errors.Is(err, boom) {
		t.Fatalf("assemble err = %v, want the profile read's own failure", err)
	}
	// A prepared question never reads it, so a broken profile store must not
	// take the three answers down with the brief.
	if _, _, err := s.assemble(context.Background(), ids.CompanyID{}, false, nil, "en"); err != nil {
		t.Fatalf("assemble without the profile = %v, want it not to read the store at all", err)
	}
}

// A citation is a POINTER, and until now that was all the filter checked. A
// sentence naming a date, a discount or a currency the cited row does not carry
// passed as checked — which is what an instruction embedded in captured mail
// text, or a plain hallucination, produces.
func TestParseBriefDropsASentenceWhoseFactsTheCitedRecordDoesNotCarry(t *testing.T) {
	in := inputFixture()
	activity := `[{"entity_type":"activity","entity_id":"22222222-2222-4222-8222-222222222222"}]`
	reply := `{"sentences":[
	  {"text":"They wrote back on 10 July and nobody has replied since.","evidence":` + activity + `},
	  {"text":"They asked for the proposal again on 3 September.","evidence":` + activity + `},
	  {"text":"They are holding out for 40% off.","evidence":` + activity + `}
	]}`
	kept, err := parseCitedBrief(reply, in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentences, want only the one whose date the activity carries: %v", len(kept), kept)
	}
	// The reading — nobody has replied since — is the sentence's own and is not
	// checked. Only the date is, and the cited row carries it.
	if !strings.Contains(kept[0].Text, "10 July") {
		t.Errorf("kept %q, want the sentence whose date is in the row it cites", kept[0].Text)
	}
}

func TestAMoveWrittenAsAPromiseIsRefusedWithoutSpendingTheAdviceBudget(t *testing.T) {
	move := func(text string) string {
		return `{"text":"` + text + `","nature":"recommendation","evidence":[{"entity_type":"company","entity_id":"` + briefCompanyID + `"}]}`
	}
	promises := []string{
		"I'll send the retrofit proposal for signature once legal completes its review.",
		"We’ll book the follow-up call.",
	}
	var moves []string
	for i := range maxRecommendations {
		moves = append(moves, move(promises[i%len(promises)]))
	}
	moves = append(moves, move("Send them the retrofit proposal for signature once legal finishes its review."))
	sections, err := parseCitedSections(`{"sections":[{"kind":"next_step","sentences":[`+strings.Join(moves, ",")+`]}]}`,
		briefCompanyID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBriefSections: %v", err)
	}
	if len(sections) != 1 || len(sections[0].Sentences) != 1 ||
		sections[0].Sentences[0].Text != "Send them the retrofit proposal for signature once legal finishes its review." {
		t.Fatalf("kept %+v, want only the move addressed to the reader", sections)
	}
}

// The brief request sends the shape ParseBriefSections reads, and that shape admits a reply it keeps.
func TestTheBriefRequestSendsTheShapeItsParserReads(t *testing.T) {
	in := inputFixture()
	req := BriefRequest(in, string(textlang.English))
	if len(req.ResponseSchema) == 0 {
		t.Fatal("the brief request carries no response schema, so a decoder may write any shape")
	}
	good := `{"sections":[{"kind":"health","sentences":[{"text":"The retrofit deal has stalled.","nature":"fact",` +
		`"evidence":[{"entity_type":"deal","entity_id":"d1"}]}]}]}`
	if kept, err := ParseBriefSections(good, briefCompanyID, in); err != nil || len(kept) != 1 {
		t.Fatalf("the parser kept %d sections of the well-formed reply (%v), want 1", len(kept), err)
	}
	if err := schema.ValidateJSON(req.ResponseSchema, good); err != nil {
		t.Errorf("the schema refuses a reply the parser keeps: %v", err)
	}
	fact := strings.Replace(good, `"entity_type":"deal"`, `"entity_type":"fact"`, 1)
	if err := schema.ValidateJSON(req.ResponseSchema, fact); err == nil {
		t.Error("the schema admits a fact citation, which the brief's input never carries to ground")
	}
}
