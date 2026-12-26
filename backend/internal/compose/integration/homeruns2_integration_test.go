// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The settlement, readiness and fixture checks of the Home fixture.
// The settlement tests seed the verdict a model would give. They drive the
// product's own pass. RepliedRequests offers the answered request.
// SettleRequest applies the verdict to the request reminder.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// settle runs the request settlement pass at asOf and applies the verdict a
// model would give to the small deal's mail request.
func (h *homeFixture) settle(request ids.UUID, asOf time.Time, verdict, remaining string) {
	h.t.Helper()
	ctx := principal.WithActor(h.e.Admin(), principal.Principal{
		Type: principal.PrincipalSystem, ID: activities.RequestSettlementActor,
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
	offered, err := h.e.Activities.RepliedRequests(ctx, asOf, 100)
	if err != nil {
		h.t.Fatalf("reading the answered requests: %v", err)
	}
	for _, candidate := range offered {
		if candidate.RequestID != request {
			continue
		}
		in := activities.RequestSettlementInput{Request: candidate, Verdict: verdict, Remaining: remaining, Confidence: 0.9, DecidedBy: "seeded-verdict"}
		if err := h.e.Activities.SettleRequest(ctx, in); err != nil {
			h.t.Fatalf("settling the request as %s: %v", verdict, err)
		}
		return
	}
	h.t.Fatalf("the pass did not offer the request at %s; it offered %d others", asOf, len(offered))
}

// reply files a buyer's message on the small deal, in the thread of its request.
func (h *homeFixture) reply(body string, at time.Time) ids.UUID {
	h.t.Helper()
	id, _ := h.inboundIn(shapeSmall, h.small.mailMessage, body, activities.OwedVerdictInformsUs, at)
	return id
}

func (h *homeFixture) reminderOpen() bool {
	return scalar[int](h.t, h.e, `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1 AND is_done = false`, h.small.mail) == 1
}

func TestRunOneAWithdrawnRequestIsClosedBySettlement(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMail, func(t *testing.T, h *homeFixture) {
		if !h.reminderOpen() {
			t.Fatal("the request has no open reminder before the withdrawal")
		}
		h.reply(h.words.withdraw, monday.Add(8*time.Hour+50*time.Minute))
		h.settle(h.small.mail, homeNow, activities.RequestSettled, "")
		if h.reminderOpen() {
			t.Error("the reminder is still open after the settled verdict")
		}
		got := h.read()
		order := h.rowOrder(t, h.homeDeals())
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateScheduled, dealstatus.OwnerSeller, dealstatus.SourceTask)
		if small.MoreRequests != 0 {
			t.Errorf("%d more requests, want none after the withdrawal", small.MoreRequests)
		}
		if order[0] != shapeDeadline {
			t.Errorf("the first deal is %s, want the deal with a deadline: the small deal left Act now", order[0])
		}
		for _, shape := range []string{shapeDeadline, shapeTwo, shapeToday} {
			if got[h.deal[shape]].State != dealstatus.StateActNow {
				t.Errorf("%s is %s, want act_now: the other deals do not move", shape, got[h.deal[shape]].State)
			}
		}
	})
}

func TestRunOneALaterContradictingMessageDecidesThroughSettlement(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMail, func(t *testing.T, h *homeFixture) {
		h.reply(h.words.withdraw, monday.Add(8*time.Hour+45*time.Minute))
		h.settle(h.small.mail, monday.Add(8*time.Hour+50*time.Minute), activities.RequestSettled, "")
		if h.reminderOpen() {
			t.Fatal("the withdrawal did not close the reminder")
		}
		h.reply(h.words.reverse, monday.Add(8*time.Hour+55*time.Minute))
		h.settle(h.small.mail, homeNow, activities.RequestStillOwed, h.words.reverse)
		if !h.reminderOpen() {
			t.Fatal("the newer message did not reopen the reminder")
		}
		got := h.read()
		h.assertStanding(t, got, shapeSmall, dealstatus.StateActNow, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		h.assertHomeOrder(t, h.homeDeals(), []string{shapeSmall}, nil)
	})
}

func TestRunOneADownloadAloneGivesNoActNow(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMail, func(t *testing.T, h *homeFixture) {
		got := h.read()
		download := h.assertStanding(t, got, shapeDownload, dealstatus.StateWaiting, dealstatus.OwnerBuyer, dealstatus.SourceNone)
		if download.DueAt != nil || len(download.Readiness) != 0 {
			t.Errorf("the download deal shows %+v, want no due time and no readiness", download)
		}
		for shape, standing := range got {
			if standing.State == dealstatus.StateActNow && h.shapeOf(shape) == shapeDownload {
				t.Errorf("the download alone put %s in Act now", shapeDownload)
			}
		}
	})
}

// activeReadiness is the readiness signals a deal still holds open.
func (h *homeFixture) activeReadiness(shape string) int {
	return scalar[int](h.t, h.e, `SELECT count(*) FROM signal WHERE entity_type = 'deal' AND entity_id = $1 AND kind = 'buying_intent' AND status = 'open' AND archived_at IS NULL`, h.deal[shape])
}

func TestRunTwoRemovingOneReadinessSignalMakesTheDealNotSuggested(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallReadiness, func(t *testing.T, h *homeFixture) {
		got := h.read()
		h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)
		if h.activeReadiness(shapeSmall) != 2 {
			t.Fatalf("the small deal holds %d readiness signals, want two", h.activeReadiness(shapeSmall))
		}
		h.e.WsExec(t, `UPDATE signal SET status = 'dismissed' WHERE entity_id = $1 AND fingerprint LIKE 'readiness:legal_cleared:%'`, h.deal[shapeSmall])
		got = h.read()
		order := h.rowOrder(t, h.homeDeals())
		if state := got[h.deal[shapeSmall]].State; state == dealstatus.StateSuggested {
			t.Errorf("the small deal is %s with one readiness signal, want it not Suggested", state)
		}
		for _, shape := range order[:3] {
			if got[h.deal[shape]].State != dealstatus.StateActNow {
				t.Errorf("%s is %s, want act_now", shape, got[h.deal[shape]].State)
			}
		}
	})
}

