// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// Suggestion dismissals end to end, over a real database.
//
// A dismissal is per user and keyed on evidence, so silencing advice must
// silence it for exactly one rep and stop silencing it when the situation
// changes — the part the rules alone (compose/company360/suggestions_test.go) cannot state.
//
// Every fixture sets its timestamps explicitly. The read's clock is pinned to
// company360Clock while the database's now() is not, so a fixture on now() would
// land on the wrong side of a stale-thread window by accident.

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// wellFormedFingerprint has the shape the endpoint accepts, so a test about the
// RECORD gate is not answered by the body check instead.
const wellFormedFingerprint = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// Dismissing a listed suggestion must reveal the next one, not shrink the card.
//
// The display cap is applied AFTER dismissals are filtered out. Capping first
// spends a slot on a row the rep has already dealt with, so a rep who judges
// five suggestions on a busy account ends up with an empty card and stalled
// deals they were never shown.
func TestDismissingASuggestionRevealsTheNextOne(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// Seven stalled deals, more than the card lists.
	for i := range 7 {
		deal := e.SeedDeal(t, fmt.Sprintf("Deal %d", i), pipelineID, stage, &e.Rep1)
		e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
			WHERE id = $1`, deal, company.UUID, company360Clock.AddDate(0, 0, -200-i))
	}

	before, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	listed := stalledFingerprints(*before.Suggestions)
	if len(listed) < 2 {
		t.Fatalf("only %d stalled suggestions listed, want the card's full complement", len(listed))
	}
	if err := svc.DismissSuggestion(rep, company, listed[0], nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	after, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("re-assemble: %v", err)
	}
	remaining := stalledFingerprints(*after.Suggestions)
	if len(remaining) != len(listed) {
		t.Errorf("stalled suggestions went from %d to %d after one dismissal — "+
			"the cap was applied before the filter, so judging a row cost a slot",
			len(listed), len(remaining))
	}
	for _, fingerprint := range remaining {
		if fingerprint == listed[0] {
			t.Error("the dismissed suggestion is still listed")
		}
	}
}

// stalledFingerprints is the stalled-deal rows of one answer, in order.
func stalledFingerprints(found []companiesapi.Company360Suggestion) []string {
	out := make([]string, 0, len(found))
	for _, suggestion := range found {
		if string(suggestion.Kind) == "stalled_deal" {
			out = append(out, suggestion.Fingerprint)
		}
	}
	return out
}

// A judgment the rep made is never resurrected, however many they make.
//
// The suggestion set is bounded only by the account's own data, so any
// count-bounded retention on the dismissals would eventually delete the earliest
// ones and bring that advice back. A rep who works through a busy account has to
// be able to reach the end of it.
func TestNoDismissalIsEverResurrected(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// More stalled deals than any retention bound would plausibly keep.
	const stalled = 60
	for i := range stalled {
		deal := e.SeedDeal(t, fmt.Sprintf("Deal %d", i), pipelineID, stage, &e.Rep1)
		e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
			WHERE id = $1`, deal, company.UUID, company360Clock.AddDate(0, 0, -200-i))
	}

	// Work the card the way a rep does: dismiss what it offers, re-read, repeat,
	// until it stops offering stalled deals.
	judged := map[string]bool{}
	for round := range stalled + 2 {
		view, err := svc.Assemble(rep, company)
		if err != nil {
			t.Fatalf("assemble in round %d: %v", round, err)
		}
		offered := stalledFingerprints(*view.Suggestions)
		if len(offered) == 0 {
			break
		}
		for _, fingerprint := range offered {
			if judged[fingerprint] {
				t.Fatalf("round %d re-offered a suggestion this rep already dismissed", round)
			}
			if err := svc.DismissSuggestion(rep, company, fingerprint, nil); err != nil {
				t.Fatalf("dismiss in round %d: %v", round, err)
			}
			judged[fingerprint] = true
		}
	}
	if len(judged) != stalled {
		t.Errorf("worked through %d suggestions, want all %d stalled deals reachable", len(judged), stalled)
	}

	// And the card is genuinely empty of them now, not merely quiet this round.
	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("final assemble: %v", err)
	}
	if left := stalledFingerprints(*view.Suggestions); len(left) != 0 {
		t.Errorf("%d stalled suggestions left after dismissing every one", len(left))
	}
	if view.SuggestionsDropped == nil || *view.SuggestionsDropped != 0 {
		t.Errorf("suggestions_dropped = %v with nothing left to show", view.SuggestionsDropped)
	}
}

