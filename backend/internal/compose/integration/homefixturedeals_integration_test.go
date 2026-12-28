// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The 30-deal fixture of the Home standing, read through GET /home/deals.
// The read must give the states and the order that the fixture's runs specify.
// Run one is the buyer asking by mail. Run two is the buyer showing readiness
// without a request. Both run in English.

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeDeals reads GET /home/deals as the fixture's seller at homeNow, after the
// standing writer has stored every deal's standing as the product's job does.
func (h *homeFixture) homeDeals() briefapi.HomeDeals {
	return h.homeDealsFor(h.maskedReader())
}

func (h *homeFixture) homeDealsFor(ctx context.Context) briefapi.HomeDeals {
	h.t.Helper()
	x := newStoredEnv(h.t, h.e, h.now())
	x.recompute(h.t, slices.Collect(maps.Values(h.deal)))
	svc := compose.NewAttentionService(h.e.Pool, approvals.NewService(h.e.DB()), func() time.Time { return h.now() })
	out, err := svc.HomeDeals(ctx)
	if err != nil {
		h.t.Fatalf("reading Home's deals: %v", err)
	}
	return out
}

// maskedReader is the seller, who may not see the amount of a deal they cannot change.
func (h *homeFixture) maskedReader() context.Context {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	reader := h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, perms)
	if actor, ok := principal.Actor(reader); ok && h.locale != "" {
		actor.Locale = h.locale
		reader = principal.WithActor(reader, actor)
	}
	return reader
}

// rowOrder is the shapes of the rows in the order the read gives them.
func (h *homeFixture) rowOrder(t *testing.T, out briefapi.HomeDeals) []string {
	t.Helper()
	if len(out.Deals) != len(h.deal) {
		t.Fatalf("got %d Home rows for %d deals", len(out.Deals), len(h.deal))
	}
	order := make([]string, 0, len(out.Deals))
	for i, row := range out.Deals {
		if row.Rank != i {
			t.Errorf("row %d has rank %d", i, row.Rank)
		}
		order = append(order, h.shapeOf(ids.UUID(row.Id)))
	}
	return order
}

var waitingShapes = []string{
	shapeLarge, shapeReviewTask, shapeHeld, shapeProposal, shapeOldClose, shapeOwnMail,
	shapeAway, shapeBounce, shapeDownload,
}

// assertHomeOrder checks the rows above Waiting against the fixture's runs.
// The Waiting rows must be the right set. Each one comes before any row due
// later, with undated rows last. Within one due date, newer events come first
// and an undated event comes last. The issue gives no order among deals with
// nothing dated.
func (h *homeFixture) assertHomeOrder(t *testing.T, out briefapi.HomeDeals, smallFirst, smallAfterActNow []string) {
	t.Helper()
	got := h.rowOrder(t, out)
	want := append(slices.Clone(smallFirst), shapeDeadline, shapeTwo, shapeToday)
	want = append(want, smallAfterActNow...)
	want = append(want, shapeReviewB, shapeReviewA, shapeTomorrow, shapeMeeting)
	waiting := append(slices.Clone(waitingShapes), quietShapes...)
	head, last := len(want), len(got)-1
	if len(got) != head+len(waiting)+1 || got[last] != shapeMasked {
		t.Fatalf("expected the teammate's deal after all of the seller's own deals: %v", got)
	}
	if !slices.Equal(got[:head], want) {
		t.Fatalf("priority deals got %v, want %v", got[:head], want)
	}
	if !slices.Equal(slices.Sorted(slices.Values(got[head:last])), slices.Sorted(slices.Values(waiting))) {
		t.Fatalf("the Waiting rows are %v, want %v", got[head:last], waiting)
	}
	for i := head + 1; i < last; i++ {
		a, b := out.Deals[i-1], out.Deals[i]
		if (a.Due == nil && b.Due != nil) || (a.Due != nil && b.Due != nil && a.Due.At.After(b.Due.At)) {
			t.Errorf("%s comes before %s, which is due sooner", got[i-1], got[i])
		}
		if (a.Due == nil) == (b.Due == nil) && (a.Due == nil || a.Due.At.Equal(b.Due.At)) {
			if a.Source.At != nil && b.Source.At != nil && a.Source.At.Before(*b.Source.At) {
				t.Errorf("%s comes before %s, whose event is newer", got[i-1], got[i])
			}
			if a.Source.At == nil && b.Source.At != nil {
				t.Errorf("%s has no event date and comes before %s, which has one", got[i-1], got[i])
			}
		}
	}
}

