// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Each scenario is written through the deals, activities and offer stores.
// SQL only ages the deal and marks mail as captured, which no store can do.

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const replayDealName = "Platform rollout"

type replayRun struct {
	t         *testing.T
	c         replayCase
	e         *integration.Env
	deal      ids.UUID
	bystander ids.UUID
	buyer     ids.UUID
	company   *ids.CompanyID
	pipeline  ids.PipelineID
	stage     ids.StageID
	nextStage ids.StageID
	criteria  map[string]string
	mails     map[string]string
	now       time.Time
	// seen is when the evidence being seeded reached the product.
	seen   time.Time
	today  time.Time
	lane   *replayStandIn
	topics *quoteTopic
}

func seedReplay(t *testing.T, c replayCase) *replayRun {
	t.Helper()
	e := integration.Setup(t)
	e.GrantRole(t, e.Rep1, "rep")
	e.GrantRole(t, e.Rep2, "rep")
	pipeline, _, _ := integration.DealFixture(t, e)
	r := &replayRun{
		t: t, c: c, e: e, pipeline: pipeline,
		criteria: map[string]string{}, mails: map[string]string{},
		lane: &replayStandIn{target: replayDealName},
	}
	r.now = r.dbNow()
	r.seen = r.now
	r.today = r.now.Truncate(24 * time.Hour)
	r.stage, r.nextStage = r.stageNamed("Proposal"), r.stageNamed("Negotiation")
	r.seedMailbox()
	r.buyer = e.SeedContact(t, "Blake Buyer", nil)
	if c.Facts.AboutOther {
		company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Northwind", nil))
		r.company = &company
	}
	r.seedCriteria()
	r.deal = r.createDeal(replayDealName, e.Rep1, r.stage, c.Facts.CloseInDays, c.Facts.Amount)
	r.age(r.deal)
	// The estimate is made before any mail or second deal, so it moves only this one.
	if c.Facts.EstimateClockDays != 0 {
		r.seedPace()
		r.sweepCloseDates(r.now.AddDate(0, 0, c.Facts.EstimateClockDays))
	}
	r.seedBystander()
	r.age(r.bystander)
	r.keepBystanderAlive()
	r.seedOffer()
	r.seedWait()
	r.seedEvents()
	r.seedLedger(c.Model)
	return r
}

// system is the writer of seeded deals: a colleague's edit would outrank the
// older buyer mail, and that is a different scenario.
func (r *replayRun) system() context.Context {
	return principal.SystemActing(r.e.Admin(), "system:replay")
}

func (r *replayRun) dbNow() time.Time {
	r.t.Helper()
	at, err := time.Parse(time.RFC3339Nano, r.e.WsScalar(r.t,
		`SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`))
	if err != nil {
		r.t.Fatal(err)
	}
	return at
}

func (r *replayRun) stageNamed(name string) ids.StageID {
	r.t.Helper()
	return ids.From[ids.StageKind](ids.MustParse(r.e.WsScalar(r.t,
		`SELECT id::text FROM stage WHERE pipeline_id = $1 AND name = $2`, r.pipeline, name)))
}

func (r *replayRun) createDeal(
	name string, seat ids.UUID, stage ids.StageID, closeInDays *int, amount *int64,
) ids.UUID {
	r.t.Helper()
	owner := ids.From[ids.UserKind](seat)
	in := deals.CreateDealInput{
		Source: "manual", Name: name, PipelineID: r.pipeline, StageID: stage,
		OwnerID: &owner, CompanyID: r.company,
	}
	if closeInDays != nil {
		date := r.today.AddDate(0, 0, *closeInDays)
		in.ExpectedClose = &date
	}
	if amount != nil {
		minor, currency := *amount*100, "EUR"
		in.AmountMinor, in.Currency = &minor, &currency
	}
	created, err := r.e.Deals.CreateDeal(r.system(), in)
	if err != nil {
		r.t.Fatalf("creating %s: %v", name, err)
	}
	return ids.UUID(created.Id)
}

func (r *replayRun) seedBystander() {
	r.t.Helper()
	name := r.c.Facts.OtherDealName
	if name == "" {
		name = "Bystander deal"
	}
	inDays, amount := 90, int64(10_000)
	// Another stage, so the scenario's exit criteria ask nothing of it.
	r.bystander = r.createDeal(name, r.e.Rep2, r.stageNamed("Discovery"), &inDays, &amount)
}

// keepBystanderAlive gives the other deal a recent buyer mail of its own, so no
// rule has a reason to move it. A change there then comes from this scenario.
func (r *replayRun) keepBystanderAlive() {
	r.t.Helper()
	contact := r.e.SeedContact(r.t, "Casey Other", nil)
	at, body, subject, inbound := r.now.AddDate(0, 0, -3), "Thanks, all is on track on our side.", "On track", "inbound"
	logged, _, err := r.e.Activities.LogActivity(r.e.Admin(), activities.LogActivityInput{
		Kind: "email", Direction: &inbound, Subject: &subject, Body: &body, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{
			{EntityType: "deal", EntityID: r.bystander}, {EntityType: "contact", EntityID: contact},
		},
	})
	if err != nil {
		r.t.Fatalf("logging the other deal's mail: %v", err)
	}
	r.markInbound(ids.UUID(logged.Id), contact)
}

