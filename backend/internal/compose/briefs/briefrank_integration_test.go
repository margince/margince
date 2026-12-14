// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefs

// The Morning-Brief deterministic spine over real rows (B-E05.1/.3b/
// .12/.13): a fixed seed + fixed clock reproduces a known queue; the
// run round-trips through the brief_run/brief_item read model; acted
// and dismissed marks drop the deal from the next run until it
// materially changes; and the candidate set is bounded by the caller's
// own row scope — a rep's brief never ranks a deal they cannot see.

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// briefClock is the fixed generation instant of the first run; marks and
// the second run happen at fixed later instants.
var briefClock = time.Date(2026, 6, 4, 6, 0, 0, 0, time.UTC)

// briefEnv is the seeded brief fixture: three open deals shaped after
// the §10.1 worked examples (warmth omitted — no stakeholders seeded, so
// the factor sits honestly at its floor).
type briefEnv struct {
	*integration.Env
	engine      *BriefEngine
	dealA       ids.UUID // 80% win, €60k, closes in 5 days, one linked activity
	dealB       ids.UUID // 25% win, no amount, closes in 200 days, no activity
	dealC       ids.UUID // 10% win, no amount, closes in 200 days — below the bar
	activityOnA ids.UUID
	pipeline    ids.PipelineID
	stageA      ids.UUID
	repCtx      context.Context
}

func setupBrief(t *testing.T) *briefEnv {
	t.Helper()
	e := integration.Setup(t)
	owner := integration.OwnerConn(t)
	pipeline, _, _ := integration.DealFixture(t, e)

	// Three open stages with the worked examples' win probabilities.
	stages, err := collectIDList(owner.Query(context.Background(), `
		SELECT id FROM stage WHERE pipeline_id = $1 AND semantic = 'open' ORDER BY position`, pipeline))
	if err != nil {
		t.Fatal(err)
	}
	if len(stages) < 3 {
		t.Fatalf("default pipeline seeds %d open stages, the fixture needs 3", len(stages))
	}
	for i, win := range []int{80, 25, 10} {
		if _, err := owner.Exec(context.Background(),
			`UPDATE stage SET win_probability = $2 WHERE id = $1`, stages[i], win); err != nil {
			t.Fatal(err)
		}
	}

	b := &briefEnv{
		Env:      e,
		engine:   NewBriefEngine(e.Pool, e.Contacts),
		pipeline: pipeline,
		stageA:   stages[0],
		repCtx:   e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms),
	}
	b.dealA = b.seedBriefDeal(t, owner, "Deal A", stages[0], new(int64(60_000_00)), closeOn(briefClock, 5), &e.Rep1)
	b.dealB = b.seedBriefDeal(t, owner, "Deal B", stages[1], nil, closeOn(briefClock, 200), &e.Rep1)
	b.dealC = b.seedBriefDeal(t, owner, "Deal C", stages[2], nil, closeOn(briefClock, 200), &e.Rep1)

	// Deal A's overnight change: one linked activity before the clock
	// (no previous run → the overnight window is all-time).
	b.activityOnA = integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'reply arrived', '2026-06-04T01:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, b.activityOnA, "deal", b.dealA)
	return b
}

// closeOn returns the expected-close date the given days after the
// clock's UTC day.
func closeOn(clock time.Time, days int) *time.Time {
	d := clock.UTC().Truncate(24*time.Hour).AddDate(0, 0, days)
	return &d
}

