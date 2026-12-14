// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefs"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

var signalsNow = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

// standingDoc reads a stored standing from the document the writer would keep.
func standingDoc(t *testing.T, doc map[string]any) dealstatus.StoredRead {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := dealstatus.DecodeStored(raw)
	if err != nil {
		t.Fatal(err)
	}
	return dealstatus.StoredRead{Stored: stored, ComputedAt: signalsNow}
}

func signalsFacts(id ids.UUID, read dealstatus.StoredRead) homeFacts {
	return homeFacts{
		reader: ids.UUID{9}, now: signalsNow, loc: time.UTC,
		stored: map[ids.UUID]dealstatus.StoredRead{id: read},
		deals:  []deals.HomeDeal{{ID: id, Name: "Deal", OwnerID: new(ids.UUID{9})}},
	}
}

func actNowOnRequest(t *testing.T, request ids.UUID, eventAt time.Time) dealstatus.StoredRead {
	t.Helper()
	return standingDoc(t, map[string]any{
		"v": 1, "state": "act_now", "owner": "buyer",
		"source":   map[string]any{"kind": "request", "activity_id": request},
		"event_at": eventAt, "readiness": []any{},
	})
}

func TestAMarkedNotRightRowWaitsAndCountsNowhereWhileTheAdviceIsTheSame(t *testing.T) {
	t.Parallel()
	deal, request := ids.UUID{1}, ids.UUID{2}
	f := signalsFacts(deal, actNowOnRequest(t, request, signalsNow.Add(-time.Hour)))
	row := homeRowOf(f, f.deals[0])
	if row.State != crmcontracts.HomeDealRowStateActNow || row.RecommendationId == nil {
		t.Fatalf("an unmarked request is Act now with a name for its advice: %+v", row)
	}
	f.marks = map[ids.UUID]dealstatus.SetAsideMark{deal: {Fingerprint: *row.RecommendationId, Reason: dealstatus.ReasonTooEarly}}
	held := homeRowOf(f, f.deals[0])
	if held.State != crmcontracts.HomeDealRowStateWaiting || held.Action != nil {
		t.Errorf("a refused advice leaves Act now and loses its button: %+v", held)
	}
	if held.NotRight == nil || held.NotRight.Reason != crmcontracts.HomeDealNotRightReasonTooEarly {
		t.Errorf("the row does not say why: %+v", held.NotRight)
	}
}

func TestANewRequestEndsTheNotRightMark(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	old := signalsFacts(deal, actNowOnRequest(t, ids.UUID{2}, signalsNow.Add(-48*time.Hour)))
	refused := *homeRowOf(old, old.deals[0]).RecommendationId
	renewed := signalsFacts(deal, actNowOnRequest(t, ids.UUID{3}, signalsNow.Add(-time.Hour)))
	renewed.marks = map[ids.UUID]dealstatus.SetAsideMark{deal: {Fingerprint: refused, Reason: dealstatus.ReasonNotRequest}}
	row := homeRowOf(renewed, renewed.deals[0])
	if row.State != crmcontracts.HomeDealRowStateActNow || row.NotRight != nil {
		t.Fatalf("a newer request must bring the deal back: %+v", row)
	}
}

func TestAPlainSetAsideWithNoReasonHoldsNothing(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	f := signalsFacts(deal, actNowOnRequest(t, ids.UUID{2}, signalsNow.Add(-time.Hour)))
	rec := *homeRowOf(f, f.deals[0]).RecommendationId
	f.marks = map[ids.UUID]dealstatus.SetAsideMark{deal: {Fingerprint: rec}}
	if row := homeRowOf(f, f.deals[0]); row.State != crmcontracts.HomeDealRowStateActNow {
		t.Fatalf("the card's Not now must not move a Home row: %+v", row)
	}
}

func sentWith(deal ids.UUID, decision string) *briefs.SubmittedMail {
	return &briefs.SubmittedMail{At: signalsNow.Add(-26 * time.Hour), Decisions: map[string]string{openapi_types.UUID(deal).String(): decision}}
}

func TestAdviceTheLastMailNamedAsItIsNowIsUnchanged(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	f := signalsFacts(deal, actNowOnRequest(t, ids.UUID{2}, signalsNow.Add(-72*time.Hour)))
	row := homeRowOf(f, f.deals[0])
	f.sent = sentWith(deal, dealstatus.AdviceDecision(row))
	if row := homeRowOf(f, f.deals[0]); row.UnchangedSinceBrief == nil || !*row.UnchangedSinceBrief {
		t.Errorf("the mail carried this very decision, so it is unchanged: %+v", row)
	}
}

