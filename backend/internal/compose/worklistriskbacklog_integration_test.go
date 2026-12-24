// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// riskBacklog is at-risk deals past both sweeps of riskSweepForTest, beside
// the waiting backlog. atRisk is each seat's deals the list must serve as at
// risk; never is what it must never serve as at risk.
type riskBacklog struct {
	waitingBacklog
	pipeline ids.PipelineID
	stage    ids.StageID
	atRisk   map[ids.UUID]map[string]bool
	never    map[string]bool
	// done is the deal Rep1 marked done; back is one that came back since.
	done, back string
}

// riskSweepForTest lowers slippingScanLimit, so a few deals cross both sweeps.
const riskSweepForTest = 5

func seedRiskBacklog(t *testing.T) riskBacklog {
	t.Helper()
	w := seedWaitingBacklog(t)
	b := riskBacklog{waitingBacklog: w, atRisk: map[ids.UUID]map[string]bool{}, never: map[string]bool{}}
	b.pipeline, b.stage, _ = integration.DealFixture(t, w.r.e)
	rep1 := w.r.e.Rep1
	// Quiet past the sweep, half undated so they close the tail.
	for i := range riskSweepForTest + 10 {
		id := b.deal(t, rep1, fmt.Sprintf("Quiet %d", i))
		b.quiet(t, id, 40+i)
		if i%2 == 0 {
			b.closes(t, id, 30+i)
		}
	}
	// Past their close, recently touched, also past the sweep.
	for i := range riskSweepForTest + 5 {
		id := b.deal(t, rep1, fmt.Sprintf("Overdue %d", i))
		b.closes(t, id, -(6 + i))
		switch i {
		case 0:
			b.taskOnDeal(t, id, -20)
			delete(b.atRisk[rep1], id.String())
			b.never[id.String()] = true
		case 1:
			b.taskOnDeal(t, id, 8)
		}
	}
	for i := range 8 {
		b.closes(t, b.deal(t, w.r.e.Rep2, fmt.Sprintf("Rep2 overdue %d", i)), -(2 + i))
	}
	// Another team's deal, and a healthy one, are never at risk here.
	b.closes(t, b.healthy(t, w.r.e.Rep3, "Rep3 overdue"), -3)
	b.healthy(t, rep1, "Healthy")
	// A customer waits on a swept deal, inside the waiting lane's scan. One
	// waits on a swept deal older than the scan reaches, and one on a deal past
	// the sweep, older than the scan reaches.
	swept := b.healthy(t, rep1, "Waited on, swept")
	b.closes(t, swept, -200)
	w.mailOnDeal(t, swept, "Waited on, swept", w.r.now.Add(-5*time.Minute))
	sweptPastScan := b.healthy(t, rep1, "Waited on past the scan, swept")
	b.closes(t, sweptPastScan, -199)
	w.mailOnDeal(t, sweptPastScan, "Waited on past the scan, swept", w.older().AddDate(0, 0, -2))
	past := b.healthy(t, rep1, "Waited on, past the sweep")
	b.closes(t, past, -3)
	w.mailOnDeal(t, past, "Waited on, past the sweep", w.older().AddDate(0, 0, -1))
	done := b.deal(t, rep1, "Marked done")
	b.closes(t, done, -2)
	back := b.deal(t, rep1, "Came back")
	b.closes(t, back, -4)
	b.done, b.back = done.String(), back.String()
	return b
}

// deal opens one deal for seat through the deals writer, expected at risk.
func (b *riskBacklog) deal(t *testing.T, seat ids.UUID, name string) ids.UUID {
	t.Helper()
	id := b.r.e.SeedDeal(t, name, b.pipeline, b.stage, &seat)
	if b.atRisk[seat] == nil {
		b.atRisk[seat] = map[string]bool{}
	}
	b.atRisk[seat][id.String()] = true
	return id
}

// healthy opens one deal the list never serves as at risk on Rep1's pages.
func (b *riskBacklog) healthy(t *testing.T, seat ids.UUID, name string) ids.UUID {
	t.Helper()
	id := b.r.e.SeedDeal(t, name, b.pipeline, b.stage, &seat)
	// Active at the list's own instant, which the writer's clock need not share.
	b.quiet(t, id, 0)
	b.never[id.String()] = true
	return id
}

func (b *riskBacklog) quiet(t *testing.T, deal ids.UUID, days int) {
	t.Helper()
	b.r.e.WsExec(t, `UPDATE deal SET created_at = $2, last_activity_at = $2 WHERE id = $1`, deal, b.r.now.AddDate(0, 0, -days))
}