// seedBriefDeal creates an open deal and pins its rank inputs directly
// (amounts in the workspace base currency, so no FX row is needed).
func (b *briefEnv) seedBriefDeal(t *testing.T, owner *pgx.Conn, name string, stage ids.UUID, amountMinor *int64, close *time.Time, ownerID *ids.UUID) ids.UUID {
	t.Helper()
	in := deals.CreateDealInput{
		Name: name, PipelineID: b.pipeline, StageID: ids.From[ids.StageKind](stage), Source: "manual",
	}
	if ownerID != nil {
		oid := ids.From[ids.UserKind](*ownerID)
		in.OwnerID = &oid
	}
	d, err := b.Deals.CreateDeal(b.Admin(), in)
	if err != nil {
		t.Fatal(err)
	}
	id := ids.UUID(d.Id)
	var currency *string
	if amountMinor != nil {
		eur := "EUR"
		currency = &eur
	}
	if _, err := owner.Exec(context.Background(), `
		UPDATE deal SET amount_minor = $2, currency = $3, expected_close_date = $4 WHERE id = $1`,
		id, amountMinor, currency, close); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBriefRankReproducesAKnownQueueOnAFixedSeedAndClock(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)

	ranking, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}

	// Fewer than ten deals carry an amount → the fallback norm; €60k caps
	// the revenue factor at 1.0.
	if ranking.RevenueNormMinor != briefRevenueNormFallbackMinor {
		t.Fatalf("revenue norm = %d, want the %d fallback below ten deals of history", ranking.RevenueNormMinor, briefRevenueNormFallbackMinor)
	}
	if ranking.CandidateCount != 2 || len(ranking.Queue) != 2 {
		t.Fatalf("queue/candidates = %d/%d, want 2/2 (Deal C below the bar, never padded in)", len(ranking.Queue), ranking.CandidateCount)
	}
	if ranking.Queue[0].DealID != b.dealA || ranking.Queue[1].DealID != b.dealB {
		t.Fatalf("queue = %v, want [Deal A, Deal B]", queueDeals(ranking.Queue))
	}

	wantA := BriefFeatureVector{Winnability: 0.80, Revenue: 1.0, Timing: 1.0, Momentum: 1.0, Warmth: 0}
	if ranking.Queue[0].Features != wantA {
		t.Fatalf("Deal A features = %+v, want %+v", ranking.Queue[0].Features, wantA)
	}
	if got, want := ranking.Queue[0].Composite, wantA.composite(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("Deal A composite = %.6f, want %.6f", got, want)
	}
	wantB := BriefFeatureVector{Winnability: 0.25, Revenue: 0, Timing: 0.2, Momentum: 0.4, Warmth: 0}
	if ranking.Queue[1].Features != wantB {
		t.Fatalf("Deal B features = %+v, want %+v", ranking.Queue[1].Features, wantB)
	}

	// Evidence resolves to real rows: Deal A carries its deal row plus
	// the overnight activity; Deal B (all factors at floors) its deal row.
	if len(ranking.Queue[0].EvidenceIDs) != 2 ||
		ranking.Queue[0].EvidenceIDs[0] != b.dealA || ranking.Queue[0].EvidenceIDs[1] != b.activityOnA {
		t.Fatalf("Deal A evidence = %v, want [deal, overnight activity]", ranking.Queue[0].EvidenceIDs)
	}
	if len(ranking.Queue[1].EvidenceIDs) != 1 || ranking.Queue[1].EvidenceIDs[0] != b.dealB {
		t.Fatalf("Deal B evidence = %v, want [deal]", ranking.Queue[1].EvidenceIDs)
	}

	// Determinism: the same seed + clock reproduces the same queue.
	again, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Queue) != len(ranking.Queue) {
		t.Fatalf("second pass queue length %d != %d", len(again.Queue), len(ranking.Queue))
	}
	for i := range again.Queue {
		if again.Queue[i].DealID != ranking.Queue[i].DealID || again.Queue[i].Composite != ranking.Queue[i].Composite {
			t.Fatalf("second pass diverged at %d: %v vs %v", i, again.Queue[i], ranking.Queue[i])
		}
	}
}

// Warmth rides the injected contacts §4 seam: with an engaged stakeholder
// the factor equals the seam's own answer and the contributing
// interactions join the evidence.
func TestBriefWinnabilityIsTheDealsOwnProbability(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	if _, err := b.Deals.UpdateDeal(b.Admin(), ids.DealID{UUID: b.dealB}, deals.UpdateDealInput{WinProbability: new(60)}); err != nil {
		t.Fatal(err)
	}
	ranking, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range ranking.Queue {
		if item.DealID == b.dealB && item.Features.Winnability != 0.60 {
			t.Fatalf("Deal B winnability = %.2f, want the 0.60 set on the deal over its stage's 0.25", item.Features.Winnability)
		}
	}
}

