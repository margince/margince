// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// A Go reader that judges a deal asks the relstrength rule dealRuleReaders
// declares for it. Progress is DealProgressSQL, plain evidence is
// DealEvidenceSQL, and a close for silence asks DealKeptOpenSQL. A file that
// reads an activity recency rule about a deal must ask one, or say why not.

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// dealRuleReaders is each declaration that asks a deal evidence rule, with one
// word per call in source order. The census derives the same map from the tree.
//
// gatekit:fixture the rules each declaration is expected to ask
var dealRuleReaders = map[string]string{
	"internal/compose/assurancemailcoverage.go:dealMailboxesSQL":                  "kept-open",
	"internal/compose/assurancepair/assurancepair.go:assurancePairSubjectsSQL":    "evidence evidence",
	"internal/compose/assuranceseam.go:assuranceSubjectsQuery":                    "progress",
	"internal/compose/assuranceseam.go:customerProgressSQL":                       "progress",
	"internal/compose/assuranceseam.go:customerRefusalAnyAudienceSQL":             "evidence",
	"internal/compose/dealclosefacts.go:closeFactsRead":                           "kept-open",
	"internal/compose/dealprivatemail/dealprivatemail.go:ChecksumSQL":             "evidence",
	"internal/compose/dealprivatemail/dealprivatemail.go:Read":                    "evidence",
	"internal/compose/dealundecided.go:undecidedFactsFor":                         "progress",
	"internal/compose/dealverdictinput.go:readVerdictActivities":                  "progress evidence",
	"internal/compose/jobs_dealbackfill.go:offerBack":                             "kept-open",
	"internal/compose/weekly/weeklyscorecard.go:scoreDeals":                       "progress",
	"internal/modules/activities/dealactivitylists.go:readDealRowsInOneStatement": "kept-open",
	"internal/modules/activities/holderreview.go:HiddenNewerMailTx":               "evidence",
	"internal/modules/activities/lasttouch.go:dealsShownMovingBy":                 "progress",
	"internal/modules/activities/overnightevidence.go:withOvernightEvidence":      "evidence",
	"internal/modules/activities/taskanswered.go:answersDealReviewSQL":            "evidence",
	"internal/modules/activities/taskcompletion.go:answerRankSQL":                 "evidence",
	"internal/modules/deals/authorside.go:MeetingEvidenceStandsSQL":               "progress",
	"internal/modules/deals/championcover.go:engagedAmong":                        "evidence",
	"internal/modules/deals/formulas.go:MeetingAheadSQL":                          "progress",
	"internal/modules/deals/formulas.go:seatTouchesSQL":                           "progress",
	"internal/modules/deals/health.go:healthInputs":                               "progress",
	"internal/modules/deals/quietfacts.go:readQuietSide":                          "progress",
	"internal/modules/deals/stageevidencewriters.go:ReadActivityAuthorship":       "progress",
	"internal/modules/deals/stageevidencewriters.go:showsProgress":                "progress",
	"internal/modules/deals/stagemoveverdict.go:activitySettlesCriterion":         "evidence progress",
}

// dealRuleNames is the word dealRuleReaders writes for each rule.
//
// gatekit:fixture the three rule functions and their words
var dealRuleNames = map[string]string{"DealProgressSQL": "progress", "DealEvidenceSQL": "evidence", "DealKeptOpenSQL": "kept-open"}

// gatekit:fixture the census hits that need not call the check, each with why.
var dealEvidenceExempt = map[string]string{
	"internal/compose/dealclosefacts.go":             "keeps a deal open on relstrength.DealKeptOpenSQL, so doubt closes nothing; its refusal reads customerRefusalAnyAudienceSQL, which carries the check",
	"internal/compose/jobs_dealbackfill.go":          "asks whether a close for silence was premature through customerProgressAnyAudienceSQL, the check dealclosefacts.go makes of the same close, and keeps a deal open on relstrength.DealKeptOpenSQL",
	"internal/compose/company360/pipelineread.go":    "reads deals.MeetingAheadSQL, which carries it",
	"internal/modules/deals/closedaterun.go":         "reads deals.MeetingAheadSQL, which carries it",
	"internal/modules/deals/deal_singleread.go":      "reads deals.MeetingAheadSQL, which carries it",
	"internal/modules/deals/lastemail.go":            "shows the newest email on the card; a personal thread is already participants-only",
	"internal/compose/meetingbrief/meeting.go":       "briefs a meeting about its attendees, not about a deal being alive",
	"internal/compose/meetingbrief/history.go":       "briefs a meeting about its attendees, not about a deal being alive",
	"internal/compose/meetingbrief/whatchanged.go":   "briefs a meeting about its attendees, not about a deal being alive",
	"internal/modules/contacts/leadassessment.go":    "a lead's next visible booking, independent of any deal",
	"internal/modules/contacts/lead_read.go":         "a lead's own touch, before any deal",
	"internal/modules/activities/activityfilter.go":  "a list filter on any record, not a deal judgement",
	"internal/modules/activities/projectcoverage.go": "a project's last update",
	"internal/modules/activities/awaitingreply.go":   "who owes a reply on a thread, not whether a deal is alive",
}

