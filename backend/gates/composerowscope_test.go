// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind reachability H2

package gates

// A returned record reference is a read. Compose joins row-scoped records
// across modules, so references inherit current access rather than access at
// write time. The module RBAC gate holds object grants; this census holds
// compose's row scope.
//
// What the gate asks, in three derived steps:
//
//   - the row-scoped VOCABULARY is read out of platform/auth's own
//     ownerScopedTables, so a table that becomes row-scoped widens this census
//     without anyone remembering to;
//   - the SITES are every SQL select list in the tier naming a `<table>_id`
//     column for one of those tables, resolved out of the string literals
//     themselves — a new read model inherits the obligation — minus the reads
//     that only re-key ids the caller passed IN (boundToCallerArgument);
//   - the OBLIGATION is that the enclosing function transitively reaches a
//     row-scope spelling. Object admission (auth.Require) deliberately does not
//     count: both halves of #632 passed auth.Require(ctx, "deal", ActionRead)
//     and served a deal the caller could not open, so a gate that accepted it
//     would have read green over the defect it was written for.

import (
	"go/ast"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	// composeTier is the subtree this gate judged first, still the only one whole.
	composeTier = "internal/compose"
	// rowScopeVocabularyPkg holds ownerScopedTables: the closed set of tables the
	// row-scope primitives interpolate, and so the references this gate is about.
	rowScopeVocabularyPkg = "internal/platform/auth"

	// wantMinimumScopedSites guards against the way this gate fails silently. An
	// extractor that stops recognising SQL finds no sites, which reads as a clean
	// tier. The floor sits below today's count, so removing a read stays an
	// ordinary change and a collapse fails.
	wantMinimumScopedSites = 10
)