func TestBriefWarmthComesFromTheStrengthSeam(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)
	stakeholder := integration.SeedStakeholder(t, b.Env, owner, b.dealA, "inbound", "outbound")

	strength, err := b.Contacts.ContactStrength(b.repCtx, ids.From[ids.ContactKind](stakeholder), briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if strength.Strength == 0 {
		t.Fatal("fixture broken: the stakeholder must have a nonzero §4 strength")
	}

	ranking, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	itemA := ranking.Queue[0]
	if itemA.DealID != b.dealA {
		t.Fatalf("queue head = %s, want Deal A", itemA.DealID)
	}
	if want := float64(strength.Strength) / 100; itemA.Features.Warmth != want {
		t.Fatalf("warmth = %v, want the seam's %v", itemA.Features.Warmth, want)
	}
	evidence := map[ids.UUID]bool{}
	for _, id := range itemA.EvidenceIDs {
		evidence[id] = true
	}
	for _, id := range strength.ContributingIDs {
		if !evidence[id.UUID] {
			t.Fatalf("warmth evidence %s missing from the item's evidence %v", id, itemA.EvidenceIDs)
		}
	}
}

func TestBriefSnapshotRoundTripsTheReadModel(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	if _, err := b.engine.LatestRun(b.repCtx, briefClock); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("latest run before any snapshot → %v, want ErrNotFound", err)
	}

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	read, err := b.engine.LatestRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if read.ID != run.ID || !read.AsOf.Equal(briefClock) || read.CandidateCount != 2 ||
		read.RevenueNormMinor != briefRevenueNormFallbackMinor || read.UserID != b.Rep1 {
		t.Fatalf("read-back run = %+v, want the snapshot %+v", read, run)
	}
	if len(read.Items) != 2 {
		t.Fatalf("read-back items = %d, want 2", len(read.Items))
	}
	for i, item := range read.Items {
		want := run.Items[i]
		if item.ID != want.ID || item.DealID != want.DealID || item.Rank != i+1 ||
			item.Composite != want.Composite || item.Features != want.Features ||
			item.State != "new" || item.StateAt != nil {
			t.Fatalf("read-back item %d = %+v, want %+v", i, item, want)
		}
		if len(item.EvidenceIDs) == 0 {
			t.Fatalf("read-back item %d lost its evidence — evidence-or-omit fails on the round trip", i)
		}
	}

	// The snapshot is audited in the same transaction (write shape).
	var audits int
	if err := owner.QueryRow(context.Background(), `
		SELECT count(*) FROM audit_log WHERE entity_type = 'brief_run' AND entity_id = $1 AND action = 'create'`,
		run.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("brief_run create audit rows = %d, want 1", audits)
	}

	// Another rep has no view into this run: their latest is not-found,
	// not their colleague's brief.
	rep2 := b.As(b.Rep2, []ids.UUID{b.Team1}, integration.AdminPerms)
	if _, err := b.engine.LatestRun(rep2, briefClock); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("rep2's latest run → %v, want ErrNotFound (a brief is personal)", err)
	}
}

// Marking is owner-only, audited, and never a silent overwrite.
func TestBriefMarksAreOwnerOnlyAuditedAndConflictSafe(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	itemA := run.Items[0]
	markAt := briefClock.Add(2 * time.Hour)

	// Only the run's owner may mark: another rep sees not-found.
	rep2 := b.As(b.Rep2, []ids.UUID{b.Team1}, integration.AdminPerms)
	if _, err := b.engine.MarkActed(rep2, itemA.ID, markAt); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("foreign mark → %v, want ErrNotFound (existence-hiding)", err)
	}

	acted, err := b.engine.MarkActed(b.repCtx, itemA.ID, markAt)
	if err != nil {
		t.Fatal(err)
	}
	if acted.State != "acted" || acted.StateAt == nil || !acted.StateAt.Equal(markAt) {
		t.Fatalf("acted item = %+v, want state acted at %s", acted, markAt)
	}

	// A second mark is a conflict, never a silent overwrite.
	if _, err := b.engine.MarkDismissed(b.repCtx, itemA.ID, markAt.Add(time.Minute)); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("double mark → %v, want ErrConflict", err)
	}

	// The mark is audited.
	var audits int
	if err := owner.QueryRow(context.Background(), `
		SELECT count(*) FROM audit_log WHERE entity_type = 'brief_item' AND entity_id = $1 AND action = 'update'`,
		itemA.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("brief_item mark audit rows = %d, want 1", audits)
	}
}