func (b *riskBacklog) closes(t *testing.T, deal ids.UUID, days int) {
	t.Helper()
	b.r.e.WsExec(t, `UPDATE deal SET expected_close_date = $2 WHERE id = $1`, deal, installationDay(t, b.r.e, b.r.now).AddDate(0, 0, days).Format(time.DateOnly))
}

// taskOnDeal gives Rep1 a task due in days, filed under a deal past the sweep.
// Due within the near-task window, the task stands in for the deal, which the
// tail then leaves out. Due later, the deal stays at risk below the task.
func (b *riskBacklog) taskOnDeal(t *testing.T, deal ids.UUID, days int) {
	t.Helper()
	subject, due := fmt.Sprintf("Chase the deal in %d days", days), b.r.now.AddDate(0, 0, days)
	rep1 := ids.From[ids.UserKind](b.r.e.Rep1)
	if _, _, err := b.r.e.Activities.LogActivity(b.r.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, Source: "manual", AssigneeID: &rep1,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatalf("logging the task on the deal: %v", err)
	}
}

// mailOnDeal logs one waiting request to Rep1, filed under the deal.
func (w *waitingBacklog) mailOnDeal(t *testing.T, deal ids.UUID, subject string, at time.Time) {
	t.Helper()
	inbound := "inbound"
	to := w.r.e.WsScalar(t, `SELECT lower(email) FROM app_user WHERE id = $1`, w.r.e.Rep1)
	row, _, err := w.r.e.Activities.LogActivity(w.r.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &inbound, OccurredAt: &at, Source: "manual",
		ThreadKey: "deal-" + subject, CounterpartyEmail: "dana@buyer.example", EmailFrom: "dana@buyer.example",
		EmailTo: []string{to},
		Links: []activities.ActivityLinkInput{
			{EntityType: "contact", EntityID: w.contact}, {EntityType: "deal", EntityID: deal},
		},
	})
	if err != nil {
		t.Fatalf("logging %q: %v", subject, err)
	}
	integration.ConfirmWaitingRequest(t, w.r.e, ids.UUID(row.Id), at)
	w.cards[w.r.e.Rep1][ids.UUID(row.Id).String()] = true
}

// Walked to its end in each scope, a backlog past every scan cap reaches each
// waiting card and at-risk deal once. The tail merges them with tasks in one
// order. A deal a customer waits on is never served as at risk. A Done deal stays off
// its reader's list, and one that came back since its Done returns. The claims
// share one seed, its cost, and the Done on a card runs last.
func TestABacklogPastEveryScanCapIsWalkedToItsEnd(t *testing.T) {
	t.Parallel()
	b := seedRiskBacklog(t)
	r := b.r
	for i := range plannedCapForTest + 6 {
		r.task(t, fmt.Sprintf("Rep1 due %d", i), r.now.Add(-time.Duration(i+1)*3*time.Hour), nil, &r.e.Rep1)
	}
	generated := generatedDateTask(t, r)
	b.markDone(t)
	t.Run("the waiting tail is the fold of the scan", b.assertTailIsTheFold)

	rep1 := b.atRisk[r.e.Rep1]
	mine, team := map[string]bool{}, map[string]bool{}
	for id := range rep1 {
		if id != b.done {
			team[id], mine[id] = true, true
		}
	}
	for id := range b.atRisk[r.e.Rep2] {
		team[id] = true
	}
	teamCards := map[string]bool{}
	for _, seat := range []ids.UUID{r.e.Rep1, r.e.Rep2} {
		for id := range b.cards[seat] {
			teamCards[id] = true
		}
	}
	checks := []struct {
		name, scope string
		ctx         context.Context
		owner       ids.UUID
		deals       map[string]bool
		cards       map[string]bool
	}{
		{"mine", "mine", b.seat(r.e.Rep1), ids.Nil, mine, b.cards[r.e.Rep1]},
		{"named owner", "mine", r.e.Admin(), r.e.Rep1, rep1, b.cards[r.e.Rep1]},
		{"team", "team", b.seat(r.e.Rep1), ids.Nil, team, teamCards},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			served, first, frozen := walkWorklist(check.ctx, t, r, check.scope, check.owner)
			b.assertCardsReached(t, check.scope, served, first, check.cards)
			b.assertDealsReached(t, served, check.deals)
			if total, stated := totalOf(first, "deals_at_risk"); stated && total != len(check.deals) {
				t.Errorf("deals_at_risk states %d, the walk holds %d", total, len(check.deals))
			}
			assertTailOrder(t, served, frozen)
			tailed := 0
			for _, row := range served {
				if row.source == briefapi.WorklistItemSourceDealAtRisk && !frozen[row.id] {
					tailed++
				}
			}
			if tailed == 0 {
				t.Error("no at-risk deal was served below the ranked top, so the tail proves nothing")
			}
			b.assertTailAdvised(check.ctx, t, served, frozen)
			if check.scope == "mine" {
				assertLastTask(t, served, generated)
			}
		})
	}
	t.Run("done on a waiting card below the ranked top takes it off", b.assertDoneTakesACardOff)
}