// unscopedReferenceReads names the authority used instead of row scope, keyed by package and function.
var unscopedReferenceReads = gatekit.Waive(map[string]string{
	"internal/compose/dealseats:readDeal":             "system event routing under the deal seats consumer's system principal (system:deal_seats) reads one deal's company, owner and description to decide whom its own records name. It serves no record to a human; each seat it writes goes through the owning module's writer and gates",
	"internal/compose/dealseats:dealsOf":              "system event routing reads the deal ids an activity is filed on, so the seat consumer can fill those deals. Only ids leave the query, to the writer",
	"internal/compose/dealseats:participants":         "the contact ids at the deal's company who took part in a workspace-visible activity filed on the deal, read under the deal seats consumer's system principal (system:deal_seats). Only ids leave, into the stakeholder writer, which re-asks the deal's write gate",
	"internal/compose/dealseats:seat":                 "the seat write reads which contacts and colleagues ever held a seat on the deal, archived rows included, so a removed one is never added back. Only ids leave, to the module writers",
	"internal/compose/contact360:sharedActivityDeals": "a UNION arm of relatedDeals, not a read of its own: the deal ids it yields reach the caller only through relatedDeals' join to deal under auth.ScopeClauseFor(\"deal\")",
	"internal/compose/chatsync:HandleEvent":           "system event routing reads company IDs only to queue work for their live associations. It serves no record to a human; the delivery engine separately checks complete audience and current record/content authority before posting",
	"internal/compose/tasktaken:linkedRecordsOf":      "the records one taken task is filed under, read in the take's transaction to find each record's owner. No record is served: only its owner is told, and only after mayBeTold asks the task's content gate as that owner",
	"internal/modules/forecasting:addTeamStandings":   "a team freeze's deal ids go through the snapshot lens before the caller sees any: the lens applies the reader's deal row scope and the team's assertion check, as FocusLists does",
	"internal/compose:adHocSpec":                      "the ad-hoc project vocabulary names the project's first customer; withProjectCompany registers it in spec.referenceScopes, so the report engine applies the company row scope and requireVocabularyGrants the company and relationship grants before it is served",
	"internal/compose:withProjectCompany":             "a project report's company filter: the edge's company_id is compared with the bound company inside an EXISTS and never selected, and filterScopes read-gates the bound company before it binds",
	// The tag scout's evidence read runs as the system principal
	// "agent:tag-scout" (jobs_tagscout.go). Each record it names goes to
	// collections.RecordTagSuggestionTx, never to a reader. A user sees the
	// suggestion only through visibleTagSuggestionsQuery, which applies the
	// record's row scope and each cited activity's content gate.
	"internal/compose/company360:employeeRoster":        "the account's employees as contacts.CompanyRosterSQL renders them, which composes the edge gate and the contact row scope into the same statement; the ids only decide which activities move the two direction clocks, and none is served",
	"internal/compose/momentaction:DoneSetAsidesTx":     "reads only the reader's own Not yet answers, keyed by question, to match them against questions the caller already built from rows it may read; the contact ids are compared, never served",
	"internal/compose:tagScoutSQL":                      "the tag scout's one read of captured activities that mention a suggestible tag's phrases, under the tag-scout sweep's system principal: every contact and company it names is one a suggestion is filed against, handed to collections.RecordTagSuggestionTx and never to a reader",
	"internal/compose:raiseFromAnswers":                 "the tag scout's model path replays the stored model answers into the contacts and companies the answered activities are filed under, under the tag-scout sweep's system principal, on tagScoutSQL's terms: each record goes to collections.RecordTagSuggestionTx and never to a reader",
	"internal/compose/winchance:StageEvidence":          "the recorded stage entries behind a stage's chance, read installation-wide as the system; the deal ids are grouped by stage inside the read and only per-stage counts and won shares are returned",
	"internal/compose:viabilityFingerprintSQL":          "a digest of what a viability assessment read about one deal: the participant and address rows are folded into one md5 inside the statement and only that hash is stored on the receipt and compared, so no contact or seat id leaves the read",
	"internal/compose/winchance:forecastRiskTallies":    "the settled frozen forecast rows behind each risk signal's effect, read installation-wide as the system; only counts per signal leave it, and the odds ratios built from them",
	"internal/compose/winchance:forecastSettledChances": "the settled frozen forecast rows behind the accuracy view, read installation-wide as the system; only a chance and whether the deal was won leave it, plus owners as seats for the small-group floor, never a deal id",
	"internal/compose/weekly:StageEntriesSQL":           "a fragment whose narrowing argument carries the row scope: both callers, measureTeamFunnel and readReportingStageConversion, render auth.ScopeClauseFor for deal on its alias d into it",
	"internal/modules/projects:LinkPhaseHistoryTx":      "the data task that links phase-history rows to their audit rows runs as the system principal and returns only the ids of the history rows it inspected, to page the next batch; it reads no project and serves nothing to a caller",
	// --- The module tier, one package at a time (censusedModules). ---
	// These are the FIRST kind of read the widening has to tell apart, and the
	// distinction is the reason this could not be one change: a store that OWNS
	// its table answers "which of my rows may you see", while a read model
	// pointing at somebody else's answers "may you still see the thing I am
	// naming". Every entry below is the first kind, and each says how its own
	// admission was already made.
	"internal/modules/commissions:summaryTx":             "the partner totals, grouped under the COMMISSION's own visibility clause (VisibleClause, applied in this statement). A caller admitted to an entry is admitted to what the entry is about, and the partner is what it is about — no company content is read, only the id it groups by. The cost is that a total confirms a partner company exists on a commission the caller may already open",
	"internal/modules/contracts:ensureLinksShareCompany": "the cross-company guard on a contract WRITE, and scoping it would defeat it. Its own doc says why: the predicate deciding who may READ a contract judges a deal-anchored one by its deal alone, so pairing company A's contract with company B's deal publishes A's agreement to everyone who can see B. The company this cannot see is exactly the one the rule protects, and what leaves the function is a refusal rather than an id",
	"internal/modules/projects:lockedDealProject":        "the project pointer read off a deal row the caller's transaction ALREADY HOLDS — the win path calls it only after its patch applied, and applying is what took the lock. The caller is past the deal's own write gate to be here, and the pointer is used to attach, never served. The cost is that a deal write learns which project the deal names",
	"internal/modules/forecasting:FocusLists":            "each team's stored focus list, behind the forecast read gate and then the store's SnapshotLens per team, as SnapshotSide reads its rows: the lens refuses a team the caller may not measure, drops the deals they cannot read and nulls masked amounts",
	"internal/modules/forecasting:SnapshotSide":          "one snapshot's frozen per-deal rows, behind the forecast read gate and then the store's SnapshotLens, which compose binds (forecastSnapshotLens): it refuses a population the caller may not measure, drops the deals they cannot read and nulls the amounts a field mask withholds. The module holds no deal table, so the row scope is applied by that injected lens rather than by a clause here",
	"internal/modules/dealrooms:liveRoomForBuyerWrite":   "a BUYER session's write precondition. Row scope over deals is the seller side's model — it narrows to a seat's own rows — and a buyer holds no seat for it to narrow to. The authority here is the room being live and the capability admitting the write, which this function is entirely about; the deal it names is the room's own subject",
	"internal/modules/dealrooms:reissueFor":              "the resend, whose authority its own doc states: the participant row IS the authority, and it was found by the address the mail will go to. The deal is that participant's room, so a scope clause would ask whether the SELLER may see a deal on a path that has no seller session at all",
	"internal/modules/signals:matchCandidates":           "the resolver matching an inbound signal to a company, on the capture path under the system principal — the same ground the edge census ratifies signals/resolver.go on. The company is what the signal is ABOUT, it goes to RecordDerived, and no reader sees it until the signal is served under their own signal row scope. The cost is that resolution reads companies with no per-caller gate",

	// Signal producers. Both run inside signalScanWorkspaceWorker, which binds
	// PrincipalSystem "agent:signal-scan" before either read (jobs_signals.go),
	// so there is no human actor for a row scope to narrow to and the company id
	// goes to the signal being written rather than to any caller. What a REP may
	// then see of those signals is decided on the read side, by
	// auth.SignalScopeClause.
	"internal/compose:resolve":            "the input check's freshness marker, under its system principal: each deal and signal it finds is recorded as changed in assurance_input_change and never served; a finding reaches a reader only through assuranceExceptionsOwnedBy, which applies the row scope",
	"internal/compose:scanGhostedThreads": "the ghosted-thread rule's account scan, under the signal-scan sweep's system principal: the company it names is what the signal is ABOUT, and it is handed to signals.RecordDerived, never to a reader",
	"internal/compose:scanQuietProjects":  "the quiet-project rule's scan, under the same sweep and the same system principal: the company it names is the account the project's signal is attributed to, handed to signals.RecordDerived and never to a reader",
	"internal/compose:conversationCTE":    "the signal extractor's conversation fold, read by the sweep under the system principal and by the pipeline trace for the message whose ladder is already gated: the single company a thread resolves to is what an extraction is filed against, and the rows go to the model lane or to a rung that names no company",

	// Deal Scout's evidence reads, inside dealScoutWorker, which binds
	// PrincipalSystem "agent:deal-scout" before any of them (jobs_dealscout.go).
	// The company each names is what a suggestion is ABOUT and goes to
	// deals.RecordSuggestionTx, never to a reader; a rep sees the suggestion
	// only through deals' suggestion visibility clause, which applies the
	// company's row scope and every evidence item's content gate.
	"internal/compose/dealscout:EvidenceSQL":      "system-only Scout candidate aggregation; selected company references go to the scoped suggestion writer and never directly to a reader",
	"internal/compose/dealscout:scoutEvidenceSQL": "the scout's one read of meetings, signal pairs and sent documents, under the deal-scout sweep's system principal: every company it names is one a suggestion is filed against, handed to deals.RecordSuggestionTx and never to a reader",

	// The company rollup's tree walk, found by the aliased-column pass:
	// `parent_company_id` is an FK to company named for its role, so the
	// name-derived extractor could not see it at all.
	//
	// The reference IS scoped, one call up rather than inside this one. CompanyRollup
	// takes auth.EnsureVisible on the root in the same transaction, and every
	// node this walk returns then passes through companyReadablePredicate's
	// auth.ScopeClauseFor over company — a node the caller cannot read is
	// pruned before a figure is summed, and a root that fails it answers
	// ErrNotFound. Scoping the walk itself would ask the same question twice and
	// lose the tree's shape, which the pruning needs whole.
	"internal/compose:loadCompanyTree": "the rollup's recursive tree walk, whose parent_company_id reference is bounded by the caller: EnsureVisible on the root in this transaction, then companyReadablePredicate's ScopeClauseFor over every node before any figure is summed",

	// The weekly retrospective's frozen deal lines. The id is served beside a
	// label written when the review was, and NOTHING live is read: the query
	// joins no deal, no stage and no company, so there is no current row
	// for a scope to narrow. Freezing is the point — a past week that changed
	// when a deal was renamed, archived or deleted would not be a record of
	// that week. The review itself is already the acting rep's own:
	// auth.OwnSeat reads the principal and takes no user id. So the lines a
	// caller reaches are the lines of their own weeks. The deal id travels so
	// the card can offer a link, which the deal page then gates on its own terms.
	"internal/compose/weekly:readDealLines": "the weekly review's frozen deal lines: every word served was written when the review was and no live record is joined, and the review row is already scoped to the acting rep by auth.OwnSeat",

	// The movement bridge's frozen drivers, the same shape as the deal lines
	// above and for the same reasons: the label was written when the review was,
	// the query joins no deal, and the review is already the acting rep's own.
	// The scope is applied on the WRITE side instead, which is where it can
	// still mean something: compose/weeklyforecastseam.go's dealLabels takes
	// auth.ScopeClauseFor for "deal" when it chooses which deals to freeze, so a
	// deal the rep could not read never becomes a driver row at all. Re-scoping
	// on read would narrow a record against a lens the reader did not have when
	// the week closed, which is a different question from the one the row
	// answers.
	"internal/compose/weekly:readDrivers": "the bridge's frozen drivers: labels written when the review was, no live record joined, the review already scoped to the acting rep — and the deals were chosen under the rep's own scope clause by the seam that froze them",
	// The lead-move counting rule is a SQL fragment over a relation of lead ids
	// its caller supplies. scoreLeads and the reporting catalog's reader both
	// build that relation under auth.ScopeClauseFor for lead.
	"internal/compose/weekly:LeadMovesSQL": "the shared lead-move rule reads only the leads its caller passes, and both callers narrow them by the lead row scope first",

	// The buying-role reading's pre-write committee check. It asks whether a
	// seat would SECOND an answer somebody has already given, and a seat the
	// caller cannot see is still an answer — so scoping it would let the
	// reading overwrite exactly the seats its author was not allowed to know
	// about. Nothing leaves the function: no contact id, no role, only the
	// decision not to write.
	"internal/compose/company360:seatedNow": "the pre-write committee re-read: an unseen seat is still a human's answer, so scoping this would let a reading overwrite the seats it may not see; no id or role escapes the function, only the decision not to write",

	"internal/compose:subjectMailScopeSQL":    "the direct-sender data task uses these contact ids only inside settleSubjectMailBatch, which requires the system principal before paging and settling cases; its other caller returns only a bounded count to a data-task reader, never contact references",
	"internal/compose:settleWhenSubjectWrote": "the notice consumer's settle pass, under the system principal HandleEvent binds (compose/noticecaseopen.go): it resolves which contacts a connector-captured mail came FROM, and each id is spent inside the same transaction recording that the contact wrote to us and closing their capture-unknown notice cases — a caller never sees it",
	"internal/compose:employerOf":             "the contact auto-enrich consumer's employer resolution, under the PrincipalSystem actor its own systemContext binds before the pass (compose/contactautoenrich.go): it answers which company's published site may describe this contact, and the id is spent inside the same transaction choosing that site — a caller never sees it",

	// The project reports' company columns. The scope IS applied — by
	// referenceScopeClauses (reportsql.go), which renders
	// auth.ScopeClauseFor("company") around every expression the spec
	// declares in referenceScopes, and both of these are declared there. This
	// gate reads SQL text and cannot follow a clause built from a map at query
	// time; reportreferencescope_test.go is what holds the declaration honest,
	// by failing when a company-bearing dimension has no entry.
	"internal/compose:projectRowDimensions":   "the project report's dimension set: its company expressions are declared in referenceScopes, and referenceScopeClauses wraps each in the company row scope before the query runs",
	"internal/compose:projectsByPhaseSpec":    "the same declaration on the projects-by-phase spec, applied the same way at query time",
	"internal/compose:projectCommitmentsSpec": "the same declaration on the project-commitments spec, applied the same way at query time",
	"internal/compose:projectsGoneQuietSpec":  "the same declaration on the projects-gone-quiet spec, applied the same way at query time",

	"internal/compose/network:readDealFacts": "the coverage view's deal row: the company id it reads is spent one function later on readDeparted's employment test and is absent from DealCoverage, so it reaches no caller. The DEAL is gated where the reference enters — network.Reads.GetDealCoverage takes auth.Require plus auth.EnsureVisibleLive on it before opening this assembly",
	// The reply consumer's sender lookup. Scoping it would be the defect, not
	// the fix: an introduction is between two colleagues, and the contact who
	// answers it is very often owned by neither of them. A row scope here would
	// narrow to a principal that does not exist — advanceContext binds
	// PrincipalSystem "system:intro-advance" before this read
	// (compose/introadvance.go) — and would silently stop closing exactly the
	// asks the workflow is for.
	//
	// Nothing escapes: the id chooses which asks to test and never leaves the
	// consumer. Who may READ the resulting ask is decided on the read side, by
	// introductions' own requester-or-introducer predicate.
	"internal/compose:inboundSenders":              "the reply consumer's sender lookup, under the PrincipalSystem actor advanceContext binds before the pass: the contact id selects which asks a message could answer and never reaches a caller, and who may read the ask is gated in introductions.ForContact on its own terms",
	"internal/modules/forecasting:attachOpenDeals": "the forecast evaluation's read of frozen contribution rows, which EvaluationVintagesTx refuses to any principal but a system one: each deal id joins a frozen deal to its outcome inside compose.ForecastEvaluationDataset, and the dataset's JSON drops it, so no id reaches a reader",
})