func TestBriefActedAndDismissedItemsLeaveTheNextQueue(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	markAt := briefClock.Add(2 * time.Hour)
	if _, err := b.engine.MarkActed(b.repCtx, run.Items[0].ID, markAt); err != nil {
		t.Fatal(err)
	}
	if _, err := b.engine.MarkDismissed(b.repCtx, run.Items[1].ID, markAt); err != nil {
		t.Fatal(err)
	}

	// Next run: both marked deals are out, nothing else clears the bar —
	// the queue is honestly empty.
	nextClock := briefClock.Add(24 * time.Hour)
	next, err := b.engine.Rank(b.repCtx, nextClock)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Queue) != 0 || next.CandidateCount != 0 {
		t.Fatalf("post-mark queue = %v (candidates %d), want empty", queueDeals(next.Queue), next.CandidateCount)
	}

	// The marks bind for OTHER runs of the same user too, not just the run they
	// were made in — and for another user not at all.
	//
	// Rep2 needs a REASON to carry these deals, not merely permission to read
	// them: the queue is scoped to the contact's own responsibility, so an open
	// task assigned to them is what puts somebody else's deal in their morning.
	// That is the assist case the scope admits, and it is exactly what makes
	// this a test about marks rather than about ownership.
	for _, item := range run.Items {
		assignTaskTo(t, owner, item.DealID, b.Rep2)
	}
	rep2 := b.As(b.Rep2, []ids.UUID{b.Team1}, integration.AdminPerms)
	rep2Ranking, err := b.engine.Rank(rep2, nextClock)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep2Ranking.Queue) != 2 {
		t.Fatalf("rep2's queue = %v, want both deals (marks are per-rep)", queueDeals(rep2Ranking.Queue))
	}

	// A dismissed deal reappears only when it materially changed: a new
	// linked activity after the mark makes Deal B re-eligible; Deal A
	// (acted, unchanged) stays out.
	fresh := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '2026-06-04T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, fresh, "deal", b.dealB)

	reranked, err := b.engine.Rank(b.repCtx, nextClock)
	if err != nil {
		t.Fatal(err)
	}
	if len(reranked.Queue) != 1 || reranked.Queue[0].DealID != b.dealB {
		t.Fatalf("post-change queue = %v, want exactly the changed Deal B", queueDeals(reranked.Queue))
	}
	// The change since the last brief view is the momentum evidence.
	if reranked.Queue[0].Features.Momentum != briefMomentumChanged {
		t.Fatalf("re-proposed deal momentum = %v, want %v (it changed overnight)", reranked.Queue[0].Features.Momentum, briefMomentumChanged)
	}
}