func stateOfRow(s dealstatus.State) commonapi.HomeDealRowState {
	return commonapi.HomeDealRowState(s)
}

// assertRowStates checks the state of every row against the fixture's table.
func (h *homeFixture) assertRowStates(t *testing.T, out briefapi.HomeDeals, small dealstatus.State) {
	t.Helper()
	want := map[string]dealstatus.State{
		shapeSmall: small, shapeLarge: dealstatus.StateWaiting, shapeMeeting: dealstatus.StateScheduled,
		shapeReviewTask: dealstatus.StateWaiting, shapeHeld: dealstatus.StateWaiting, shapeProposal: dealstatus.StateWaiting,
		shapeOldClose: dealstatus.StateWaiting, shapeOwnMail: dealstatus.StateWaiting, shapeAway: dealstatus.StateWaiting,
		shapeBounce: dealstatus.StateWaiting, shapeDownload: dealstatus.StateWaiting, shapeMasked: dealstatus.StateWaiting,
		shapeDeadline: dealstatus.StateActNow, shapeTwo: dealstatus.StateActNow, shapeToday: dealstatus.StateActNow,
		shapeTomorrow: dealstatus.StateScheduled, shapeReviewA: dealstatus.StateReview, shapeReviewB: dealstatus.StateReview,
	}
	for _, shape := range quietShapes {
		want[shape] = dealstatus.StateWaiting
	}
	for _, row := range out.Deals {
		shape := h.shapeOf(ids.UUID(row.Id))
		if row.State != stateOfRow(want[shape]) {
			t.Errorf("%s is %s, want %s", shape, row.State, want[shape])
		}
	}
}

func TestHomeDealsGivesTheFixtureRunOneInStateAndOrder(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	out := h.homeDeals()
	if len(out.Deals) != 30 || out.Header.OpenDeals != 30 {
		t.Fatalf("%d rows and %d open deals, want 30 of each", len(out.Deals), out.Header.OpenDeals)
	}
	h.assertHomeOrder(t, out, []string{shapeSmall}, nil)
	h.assertRowStates(t, out, dealstatus.StateActNow)
	if !slices.ContainsFunc(out.Deals, func(r commonapi.HomeDealRow) bool {
		return ids.UUID(r.Id) == h.deal[shapeSmall] && r.CountsForToday && r.Action != nil && r.Source.Ref != nil && ids.UUID(r.Source.Ref.Id) == h.small.mail
	}) {
		t.Error("the small deal does not cite its buyer's mail")
	}
	h.assertQuotes(t, out, shapeSmall, h.words.smallAsk)
}

// assertQuotes checks that a row's source quotes the start of words.
func (h *homeFixture) assertQuotes(t *testing.T, out briefapi.HomeDeals, shape, words string) {
	t.Helper()
	source := h.rowsByShape(out)[shape].Source
	if source.Excerpt == nil || *source.Excerpt == "" || !strings.HasPrefix(words, strings.TrimSuffix(*source.Excerpt, "…")) {
		t.Errorf("%s quotes %v of a %s source, want the start of %q", shape, source.Excerpt, source.Kind, words)
	}
}

func TestHomeDealsMasksTheTeammatesAmountAndKeepsTheSmallDealFirst(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	out := h.homeDeals()
	if !out.Header.MaskedAmountsLeftOut {
		t.Error("the header does not say a masked amount was left out")
	}
	for _, row := range out.Deals {
		masked := row.AmountMasked != nil && *row.AmountMasked
		if shape := h.shapeOf(ids.UUID(row.Id)); masked != (shape == shapeMasked) {
			t.Errorf("%s: amount masked is %v", shape, masked)
		}
	}
	if order := h.rowOrder(t, out); order[0] != shapeSmall {
		t.Errorf("the small deal is not first: %v", order[:3])
	}
}