// assertTailAdvised holds that each at-risk deal served below the ranked top
// carries the step its status card names, as a ranked row of it would.
func (b *riskBacklog) assertTailAdvised(ctx context.Context, t *testing.T, served []servedRow, frozen map[string]bool) {
	t.Helper()
	tail := map[ids.UUID]*commonapi.WorklistMove{}
	for _, row := range served {
		if row.source == briefapi.WorklistItemSourceDealAtRisk && !frozen[row.id] {
			tail[ids.MustParse(row.id)] = row.move
		}
	}
	cards := newDealStatusService(b.r.e.Pool, func() time.Time { return b.r.now })
	want, err := cards.CurrentMoves(ctx, slices.Collect(maps.Keys(tail)))
	if err != nil {
		t.Fatalf("reading the tail deals' current steps: %v", err)
	}
	for deal, move := range tail {
		card, advised := want[deal]
		if !advised {
			t.Fatalf("the status card names no step for tail deal %s, so the check proves nothing", deal)
		}
		if !sameMove(move, card) {
			t.Errorf("tail deal %s carries %+v, its card names %+v", deal, move, card)
		}
	}
}

// sameMove is whether a row carries the card's move. The wire spells a card's
// draft_email that names a message draft_reply, and copies everything else.
func sameMove(move *commonapi.WorklistMove, card dealsapi.DealStatusCardMove) bool {
	if move == nil {
		return false
	}
	action := string(move.Action)
	if move.Action == commonapi.WorklistMoveActionDraftReply && move.ActivityId != nil {
		action = string(commonapi.WorklistMoveActionDraftEmail)
	}
	return action == card.Action && reflect.DeepEqual(move.Arguments, card.Arguments) &&
		reflect.DeepEqual(move.Basis, card.Basis) && reflect.DeepEqual(move.MailCoverage, card.MailCoverage) &&
		reflect.DeepEqual(move.Recommendation, card.Recommendation)
}

// markDone has Rep1 mark two deals below the ranked top done, through the
// verb the page offers. One of them closes after the press, so it came back.
func (b *riskBacklog) markDone(t *testing.T) {
	t.Helper()
	r := b.r
	svc := newAttentionServiceCapped(r.e.Pool, approvals.NewService(r.e.DB()), func() time.Time { return r.now }, laneScanCaps{slipping: riskSweepForTest})
	rows := []attention.RowRef{{Source: "deal_at_risk", RowID: b.done}, {Source: "deal_at_risk", RowID: b.back}}
	if err := svc.MarkRowsDone(b.seat(r.e.Rep1), rows); err != nil {
		t.Fatalf("marking deals below the ranked top done: %v", err)
	}
	r.e.WsExec(t, `UPDATE worklist_done SET done_at = $2 WHERE row_id = $1`, b.back, r.now.AddDate(0, 0, -10))
}

// assertDealsReached holds that the walk served these at-risk deals and no others,
// each once, and nothing it must never serve.
func (b *riskBacklog) assertDealsReached(t *testing.T, served []servedRow, want map[string]bool) {
	t.Helper()
	seen := map[string]bool{}
	for _, row := range served {
		if seen[string(row.source)+row.id] {
			t.Fatalf("%s %s was served twice", row.source, row.id)
		}
		seen[string(row.source)+row.id] = true
		if row.source != briefapi.WorklistItemSourceDealAtRisk {
			continue
		}
		if b.never[row.id] {
			t.Errorf("deal %s was served as at risk, and it never is", row.id)
		} else if !want[row.id] {
			t.Errorf("deal %s was served as at risk on a page it is not on", row.id)
		}
	}
	for id := range want {
		if !seen[string(briefapi.WorklistItemSourceDealAtRisk)+id] {
			t.Errorf("at-risk deal %q was never reached", b.r.e.WsScalar(t, `SELECT name FROM deal WHERE id = $1`, ids.MustParse(id)))
		}
	}
}