// rowScopeSpellings are the platform/auth entry points that APPLY a row scope.
//
// auth.Require and its siblings are absent on purpose: they answer whether the
// principal may touch this KIND of record, which is a different question and
// the one both #632 sites already passed. auth.Unbounded/UnboundedFor are
// absent for the mirror reason — they are how a caller asks whether it may SKIP
// the clause, so on their own they apply nothing.
var rowScopeSpellings = map[string]bool{
	"ScopeClause": true, "ScopeClauseFor": true,
	"OwnerPredicate": true, "VisiblePredicate": true,
	"EnsureVisible": true, "EnsureVisibleLive": true, "EnsureVisibleExisting": true, "EnsureVisibleForSubjectRights": true,
	"HoldLiveAnchor": true, "EnsureLinkTarget": true, "EnsureAttachTarget": true,
	"VisibleTo": true, "LinkTargetVisibleClause": true, "LinkTargetReadableClause": true,
	"ActivityDiscoverClause": true, "ActivityContentClause": true, "ActivityMessageContentClause": true,
	"EnsureActivityVisible": true, "EnsureActivityVisibleLive": true,
	"EnsureActivityContentVisible": true, "EnsureActivityContentVisibleLive": true,
	"DealChildScopeClause": true, "SignalScopeClause": true, "EnsureSignalVisible": true, "EnsureSignalVisibleLive": true,
	"RelationshipEndpointScope": true, "EnsureRelationshipVisible": true,
	// EdgeReadScope returns RelationshipEndpointScope's clause behind the
	// object gate. A read reaching it applies the endpoint bound as surely as
	// one calling the conjunction directly. Without this entry such a read
	// reported as unscoped, inviting a second scope call over a covered column.
	//
	// Adding it does not weaken the census. This list accepts the pair because
	// it includes the row half; backend/gates/edgereaders_test.go refuses the
	// row half alone. Neither gate accepts the object half on its own.
	"EdgeReadScope": true,
	// The write-authority family, for the same reason EdgeReadScope is here:
	// each OPENS with a member of the EnsureVisible family and then narrows
	// further. EnsureWritable calls EnsureVisible, EnsureWritableLive calls
	// EnsureVisibleLive, and HoldWritableLive is EnsureWritableLive followed by
	// the subject lock — so a read reaching any of them has applied the row
	// bound as surely as one calling the visible half directly, and strictly
	// more besides.
	//
	// Their absence was a gap rather than a policy, and it pushed in the wrong
	// direction: a writer that correctly took the STRONGER probe reported as
	// unscoped, and the fix a reader would reach for from that message is a
	// second, weaker call over the same row.
	"EnsureWritable": true, "EnsureWritableLive": true, "HoldWritableLive": true,
	// The whole-record admissions open with the object grant and then call
	// EnsureVisible and EnsureWritableLive, so they bound the row the same way.
	"EnsureReadable": true, "EnsureChangeable": true,
	// VisibleSubset renders VisiblePredicate over the ids it is handed, so a
	// projection whose references pass through it is bounded row by row.
	// It counts at function granularity, as EnsureVisible and VisibleTo do.
	"VisibleSubset": true, "PassingSubset": true, "ActivityContentSubset": true, "ActivityDiscoverSubset": true, "ActivityAccessOf": true, "SignalVisibleLiveSubset": true, "RelationshipVisibleSubset": true,
	"ProjectCompanyPredicates": true, "ProjectCustomerSQL": true, "ProjectCompanyEdgesSQL": true, // company scope
}