func TestRunTwoADownloadPlusOneSignalIsNotSuggested(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallReadiness, func(t *testing.T, h *homeFixture) {
		reply, _ := h.inboundIn(shapeDownload, "", h.words.readyLegal, activities.OwedVerdictInformsUs, monday.Add(-2*24*time.Hour))
		h.readiness(shapeDownload, reply, "legal_cleared", h.words.readyLegal, monday.Add(-2*24*time.Hour))
		got := h.read()
		if state := got[h.deal[shapeDownload]].State; state == dealstatus.StateSuggested || state == dealstatus.StateActNow {
			t.Errorf("a download and one signal give %s, want neither Suggested nor Act now", state)
		}
		h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)
	})
}

// contradictFrom stores one open signal against a buy on the small deal. It
// cites a message and is detected at the given time, which may be much later.
func (h *homeFixture) contradictFrom(kind string, message ids.UUID, at time.Time) {
	h.t.Helper()
	ctx := principal.SystemActing(context.Background(), "agent:signal-scan")
	err := database.WithTx(ctx, h.e.Pool, func(tx pgx.Tx) error {
		_, err := signals.RecordDerived(ctx, tx, signals.DerivedSignal{
			Kind: kind, CompanyID: h.company, DealID: h.deal[shapeSmall],
			Summary: h.words.paused, Severity: "warn",
			Fingerprint: fmt.Sprintf("contradiction:%s:%s:%s", kind, message, h.deal[shapeSmall]),
			Evidence:    []signals.DerivedEvidence{{ActivityID: message, Snippet: h.words.paused}},
		}, at)
		return err
	})
	if err != nil {
		h.t.Fatalf("recording the %s signal: %v", kind, err)
	}
}

func TestRunTwoNewerContradictingEvidenceStalesReadiness(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallReadiness, func(t *testing.T, h *homeFixture) {
		older := h.inbound(shapeSmall, h.words.paused, activities.OwedVerdictInformsUs, monday.Add(-3*24*time.Hour))
		h.contradictFrom("project_gone_quiet", older, monday.Add(-time.Hour))
		got := h.read()
		h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)

		h.e.WsExec(t, `UPDATE signal SET status = 'dismissed' WHERE entity_id = $1 AND kind = 'project_gone_quiet'`, h.deal[shapeSmall])
		newer := h.inbound(shapeSmall, h.words.paused, activities.OwedVerdictInformsUs, monday.Add(-time.Hour))
		h.contradictFrom("risk", newer, monday.Add(-time.Hour))
		got = h.read()
		if state := got[h.deal[shapeSmall]].State; state == dealstatus.StateSuggested {
			t.Errorf("a risk the buyer wrote after the readiness leaves the deal %s, want it not Suggested", state)
		}

		h.e.WsExec(t, `UPDATE signal SET status = 'dismissed' WHERE entity_id = $1 AND kind = 'risk'`, h.deal[shapeSmall])
		got = h.read()
		h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)
	})
}

func TestHomeFixtureIsInventedAndTheSmallDealRanksBelowEighthByValue(t *testing.T) {
	t.Parallel()
	for _, lang := range homeLangs {
		h := buildHomeFixture(t, lang, smallMail)
		if len(h.deal) != 30 {
			t.Fatalf("%s: %d deals, want 30", lang, len(h.deal))
		}
		richer := scalar[int](t, h.e, `SELECT count(*) FROM deal WHERE amount_minor > (SELECT amount_minor FROM deal WHERE id = $1)`, h.deal[shapeSmall])
		if richer < 8 {
			t.Errorf("%s: %d deals are worth more than the small deal, want at least 8 so it sits below eighth place", lang, richer)
		}
		if owned := scalar[int](t, h.e, `SELECT count(*) FROM deal WHERE owner_id = $1 AND status = 'open'`, h.e.Rep1); owned != 29 {
			t.Errorf("%s: the seller owns %d open deals, want 29 beside the masked one of another owner", lang, owned)
		}
		if masked := scalar[ids.UUID](t, h.e, `SELECT owner_id FROM deal WHERE id = $1`, h.deal[shapeMasked]); masked != h.e.Rep3 {
			t.Errorf("%s: the masked deal belongs to %v, want another owner", lang, masked)
		}
		bad := scalar[string](t, h.e, `SELECT coalesce(string_agg(DISTINCT counterparty_email, ', '), '') FROM activity
			WHERE counterparty_email IS NOT NULL AND counterparty_email NOT LIKE '%.test'`)
		if bad != "" {
			t.Errorf("%s: addresses outside .test: %s", lang, bad)
		}
		for shape, buyer := range homeBuyers {
			if !strings.HasSuffix(buyer.address, ".test") {
				t.Errorf("%s: %s writes from %s, want a .test address", lang, shape, buyer.address)
			}
		}
		for name, text := range map[string]string{"smallAsk": h.words.smallAsk, "large": h.words.large, "withdraw": h.words.withdraw, "reverse": h.words.reverse} {
			if strings.Contains(text, "@") || strings.Contains(strings.ToLower(text), "http") {
				t.Errorf("%s: the %s text carries an address or a link: %q", lang, name, text)
			}
		}
	}
}