func TestHomeDealsGivesTheFixtureRunTwoInStateAndOrder(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallReadiness)
	out := h.homeDeals()
	if len(out.Deals) != 30 {
		t.Fatalf("%d rows, want 30", len(out.Deals))
	}
	h.assertHomeOrder(t, out, nil, []string{shapeSmall})
	h.assertRowStates(t, out, dealstatus.StateSuggested)
	h.assertQuotes(t, out, shapeSmall, h.words.readyLegal)
}

// A delivery notice alone is dropped by capture. Only the send's own record
// establishes whether the message left or came back.
func TestHomeShowsTheGermanBuyersWordsAndVerifiedSendFailures(t *testing.T) {
	t.Parallel()
	h := buildHomeFixtureFor(t, "de", smallMail, "Europe/Berlin", "de")
	out := h.homeDeals()
	h.assertHomeOrder(t, out, []string{shapeSmall}, nil)
	rows := h.rowsByShape(out)
	large := rows[shapeLarge]
	if len(out.Deals) != 30 || large.CountsForToday || large.Source.EmailExcerpt == nil || *large.Source.EmailExcerpt != h.words.large {
		t.Fatalf("the large deal needs the buyer's own timing: %+v", large.Source)
	}
	bounced, unsent := rows[shapeBounce], rows[shapeOwnMail]
	if bounced.Source.Ref == nil || unsent.Source.Ref == nil || bounced.Source.DeliveryIssue != nil {
		t.Fatal("a dropped notice alone cannot establish delivery")
	}
	owner := integration.OwnerConn(t)
	send := func(row commonapi.HomeDealRow, status string) ids.UUID {
		id := ids.NewV7()
		_, err := owner.Exec(context.Background(), `INSERT INTO comms_outbound
  (id,activity_id,provider,message_id,recipients,subject,body,status,sender_kind,template_key,template_version)
  VALUES ($1,$2,'operator_relay',$3,'["recipient@example.test"]'::jsonb,'Offer','Body',$4,'controller','record_confirmation',1)`,
			id, row.Source.Ref.Id, id.String()+"@example.test", status)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	bouncedID := send(bounced, "sent")
	unsentID := send(unsent, "parked")
	before := homeVersionRowsOf(t, h.e, h.e.Rep1)
	if _, err := owner.Exec(context.Background(), `UPDATE comms_outbound SET bounced_at=now(),bounce_kind='hard',bounce_recipient='recipient@example.test' WHERE id=$1`, bouncedID); err != nil {
		t.Fatal(err)
	}
	if before == homeVersionRowsOf(t, h.e, h.e.Rep1) {
		t.Error("the bounce left the cached Home unchanged")
	}
	leads := leadWorldAt(t, h.e, h.now())
	leads.lead("Anfrage", &h.e.Rep1, 90, 20)
	reader := h.maskedReader()
	actor, ok := principal.Actor(reader)
	if !ok {
		t.Fatal("missing seller")
	}
	actor.Permissions.Objects["lead"] = principal.ObjectGrant{Read: true, Update: true}
	out = h.homeDealsFor(principal.WithActor(reader, actor))
	if len(out.Deals) != 30 || h.shapeOf(ids.UUID(out.Deals[0].Id)) != shapeSmall {
		t.Fatal("a failed delivery displaced the callback")
	}
	sameNames(t, leadNames(out.Leads.Rows), "Anfrage")
	if reply := out.Leads.Rows[0].Reply; reply == nil || reply.State != briefapi.HomeLeadReplyStateBreached {
		t.Fatalf("want an overdue first reply alongside the callback, got %+v", reply)
	}
	rows = h.rowsByShape(out)
	for shape, want := range map[string]commonapi.HomeDealSourceDeliveryIssue{shapeBounce: commonapi.HomeDealSourceDeliveryIssueBounced, shapeOwnMail: commonapi.HomeDealSourceDeliveryIssueUnsent} {
		row := rows[shape]
		if row.Source.Excerpt != nil {
			t.Errorf("%s quotes %q, which its reader never got", shape, *row.Source.Excerpt)
		}
		if row.Source.DeliveryIssue == nil || *row.Source.DeliveryIssue != want || row.State != commonapi.HomeDealRowStateReview || row.CountsForToday || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByRule {
			t.Errorf("%s: want %s, got %+v", shape, want, row)
		}
	}
	assertOwnRowsByState(t, out)
	h.checkPrivateMail(t, ids.UUID(large.Source.Ref.Id), ids.UUID(bounced.Source.Ref.Id))
	if _, err := owner.Exec(context.Background(), `UPDATE comms_outbound SET cc='["other@example.test"]'::jsonb WHERE id=$1`, bouncedID); err != nil {
		t.Fatal(err)
	}
	if h.rowsByShape(h.homeDeals())[shapeBounce].Source.DeliveryIssue != nil {
		t.Error("another recipient received the email")
	}
	for _, reason := range []string{"sent_by_hand", "unknown"} {
		if _, err := owner.Exec(context.Background(), `UPDATE comms_outbound SET reason=$1, inflight_at=CASE WHEN $1='unknown' THEN now() END WHERE id=$2`, reason, unsentID); err != nil {
			t.Fatal(err)
		}
		if h.rowsByShape(h.homeDeals())[shapeOwnMail].Source.DeliveryIssue != nil {
			t.Errorf("%s does not prove that mail was never sent", reason)
		}
	}
	if _, err := owner.Exec(context.Background(), `UPDATE comms_outbound SET reason=NULL,inflight_at=NULL WHERE id=$1`, unsentID); err != nil {
		t.Fatal(err)
	}
	retry := send(rows[shapeAway], "sent")
	if _, err := owner.Exec(context.Background(), `DELETE FROM activity_link WHERE activity_id=(SELECT activity_id FROM comms_outbound WHERE id=$1)`, retry); err != nil {
		t.Fatal(err)
	}
	before = homeVersionRowsOf(t, h.e, h.e.Rep1)
	if _, err := owner.Exec(context.Background(), `UPDATE comms_outbound SET resent_from=$1 WHERE id=$2`, unsentID, retry); err != nil {
		t.Fatal(err)
	}
	if before == homeVersionRowsOf(t, h.e, h.e.Rep1) {
		t.Error("resending left the original owner's day cached")
	}
	if h.rowsByShape(h.homeDeals())[shapeOwnMail].Source.DeliveryIssue != nil {
		t.Error("a successful resend must clear the original failure")
	}
}

// assertOwnRowsByState checks that the reader's own rows run in the order the
// states win in, by the state each row shows.
func assertOwnRowsByState(t *testing.T, out briefapi.HomeDeals) {
	t.Helper()
	order := []commonapi.HomeDealRowState{
		commonapi.HomeDealRowStateActNow, commonapi.HomeDealRowStateSuggested, commonapi.HomeDealRowStateReview,
		commonapi.HomeDealRowStateScheduled, commonapi.HomeDealRowStateWaiting,
	}
	last := 0
	for _, row := range out.Deals {
		if row.ReaderRole != commonapi.HomeDealRowReaderRoleDealOwner && row.ReaderRole != commonapi.HomeDealRowReaderRoleBoth {
			continue
		}
		rank := slices.Index(order, row.State)
		if rank < last {
			t.Errorf("%s shows %s after a row of a later state", row.Name, row.State)
		}
		last = max(last, rank)
	}
}

func (h *homeFixture) checkPrivateMail(t *testing.T, mail ...ids.UUID) {
	t.Helper()
	ctx := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	tx, err := integration.OwnerConn(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back the private mail test: %v", err)
		}
	}()
	open, err := activities.HomeSourcesTx(ctx, tx, mail, false)
	if err != nil {
		t.Fatal(err)
	}
	if src, ok := open[mail[0]]; !ok || src.Excerpt == nil {
		t.Fatalf("a teammate reads no quote of an open mail: %+v", src)
	}
	if _, err := tx.Exec(ctx, `UPDATE activity SET audience='participants' WHERE id=ANY($1)`, mail); err != nil {
		t.Fatal(err)
	}
	sources, err := activities.HomeSourcesTx(ctx, tx, mail, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range sources {
		if src.EmailExcerpt != nil || src.Excerpt != nil || src.DeliveryIssue != nil {
			t.Error("a teammate outside the audience saw the email")
		}
	}
}