// referenceSite is one SQL select list in the compose tier that names a
// row-scoped record's id column.
type referenceSite struct {
	dir, recv, fn string
	line          int
	table         string
}

// censusedModules are the module packages this census reaches, admitted ONE AT
// A TIME as their sites are read and ratified.
//
// A list, and it is the honest shape for the state this is in rather than a
// permanent one. `internal/modules` holds 96 sites of this shape, and widening
// to the tier in one step would mean 96 waivers written in one sitting — a
// waiver list nobody read is worse than no gate, because it reads as handled.
// So the roots grow one package at a time, each with its sites actually read,
// and this slice is the visible measure of how far that has got: what is not in
// it is not claimed.
//
// It is NOT the end state. What the census wants is gatekit.Scope over the whole
// tier, where a site outside every root FAILS rather than being invisible — a
// negative sweep is what makes a root a proof instead of a claim. That needs
// every module ratified first, which is what this list is for getting to.
//
// Issue 799 carries the per-module counts, so the next slice can be picked by
// size rather than by grepping.
var censusedModules = []string{
	"internal/modules/commissions",
	"internal/modules/contracts",
	"internal/modules/dealrooms",
	"internal/modules/forecasting",
	"internal/modules/projects",
	"internal/modules/signals",
}

func TestEveryComposeReadOfARecordReferenceAppliesItsRowScope(t *testing.T) {
	t.Parallel()
	defer unscopedReferenceReads.AssertAllMatched(t)

	tables := rowScopedTables(t)
	pkgs, sites := referenceSites(t, referenceVocabulary{
		tables:  tables,
		columns: referenceColumns(t, tables),
		edge:    relationshipEndpointTables(t),
	})
	if len(sites) < wantMinimumScopedSites {
		t.Fatalf("only %d record-reference reads found in %s, want at least %d — the SQL extractor lost its source",
			len(sites), composeTier, wantMinimumScopedSites)
	}
	// PER ROOT, not a total. An aggregate floor cannot see ONE root going dark:
	// six roots contributing about one site each stay above any floor low enough
	// not to be brittle, so the root the extractor stopped reading reports PASS —
	// which is the failure this is here to catch, wearing the shape of the guard
	// against it.
	inModules := map[string]int{}
	for _, site := range sites {
		for _, root := range censusedModules {
			if site.dir == root || strings.HasPrefix(site.dir, root+"/") {
				inModules[root]++
			}
		}
	}
	for _, root := range censusedModules {
		if inModules[root] == 0 {
			t.Errorf("%s is a censused root and the extractor found no record-reference read in it — "+
				"either its sites were removed, in which case drop the root and its waivers, or the "+
				"extractor has stopped reading it and this root is being reported clean without being read",
				root)
		}
	}

	for _, site := range sites {
		if reachesRowScope(pkgs[site.dir].visibleTo(site.recv), site.fn, site.table, map[string]bool{}) {
			continue
		}
		if unscopedReferenceReads.Waived(t, site.dir+":"+site.fn) {
			continue
		}
		t.Errorf("%s:%d: %s hands back a %s reference and reaches no row-scope clause (directly or via same-package "+
			"helpers) — a persisted reference is re-checked when it is SERVED, not trusted from when it was written; "+
			"apply auth.ScopeClauseFor/EnsureVisible for %q, or ratify the read in unscopedReferenceReads",
			site.dir, site.line, site.fn, site.table, site.table)
	}
}

