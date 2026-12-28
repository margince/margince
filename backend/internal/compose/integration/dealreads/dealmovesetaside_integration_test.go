// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealreads

// The deal card's "Not now" and its undo, over a real database.
//
// The set-aside is one reader's, held against the move's fingerprint. The
// card stops naming that move for them and keeps naming it for others. After
// the undo it names the move again.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestSettingTheDealMoveAsideHidesItForThatReaderUntilTheUndo(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Turbinenbau Renewal", pipelineID, stage, &e.Rep1)
	subject := "Send the signed contract"
	now := clocktest.Now(t)
	due := now.Add(48 * time.Hour)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, Source: "manual",
		AssigneeID: new(ids.From[ids.UserKind](e.Rep1)),
		Links:      []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatalf("logging the task: %v", err)
	}
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now })
	dealID := ids.From[ids.DealKind](deal)
	next := func(who string) *dealsapi.DealStatusCardMove {
		t.Helper()
		ctx := e.Admin()
		if who == "rep" {
			ctx = e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
		}
		card, err := svc.ReadFacts(ctx, dealID)
		if err != nil {
			t.Fatalf("reading the card as %s: %v", who, err)
		}
		return card.Next
	}

	before := next("rep")
	if before == nil || before.Action != dealstatus.ActionOpenTask || before.Fingerprint == nil {
		t.Fatalf("move = %+v, want the open task with a fingerprint to set it aside by", before)
	}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	if err := svc.DismissMove(rep, dealID, *before.Fingerprint, ""); err != nil {
		t.Fatalf("setting the move aside: %v", err)
	}
	if got := next("rep"); got != nil {
		t.Fatalf("the set-aside move is still on the card: %+v", got)
	}
	if got := next("admin"); got == nil || got.Fingerprint == nil || *got.Fingerprint != *before.Fingerprint {
		t.Errorf("another reader's move = %+v, want the same move untouched", got)
	}
	// The Worklist's deal rows ask the same question of the cached move.
	queued := func(ctx context.Context) bool {
		t.Helper()
		moves, err := svc.CurrentMoves(ctx, []ids.UUID{deal})
		if err != nil {
			t.Fatalf("reading the cached moves: %v", err)
		}
		_, ok := moves[deal]
		return ok
	}
	if queued(rep) {
		t.Error("the set-aside move still reaches this reader's Worklist row")
	}
	if !queued(e.Admin()) {
		t.Error("another reader's Worklist row lost the move this reader set aside")
	}
	if err := svc.RestoreMove(rep, dealID, *before.Fingerprint); err != nil {
		t.Fatalf("undoing the set-aside: %v", err)
	}
	if got := next("rep"); got == nil || got.Fingerprint == nil || *got.Fingerprint != *before.Fingerprint {
		t.Errorf("after the undo the move = %+v, want it back", got)
	}
	if !queued(rep) {
		t.Error("after the undo the move is still off this reader's Worklist row")
	}

	// A digest of the wrong shape is the client's mistake, said as one.
	err := svc.DismissMove(rep, dealID, "not-a-digest", "")
	var problem *httperr.DetailedError
	if !errors.As(err, &problem) || problem.Status != 422 {
		t.Errorf("a malformed fingerprint answered %v, want a 422", err)
	}
}

// An agent reads the card as its user left it, and what it sets aside its user
// finds set aside.
func TestAnAgentSharesItsUsersSetAsideOnTheDealCard(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Turbinenbau Agent", pipelineID, stage, &e.Rep1)
	subject := "Send the signed contract"
	now := clocktest.Now(t)
	due := now.Add(48 * time.Hour)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatalf("logging the task: %v", err)
	}
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now })
	dealID := ids.From[ids.DealKind](deal)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	agent := e.AgentFor(t, e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	next := func(ctx context.Context) *dealsapi.DealStatusCardMove {
		t.Helper()
		card, err := svc.ReadFacts(ctx, dealID)
		if err != nil {
			t.Fatalf("reading the card: %v", err)
		}
		return card.Next
	}

	move := next(agent)
	if move == nil || move.Fingerprint == nil {
		t.Fatalf("the agent's move = %+v, want one to set aside", move)
	}
	if err := svc.DismissMove(agent, dealID, *move.Fingerprint, ""); err != nil {
		t.Fatalf("the agent setting the move aside: %v", err)
	}
	if got := next(agent); got != nil {
		t.Errorf("the agent still reads the move it set aside: %+v", got)
	}
	if got := next(rep); got != nil {
		t.Errorf("its user still reads the move their agent set aside: %+v", got)
	}
}

