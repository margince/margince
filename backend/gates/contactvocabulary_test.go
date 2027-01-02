// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H1

//go:build !integration

package gates

// The record is called a contact, and its retired name fails here.
//
// The screen half was done first and stopped at the last layer a reader can
// see: the browser said `#/contacts/:id` and the request it fired said
// `GET /people/{id}`, the table was `person`, the public events were
// `person.created`, and the search DSL had a third spelling again in `persons`.
// Nothing failed, because nothing was looking — which is why the fix is a test
// and not a sweep. frontend/src/i18n/record-noun.test.ts holds the copy in both
// directions and had no counterpart below it; this is that counterpart.
//
// WHAT THIS DOES NOT COVER, said rather than left to be assumed. The word
// `contact` itself, which this tree already used for three other things before
// the rename — a `graph_contact_edge`, a `company_fact` whose field is
// `contact_email`, a lead that has been
// `contacted`. Telling a NEW second spelling of the record apart from those is
// judgement per occurrence, so this test does not pretend to: it refuses the
// retired word and says nothing about the new one.
//
// The corpus comes from the index, so a new file is in scope automatically and
// an untracked scratch file is not. The walk is a row of
// TestEachRecordIsCalledByItsName (companyvocabulary_test.go); this file holds
// the word, its exemptions and its planted cases.

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// theRetiredWord matches the record's former names. `person` and `people`
// only — `persons`, the search DSL's third spelling, is `person` with a
// suffix and needs no arm of its own.
var theRetiredWord = regexp.MustCompile(`(?i)person|people`)

// notThisRecord is the words that merely spell those letters. Some are a mask,
// an adjective, a payroll noun or the German for persons. Others are a forgery,
// a job title, the law's natural and legal persons, and the word for being
// physically present. They are removed before the match rather than waived per site,
// because they are a property of the language and not of any one file.
//
// Each is a STEM and not a next-character rule, which is the case this test was
// written without. A lowercase run has no boundary in it: `personname.go` and
// `personaccess.tsx` are the record, and a predicate that read "person followed
// by a or n" protected the record's own file names from it and reported a clean
// tree over a planted one.
var notThisRecord = regexp.MustCompile(
	`(?i)personal\w*|personnel\w*|personas?(?:[^a-z]|$)|personen\w*` +
		`|impersonat\w*|salespe(?:rson|ople)\w*` +
		// The law's two kinds of addressee, as the ePrivacy Directive and its
		// national acts name them.
		`|(?:natural|legal) persons?(?:'s)?` +
		// Physically present. The separator decides how far this reaches:
		// `in_person` and `InPerson` are one name, so nothing after them
		// matters, while a prose "in person" ends where the word ends — "it
		// lands in person_social" names a table and "we met in person" does not.
		`|[Ii][Nn][_-][Pp]erson\w*|[Ii]n[Pp]erson\w*` +
		`|(?:^|[^A-Za-z])[Ii][Nn] [Pp]erson(?:[^A-Za-z0-9_]|$)`)

// humanSense is the sentences where the catalog says the word about a HUMAN
// BEING rather than about this record — a colleague, a sender, an attendee,
// somebody with a seat here.
//
// DERIVED from the catalogs rather than listed, because they already have an
// owner. frontend/src/testing/record-noun.fixtures.ts names every such key, per
// locale, with the reason the word stays. record-noun.test.ts holds each from
// both sides. A second copy here would be a second answer to one question,
// and the one that went stale would be this one.
//
// Only a value of ten characters or more, and only as far as its first
// placeholder: `People` and `Person` are labels short enough to appear as
// ordinary words anywhere, and stripping them would take the gate's subject
// with them.
var humanSense = sync.OnceValue(humanSenseSentences)

// quotedSentence is one of those sentences, ready to be found in any letter
// case. A label the screen sets in sentence case is still the same sentence
// when a comment quotes it mid-prose or a test queries it with /…/i, and an
// exemption that read case exactly went stale the moment a catalog value was
// recapitalised — every quote of it in the tree turned into a finding about a
// word it does not use.
type quotedSentence struct {
	lower    string
	anyCase  *regexp.Regexp
	anchored bool
}