// rowScopedTables reads platform/auth's own ownerScopedTables, resolving the
// table-name consts the map is keyed by. Deriving the vocabulary rather than
// restating it is what makes a newly row-scoped table widen this census on its
// own; a restated copy would go quietly stale instead.
func rowScopedTables(t *testing.T) map[string]bool {
	t.Helper()
	consts := map[string]string{}
	// Keyed by the key as WRITTEN, valued by whether it was written as an
	// identifier — a const still owed a resolution — rather than as a literal
	// that already IS the table name.
	var tables map[string]bool
	for _, src := range tierFiles(t, rowScopeVocabularyPkg) {
		for _, decl := range src.File.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
					continue
				}
				if gen.Tok == token.CONST {
					if text, ok := stringConst(value.Values[0]); ok {
						consts[value.Names[0].Name] = text
					}
					continue
				}
				if gen.Tok == token.VAR && value.Names[0].Name == "ownerScopedTables" {
					tables = map[string]bool{}
					collectMapKeys(t, value.Values[0], tables)
				}
			}
		}
	}
	if len(tables) == 0 {
		t.Fatalf("%s declares no ownerScopedTables map — teach this gate where the row-scope vocabulary moved", rowScopeVocabularyPkg)
	}
	// The const pass and the map pass run over the same file set, so a key
	// spelled as an identifier resolves only after both are collected.
	resolved := make(map[string]bool, len(tables))
	for key, spelledAsIdent := range tables {
		text, isConst := consts[key]
		switch {
		case isConst:
			resolved[text] = true
		case spelledAsIdent:
			// An identifier this pass did not collect a const for resolves to
			// nothing, and taking its NAME for a table name would drop a real
			// table out of the vocabulary while the census went on reading
			// green over the reads that reference it. That is the quiet
			// narrowing this gate exists to refuse, so it refuses it here too
			// rather than only in the tier it judges.
			t.Fatalf("%s: ownerScopedTables is keyed by %s, which resolves to no string const this pass collected "+
				"(it reads single-name const specs in this package only) — teach this gate where the table name is declared",
				rowScopeVocabularyPkg, key)
		default:
			resolved[key] = true
		}
	}
	return resolved
}

// collectMapKeys records a map literal's keys as written — a string literal by
// its text, an identifier by its name — saying which of the two each was, so
// an identifier that never resolves is a finding rather than a table name.
func collectMapKeys(t *testing.T, expr ast.Expr, into map[string]bool) {
	t.Helper()
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		t.Fatalf("%s: ownerScopedTables is no longer a composite literal — teach this gate the new shape", rowScopeVocabularyPkg)
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			t.Fatalf("%s: ownerScopedTables holds a non key/value element — teach this gate the new shape", rowScopeVocabularyPkg)
		}
		switch key := kv.Key.(type) {
		case *ast.Ident:
			into[key.Name] = true
		case *ast.BasicLit:
			text, ok := stringConst(key)
			if !ok {
				t.Fatalf("%s: ownerScopedTables is keyed by a non-string literal", rowScopeVocabularyPkg)
			}
			into[text] = false
		default:
			t.Fatalf("%s: ownerScopedTables holds an unreadable key %T", rowScopeVocabularyPkg, kv.Key)
		}
	}
}

// stringConst is gatekit.LiteralText's question with the opposite answer for one
// case, and the difference is deliberate: a literal strconv cannot unquote is
// DROPPED here, where gatekit keeps its raw form.
//
// Each is right for its own gate. gatekit's censuses ask "does this text name a
// table" — a raw form still answers that, and dropping it would leave a read
// nobody judged. This gate parses SQL structurally, and a literal it cannot
// unquote is text it cannot locate a projection inside; treating the quoted form
// as SQL would make it find columns at the wrong offsets and report a bound as
// missing.
func stringConst(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}

// rowScopeFnInfo is what this gate needs about one function: whether its body
// applies a row scope, and the names it mentions (the resolution edges).
type rowScopeFnInfo struct {
	// scopes are the tables this function bounds directly, anyTable among them
	// when a spelling names none. A SET rather than a flag: a function that
	// probes a deal has not bounded the company it also projects, and
	// counting probes instead of matching them is what would have read green
	// over #1876.
	scopes map[string]bool
	calls  map[string]bool
}

// rowScopePkg is one package's function index, bucketed by receiver — the ""
// bucket holding package-level functions, which every receiver may call. The
// bucketing is rbacgate's, and for its reason: a handler and a store in one
// package routinely spell the same method name, and a flat index lets one
// answer for the other.
type rowScopePkg map[string]map[string]*rowScopeFnInfo