func TestADealTheLastMailDidNotNameIsNotUnchanged(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	f := signalsFacts(deal, actNowOnRequest(t, ids.UUID{2}, signalsNow.Add(-72*time.Hour)))
	f.sent = sentWith(ids.UUID{9}, "0123456789abcdef")
	if row := homeRowOf(f, f.deals[0]); *row.UnchangedSinceBrief {
		t.Errorf("a deal absent from the last mail cannot be unchanged: %+v", row)
	}
	f.sent = nil
	if row := homeRowOf(f, f.deals[0]); *row.UnchangedSinceBrief {
		t.Errorf("with no mail before, nothing is unchanged: %+v", row)
	}
}

func TestAChangedActionWithTheSameSourceTimeIsNotUnchanged(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	f := signalsFacts(deal, actNowOnRequest(t, ids.UUID{2}, signalsNow.Add(-72*time.Hour)))
	row := homeRowOf(f, f.deals[0])
	earlier := row
	earlier.Action = &crmcontracts.HomeDealAction{Kind: crmcontracts.HomeDealActionKindEmail}
	earlier.RecommendationId = nil
	f.sent = sentWith(deal, dealstatus.AdviceDecision(earlier))
	if now := homeRowOf(f, f.deals[0]); *now.UnchangedSinceBrief {
		t.Errorf("the mail named another action for the same passage, so this is not unchanged: %+v", now)
	}
}

func TestASofterSignalIsNamedWithItsMessageAndSetsNoDate(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]crmcontracts.HomeDealSoftSignalKind{
		"invoice_address_asked": crmcontracts.HomeDealSoftSignalKindInvoiceAddressAsked,
		"start_date_asked":      crmcontracts.HomeDealSoftSignalKindStartDateAsked,
		"contract_terms_asked":  crmcontracts.HomeDealSoftSignalKindContractTermsAsked,
		"procurement_asked":     crmcontracts.HomeDealSoftSignalKindProcurementAsked,
	} {
		deal, message := ids.UUID{1}, ids.UUID{7}
		f := signalsFacts(deal, standingDoc(t, map[string]any{
			"v": 1, "state": "waiting", "owner": "buyer", "source": map[string]any{"kind": "none"},
			"readiness": []any{map[string]any{"activity_id": message, "kind": kind, "at": signalsNow}},
		}))
		row := homeRowOf(f, f.deals[0])
		if row.SoftSignal == nil || row.SoftSignal.Kind != want || row.SoftSignal.Ref.Id != openapi_types.UUID(message) {
			t.Fatalf("%s: the row does not name the question and its message: %+v", kind, row.SoftSignal)
		}
		if row.Due != nil || row.State != crmcontracts.HomeDealRowStateWaiting {
			t.Errorf("%s: one softer signal set a date or a state: %+v", kind, row)
		}
		if got := homeSoftWeight(f.stored[deal]); got != buyerreadiness.SoftSignalWeight {
			t.Errorf("%s weighs %v, want the one constant %v", kind, got, buyerreadiness.SoftSignalWeight)
		}
	}
}

func TestAContactInOneZoneCountryHasAZoneAndOtherCountriesHaveNone(t *testing.T) {
	t.Parallel()
	for country, want := range map[string]string{"AT": "Europe/Vienna", "DE": "Europe/Berlin", "vn": "Asia/Ho_Chi_Minh", "US": "", "Germany": "", "": ""} {
		got := homeContactZone(country, signalsNow)
		switch {
		case want == "" && got != nil:
			t.Errorf("%q has the zone %s, want none", country, *got)
		case want != "" && (got == nil || *got != want):
			t.Errorf("%q has the zone %v, want %s", country, got, want)
		}
	}
}

func workNextRow(state crmcontracts.HomeDealRowState) crmcontracts.HomeDealRow {
	return crmcontracts.HomeDealRow{
		State: state, ReaderRole: crmcontracts.HomeDealRowReaderRoleDealOwner, CountsForToday: true,
	}
}

// workNextAgo is when the deal's newest exchange happened, that many days back.
func workNextAgo(days int) time.Time { return signalsNow.Add(-time.Duration(days) * 24 * time.Hour) }

func TestADealContactedYesterdayIsNotProposedWhateverItsSourceSays(t *testing.T) {
	t.Parallel()
	old := workNextAgo(30)
	row := workNextRow(crmcontracts.HomeDealRowStateWaiting)
	row.Source.At = &old
	if workNextEligible(row, workNextAgo(1), signalsNow) {
		t.Error("the reader wrote to the buyer yesterday, so the deal is not quiet")
	}
	if !workNextEligible(row, time.Time{}, signalsNow) {
		t.Error("a deal with no exchange at all is quiet")
	}
}