// A dismissed stall comes back when the deal stalls AGAIN, end to end.
//
// The unit test pins the fingerprint; this pins that the read produces the
// changed one, so the two halves cannot pass while disagreeing.
func TestADismissedStallReturnsWhenTheDealStallsAgain(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	deal := e.SeedDeal(t, "Renewal", pipelineID, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
		WHERE id = $1`, deal, company.UUID, company360Clock.AddDate(0, 0, -200))

	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	first := stalledFingerprints(*view.Suggestions)
	if len(first) != 1 {
		t.Fatalf("got %d stalled suggestions, want the one seeded deal", len(first))
	}
	if err := svc.DismissSuggestion(rep, company, first[0], nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	if after, err := svc.Assemble(rep, company); err != nil {
		t.Fatalf("re-assemble: %v", err)
	} else if left := stalledFingerprints(*after.Suggestions); len(left) != 0 {
		t.Fatalf("%d stalled suggestions right after dismissing the only one", len(left))
	}

	// The deal is worked, and then goes quiet again for longer than the window.
	e.WsExec(t, `UPDATE deal SET last_activity_at = $2 WHERE id = $1`,
		deal, company360Clock.AddDate(0, 0, -90))

	again, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble after the second stall: %v", err)
	}
	second := stalledFingerprints(*again.Suggestions)
	if len(second) != 1 {
		t.Fatalf("the second stall raised %d suggestions, want 1 — the first dismissal "+
			"silenced this deal for good", len(second))
	}
	if second[0] == first[0] {
		t.Error("the second stall reuses the first stall's fingerprint")
	}
}

// A deferral cannot resurrect a dismissal, however it is moved.
//
// "The customer asked us to wait" suppresses the stall while the wait runs, so no
// advice is due for a dismissal to affect. What must never happen is the wait being
// set, expiring and then CLEARED, walking the deal back to a shape the rep already
// dismissed — the earlier fingerprint would come back to life and silence advice
// they may have been shown again in between. The fingerprint carries only the idle
// instant, which activities advance with greatest() and nothing lowers.
func TestADeferralNeverResurrectsADismissal(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	deal := e.SeedDeal(t, "Renewal", pipelineID, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
		WHERE id = $1`, deal, company.UUID, company360Clock.AddDate(0, 0, -200))

	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	dismissed := stalledFingerprints(*view.Suggestions)
	if len(dismissed) != 1 {
		t.Fatalf("got %d stalled suggestions, want the one seeded deal", len(dismissed))
	}
	if err := svc.DismissSuggestion(rep, company, dismissed[0], nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	// A live deferral: the deal is not stalled, so nothing is advised either way.
	e.WsExec(t, `UPDATE deal SET wait_until = $2 WHERE id = $1`,
		deal, company360Clock.AddDate(0, 0, 30))
	held, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble while deferred: %v", err)
	}
	if left := stalledFingerprints(*held.Suggestions); len(left) != 0 {
		t.Errorf("%d stalled suggestions while the deal is deferred", len(left))
	}

	// The deferral expires, and is then cleared. Neither may hand back advice the
	// rep dismissed, and neither may lose a dismissal they still hold.
	for _, step := range []struct {
		name string
		wait any
	}{
		{"the deferral expires", company360Clock.AddDate(0, 0, -5)},
		{"the deferral is cleared", nil},
	} {
		e.WsExec(t, `UPDATE deal SET wait_until = $2 WHERE id = $1`, deal, step.wait)
		again, err := svc.Assemble(rep, company)
		if err != nil {
			t.Fatalf("assemble after %s: %v", step.name, err)
		}
		if left := stalledFingerprints(*again.Suggestions); len(left) != 0 {
			t.Errorf("after %s the card offers %d stalled suggestions, want the rep's "+
				"dismissal to still hold — nothing was worked on this deal", step.name, len(left))
		}
	}

	// Working the deal is what ends the silence.
	e.WsExec(t, `UPDATE deal SET last_activity_at = $2 WHERE id = $1`,
		deal, company360Clock.AddDate(0, 0, -90))
	worked, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble after the deal was worked: %v", err)
	}
	fresh := stalledFingerprints(*worked.Suggestions)
	if len(fresh) != 1 {
		t.Fatalf("the new stall raised %d suggestions, want 1", len(fresh))
	}
	if fresh[0] == dismissed[0] {
		t.Error("the new stall reuses the dismissed fingerprint")
	}
}