// markInbound marks a mail as captured from an authenticated sender.
func (r *replayRun) markInbound(id, sender ids.UUID) {
	r.t.Helper()
	r.e.WsExec(r.t, `UPDATE activity SET captured_by = 'connector:gmail',
		inbound_sender_authenticated = true WHERE id = $1`, id)
	r.e.WsExec(r.t, `UPDATE activity_participant SET role = 'from'
		WHERE activity_id = $1 AND contact_id = $2`, id, sender)
}

func (r *replayRun) seedCriteria() {
	r.t.Helper()
	for i, label := range r.c.Facts.Criteria {
		criterion, err := r.e.Deals.CreateStageExitCriterion(r.e.Admin(), deals.CreateCriterionInput{
			StageID: r.stage, Key: "replay_" + strconv.Itoa(i), Label: label, Kind: string(deals.CriterionCustom),
		})
		if err != nil {
			r.t.Fatal(err)
		}
		r.criteria[label] = criterion.Id.String()
	}
}

// seedPace records enough won deals for the sweep to estimate a date.
func (r *replayRun) seedPace() {
	r.t.Helper()
	owner := integration.OwnerConn(r.t)
	early := r.stageNamed("Discovery")
	for range deals.CloseDateMinHistory {
		id := ids.NewV7()
		if _, err := owner.Exec(r.t.Context(), `INSERT INTO deal (id,name,pipeline_id,stage_id,status,closed_at,source,captured_by)
			VALUES ($1,'Observed won deal',$2,$3,'won',now(),'manual','human:x')`, id, r.pipeline, r.nextStage); err != nil {
			r.t.Fatal(err)
		}
		if _, err := owner.Exec(r.t.Context(), `INSERT INTO deal_stage_history(deal_id,to_stage_id,changed_by,changed_at)
			VALUES ($1,$2,'human:x',now()-interval '28 days'),($1,$3,'human:x',now()-interval '14 days')`,
			id, early, r.nextStage); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *replayRun) seedOffer() {
	r.t.Helper()
	offered := r.c.Facts.Offer
	if offered == nil {
		return
	}
	description, price, tax := "Rollout", offered.Price*100, "0.00"
	validUntil := r.today.AddDate(0, 0, 30).Format(time.DateOnly)
	created, err := r.e.Deals.CreateOffer(r.system(), ids.From[ids.DealKind](r.deal), deals.CreateOfferInput{
		Currency: "EUR", Source: "manual", ValidUntil: &validUntil,
		LineItems: []deals.OfferLineInputRow{{Description: &description, Quantity: "1", UnitPriceMinor: &price, TaxRate: &tax}},
	})
	if err != nil {
		r.t.Fatalf("creating the offer: %v", err)
	}
	offer := ids.From[ids.OfferKind](ids.UUID(created.Id))
	if _, err := r.e.Deals.SendOffer(r.system(), offer, nil); err != nil {
		r.t.Fatalf("sending the offer: %v", err)
	}
	if offered.State == "accepted" {
		if _, err := r.e.Deals.AcceptOffer(r.system(), offer, nil); err != nil {
			r.t.Fatalf("accepting the offer: %v", err)
		}
		return
	}
	// A lapsed offer cannot be sent, so it is sent first and lapses afterwards.
	r.e.WsExec(r.t, `UPDATE offer SET valid_until = $2 WHERE id = $1`,
		offer.UUID, r.today.AddDate(0, 0, -offered.ExpiredDaysAgo))
}

func (r *replayRun) age(deal ids.UUID) {
	r.t.Helper()
	created := r.now.AddDate(0, 0, -r.c.Facts.AgeDays)
	r.e.WsExec(r.t, `UPDATE deal SET created_at = $2 WHERE id = $1`, deal, created)
	r.e.WsExec(r.t, `UPDATE deal_stage_history SET changed_at = $2 WHERE deal_id = $1`, deal, created)
}

func (r *replayRun) seedWait() {
	r.t.Helper()
	if r.c.Facts.WaitInDays == 0 {
		return
	}
	until := r.today.AddDate(0, 0, r.c.Facts.WaitInDays)
	if _, err := r.e.Deals.UpdateDeal(r.system(), ids.From[ids.DealKind](r.deal),
		deals.UpdateDealInput{WaitUntil: &until}); err != nil {
		r.t.Fatalf("marking the deal waiting: %v", err)
	}
}

// seedMailbox connects both owners' mailboxes and marks the mail backfill done,
// without which no silence is believed. Only the scenario owner's may be broken.
func (r *replayRun) seedMailbox() {
	r.t.Helper()
	for _, seat := range []ids.UUID{r.e.Rep1, r.e.Rep2} {
		connection := ids.NewV7()
		r.e.WsExec(r.t, `INSERT INTO capture_connection (id, provider, user_id, status)
			VALUES ($1, 'gmail', $2, 'connected')`, connection, seat)
		r.e.WsExec(r.t, `INSERT INTO capture_sync_state (connection_id, last_success_at) VALUES ($1, $2)`, connection, r.now)
	}
	if r.c.Facts.Mailbox == "broken" {
		r.e.WsExec(r.t, `UPDATE capture_connection SET status = 'reauth_required' WHERE user_id = $1`, r.e.Rep1)
	}
	err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
		at := r.now
		return storekit.StoreInstallationStateTx(r.e.Admin(), tx, storekit.StateStakeholderMailBackfill,
			capture.StakeholderBackfillState{Version: capture.StakeholderBackfillVersion, FinishedAt: &at})
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *replayRun) refreshMailbox(at time.Time) {
	r.t.Helper()
	r.e.WsExec(r.t, `UPDATE capture_sync_state SET last_success_at = $1`, at.Add(-3*time.Hour))
}

// seedEvents logs the history oldest first, meetings still ahead last.
func (r *replayRun) seedEvents() {
	r.t.Helper()
	events := slices.Clone(r.c.Facts.Events)
	slices.SortStableFunc(events, func(a, b replayEvent) int {
		return (b.DaysAgo - b.InDays) - (a.DaysAgo - a.InDays)
	})
	for _, event := range events {
		r.log(event, r.now.AddDate(0, 0, event.InDays-event.DaysAgo))
	}
}

func (r *replayRun) log(event replayEvent, at time.Time) {
	r.t.Helper()
	body := replayDated(event.Text, r.today)
	subject, _, _ := strings.Cut(body, ".")
	in := activities.LogActivityInput{
		Kind: "email", Subject: &subject, Body: &body, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: r.deal}},
	}
	inbound, outbound := "inbound", "outbound"
	buyerLink := activities.ActivityLinkInput{EntityType: "contact", EntityID: r.buyer}
	switch event.Kind {
	case "buyer_mail":
		in.Direction, in.Links = &inbound, append(in.Links, buyerLink)
		if event.Verdict == activities.OwedVerdictAsksUs {
			in.EmailFrom, in.EmailTo = "blake@buyer.example", []string{r.ownerAddress()}
			in.ThreadKey = ids.NewV7().String()
		}
	case "our_mail":
		in.Direction, in.Links = &outbound, append(in.Links, buyerLink)
	case "intro_mail":
		in.Direction, in.EmailFrom = &inbound, "partner@partner.example"
	case "meeting_ahead":
		in.Kind, in.Links = "meeting", append(in.Links, buyerLink)
	default:
		r.t.Fatalf("unknown event kind %q", event.Kind)
	}
	logged, _, err := r.e.Activities.LogActivity(r.e.Admin(), in)
	if err != nil {
		r.t.Fatalf("logging %q: %v", body, err)
	}
	id := ids.UUID(logged.Id)
	r.mails[event.Key] = id.String()
	r.markCaptured(event, id)
	r.recordVerdict(event, id)
}