func TestABriefFromBeforeThePreviousWorkingDayGivesNoReasons(t *testing.T) {
	t.Parallel()
	monday := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		made time.Time
		want bool
	}{
		"this morning":           {monday.Add(-3 * time.Hour), true},
		"on the Friday before":   {time.Date(2026, 12, 11, 6, 0, 0, 0, time.UTC), true},
		"on the Thursday before": {time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC), false},
		"never made":             {time.Time{}, false},
	} {
		if got := workNextBriefFresh(tc.made, monday, time.UTC); got != tc.want {
			t.Errorf("a brief made %s is fresh = %t, want %t", name, got, tc.want)
		}
	}
}

func TestOnlyAQuietOwnDealOfTheRightStateIsProposedToWorkNext(t *testing.T) {
	t.Parallel()
	if !workNextEligible(workNextRow(crmcontracts.HomeDealRowStateWaiting), workNextAgo(10), signalsNow) {
		t.Error("a deal quiet for ten days is proposed")
	}
	if workNextEligible(workNextRow(crmcontracts.HomeDealRowStateWaiting), workNextAgo(2), signalsNow) {
		t.Error("a deal the buyer was written to two days ago waits for the buyer")
	}
	if workNextEligible(workNextRow(crmcontracts.HomeDealRowStateSuggested), workNextAgo(10), signalsNow) {
		t.Error("a Suggested deal is a full row, never a proposal")
	}
	planned := workNextRow(crmcontracts.HomeDealRowStateScheduled)
	planned.Due = &crmcontracts.HomeDealDue{At: signalsNow.Add(5 * time.Hour)}
	if workNextEligible(planned, workNextAgo(10), signalsNow) {
		t.Error("a deal already planned for today is not proposed")
	}
	refused := workNextRow(crmcontracts.HomeDealRowStateWaiting)
	refused.NotRight = &crmcontracts.HomeDealNotRight{}
	if workNextEligible(refused, workNextAgo(10), signalsNow) {
		t.Error("a deal the seller refused is not proposed")
	}
	colleague := workNextRow(crmcontracts.HomeDealRowStateWaiting)
	colleague.ReaderRole = crmcontracts.HomeDealRowReaderRoleAccountOwner
	if workNextEligible(colleague, workNextAgo(10), signalsNow) {
		t.Error("a deal a colleague owns is not the reader's to work")
	}
}

func TestAnyBuyerSignalThatCountsEmptiesTheWorkNextList(t *testing.T) {
	t.Parallel()
	if !needsReaderNow(workNextRow(crmcontracts.HomeDealRowStateSuggested)) {
		t.Error("a Suggested row is a buyer signal")
	}
	unreachable := workNextRow(crmcontracts.HomeDealRowStateActNow)
	unreachable.CountsForToday = false
	if needsReaderNow(unreachable) {
		t.Error("a row whose contact may not be reached counts for nothing today")
	}
	if needsReaderNow(workNextRow(crmcontracts.HomeDealRowStateWaiting)) {
		t.Error("a waiting row is no signal")
	}
}

func TestTheWorkNextReasonsSpeakEveryShippedLanguage(t *testing.T) {
	t.Parallel()
	langcopytest.Census(t, workNextWords)
}

func TestAHeldMarkEndsWhenTheReadinessKindChanges(t *testing.T) {
	t.Parallel()
	deal, message := ids.UUID{1}, ids.UUID{7}
	standing := func(kind string) dealstatus.StoredRead {
		return standingDoc(t, map[string]any{
			"v": 1, "state": "suggested", "owner": "margince",
			"source":    map[string]any{"kind": "readiness", "activity_id": message},
			"event_at":  signalsNow.Add(-time.Hour),
			"readiness": []any{map[string]any{"activity_id": message, "kind": kind, "at": signalsNow}},
		})
	}
	f := signalsFacts(deal, standing("budget_confirmed"))
	row := homeRowOf(f, f.deals[0])
	if row.RecommendationId == nil || row.State != crmcontracts.HomeDealRowStateSuggested {
		t.Fatalf("the fixture must give advice: %+v", row)
	}
	f.marks = map[ids.UUID]dealstatus.SetAsideMark{deal: {Fingerprint: *row.RecommendationId, Reason: dealstatus.ReasonTooEarly}}
	if held := homeRowOf(f, f.deals[0]); held.NotRight == nil {
		t.Fatalf("the same evidence keeps the mark: %+v", held)
	}
	f.stored = map[ids.UUID]dealstatus.StoredRead{deal: standing("legal_cleared")}
	if back := homeRowOf(f, f.deals[0]); back.NotRight != nil || back.State != crmcontracts.HomeDealRowStateSuggested {
		t.Fatalf("evidence of another kind must bring the deal back: %+v", back)
	}
}