// A reader's reason for refusing the advice is kept on the same record, one
// reason per reader and deal, and an unknown reason is refused. A reason is
// taken only for the advice the deal gives now.
func TestTheReasonForNotRightIsKeptOnTheDismissRecord(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Turbinenbau Reason", pipelineID, stage, &e.Rep1)
	now := clocktest.Now(t)
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	current := digest
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now }).
		WithHomeRow(func(context.Context, ids.UUID) (*commonapi.HomeDealRow, error) {
			return &commonapi.HomeDealRow{RecommendationId: &current}, nil
		})
	dealID := ids.From[ids.DealKind](deal)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	err := svc.DismissMove(rep, dealID, digest, "because")
	var problem *httperr.DetailedError
	if !errors.As(err, &problem) || problem.Status != 422 {
		t.Fatalf("an unknown reason answered %v, want a 422", err)
	}
	current = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	err = svc.DismissMove(rep, dealID, digest, dealstatus.ReasonTooEarly)
	if !errors.As(err, &problem) || problem.Status != 409 {
		t.Fatalf("a reason for advice the deal no longer gives answered %v, want a 409", err)
	}
	if n := e.WsCount(t, "SELECT count(*) FROM deal_move_dismissal WHERE deal_id = $1", deal); n != 0 {
		t.Fatalf("a refused reason left %d records", n)
	}
	current = digest
	if err := svc.DismissMove(rep, dealID, digest, dealstatus.ReasonTooEarly); err != nil {
		t.Fatalf("setting aside with a reason: %v", err)
	}
	if got := e.WsScalar(t, "SELECT reason FROM deal_move_dismissal WHERE deal_id = $1", deal); got != dealstatus.ReasonTooEarly {
		t.Errorf("stored reason = %q, want %q", got, dealstatus.ReasonTooEarly)
	}
	if err := svc.DismissMove(rep, dealID, digest, dealstatus.ReasonWrongContact); err != nil {
		t.Fatalf("a second set-aside: %v", err)
	}
	if n := e.WsCount(t, "SELECT count(*) FROM deal_move_dismissal WHERE deal_id = $1 AND reason = 'wrong_contact'", deal); n != 1 {
		t.Errorf("rows holding the newer reason = %d, want the one record replaced", n)
	}
	if err := svc.RestoreMove(rep, dealID, digest); err != nil {
		t.Fatalf("undoing: %v", err)
	}
	if n := e.WsCount(t, "SELECT count(*) FROM deal_move_dismissal WHERE deal_id = $1", deal); n != 0 {
		t.Errorf("records after the undo = %d, want none", n)
	}
}

// An older replica sets the move aside with a plain "Not now" that writes only
// the fingerprint. The reason it leaves behind was given for the old
// fingerprint, so it neither holds the Home row nor counts in the gauge.
func TestAReasonGivenForOlderAdviceStopsHoldingAfterAPlainSetAside(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Turbinenbau Old Replica", pipelineID, stage, &e.Rep1)
	now := clocktest.Now(t)
	first := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	second := "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now }).
		WithHomeRow(func(context.Context, ids.UUID) (*commonapi.HomeDealRow, error) {
			return &commonapi.HomeDealRow{RecommendationId: &first}, nil
		})
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	if err := svc.DismissMove(rep, ids.From[ids.DealKind](deal), first, dealstatus.ReasonAlreadyDone); err != nil {
		t.Fatal(err)
	}
	marks := func() dealstatus.SetAsideMark {
		var out map[ids.UUID]dealstatus.SetAsideMark
		if err := e.DB().Tx(rep, func(tx pgx.Tx) (err error) {
			out, _, err = dealstatus.MovePreferencesTx(rep, tx, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out[deal]
	}
	counts := func() int64 {
		var n map[string]int64
		if err := e.DB().Tx(rep, func(tx pgx.Tx) (err error) {
			n, err = dealstatus.ReasonCountsTx(rep, tx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n[dealstatus.ReasonAlreadyDone]
	}
	if got := marks(); got.Reason != dealstatus.ReasonAlreadyDone || counts() != 1 {
		t.Fatalf("the reason was not held: %+v, counted %d", got, counts())
	}
	e.WsExec(t, `UPDATE deal_move_dismissal SET fingerprint = $2 WHERE deal_id = $1`, deal, second)
	if got := marks(); got.Fingerprint != second || got.Reason != "" || counts() != 0 {
		t.Errorf("after the old replica's write the mark is %+v, counted %d, want the new fingerprint and no reason", got, counts())
	}
}

func TestTooEarlyCanBeRenewedAfterAWeek(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Turbinenbau Old Replica", pipelineID, stage, &e.Rep1)
	now := clocktest.Now(t)
	first := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now }).
		WithHomeRow(func(context.Context, ids.UUID) (*commonapi.HomeDealRow, error) {
			return &commonapi.HomeDealRow{RecommendationId: &first}, nil
		})
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	if err := svc.DismissMove(rep, ids.From[ids.DealKind](deal), first, dealstatus.ReasonTooEarly); err != nil {
		t.Fatal(err)
	}
	marks := func() dealstatus.SetAsideMark {
		var out map[ids.UUID]dealstatus.SetAsideMark
		if err := e.DB().Tx(rep, func(tx pgx.Tx) (err error) {
			out, _, err = dealstatus.MovePreferencesTx(rep, tx, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out[deal]
	}

	e.WsExec(t, `UPDATE deal_move_dismissal SET dismissed_at=dismissed_at-interval '7 days' WHERE deal_id=$1`, deal)
	if marks().Fingerprint != "" {
		t.Fatal("too early held beyond a week")
	}
	if err := svc.DismissMove(rep, ids.From[ids.DealKind](deal), first, dealstatus.ReasonTooEarly); err != nil {
		t.Fatal(err)
	}
	if marks().Reason != dealstatus.ReasonTooEarly {
		t.Fatal("renewed dismissal already expired")
	}
}