func (r *replayRun) ownerAddress() string {
	r.t.Helper()
	return r.e.WsScalar(r.t, `SELECT email FROM app_user WHERE id = $1`, r.e.Rep1)
}

func (r *replayRun) markCaptured(event replayEvent, id ids.UUID) {
	r.t.Helper()
	switch event.Kind {
	case "meeting_ahead":
		r.e.WsExec(r.t, `UPDATE activity_participant SET response = 'accepted'
			WHERE activity_id = $1 AND contact_id = $2`, id, r.buyer)
	case "our_mail":
		r.e.WsExec(r.t, `UPDATE activity SET captured_by = 'connector:gmail' WHERE id = $1`, id)
	default:
		r.markInbound(id, r.buyer)
	}
}

func (r *replayRun) recordVerdict(event replayEvent, id ids.UUID) {
	r.t.Helper()
	var err error
	switch event.Verdict {
	case "":
		return
	case "refusal":
		_, err = r.e.Activities.SetReplyVerdict(r.e.Admin(), id, activities.ReplyVerdictNegative, "replay")
	case activities.OwedVerdictAsksUs:
		_, err = r.e.Activities.SetOwedVerdict(r.e.Admin(), id, activities.OwedVerdictAsksUs, "replay", r.now)
	default:
		r.t.Fatalf("unknown verdict %q", event.Verdict)
	}
	if err != nil {
		r.t.Fatalf("recording the verdict: %v", err)
	}
}