var (
	dealRecencyRuleRe = regexp.MustCompile(`relstrength\.(HadContactSQL|MeetingAheadSQL|LastActivityCountsSQL|ExternalActivityCountsSQL|InteractionCountsSQL|InteractionCountsAtSQL|MeetingInTouchSQL)\(|\bMeetingAheadSQL\(|healthInteraction\(|customerProgress\w*SQL\(`)
	dealNameRe        = regexp.MustCompile(`deal_id|DealID|deal\.id`)
)

// dealRecencyCensusFloor is below the readers this census finds today.
const dealRecencyCensusFloor = 15

// dealRuleSource answers a file's code without its comments, and the rules
// each of its declarations asks.
func dealRuleSource(rel string) (string, map[string]string, error) {
	text, err := gatekit.ReadText(rel)
	if err != nil {
		return "", nil, err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, text, parser.SkipObjectResolution)
	if err != nil {
		return "", nil, err
	}
	var code strings.Builder
	if err := printer.Fprint(&code, fset, file); err != nil {
		return "", nil, err
	}
	asks := map[string]string{}
	for _, decl := range file.Decls {
		var words []string
		ast.Inspect(decl, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "relstrength" && dealRuleNames[sel.Sel.Name] != "" {
					words = append(words, dealRuleNames[sel.Sel.Name])
				}
			}
			return true
		})
		if len(words) > 0 {
			asks[rel+":"+ruleAskerName(decl)] = strings.Join(words, " ")
		}
	}
	return code.String(), asks, nil
}

func ruleAskerName(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.GenDecl:
		if spec, ok := d.Specs[0].(*ast.ValueSpec); ok {
			return spec.Names[0].Name
		}
	}
	return "?"
}

func TestEveryDealRecencyReaderAsksTheDealEvidenceCheck(t *testing.T) {
	t.Parallel()
	found := map[string]bool{}
	asked := map[string]string{}
	err := gatekit.WalkDir("internal", func(rel string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(rel, ".go") ||
			strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, "_gen.go") {
			return err
		}
		code, asks, err := dealRuleSource(rel) // #nosec G304 -- a *.go file from walking the trusted backend tree
		if err != nil {
			return err
		}
		maps.Copy(asked, asks)
		if !dealRecencyRuleRe.MatchString(code) || !dealNameRe.MatchString(code) {
			return nil
		}
		found[rel] = true
		if len(asks) == 0 && dealEvidenceExempt[rel] == "" {
			t.Errorf("%s reads an activity recency rule about a deal and asks no deal evidence rule of relstrength, "+
				"so an activity about something else can keep it warm. Ask one, or name why not in dealEvidenceExempt", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking internal: %v", err)
	}
	if len(found) < dealRecencyCensusFloor {
		t.Fatalf("the census found %d deal-recency readers, under its floor of %d: the walk read the wrong place", len(found), dealRecencyCensusFloor)
	}
	for rel := range dealEvidenceExempt {
		if !found[rel] {
			t.Errorf("%s is exempt but the census no longer finds it. Remove the stale entry", rel)
		}
	}
	for _, reader := range slices.Sorted(maps.Keys(asked)) {
		if want := dealRuleReaders[reader]; want != asked[reader] {
			t.Errorf("%s asks %q and dealRuleReaders says %q. A reader that shows a deal moving asks DealProgressSQL; "+
				"declare the rule it means", reader, asked[reader], want)
		}
	}
	for reader := range dealRuleReaders {
		if asked[reader] == "" {
			t.Errorf("%s no longer asks a deal evidence rule. Remove the stale entry, or restore the call", reader)
		}
	}
}

// meetingScopeMigration defines meeting_about_deal, which relstrength.DealProgressSQL calls.
const meetingScopeMigration = "migrations/core/1798871433_a_meeting_moves_a_deal_clock_only_when_about_it.up.sql"

// A database function cannot call Go, so it carries the choice and the
// inherited-project tests as text. A change to either needs a new migration.
func TestTheMeetingScopeFunctionCarriesTheFilingRules(t *testing.T) {
	t.Parallel()
	migration, err := gatekit.ReadText(meetingScopeMigration)
	if err != nil {
		t.Fatal(err)
	}
	for name, rule := range map[string]string{
		"provenance.HumanChoseDealSQL":       provenance.HumanChoseDealSQL("aid", "did"),
		"provenance.InheritedProjectLinkSQL": provenance.InheritedProjectLinkSQL("aid", "pl.project_id"),
		"relstrength.DealRelevant":           "r.deal_relevance = '" + relstrength.DealRelevant + "'",
	} {
		if !strings.Contains(migration, rule) {
			t.Errorf("%s: meeting_about_deal no longer carries %s. Replace the function in a new migration with %q", meetingScopeMigration, name, rule)
		}
	}
}