// A rep's brief ranks every deal the read model lets them see, and a deal is
// workspace-shared identity (platform/auth tableclass.go): a team-scoped rep
// ranks another team's deal exactly as an all-scope principal does. The
// candidate query still composes the deal read predicate, so this is the
// place that proves it widens nothing beyond what read_record answers.
// The morning queue is the reader's OWN work, not everything they may read.
//
// A deal is workspace-readable here: ScopeClauseFor renders no predicate for a
// rep on `deal`, so every seat may read every deal. The queue used to take its
// top seven from that whole population and let the worklist narrow to "mine"
// afterwards — so a rep whose colleagues carried larger deals watched all seven
// slots fill with work that was never theirs, and their own deals never entered
// the ranking. One observed morning selected six colleague deals out of seven.
//
// A big colleague deal is still VISIBLE; the team view is where breadth
// belongs. What it may no longer do is consume a slot in this rep's morning.
func TestTheQueueRanksTheReadersOwnWorkRatherThanEverythingVisible(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	// Deliberately the most attractive deal in the fixture: if value alone
	// still decided the queue, this would take the top slot.
	foreign := b.seedBriefDeal(t, owner, "Foreign", b.stageA, new(int64(90_000_00)), closeOn(briefClock, 3), &b.Rep3)

	scoped, err := b.engine.Rank(b.As(b.Rep1, []ids.UUID{b.Team1}, integration.RepPerms), briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if queueHasDeal(scoped.Queue, foreign) {
		t.Errorf("queue = %v carries a deal owned by somebody else and unassigned to this rep",
			queueDeals(scoped.Queue))
	}
	if len(scoped.Queue) != 2 {
		t.Fatalf("queue = %v, want rep1's own two candidates", queueDeals(scoped.Queue))
	}

	// An ASSIST puts it back: an open task assigned to this rep is a reason to
	// carry somebody else's deal, which permission alone is not.
	assignTaskTo(t, owner, foreign, b.Rep1)
	withAssist, err := b.engine.Rank(b.As(b.Rep1, []ids.UUID{b.Team1}, integration.RepPerms), briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if !queueHasDeal(withAssist.Queue, foreign) {
		t.Errorf("queue = %v drops a colleague's deal this rep has an open task on",
			queueDeals(withAssist.Queue))
	}
}

// assignTaskTo gives one contact an open task on a deal — the assist that makes
// somebody else's deal their responsibility for the morning.
func assignTaskTo(t *testing.T, owner *pgx.Conn, dealID, assignee ids.UUID) {
	t.Helper()
	activity := ids.NewV7()
	ctx := context.Background()
	if _, err := owner.Exec(ctx, `
		INSERT INTO activity (id, kind, subject, assignee_id, is_done, occurred_at, source, captured_by)
		VALUES ($1, 'task', 'Assist', $2, false, now(), 'manual', 'human:x')`, activity, assignee); err != nil {
		t.Fatalf("seeding the assist task: %v", err)
	}
	if _, err := owner.Exec(ctx, `
		INSERT INTO activity_link (activity_id, entity_type, deal_id)
		VALUES ($1, 'deal', $2)`,
		activity, dealID); err != nil {
		t.Fatalf("linking the assist task: %v", err)
	}
}

func queueHasDeal(queue []BriefQueueItem, dealID ids.UUID) bool {
	for _, item := range queue {
		if item.DealID == dealID {
			return true
		}
	}
	return false
}

// A deal that comes back says so, and says why.
//
// The suppression rule is what makes the sentence honest: a dismissed deal is
// held out of every later queue until a linked activity occurs after the mark,
// so a deal that reappears is ALWAYS one the rep waved away and that has since
// moved. The lineage states that rule rather than guessing at it — which is
// also why it can only ever name an activity: nothing else brings a dismissed
// deal back, so a line naming an offer or a stage move would describe a reason
// that cannot be why the deal is here.
func TestADismissedDealComesBackCarryingWhyItReturned(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	markAt := briefClock.Add(2 * time.Hour)
	dismissed := run.Items[1]
	if _, err := b.engine.MarkDismissed(b.repCtx, dismissed.ID, markAt); err != nil {
		t.Fatal(err)
	}

	returnedAt := "2026-06-04T10:00:00Z"
	fresh := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '`+returnedAt+`', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, fresh, "deal", dismissed.DealID)

	nextClock := briefClock.Add(24 * time.Hour)
	reranked, err := b.engine.Rank(b.repCtx, nextClock)
	if err != nil {
		t.Fatal(err)
	}
	var back *BriefQueueItem
	for i := range reranked.Queue {
		if reranked.Queue[i].DealID == dismissed.DealID {
			back = &reranked.Queue[i]
		}
	}
	if back == nil {
		t.Fatalf("the re-qualified deal is not in the queue: %v", queueDeals(reranked.Queue))
	}
	if back.Lineage == nil {
		t.Fatal("the returning deal carries no lineage — the rep sees a deal they dismissed " +
			"sitting in today's queue with no explanation, which reads as the product having forgotten")
	}
	// The DAY they dismissed it, in the installation's reporting zone — the
	// same zone the run's own local_day is stamped in.
	if got := back.Lineage.DismissedOn.Format(time.DateOnly); got != markAt.Format(time.DateOnly) {
		t.Errorf("lineage says dismissed on %s, want %s", got, markAt.Format(time.DateOnly))
	}
	// And the activity that actually brought it back.
	if got := back.Lineage.ReturnedWith.UTC().Format(time.RFC3339); got != returnedAt {
		t.Errorf("lineage cites an activity at %s, want the one that re-qualified it (%s)", got, returnedAt)
	}
}

// An item nobody dismissed carries no lineage. Without this the test above
// passes against an engine that attaches the same sentence to everything.
func TestAnItemNobodyDismissedCarriesNoLineage(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Items) == 0 {
		t.Fatal("the seeded run ranked nothing, so this test proves nothing")
	}
	for _, item := range run.Items {
		if item.Lineage != nil {
			t.Errorf("deal %s was never dismissed but carries lineage %+v — "+
				"the rep is told they waved away something they never saw", item.DealID, item.Lineage)
		}
	}
}