// Advancing the deal re-arms the advice; re-selecting its stage does not.
//
// A stage advance is the most deliberate kind of work there is on a deal, and it
// moves no timestamp the stall rule reads — so a fingerprint built from that rule's
// own inputs would keep the advice silenced through every stage the deal reached.
// It goes through deals.AdvanceDeal rather than an UPDATE, because what the episode
// counts is the history row that path writes.
func TestAdvancingADealReArmsDismissedStallAdvice(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	next := secondOpenStage(t, e, pipelineID, stage)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	deal := e.SeedDeal(t, "Renewal", pipelineID, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
		WHERE id = $1`, deal, company.UUID, company360Clock.AddDate(0, 0, -200))

	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	dismissed := stalledFingerprints(*view.Suggestions)
	if len(dismissed) != 1 {
		t.Fatalf("got %d stalled suggestions, want the one seeded deal", len(dismissed))
	}
	if err := svc.DismissSuggestion(rep, company, dismissed[0], nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	if quiet, err := svc.Assemble(rep, company); err != nil {
		t.Fatalf("re-assemble: %v", err)
	} else if left := stalledFingerprints(*quiet.Suggestions); len(left) != 0 {
		t.Fatalf("%d stalled suggestions right after dismissing the only one", len(left))
	}

	// The deal moves to another OPEN stage, so it stays a candidate. Nothing logs
	// an activity, so the stall rule's own inputs are unchanged and the deal is
	// still stalled — but it has plainly been worked.
	if _, err := e.Deals.AdvanceDeal(e.As(e.Rep1, nil, testworkspace.AdminPerms),
		ids.From[ids.DealKind](deal), deals.AdvanceDealInput{ToStageID: next}); err != nil {
		t.Fatalf("advancing the deal: %v", err)
	}

	after, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble after the advance: %v", err)
	}
	fresh := stalledFingerprints(*after.Suggestions)
	if len(fresh) != 1 {
		t.Fatalf("the advanced deal raised %d stalled suggestions, want 1 — the "+
			"dismissal outlasted a stage the rep never judged", len(fresh))
	}
	if fresh[0] == dismissed[0] {
		t.Error("the advanced deal reuses the dismissed fingerprint")
	}

	// Now the other half. The rep judges the new advice, and then someone opens the
	// stage picker and re-selects the stage the deal is already in. That writes a
	// history row and is not work, so the advice must stay dismissed.
	//
	// The dismissal has to happen HERE, after the advance: asserting against the
	// pre-advance fingerprint would hold whether or not the no-op row is counted,
	// which is a test that cannot fail for the behaviour it names.
	if err := svc.DismissSuggestion(rep, company, fresh[0], nil); err != nil {
		t.Fatalf("dismiss the post-advance advice: %v", err)
	}
	if _, err := e.Deals.AdvanceDeal(e.As(e.Rep1, nil, testworkspace.AdminPerms),
		ids.From[ids.DealKind](deal), deals.AdvanceDealInput{ToStageID: next}); err != nil {
		t.Fatalf("re-selecting the same stage: %v", err)
	}

	settled, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble after the no-op: %v", err)
	}
	if left := stalledFingerprints(*settled.Suggestions); len(left) != 0 {
		t.Errorf("re-selecting the same stage handed back %d dismissed suggestions — "+
			"opening the stage picker and changing nothing counted as work", len(left))
	}
}

// secondOpenStage finds another open stage in the pipeline, so a deal can be
// advanced without leaving the open set the suggestion rules read.
func secondOpenStage(t *testing.T, e *recordfixture.Env, pipelineID ids.PipelineID, notThisOne ids.StageID) ids.StageID {
	t.Helper()
	p, err := e.Deals.GetPipeline(e.Admin(), pipelineID)
	if err != nil {
		t.Fatalf("reading the pipeline: %v", err)
	}
	// Dereferencing a nil Stages would surface as a panic somewhere unrelated;
	// the fixture's own precondition should say what is missing.
	if p.Stages == nil {
		t.Fatal("the pipeline read carried no stages, so no advance target exists")
	}
	for _, st := range *p.Stages {
		id := ids.From[ids.StageKind](ids.UUID(st.Id))
		if st.Semantic == "open" && id != notThisOne {
			return id
		}
	}
	t.Fatal("the default pipeline has only one open stage, so a deal cannot advance within it")
	return ids.StageID{}
}

// The no-next-step fingerprint covers every open deal, not the listed ones.
//
// Closing a deal the card never showed still changes the situation the rep
// judged, so a dismissal has to re-arm. A fingerprint built from a fetched page
// would stay in force over a pipeline the account no longer has.
func TestNoNextStepFingerprintFollowsUnlistedDeals(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// Two stalled deals — under the card's cap, so the no-next-step row is
	// listed too — plus a healthy third the stalled listing never mentions.
	var healthy ids.UUID
	for i := range 3 {
		deal := e.SeedDeal(t, fmt.Sprintf("Deal %d", i), pipelineID, stage, &e.Rep1)
		idleSince := company360Clock.AddDate(0, 0, -200)
		if i == 2 {
			idleSince = company360Clock.AddDate(0, 0, -1)
			healthy = deal
		}
		e.WsExec(t, `UPDATE deal SET company_id = $2, created_at = $3, last_activity_at = $3
			WHERE id = $1`, deal, company.UUID, idleSince)
	}

	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	before := fingerprintOfKind(t, *view.Suggestions, "no_next_step")

	e.WsExec(t, `UPDATE deal SET status = 'lost', lost_reason = 'other', closed_at = $2 WHERE id = $1`,
		healthy, company360Clock)

	after, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("re-assemble: %v", err)
	}
	if got := fingerprintOfKind(t, *after.Suggestions, "no_next_step"); got == before {
		t.Error("closing a deal the stalled listing never named left the no-next-step " +
			"fingerprint unchanged — a dismissal would stay in force over a pipeline the account no longer has")
	}
}

// fingerprintOfKind finds the one suggestion of a kind, failing loudly when the
// scenario did not produce it — a test that silently found nothing would pass by
// comparing two empty strings.
func fingerprintOfKind(
	t *testing.T, found []companiesapi.Company360Suggestion, kind string,
) string {
	t.Helper()
	for _, suggestion := range found {
		if string(suggestion.Kind) == kind {
			return suggestion.Fingerprint
		}
	}
	t.Fatalf("no %q suggestion among %+v", kind, found)
	return ""
}

// A dismissal belongs to the rep who made it. One rep judging a suggestion
// must not decide it for their colleague, who has never seen it.
func TestSuggestionDismissalIsPerUser(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	seedUnansweredCall(t, e, company.UUID)

	rep1 := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	rep2 := e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	view, err := svc.Assemble(rep1, company)
	if err != nil {
		t.Fatalf("assemble as the first rep: %v", err)
	}
	if view.Suggestions == nil {
		t.Fatalf("suggestions absent (sections_omitted=%v)", view.SectionsOmitted)
	}
	// Named by kind rather than taken at [0]: a fixture that later grows a deal
	// would put a stalled-deal row first, and this would silently start testing
	// per-user-ness of a rule it was not written for.
	fingerprint := fingerprintOfKind(t, *view.Suggestions, "no_reply")

	if err := svc.DismissSuggestion(rep1, company, fingerprint, nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	after, err := svc.Assemble(rep1, company)
	if err != nil {
		t.Fatalf("re-assemble as the first rep: %v", err)
	}
	for _, suggestion := range *after.Suggestions {
		if suggestion.Fingerprint == fingerprint {
			t.Error("the dismissed suggestion came back for the rep who dismissed it")
		}
	}

	colleague, err := svc.Assemble(rep2, company)
	if err != nil {
		t.Fatalf("assemble as the second rep: %v", err)
	}
	if colleague.Suggestions == nil {
		t.Fatal("suggestions absent for the second rep")
	}
	found := false
	for _, suggestion := range *colleague.Suggestions {
		if suggestion.Fingerprint == fingerprint {
			found = true
		}
	}
	if !found {
		t.Error("the second rep lost a suggestion they never saw — the dismissal is not per user")
	}
}

// The dismissal is keyed on the EVIDENCE, so it stays in force while the
// situation holds and stops applying when the situation is genuinely a new
// one. Without that, the surface would get quieter the longer it ran.
func TestSuggestionDismissalReArmsWhenTheEvidenceChanges(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	seedUnansweredOutbound(t, e, company.UUID)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	first, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	dismissedFingerprint := fingerprintOfKind(t, *first.Suggestions, "no_reply")
	if err := svc.DismissSuggestion(rep, company, dismissedFingerprint, nil); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	// A second unanswered outbound message: the same rule, a different message,
	// so this is a new fact about the account rather than the one already judged.
	seedUnansweredOutbound(t, e, company.UUID)

	again, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("re-assemble: %v", err)
	}
	if again.Suggestions == nil {
		t.Fatal("suggestions absent")
	}
	// It has to be a NO_REPLY with a different fingerprint. Asserting that
	// something fired, or that nothing carries the dismissed fingerprint, both
	// pass on a suggestion from another rule entirely — so fingerprintOfKind
	// fatals when the rule under test stayed silenced.
	reArmed := fingerprintOfKind(t, *again.Suggestions, "no_reply")
	if reArmed == dismissedFingerprint {
		t.Error("the re-armed suggestion carries the dismissed fingerprint")
	}
}

// A dismissal names a record, so it is a read: an account this caller cannot
// see must refuse rather than confirm it exists.
func TestSuggestionDismissalRefusesAnInvisibleAccount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	// Capture-private to Rep3: the one state that hides an account from
	// every other seat.
	companyRaw := e.SeedCompany(t, "Someone else's private account", &e.Rep3)
	e.MakeCapturePrivate(t, "company", companyRaw, e.Rep3)
	company := ids.From[ids.CompanyKind](companyRaw)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// The record gate runs before anything else, so this is a 404 rather than the
	// silent success an unmatched fingerprint gets on a visible account.
	err := svc.DismissSuggestion(rep, company, wellFormedFingerprint, nil)
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("dismiss on an invisible account → %v, want ErrNotFound (existence-hiding)", err)
	}
	if count := e.WsCount(t, `SELECT count(*) FROM suggestion_dismissal`); count != 0 {
		t.Errorf("suggestion_dismissal rows = %d after a refused dismissal, want 0", count)
	}
}

// An agent has no opinion to record. Consuming a human's dismissal on their
// behalf would silence advice that human never saw.
func TestSuggestionDismissalRefusesAnAgent(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))

	err := svc.DismissSuggestion(testworkspace.AgentWithCompanyRead(&e.Fixture), company, wellFormedFingerprint, nil)
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("agent dismissal → %v, want ErrPermissionDenied", err)
	}
}

// A fingerprint the account does not currently raise stores nothing.
//
// That is what bounds the table: without it, every distinct well-formed value a
// caller sends is a row nothing will ever collect — an authenticated write sink
// in their own tenant. It answers success because there is genuinely nothing to
// dismiss, and saying which reason would answer a question the caller has no
// business asking.
func TestSuggestionDismissalStoresNothingForASuggestionTheAccountDoesNotRaise(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// A quiet account raises nothing, so no fingerprint can match.
	for _, forged := range []string{wellFormedFingerprint, strings.Repeat("a", 64)} {
		if err := svc.DismissSuggestion(rep, company, forged, nil); err != nil {
			t.Errorf("dismiss %q → %v, want success with nothing written", forged, err)
		}
	}
	if count := e.WsCount(t, `SELECT count(*) FROM suggestion_dismissal`); count != 0 {
		t.Errorf("suggestion_dismissal rows = %d, want 0 — the endpoint is a write sink", count)
	}

	// And the real one still stores, so the check is not simply refusing everything.
	seedUnansweredOutbound(t, e, company.UUID)
	view, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Suggestions == nil {
		t.Fatal("suggestions absent")
	}
	served := fingerprintOfKind(t, *view.Suggestions, "no_reply")
	if err := svc.DismissSuggestion(rep, company, served, nil); err != nil {
		t.Fatalf("dismiss a served suggestion: %v", err)
	}
	if count := e.WsCount(t, `SELECT count(*) FROM suggestion_dismissal`); count != 1 {
		t.Errorf("suggestion_dismissal rows = %d after dismissing a served suggestion, want 1", count)
	}
}

// A malformed fingerprint is a stated 422, not the silent no-op above — a client
// that mangled the value must be able to tell that from a hit. The shape is
// checked after the record gate, so the refusal cannot double as an existence
// probe.
func TestSuggestionDismissalRefusesAMalformedFingerprint(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	for _, refused := range []string{"", "   ", "not-a-digest", strings.ToUpper(wellFormedFingerprint)} {
		var detailed *httperr.DetailedError
		err := svc.DismissSuggestion(rep, company, refused, nil)
		if !errors.As(err, &detailed) || detailed.Status != http.StatusUnprocessableEntity {
			t.Errorf("fingerprint %q → %v, want a 422 validation error", refused, err)
		}
	}
	if count := e.WsCount(t, `SELECT count(*) FROM suggestion_dismissal`); count != 0 {
		t.Errorf("suggestion_dismissal rows = %d after refused dismissals, want 0", count)
	}
}

// A dismissal made on a project-scoped page has to land.
//
// A fingerprint is derived from the suggestion's EVIDENCE, so advice whose
// evidence is an ACTIVITY carries a different fingerprint on a scoped page from
// the one it carries on the whole account. The dismissal re-derives the
// suggestions to check the caller was really served the one they name, and
// re-deriving unscoped matches nothing: it stores nothing and answers 204,
// which the reader sees as the card refusing to go away.
//
// The no-reply rule is the subject rather than the stalled-deal one beside it.
// A stalled deal is evidenced by the DEAL, which the scope does not narrow, so
// its fingerprint is the same either way and would prove nothing here.
//
// Both halves are asserted: sending the project must make the dismissal stick,
// and not sending it must leave the card alone — otherwise the first half would
// pass against a dismissal that fired on any fingerprint at all.
func TestASuggestionDismissedOnAScopedPageStaysDismissed(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	// AccountRepPerms deliberately carries no project grant, and widening the
	// shared fixture would make the suites that read it as "a rep who cannot see
	// a project" pass while proving nothing. A deep copy, because a plain struct
	// copy shares the Objects map with every one of them.
	perms := testworkspace.AccountRepPerms
	perms.Objects = make(map[string]principal.ObjectGrant, len(testworkspace.AccountRepPerms.Objects)+1)
	maps.Copy(perms.Objects, testworkspace.AccountRepPerms.Objects)
	perms.Objects["project"] = principal.ObjectGrant{Read: true}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)

	newProject := func(name string) ids.ProjectID {
		created, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{
			Name: name, CompanyID: company, Source: "manual",
		})
		if err != nil {
			t.Fatalf("creating %q: %v", name, err)
		}
		return ids.From[ids.ProjectKind](ids.UUID(created.Id))
	}
	erp, other := newProject("ERP rollout"), newProject("Datacentre migration")

	// One unanswered outbound per engagement, both older than the no-reply
	// threshold, the other engagement's the more recent — so the account's
	// newest exchange and the ERP page's newest exchange are different messages,
	// which is what makes the two fingerprints differ at all.
	// The rep logs each mail to a contact there, so the rep is its sender. The
	// mail then waits on the other side, as the rep's own History badge reads it.
	buyer := e.SeedContact(t, "Anna Buyer", &e.Rep1)
	employ(t, e, buyer, company.UUID, "Buyer")
	unanswered := func(subject string, within ids.ProjectID, daysAgo int) {
		at, outbound := company360Clock.AddDate(0, 0, -daysAgo), "outbound"
		logged, _, err := e.Activities.LogActivity(rep, activities.LogActivityInput{
			Kind: "email", Direction: &outbound, Subject: &subject, OccurredAt: &at,
			Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}},
		})
		if err != nil {
			t.Fatalf("logging %q: %v", subject, err)
		}
		if _, err := e.Activities.RelinkActivity(e.Admin(),
			ids.From[ids.ActivityKind](ids.UUID(logged.Id)),
			activities.RelinkActivityInput{EntityType: "project", EntityID: within.UUID}); err != nil {
			t.Fatalf("filing %q under its project: %v", subject, err)
		}
	}
	unanswered("ERP cutover plan", erp, 30)
	unanswered("Rack decommissioning", other, 12)

	scoped := company360.AssembleOptions{ProjectID: &erp}
	before, err := svc.AssembleScoped(rep, company, scoped)
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	if before.Suggestions == nil {
		t.Fatal("the scoped page carried no suggestions, so there is nothing to dismiss")
	}
	scopedPrints := noReplyFingerprints(*before.Suggestions)
	if len(scopedPrints) == 0 {
		t.Fatal("the scoped page raised no no-reply suggestion, so this proves nothing about dismissing one")
	}
	wide, err := svc.Assemble(rep, company)
	if err != nil {
		t.Fatal(err)
	}
	if wide.Suggestions == nil {
		t.Fatal("the unscoped page withheld its suggestions, so the two fingerprints cannot be compared")
	}
	if slices.Contains(noReplyFingerprints(*wide.Suggestions), scopedPrints[0]) {
		t.Fatalf("the scoped and unscoped pages raise the SAME no-reply fingerprint, so the " +
			"dismissal below cannot show that the scope reached it")
	}

	// Unscoped first: the dismissal cannot reproduce a scoped fingerprint from
	// the whole account, so it must store nothing and the card must be unchanged.
	if err := svc.DismissSuggestion(rep, company, scopedPrints[0], nil); err != nil {
		t.Fatalf("dismiss without the project: %v", err)
	}
	stillThere, err := svc.AssembleScoped(rep, company, scoped)
	if err != nil {
		t.Fatal(err)
	}
	if stillThere.Suggestions == nil {
		t.Fatal("the scoped page withheld its suggestions after a dismissal that named no project")
	}
	if !slices.Contains(noReplyFingerprints(*stillThere.Suggestions), scopedPrints[0]) {
		t.Fatalf("a dismissal naming no project silenced a scoped suggestion — then the " +
			"assertion below cannot tell the scope from any dismissal at all")
	}

	if err := svc.DismissSuggestion(rep, company, scopedPrints[0], &erp); err != nil {
		t.Fatalf("dismiss on the scoped page: %v", err)
	}
	after, err := svc.AssembleScoped(rep, company, scoped)
	if err != nil {
		t.Fatal(err)
	}
	if after.Suggestions != nil &&
		slices.Contains(noReplyFingerprints(*after.Suggestions), scopedPrints[0]) {
		t.Errorf("the suggestion the rep dismissed on the ERP page is still on it (%s) — "+
			"the dismissal re-derived the account unscoped and matched nothing", scopedPrints[0])
	}
}

// noReplyFingerprints is stalledFingerprints' sibling for the rule whose
// evidence the project scope actually narrows.
func noReplyFingerprints(found []companiesapi.Company360Suggestion) []string {
	out := make([]string, 0, len(found))
	for _, suggestion := range found {
		if string(suggestion.Kind) == "no_reply" {
			out = append(out, suggestion.Fingerprint)
		}
	}
	return out
}