func (p rowScopePkg) visibleTo(recv string) map[string]*rowScopeFnInfo {
	fns := make(map[string]*rowScopeFnInfo, len(p[""])+len(p[recv]))
	maps.Copy(fns, p[""])
	for name, info := range p[recv] {
		if pkgLevel, both := fns[name]; both {
			// Two same-named functions the index cannot tell apart at a call
			// site: union them into a third value rather than folding one into
			// the other, which would leak this receiver's edges into the next.
			merged := &rowScopeFnInfo{scopes: map[string]bool{}, calls: map[string]bool{}}
			for table := range pkgLevel.scopes {
				merged.scopes[table] = true
			}
			for table := range info.scopes {
				merged.scopes[table] = true
			}
			for _, src := range []*rowScopeFnInfo{pkgLevel, info} {
				for call := range src.calls {
					merged.calls[call] = true
				}
			}
			fns[name] = merged
			continue
		}
		fns[name] = info
	}
	return fns
}

// reachesRowScope resolves the obligation transitively over same-package calls;
// seen breaks recursion cycles.
//
// The obligation is PER TABLE. A read that projects a company satisfies
// nothing by probing a deal — that is #1876 exactly, and a gate that counted
// probes would have gone green over it and then certified it, because the
// obvious way to quiet such a gate is to add a probe over whatever table the
// function already had in hand.
func reachesRowScope(fns map[string]*rowScopeFnInfo, name, table string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	info, indexed := fns[name]
	if !indexed {
		return false
	}
	if info.scopes[table] || info.scopes[anyTable] {
		return true
	}
	for call := range info.calls {
		if _, indexed := fns[call]; indexed && reachesRowScope(fns, call, table, seen) {
			return true
		}
	}
	return false
}

// referenceSites indexes the compose tier and returns every SQL select list in
// it that names a row-scoped record's id column, with the function it sits in.
//
// SQL lives in two places, and both are read. A literal inside a function body
// attributes to that function directly. A query grown long enough to move to a
// package-level var (signalextractrule.go's dueThreadsQuery is the standing
// example) attributes to every function that mentions the var's name: leaving
// declarations unread would let any query walk out of this census by being
// promoted, which is the quiet narrowing the extractor floor below exists to
// refuse.
func referenceSites(t *testing.T, vocab referenceVocabulary) (map[string]rowScopePkg, []referenceSite) {
	pkgs, sites := referenceSitesIn(t, composeTier, vocab)
	for _, root := range censusedModules {
		morePkgs, moreSites := referenceSitesIn(t, root, vocab)
		maps.Copy(pkgs, morePkgs)
		sites = append(sites, moreSites...)
	}
	return pkgs, sites
}

// referenceSitesIn is referenceSites over one named tier, so a second tier can
// be judged by the same index rather than by a copy of it.
func referenceSitesIn(t *testing.T, tier string, vocab referenceVocabulary) (map[string]rowScopePkg, []referenceSite) {
	t.Helper()
	pkgs := map[string]rowScopePkg{}
	queryVars := map[string]map[string][]referenceSite{}
	type funcUse struct {
		at     referenceSite
		idents map[string]bool
	}
	var uses []funcUse
	var sites []referenceSite
	for _, src := range tierFiles(t, tier) {
		dir := filepath.ToSlash(filepath.Dir(src.Path))
		if pkgs[dir] == nil {
			pkgs[dir] = rowScopePkg{}
		}
		for _, decl := range src.File.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				collectQueryVars(gen, vocab, dir, src, queryVars)
				continue
			}
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			recv := receiverName(fn)
			if pkgs[dir][recv] == nil {
				pkgs[dir][recv] = map[string]*rowScopeFnInfo{}
			}
			info := pkgs[dir][recv][fn.Name.Name]
			if info == nil {
				info = &rowScopeFnInfo{scopes: map[string]bool{}, calls: map[string]bool{}}
				pkgs[dir][recv][fn.Name.Name] = info
			}
			// Seeded without a line: every site reports the line of the SQL that
			// holds the reference, which is what a reader has to go and look at.
			at := referenceSite{dir: dir, recv: recv, fn: fn.Name.Name}
			idents := map[string]bool{}
			sites = append(sites, indexFuncBody(fn, info, vocab, at, src, idents)...)
			uses = append(uses, funcUse{at: at, idents: idents})
		}
	}
	for _, use := range uses {
		for name, varSites := range queryVars[use.at.dir] {
			if !use.idents[name] {
				continue
			}
			for _, site := range varSites {
				site.recv, site.fn = use.at.recv, use.at.fn
				sites = append(sites, site)
			}
		}
	}
	return pkgs, sites
}

// collectQueryVars records the reference sites held by a package-level string
// declaration — a query var or const, including one assembled by `+`. The line
// points into the declaration itself, where the SQL is.
func collectQueryVars(gen *ast.GenDecl, vocab referenceVocabulary, dir string, src tierFile, into map[string]map[string][]referenceSite) {
	if gen.Tok != token.VAR && gen.Tok != token.CONST {
		return
	}
	for _, spec := range gen.Specs {
		value, ok := spec.(*ast.ValueSpec)
		if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
			continue
		}
		sql, holdsLiteral := concatenatedSQL(value.Values[0], map[ast.Node]bool{})
		if !holdsLiteral {
			continue
		}
		for _, ref := range referencedTables(sql, vocab) {
			if into[dir] == nil {
				into[dir] = map[string][]referenceSite{}
			}
			into[dir][value.Names[0].Name] = append(into[dir][value.Names[0].Name], referenceSite{
				dir: dir, table: ref.table, line: src.Line(value.Pos()) + ref.lineOffset,
			})
		}
	}
}