// The lineage survives the round trip through the row, because that is where it
// is read from every morning after the one it was computed on.
func TestTheLineageIsPersistedNotRecomputedOnEveryRead(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	dismissed := run.Items[1]
	if _, err := b.engine.MarkDismissed(b.repCtx, dismissed.ID, briefClock.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	fresh := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '2026-06-04T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, fresh, "deal", dismissed.DealID)

	// A fresh run on a later day persists the returning item...
	nextClock := briefClock.Add(24 * time.Hour)
	if _, err := b.engine.SnapshotRun(b.repCtx, nextClock); err != nil {
		t.Fatal(err)
	}
	// ...and the on-open read serves it back from the row.
	read, err := b.engine.LatestRun(b.repCtx, nextClock)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, item := range read.Items {
		if item.DealID == dismissed.DealID {
			found = true
			if item.Lineage == nil {
				t.Error("the persisted returning item read back with no lineage — " +
					"the sentence would appear the morning it was computed and vanish the next")
			}
		}
	}
	if !found {
		t.Fatalf("the returning deal is not in the persisted run: %v", read.Items)
	}
}

// The lineage names the day the rep DISMISSED it, not the day the brief was
// for. A rep who opens Tuesday's brief on Wednesday and waves a deal away did
// that on Wednesday, and a card telling them otherwise is describing an act
// they did not perform on a day they did not perform it.
func TestTheLineageIsDatedWhenTheRepActedNotWhenTheBriefWasFor(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	dismissed := run.Items[1]
	// The brief is for briefClock's day; the rep gets to it the NEXT day.
	dismissedNextDay := briefClock.Add(26 * time.Hour)
	if _, err := b.engine.MarkDismissed(b.repCtx, dismissed.ID, dismissedNextDay); err != nil {
		t.Fatal(err)
	}
	fresh := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '2026-06-05T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, fresh, "deal", dismissed.DealID)

	reranked, err := b.engine.Rank(b.repCtx, briefClock.Add(72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range reranked.Queue {
		if item.DealID != dismissed.DealID {
			continue
		}
		if item.Lineage == nil {
			t.Fatal("the returning deal carries no lineage")
		}
		want := dismissedNextDay.Format(time.DateOnly)
		if got := item.Lineage.DismissedOn.Format(time.DateOnly); got != want {
			t.Errorf("lineage says dismissed on %s, want %s — the day the rep acted, "+
				"not the day the brief was assembled for", got, want)
		}
		return
	}
	t.Fatalf("the returning deal is not in the queue: %v", queueDeals(reranked.Queue))
}

// A deal dismissed, returned, and then ACTED on carries no lineage: the act is
// the last thing the rep said about it, and reopening the dismissal would
// reargue a point they have already closed.
func TestALaterActRetiresTheDismissalLineage(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	deal := run.Items[1]
	if _, err := b.engine.MarkDismissed(b.repCtx, deal.ID, briefClock.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	first := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '2026-06-04T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, first, "deal", deal.DealID)

	// It returns, and this time the rep acts on it.
	second, err := b.engine.SnapshotRun(b.repCtx, briefClock.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var returned ids.UUID
	for _, item := range second.Items {
		if item.DealID == deal.DealID {
			returned = item.ID
		}
	}
	if returned.IsZero() {
		t.Fatalf("the deal did not return on day two: %v", second.Items)
	}
	if _, err := b.engine.MarkActed(b.repCtx, returned, briefClock.Add(26*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A third activity brings it back again — but the last thing the rep said
	// was "acted", not "dismissed".
	third := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'and again', '2026-06-06T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, third, "deal", deal.DealID)

	final, err := b.engine.Rank(b.repCtx, briefClock.Add(72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range final.Queue {
		if item.DealID == deal.DealID && item.Lineage != nil {
			t.Errorf("the deal carries a dismissal line after the rep ACTED on it (%+v) — "+
				"the card reopens an argument they already closed", item.Lineage)
		}
	}
}

// A deal dismissed, returned and then snoozed keeps its dismissal line once the
// snooze runs out. An expired snooze is not a mark, so the item comes back with
// the reason it returned.
func TestAnExpiredSnoozeDoesNotRetireTheDismissalLineage(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	deal := run.Items[1]
	if _, err := b.engine.MarkDismissed(b.repCtx, deal.ID, briefClock.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	back := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'they came back', '2026-06-04T10:00:00Z', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, back, "deal", deal.DealID)

	dayTwo := briefClock.Add(24 * time.Hour)
	second, err := b.engine.SnapshotRun(b.repCtx, dayTwo)
	if err != nil {
		t.Fatal(err)
	}
	var returned ids.UUID
	for _, item := range second.Items {
		if item.DealID == deal.DealID {
			returned = item.ID
		}
	}
	if returned.IsZero() {
		t.Fatalf("the deal did not return on day two: %v", second.Items)
	}
	until := dayTwo.Add(2 * time.Hour)
	if _, err := b.engine.MarkSnoozed(b.repCtx, returned, values.ReopenOnTime, &until, nil, dayTwo.Add(time.Hour), nil); err != nil {
		t.Fatal(err)
	}

	later, err := b.engine.Rank(b.repCtx, until.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range later.Queue {
		if item.DealID == deal.DealID {
			if item.Lineage == nil {
				t.Fatal("the expired snooze hid the dismissal line; a snooze that ran out is not the rep's last word")
			}
			return
		}
	}
	t.Fatalf("the deal is not back after its snooze ran out: %v", queueDeals(later.Queue))
}

// A future-dated activity is not overnight momentum.
//
// Momentum folds any evidence in the window to 1.0 against a 0.4 baseline, so a
// task dated next week would say the deal moved — on every morning until that
// date arrives. Evidence of movement is bounded by the cutoff it is evidence
// for.
func TestAFutureDatedActivityIsNotOvernightMomentum(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := integration.OwnerConn(t)

	// Dated a week past the clock this run judges against, so it cannot have
	// happened by the time the queue is built.
	ahead := briefClock.Add(7 * 24 * time.Hour)
	scheduled := integration.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'task', 'prepare the renewal deck', $2, 'manual', 'human:x')`,
		ahead)
	integration.LinkActivity(t, owner, scheduled, "deal", b.dealB)

	ranking, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range ranking.Queue {
		if item.DealID != b.dealB {
			continue
		}
		if item.Features.Momentum != briefMomentumUnchanged {
			t.Errorf("momentum = %v, want the %v baseline — nothing has happened on this deal yet",
				item.Features.Momentum, briefMomentumUnchanged)
		}
		return
	}
	t.Fatal("deal B left the queue entirely; this test can say nothing about its momentum")
}

// Home's work-next list reads the deals of the newest brief run that nobody
// has answered, with the run's time. Its "unchanged" mark reads the advice the
// last accepted morning email named.
func TestTheNewestBriefRunGivesWorkNextCandidatesAndTheLastMailsDecisions(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	run, err := b.engine.SnapshotRun(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.engine.MarkActed(b.repCtx, run.Items[0].ID, briefClock.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	user := ids.UUID(b.Rep1)
	owner := integration.OwnerConn(t)
	if _, err := owner.Exec(context.Background(), `
		UPDATE brief_run SET mail_submitted_at = $2, mail_decisions = '{"d1":"abc"}'::jsonb WHERE id = $1`,
		run.ID, briefClock.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var list WorkNextList
	var home HomeBrief
	err = database.WithTx(b.repCtx, b.Pool, func(tx pgx.Tx) error {
		var err error
		if list, err = WorkNextCandidatesTx(b.repCtx, tx, user); err != nil {
			return err
		}
		home, err = HomeBriefTx(b.repCtx, tx, user, briefClock.Add(24*time.Hour))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Candidates) != len(run.Items)-1 || !list.GeneratedAt.Equal(briefClock) {
		t.Errorf("candidates = %d made at %v, want the %d items nobody acted on, made at %v",
			len(list.Candidates), list.GeneratedAt, len(run.Items)-1, briefClock)
	}
	for _, c := range list.Candidates {
		if c.DealID == run.Items[0].DealID {
			t.Errorf("deal %s was acted on and must not be proposed", c.DealID)
		}
	}
	if home.GeneratedAt == nil || !home.GeneratedAt.Equal(briefClock) || home.Sent == nil || home.Sent.Decisions["d1"] != "abc" {
		t.Errorf("home brief = %+v, want the run at %v and the mail's decisions", home, briefClock)
	}
	early, err := homeBriefAt(t, b, user, briefClock.Add(time.Hour))
	if err != nil || early.Sent != nil {
		t.Errorf("a mail not yet sent at that time was read: %+v, %v", early.Sent, err)
	}
}

func homeBriefAt(t *testing.T, b *briefEnv, user ids.UUID, at time.Time) (HomeBrief, error) {
	t.Helper()
	var out HomeBrief
	err := database.WithTx(b.repCtx, b.Pool, func(tx pgx.Tx) (err error) {
		out, err = HomeBriefTx(b.repCtx, tx, user, at)
		return err
	})
	return out, err
}