// humanSenseQuoted keeps humanSense's longest-first order.
//
// One small pattern per sentence, run only on a line that already contains the
// sentence, and never one case-folding alternation over every line: the census
// reads the whole tree, and that alternation cost it minutes where the exact
// match had cost it seconds.
var humanSenseQuoted = sync.OnceValue(func() []quotedSentence {
	sentences := humanSense()
	out := make([]quotedSentence, len(sentences))
	for i, sentence := range sentences {
		lower := strings.ToLower(sentence)
		out[i] = quotedSentence{
			lower:    lower,
			anyCase:  regexp.MustCompile(`(?i)` + regexp.QuoteMeta(sentence)),
			anchored: strings.Contains(lower, "person") || strings.Contains(lower, "people"),
		}
	}
	return out
})

func humanSenseSentences() []string {
	entry := regexp.MustCompile(`(?m)^\s*"(?:[^"\\]|\\.)+":\s*"((?:[^"\\]|\\.)*)",\s*$`)
	seen := map[string]bool{}
	for _, locale := range []string{"en", "de", "vi"} {
		body, err := gatekit.ReadText(filepath.Join( // #nosec G304 -- a fixed catalog name
			repoRoot, "frontend", "src", "i18n", locale+".ts"))
		if err != nil {
			continue
		}
		for _, m := range entry.FindAllStringSubmatch(body, -1) {
			value, _, _ := strings.Cut(m[1], "{")
			value = strings.TrimSpace(value)
			if len(value) >= 10 && namesTheRetiredWord(value) {
				seen[value] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for value := range seen {
		out = append(out, value)
	}
	// Longest first, so a sentence that contains a shorter one is taken whole.
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// frozenCriteria is the judge questions a recorded verdict has already
// answered, which this rename is not free to reword.
//
// A verdict under e2e/llm/testdata/judge is filed under sha256(criterion +
// answer), so a criterion reworded by one word MISSES its recording and the
// checker refuses to run rather than replay a verdict about a question nobody
// asked — the direction e2e/llm/judge.py deliberately fails in. Re-asking one
// costs a real model call, which the Makefile keeps opt-in because it costs
// money. The sibling rename settled the same point by touching no criterion at
// all; this says why in a form that fails.
//
// DERIVED from the verdict corpus and not listed, so re-recording a verdict
// narrows this by itself. The recorded criterion is the WHOLE of what is
// frozen: a scenario's own comments are not, and stay in scope. A corpus this
// cannot read yields nothing and makes the census louder, never quieter, which
// is the only direction an exemption may fail in.
var frozenCriteria = sync.OnceValue(recordedCriteria)

func recordedCriteria() []string {
	dir := filepath.Join(repoRoot, "e2e", "llm", "testdata", "judge")
	entries, err := gatekit.ReadDir(dir)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		body, err := gatekit.ReadFile(filepath.Join(dir, entry.Name())) // #nosec G304 -- a corpus this test owns
		if err != nil {
			continue
		}
		var recorded struct {
			Criterion string `json:"criterion"`
		}
		if json.Unmarshal(body, &recorded) != nil {
			continue
		}
		if namesTheRetiredWord(recorded.Criterion) {
			seen[recorded.Criterion] = true
		}
	}
	out := make([]string, 0, len(seen))
	for criterion := range seen {
		out = append(out, criterion)
	}
	sort.Strings(out)
	return out
}

// retired names a path and says why the word is right there. The reason is the
// point: a waiver nobody had to justify is how a second spelling survives
// review for a year.
var retired = gatekit.Waive(map[string]string{
	"backend/internal/compose/ownerprompts.go":                              "the mail prompt distinguishes first-person commitments from quoted words",
	"docs/reference/ai-prompts.json":                                        "the prompt catalog quotes the language of a mail decision",
	"docs/reference/ai-prompts.md":                                          "the prompt catalog quotes the language of a mail decision",
	"backend/gates/productiongrant_test.go":                                 "people and persons describe licensed seats in deliberately withdrawn grant wording, never contact records",
	"backend/internal/compose/meetingbrief/coachingcopy.go":                 "German human-role wording names the sales colleague and accountable actor, not the contact record type",
	"backend/internal/compose/meetingbrief/objectivecopy.go":                "German human-role wording names the responsible colleague or buying role, not the contact record type",
	"backend/internal/compose/metriccopy/metriccopy.go":                     "German human-role wording names the responsible colleague or buying role, not the contact record type",
	"backend/internal/compose/metriccopy/labels.go":                         "German human-role wording names the responsible colleague or buying role, not the contact record type",
	"frontend/src/components/messenger":                                     "People names provider participants and internal colleagues in a private conversation, never the CRM Contact type",
	"backend/internal/modules/contacts/leadtitle.go":                        "chairperson is a job title a lead can hold, never a contact record",
	"backend/internal/modules/chatlinks":                                    "people and person name provider conversation participants and internal member rosters, never the CRM contact record type",
	"backend/internal/compose/messengeraccounts/roster.go":                  "RecordPerson is an internal assignee or owner resolved to a provider participant, never a CRM contact",
	"backend/internal/compose/messengeraccounts/roster_integration_test.go": "fixture directory participants and internal assignees exercise the provider roster, never the CRM contact type",

	"frontend/e2e/homewalk.ts":                      "quotes the release-12 click dummy verbatim; the product's own copy is checked where it ships",
	"frontend/e2e/reference/home-reference.data.ts": "quotes the release-12 click dummy verbatim; the product's own copy is checked where it ships",
	"frontend/e2e/reference/home-reference.html":    "the release-12 click dummy itself, a frozen file; the product's own copy is checked where it ships",

	"backend/internal/modules/contacts/reachfunction.go":      "\"head of people\" is an HR job title the reach card sorts LinkedIn connections by, not the record type",
	"backend/internal/modules/contacts/reachfunction_test.go": "the same HR job titles, as the test table that pins them",

	"backend/migrations/core": "shipped migrations are never edited — the SQL that built the " +
		"old names is the record of how the schema got here",
	"backend/migrations/baseline": "written from the shipped migrations above, so it carries " +
		"their names and comments",
	"backend/migrationrewrites.txt": "each line opens with a shipped migration's file name, verbatim, " +
		"and a shipped migration is never renamed",
	"backend/migrations/renumbered.txt": "each line names a shipped migration, verbatim, at the " +
		"versions it has had",
	"backend/migrations/testdata/oldhead-e549efee.txt": "the migration file names one past commit " +
		"shipped, verbatim, which an upgrade test rebuilds",
	"backend/migrations/testdata/rbac_baseline_era_defaults.json": "pinned byte for byte to the " +
		"baseline commit by rbacbaselineerafixture_test.go; it IS the matrix the server seeded then",
	"backend/migrations/enginebackfill_integration_test.go": "it REPLAYS a shipped migration, " +
		"and names the columns back for the length of the replay so the real file runs rather " +
		"than a retyped copy of it",
	"backend/migrations/contactretentionscope_integration_test.go": "it seeds the retention rows " +
		"an installation stored under the retired name, which is what the migration it replays exists " +
		"to carry over",
	"backend/internal/modules/capture/graphcal/data/LICENSE-cldr.txt": "the copied Unicode " +
		"licence grants rights to any person, a legal term that ships verbatim with the data",
	"backend/internal/platform/cldrzone/data/LICENSE-cldr.txt": "the same Unicode licence, " +
		"shipped beside the zone list this package reads",
	"backend/internal/modules/deals/fonts/LICENSE": "the SIL Open Font License of the embedded " +
		"offer PDF faces names any person who contributed, a legal term that ships verbatim with the fonts",
	"frontend/src/design-system/icons/pixilui/LICENSE": "the MIT licence of the copied icons grants " +
		"rights to any person, a legal term that ships verbatim with them",
	"CODE_OF_CONDUCT.md": "the adopted Contributor Covenant, held verbatim by " +
		"docscodeofconduct_test.go; its people are human beings, never this record",
	"LICENSING.md": "counsel's explanation of the CLA, kept verbatim beside it",
	"CLA.md": "counsel's agreement text, where a person is a party to a contract; rewording it " +
		"changes what a contributor accepted",
	"sbom-schemas": "a vendored SPDX schema, not ours to rename",
	"e2e/llm/testdata": "recorded model output — what a model actually said on a run, which " +
		"editing would falsify",

	"frontend/src/format/rbacobjects.ts": "a grant area named for the seats settings group",
	"frontend/src/i18n/en.ts": "the catalog's human-sense values, held key by key and from both " +
		"sides by frontend/src/i18n/record-noun.test.ts; record-noun.fixtures.ts is where the reason " +
		"each one keeps the word is written down",
	"frontend/src/i18n/de.ts":                      "the same catalog, one locale over",
	"frontend/src/i18n/vi.ts":                      "the same catalog, one locale over",
	"frontend/src/i18n/record-noun.test.ts":        "it names both words in order to hold one of them",
	"frontend/src/testing/record-noun.fixtures.ts": "the human-sense keys, each with the reason the word stays",

	// Settings → People is the SEATS group, beside Company and Sales. It heads
	// the pages about colleagues with a licence, and it is the one surface in
	// this tree where the plural still means the humans who work here.
	"frontend/src/lib/settingscatalog.ts":                           "the seats settings group",
	"frontend/src/lib/settingscatalog.business.ts":                  "the seats settings group",
	"frontend/src/app/shell.stories.tsx":                            "the seats settings group",
	"frontend/src/app/settings/settings-chrome.test.tsx":            "the seats settings group",
	"frontend/src/features/settings/license.stories.tsx":            "a page under the seats settings group",
	"frontend/src/features/settings/licenseholder.stories.tsx":      "a page under the seats settings group",
	"frontend/src/features/settings/roles-detail.stories.tsx":       "a page under the seats settings group",
	"frontend/src/features/settings/roles-drawer.stories.tsx":       "a page under the seats settings group",
	"frontend/src/features/settings/roles-settings.stories.tsx":     "a page under the seats settings group",
	"frontend/src/features/settings/sharedmergereviews.stories.tsx": "a page under the seats settings group",
	"frontend/src/features/settings/team-dialogs.stories.tsx":       "a page under the seats settings group",
	"frontend/src/features/settings/users-access.stories.tsx":       "a page under the seats settings group",
	"frontend/src/components/roster.stories.tsx":                    "the member roster under the seats settings group",
	"frontend/src/features/settings/users-edit.stories.tsx":         "a page under the seats settings group",
	"frontend/src/features/settings/users-entitycell.stories.tsx":   "a page under the seats settings group",
	"frontend/src/features/settings/users-retire.stories.tsx":       "a page under the seats settings group",
	"frontend/src/features/settings/users-handover.stories.tsx":     "a page under the seats settings group",
	"frontend/src/features/settings/users-admin.stories.tsx":        "a page under the seats settings group",
	"frontend/src/components/accesspreview.stories.tsx":             "a page under the seats settings group",
	"frontend/src/components/users-invite-form.stories.tsx":         "a page under the seats settings group",
	"frontend/src/components/users-teams.stories.tsx":               "a page under the seats settings group",
	"frontend/src/features/settings/users-memberverbs.stories.tsx":  "a page under the seats settings group",
	"frontend/src/features/settings/users-membercells.stories.tsx":  "a page under the seats settings group",
	"frontend/src/components/users-password-link.stories.tsx":       "a page under the seats settings group",
	"frontend/src/features/settings/users-rolecell.stories.tsx":     "a page under the seats settings group",
	"frontend/src/components/share.parts.tsx": "the share target kind: a colleague with a seat, or a team " +
		"of them — never this record",
	"docs/handbook/settings.md": "it names the seats settings group, which is the heading a " +
		"reader navigating Settings actually sees",
	// The embedded corpus is `make -C backend handbook-embed` output — a byte copy of
	// the page above, held to it by TestTheEmbeddedHandbookMatchesTheDocs. Waiving the
	// source without its mirror would fail the moment the two are brought into line.
	"backend/internal/modules/knowledge/handbook/settings.md": "the embedded copy of the page above",
	"docs/handbook/roles-and-permissions.md": "the Settings group label People, which is the heading a " +
		"reader navigating Settings actually sees",
	"backend/internal/modules/knowledge/handbook/roles-and-permissions.md": "the embedded copy of the page above",
	"docs/handbook/records.md": "the record details section People, which holds the owner and is the heading a " +
		"reader editing a contact or company actually sees",
	"backend/internal/modules/knowledge/handbook/records.md": "the embedded copy of the page above",
	"docs/handbook/leads-deals-and-projects.md": "the record details section People, which holds the owner and is the " +
		"heading a reader editing a lead, deal or project actually sees",
	"backend/internal/modules/knowledge/handbook/leads-deals-and-projects.md": "the embedded copy of the page above",
	"docs/handbook/plain-words.txt": "the handbook's plain word list must admit every word its " +
		"pages use: the seats settings group, the trust mark for a value a human typed, and a deal won in person",

	// The German compliance package: a works agreement, a consent form, an
	// employee information sheet and the processing record. "Die beschäftigte
	// Person" is the ordinary German for a human being and the term these
	// documents are written in — none of them names this product's record at
	// all, because none of them is about the CRM's contacts. They are about the
	// colleagues whose mail is captured.
	//
	// Waived rather than renamed because the rename was tried: it produced
	// "die beschäftigte Contact" and "Eine Einwilligung je Contact", which are
	// not German, in four documents that get printed and signed.
	"extensions/eu/documents/de/de": "German legal prose about the employees whose mail is captured — " +
		"die beschäftigte Person is a human being, and these documents never name this record",

	"scripts/handbook-ask/questions.txt": "questions in the words users type — \"add a new " +
		"contact\" is not what they say — and the bank exists to prove the handbook answers them anyway",

	"docs/reference/record-vocabulary.md": "it states the rule, which it cannot do without " +
		"naming the word the rule retires",
	"docs/reference/ui-copy-style-de.md": "it states the German human-sense rule that " +
		"record-noun.test.ts holds, which it cannot do without the German word for a human being",

	"backend/internal/compose/testdata/pipelinereplay/reference.json": "invented mail and a judgment " +
		"stated before any run, where the word means a human and never the record",

	"docs/reference/deal-scenario-replay.md": "generated from reference.json, and carries its words",

	"backend/gates/contactvocabulary_test.go": "this file names the word in order to refuse it",

	// Surfe serves POST /v2/people/enrich and reads its subjects from a
	// `people` array. That is the VENDOR's noun for its own API, and this
	// rule does not reach across the wire. Waived here rather than renamed,
	// because renaming it once already shipped: the adapter began calling a
	// path Surfe does not serve, every run answered 404, and the connection
	// sat in provider_error until somebody read a staging log.
	"backend/internal/modules/integrations/surfe/enrich.go": "the vendor's own path and array " +
		"name, which this tree does not get to rename — surfe/testdata/vendor-wire.json is the " +
		"recording that holds them",
	"backend/internal/modules/integrations/surfe/surfe_test.go":      "the same vendor names, asserted",
	"backend/internal/modules/integrations/surfe/vendorwire_test.go": "the same, plus the reason",
	"backend/internal/modules/integrations/surfe/testdata":           "the recording itself: the vendor's bytes",

	// The Google Docs API names a mention of somebody in a Doc a `person`
	// element with `personProperties`. Decoding it needs those exact keys.
	"backend/internal/modules/capture/gdocs/document.go": "the Google Docs API's own element " +
		"and property names, which decoding a Doc must spell as Google does",
	"backend/internal/modules/capture/gdocs/document_test.go": "the same Google element names, in the Docs the tests decode",
})

// beyondTheExemptions is the part of a line this census still judges: what is
// left once the sentences that have another owner are taken out of it.
//
// Taken out of the line rather than skipping the line, because both exemptions
// are SENTENCES and a line carries more than one thing. A scenario comment
// quoting a frozen criterion and then naming `person_id` is still naming the
// column, and a skip-the-line rule would read that as clean.
func beyondTheExemptions(line string) string {
	line = withoutHumanSense(line)
	for _, criterion := range frozenCriteria() {
		line = strings.ReplaceAll(line, criterion, "")
	}
	return line
}

// withoutHumanSense takes every catalog sentence out of a line, in any case,
// longest first.
//
// The cheap question comes first. Almost no line in the tree names the word,
// and a sentence carrying it cannot be in a line that does not — so such a line
// is looked at no further. A sentence the derivation admitted without the plain
// letters (its match was on masked text) is not anchored, and is checked on
// every line rather than skipped by a filter it does not satisfy.
func withoutHumanSense(line string) string {
	lower := strings.ToLower(line)
	mayQuote := strings.Contains(lower, "person") || strings.Contains(lower, "people")
	for _, sentence := range humanSenseQuoted() {
		if sentence.anchored && !mayQuote {
			continue
		}
		if strings.Contains(lower, sentence.lower) {
			line = sentence.anyCase.ReplaceAllString(line, "")
			lower = strings.ToLower(line)
		}
	}
	return line
}

// TestTheCensusSeesAConcatenatedName plants the case the stem guards exist for.
// Under-recognition is silent: a guard widened by one character would leave the
// census reporting a clean tree, and no assertion above would notice.
func TestTheCensusSeesAConcatenatedName(t *testing.T) {
	t.Parallel()

	for _, named := range []string{
		"backend/internal/modules/people/doc.go",
		"frontend/src/screens/personname.tsx",
		"frontend/src/screens/personaccess.tsx",
		"backend/internal/compose/personautoenrich.go",
		"backend/internal/shared/ports/persondata/port.go",
	} {
		if !pathNamesTheRetiredWord(named) {
			t.Errorf("%s is named for the retired word and the path check does not see it", named)
		}
	}

	for _, innocent := range []string{
		"backend/internal/modules/capture/domainpersonal.go",
		"backend/internal/compose/capturepersonalpurge_integration_test.go",
		"backend/internal/modules/ai/personality.go",
		"frontend/src/screens/personalpurgewindow.test.ts",
	} {
		if pathNamesTheRetiredWord(innocent) {
			t.Errorf("%s is ordinary English and the path check reads it as the retired word", innocent)
		}
	}

	for _, line := range []string{
		`func (s *Store) EnsurePersonByEmail(ctx context.Context) error {`,
		`	var in persondraft.Input`,
		`  it lands in person_social and no column of the human moves`,
		`const ROUTABLE = new Set(["deal", "person"]);`,
		`ALTER TABLE person RENAME TO contact;`,
		`	PersonID ids.PersonID ` + "`json:\"person_id\"`",
		`// the structs in person360 are hand-written`,
	} {
		if !namesTheRetiredWord(line) {
			t.Errorf("the census reads past the retired word in:\n\t%s", line)
		}
	}

	for _, innocent := range []string{
		`	// DeletesAt Present only for a ` + "`personal`" + ` verdict`,
		`	ConsentQualifyingEventKindInPerson ConsentQualifyingEventKind = "in_person"`,
		`		"requested_quote_or_meeting", "in_person_permission":`,
		`	voiceKeyPersonalityMD = "personality_md"`,
		`	confidentialityPersonnel = "personnel"`,
		`// a salesperson reading the queue`,
		`	if principal.Impersonating() {`,
		`  "co.notice.personenbezogene": "Personenbezogene Daten",`,
		`			t.Fatalf("a card handed over in person carries no message")`,
	} {
		if namesTheRetiredWord(innocent) {
			t.Errorf("the census reads ordinary English as the retired word in:\n\t%s", innocent)
		}
	}
}

// pathNamesTheRetiredWord reports whether a path segment is named for the
// record's retired name. It shares the line predicate, because both face the
// same problem: a Go file name is one lowercase run with no boundary in it.
func pathNamesTheRetiredWord(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if namesTheRetiredWord(segment) {
			return true
		}
	}
	return false
}

// namesTheRetiredWord reports whether a line calls this record by a retired
// name, once the words that merely resemble it are taken out.
func namesTheRetiredWord(line string) bool {
	// Both words, and every stem removed first, spell "person" or "people".
	if !mayHoldFolded(line, "person", "people") {
		return false
	}
	return theRetiredWord.MatchString(notThisRecord.ReplaceAllString(line, ""))
}

// retirementCovers reports whether path, or a directory above it, is ratified.
// The waiver set holds each reason to a standard and reports the entries that
// stopped matching, so a path that moves does not leave a standing permission.
func retirementCovers(t *testing.T, path string) bool {
	// fe-drift proves each generated catalog copies its source; record-noun judges that source.
	if filepath.ToSlash(filepath.Dir(path)) == "frontend/src/i18n/essential" && strings.HasSuffix(path, "_gen.json") {
		locale := strings.TrimSuffix(filepath.Base(path), "_gen.json")
		path = "frontend/src/i18n/" + locale + ".ts"
	}
	for _, prefix := range retired.Subjects() {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return retired.Waived(t, prefix)
		}
	}
	return false
}

// TestAFrozenCriterionExemptsItselfAndNothingElse plants the case the recorded
// criteria exempt, and the case beside it that they must not.
//
// This is the exemption that goes silently permissive: it is derived from a
// corpus, so widening it needs no edit here, and a census that took a whole
// LINE out on a criterion's account would report a clean tree over a planted
// one.
func TestAFrozenCriterionExemptsItselfAndNothingElse(t *testing.T) {
	t.Parallel()

	frozen := frozenCriteria()
	if len(frozen) == 0 {
		t.Skip("no recorded verdict names the retired word, so there is nothing to exempt")
	}
	criterion := frozen[0]

	if namesTheRetiredWord(beyondTheExemptions(criterion)) {
		t.Errorf("a recorded criterion is frozen by its own digest and the census rewrites it:"+
			"\n\t%s", criterion)
	}
	beside := criterion + ` and the column is still person_id`
	if !namesTheRetiredWord(beyondTheExemptions(beside)) {
		t.Error("the census takes a whole line out on a frozen criterion's account, so a " +
			"retired name written beside one walks past it")
	}
}

// TestACatalogSentenceIsExemptInAnyCase plants a catalog sentence quoted in a
// case the catalog does not spell it in, and the retired name beside it.
func TestACatalogSentenceIsExemptInAnyCase(t *testing.T) {
	t.Parallel()

	sentences := humanSense()
	if len(sentences) == 0 {
		t.Fatal("the catalogs yielded no human-sense sentence to plant")
	}
	for _, quoted := range []string{strings.ToLower(sentences[0]), strings.ToUpper(sentences[0])} {
		if namesTheRetiredWord(beyondTheExemptions(`// never "` + quoted + `"`)) {
			t.Errorf("a catalog sentence quoted in another case is read as the retired name:\n\t%s", quoted)
		}
		beside := quoted + ` and the column is still person_id`
		if !namesTheRetiredWord(beyondTheExemptions(beside)) {
			t.Error("the census takes a whole line out on a re-cased catalog sentence's account, " +
				"so a retired name written beside one walks past it")
		}
	}
}

func TestGeneratedCatalogUsesItsSourceVocabularyOwner(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{"en", "de", "vi"} {
		if !retirementCovers(t, "frontend/src/i18n/essential/"+locale+"_gen.json") {
			t.Errorf("generated %s catalog lost its source owner", locale)
		}
	}
	for _, path := range []string{"frontend/src/i18n/essential/unknown_gen.json", "frontend/src/i18n/essential/notes.json", "frontend/src/i18n/essential/en_gen.ts"} {
		if retirementCovers(t, path) {
			t.Errorf("%s is not a generated copy of a vocabulary-owned catalog", path)
		}
	}
}