// indexFuncBody records one function's row-scope calls and edges, and returns
// the reference sites its SQL holds.
func indexFuncBody(fn *ast.FuncDecl, info *rowScopeFnInfo, vocab referenceVocabulary, at referenceSite, src tierFile, idents map[string]bool) []referenceSite {
	var sites []referenceSite
	// A statement assembled by `+` is read as ONE query, and its parts are not
	// read again on their own. Half a statement is the shape that reads green
	// for the wrong reason: the projection sits in the first fragment and the
	// predicate that bounds it in the last, so each half alone looks unbounded.
	joined := map[ast.Node]bool{}
	record := func(sql string, pos token.Pos) {
		for _, ref := range referencedTables(sql, vocab) {
			site := at
			site.table, site.line = ref.table, src.Line(pos)+ref.lineOffset
			sites = append(sites, site)
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			// CALLS, not every selector: `item.Rank` is a struct field and
			// `BriefEngine.Rank` is the ranking pass, and a name-keyed index
			// that reads the first as an edge to the second lets a scoped
			// function vouch for an unscoped one that merely shares a word.
			// That is not hypothetical — it is what let a first draft of this
			// gate pass over both halves of #632.
			switch fun := node.Fun.(type) {
			case *ast.Ident:
				info.calls[fun.Name] = true
			case *ast.SelectorExpr:
				if pkg, isPkg := fun.X.(*ast.Ident); isPkg && pkg.Name == "auth" {
					if rowScopeSpellings[fun.Sel.Name] {
						for _, table := range vocab.scopedBy(fun.Sel.Name, node.Args) {
							info.scopes[table] = true
						}
					}
					return true
				}
				info.calls[fun.Sel.Name] = true
			}
		case *ast.BinaryExpr:
			if node.Op != token.ADD || joined[node] {
				return true
			}
			if sql, holdsLiteral := concatenatedSQL(node, joined); holdsLiteral {
				record(sql, node.Pos())
			}
		case *ast.BasicLit:
			if text, isString := stringConst(node); isString && !joined[node] {
				record(text, node.Pos())
			}
		case *ast.Ident:
			// The names this body mentions, so a package-level query var's
			// sites can be attributed to the functions that actually run it.
			idents[node.Name] = true
		}
		return true
	})
	return sites
}

// concatenatedSQL flattens a `+` chain into the one string it builds, marking
// the literals it consumed so the walk does not re-read them alone. A part that
// is not a literal — an interpolated clause, a helper's return — renders as an
// inert placeholder: it stands for text this gate cannot see, and must not read
// as a predicate the query does not provably have.
func concatenatedSQL(expr ast.Expr, joined map[ast.Node]bool) (string, bool) {
	switch node := expr.(type) {
	case *ast.BasicLit:
		text, isString := stringConst(node)
		if !isString {
			return " ~ ", false
		}
		joined[node] = true
		return text, true
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return " ~ ", false
		}
		joined[node] = true
		left, leftLiteral := concatenatedSQL(node.X, joined)
		right, rightLiteral := concatenatedSQL(node.Y, joined)
		return left + right, leftLiteral || rightLiteral
	case *ast.ParenExpr:
		return concatenatedSQL(node.X, joined)
	default:
		return " ~ ", false
	}
}

// tableReference is one row-scoped record id found in a select list, with how
// many lines into the SQL literal it sits.
type tableReference struct {
	table      string
	lineOffset int
}

// fkColumn matches a qualified or bare `<something>_id` column reference.
var fkColumn = regexp.MustCompile(`\b(?:[A-Za-z_][\w]*\.)?([a-z_]+)_id\b`)

// referencedTables finds the row-scoped record ids a SQL statement's SELECT
// LISTS hand back. The list, not the whole statement: a `<table>_id` in a WHERE
// or a JOIN condition is how a query NARROWS, and reading those as disclosures
// would flag the row-scope clauses themselves.
// referenceVocabulary is what a reference IS: the row-scoped tables, and the
// columns that point at one. The two travel together because neither answers
// the question alone — a column is a reference because of the table it names,
// and a table is reachable through columns that do not carry its name.
type referenceVocabulary struct {
	tables  map[string]bool
	columns map[string]string
	// edge is what the endpoint conjunction bounds — the relationship and every
	// endpoint table it names — read out of platform/auth rather than restated.
	edge map[string]bool
}

// scopedBy is the tables one row-scope call bounds.
func (v referenceVocabulary) scopedBy(spelling string, args []ast.Expr) []string {
	table := scopedTable(spelling, args)
	if table != edgeEndpoints {
		return []string{table}
	}
	tables := make([]string, 0, len(v.edge))
	for endpoint := range v.edge {
		tables = append(tables, endpoint)
	}
	return tables
}

func referencedTables(sql string, vocab referenceVocabulary) []tableReference {
	projected := projectedBytes(sql)
	var found []tableReference
	seen := map[string]bool{}
	add := func(table string, at int) {
		if seen[table] {
			return
		}
		seen[table] = true
		found = append(found, tableReference{table: table, lineOffset: strings.Count(sql[:at], "\n")})
	}
	counted := countedBytes(sql)
	for _, at := range fkColumn.FindAllStringSubmatchIndex(sql, -1) {
		table := sql[at[2]:at[3]]
		if !projected[at[0]] || counted[at[0]] || !vocab.tables[table] || boundToCallerArgument(sql, table+"_id") {
			continue
		}
		add(table, at[0])
	}
	// The columns the name-derived pass above cannot see: an FK named for its
	// ROLE. The schema says which table each one points at, so a reference is
	// found by what it REFERS TO rather than by what it is called.
	for column, table := range vocab.columns {
		if column == table+"_id" || !vocab.tables[table] || !strings.Contains(sql, column) || boundToCallerArgument(sql, column) {
			continue
		}
		at := namedColumn(column).FindStringIndex(sql)
		if at == nil || !projected[at[0]] || counted[at[0]] {
			continue
		}
		add(table, at[0])
	}
	return found
}

// namedColumn matches one column by name, optionally qualified by an alias.
func namedColumn(column string) *regexp.Regexp {
	return compiledPattern(`\b(?:[A-Za-z_][\w]*\.)?` + column + `\b`)
}

// countedBytes marks the bytes inside a count(), which hands back a NUMBER.
//
// count is the whole list, and one entry is the honest length of it. sum and
// avg over an id are nonsense nobody writes, while min and max over a uuid
// return an id — so widening this to "aggregates" would start dropping real
// references. array_agg and json_agg are the case that proves the rule: they
// wrap ids and hand every one of them back, so they must stay visible here.
//
// It exists because an account's stakeholder TOTAL is deliberately counted past
// the caller's contact scope — the difference between that total and the visible
// set is what "contacts you cannot see" means on the coverage card, and a scope
// clause there would collapse it to zero and report every account complete.
func countedBytes(sql string) []bool {
	counted := make([]bool, len(sql)+1)
	// Both spellings: the tree writes count() lower-case today, and a mask that
	// saw one of them would report the other's references and be argued with
	// rather than read.
	starts := append(keywordOffsets(sql, "count"), keywordOffsets(sql, "COUNT")...)
	for _, start := range starts {
		depth, from := 0, -1
		for i := start; i < len(sql); i++ {
			switch sql[i] {
			case '(':
				if depth == 0 {
					from = i
				}
				depth++
			case ')':
				depth--
				if depth == 0 {
					for j := from; j <= i; j++ {
						counted[j] = true
					}
					i = len(sql)
				}
			}
			if depth == 0 && from >= 0 {
				break
			}
		}
	}
	return counted
}

// projectedBytes marks which bytes of a statement sit in a SELECT's projection.
//
// It is a two-pass mask because the two are not the same set. A subquery inside
// a projection is projected — a scalar subselect hands its column back through
// the outer row — but only up to its OWN from: everything after that is the
// subquery's own reading, and a correlated `WHERE e.contact_id = p.id` there is
// a join condition wearing the outer projection's clothes. So: unmask every
// projection, then re-mask every select's from-onwards region.
func projectedBytes(sql string) []bool {
	selects := selectLists(sql)
	projected := make([]bool, len(sql)+1)
	for _, s := range selects {
		for i := s.from; i < s.to; i++ {
			projected[i] = true
		}
	}
	for _, s := range selects {
		for i := s.to; i < s.stop; i++ {
			projected[i] = false
		}
	}
	return projected
}

// boundToCallerArgument reports whether the statement also FILTERS on the same
// id column against a query argument — `contact_id = ANY($1)`, `deal_id = $2`.
//
// Such a read answers a subset of the ids it was handed, so it discloses no
// reference the caller did not already hold; the row scope belongs on the read
// that produced that list, one level up, and probing again here would be a
// second enforcement of one rule with its own way of being wrong. company360's
// contact sections and network's departure test are both written that way and
// say so in their own comments.
//
// The limit is worth stating rather than discovering: the gate then trusts the
// CALLER to have scoped the ids it passes down. What it still catches is what
// both halves of #632 were — a query that DISCOVERS references, keyed on
// something other than the referenced record itself.
func boundToCallerArgument(sql, column string) bool {
	return compiledPattern(
		`\b(?:[A-Za-z_][\w]*\.)?` + column + `\s*(?:=|IN)\s*(?:ANY\s*\(\s*)?(?:\$\d+|@[A-Za-z_][\w]*)`).MatchString(sql)
}

// selectSpan locates one SELECT: [from, to) is its projection, and [to, stop)
// the rest of its own query — the clauses that narrow rather than answer.
type selectSpan struct{ from, to, stop int }

// selectLists returns a span for every SELECT in the statement. The projection
// runs from just after the keyword to the FROM that closes it at the same paren
// depth; the query itself runs on to the paren that encloses it, or to the end.
//
// Nested selects are found on their own pass as well as inside an outer span,
// which is right rather than redundant: a scalar subquery in a projection hands
// its column back through the outer row, while its own predicates do not.
func selectLists(sql string) []selectSpan {
	var lists []selectSpan
	for _, start := range keywordOffsets(sql, "SELECT") {
		from := start + len("SELECT")
		depth, to, stop := 0, -1, len(sql)
		for i := from; i < len(sql); i++ {
			switch sql[i] {
			case '(':
				depth++
				continue
			case ')':
				if depth == 0 {
					// This select is a subquery, and its enclosing paren is
					// where everything it can say about itself ends.
					stop = i
					i = len(sql)
					continue
				}
				depth--
				continue
			}
			if depth == 0 && to < 0 && isKeywordAt(sql, i, "FROM") {
				to = i
			}
		}
		if to < 0 || to > stop {
			// No FROM of its own: the whole thing is projection.
			to = stop
		}
		lists = append(lists, selectSpan{from: from, to: to, stop: stop})
	}
	return lists
}

// keywordOffsets finds each word-bounded occurrence of an uppercase SQL
// keyword. This tree writes its SQL keywords uppercase and its identifiers
// lowercase, which is what lets the match stay case-sensitive and so never
// mistake a column named `from` for the clause.
func keywordOffsets(sql, keyword string) []int {
	var at []int
	for i := 0; i+len(keyword) <= len(sql); i++ {
		if isKeywordAt(sql, i, keyword) {
			at = append(at, i)
		}
	}
	return at
}

func isKeywordAt(sql string, i int, keyword string) bool {
	if i+len(keyword) > len(sql) || sql[i:i+len(keyword)] != keyword {
		return false
	}
	if i > 0 && isSQLWordByte(sql[i-1]) {
		return false
	}
	end := i + len(keyword)
	return end == len(sql) || !isSQLWordByte(sql[end])
}

func isSQLWordByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// tierFile is one swept source file plus the offsets to report positions in.
type tierFile struct {
	Path string
	File *ast.File
	fset *token.FileSet
}

func (p tierFile) Line(pos token.Pos) int { return p.fset.Position(pos).Line }

// tierFiles parses every production Go file under one subtree. Test and
// integration-tagged sources are excluded for the reason the other gates
// exclude them: the obligation binds code that can reach a shipped binary.
func tierFiles(t *testing.T, root string) []tierFile {
	t.Helper()
	fset := gatekit.SourceFileSet()
	var files []tierFile
	err := gatekit.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") || isIntegrationTagged(path) {
			return err
		}
		parsed, parseErr := gatekit.ParseFile(path, 0)
		if parseErr != nil {
			return parseErr
		}
		files = append(files, tierFile{Path: filepath.ToSlash(path), File: parsed, fset: fset})
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	if len(files) == 0 {
		t.Fatalf("%s holds no production Go files — teach this gate where the tier moved", root)
	}
	return files
}
