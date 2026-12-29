// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package costestimate

// ADR-0068 phase 2's real-Postgres proof: the estimator composes five RLS reads
// (served ai_call totals, ai_model_rate, the router's bindings,
// capture_labeled_at counts, and a connection's capture_backfill yields) into a
// priced backfill estimate. This lane exercises the SQL a pure-Go fake cannot:
// the served-row filter, the labeled-message denominator, connection-scoped
// yields (no cross-connection blend), rate-less exclusion, the cold-start floor,
// and cross-workspace invisibility carried by RLS alone.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// clockAt is the estimator's injected clock — the 7-day window and the rate
// as-of day both derive from it, so the fixtures below place their history
// inside [now-7d, now] and their rates before it.
var clockAt = fixedClock{t: time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)}

// inWindow is a served-history instant safely inside the trailing 7-day window;
// rateDay is an effective date the fixtures' rates all predate.
var (
	inWindow = clockAt.t.Add(-2 * 24 * time.Hour)
	rateDay  = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

type estEnv struct {
	owner  *pgx.Conn
	pool   *pgxpool.Pool
	router *ai.Router
}

func setupEstimator(t *testing.T) *estEnv {
	t.Helper()
	db := testdb.New(t)
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, db.OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})

	pool, err := testdb.OwnPool(ctx, db.AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	// A router whose tiers bind to the offline fake provider but carry DISTINCT
	// model names per tier, so BoundLadder / CurrentModelForTier resolve real
	// (provider, model) identities the served slices and rates are keyed on —
	// no network, no API keys.
	router, err := ai.NewLocalRouter(ai.RoutingConfig{
		Profile: ai.ProfileEUHosted,
		Tiers: map[ai.Tier]ai.ProviderConfig{
			ai.TierLocalSmall: {Provider: ai.ProviderFake, Model: "local-model"},
			ai.TierCheapCloud: {Provider: ai.ProviderFake, Model: "cloud-model"},
			ai.TierPremium:    {Provider: ai.ProviderFake, Model: "premium-model"},
		},
		Embeddings: ai.EmbeddingsConfig{ProviderConfig: ai.ProviderConfig{Provider: ai.ProviderFake, Model: "embed-model"}},
	})
	if err != nil {
		t.Fatalf("NewLocalRouter: %v", err)
	}
	return &estEnv{owner: owner, pool: pool, router: router}
}

// newEstimatorOverPool wires the estimator over the real stores — the same
// construction B6 wires in compose.
func (e *estEnv) newEstimator(ws ids.UUID) *Estimator {
	return NewEstimator(
		ai.NewCallReadStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](ws))),
		ai.NewRateStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](ws))),
		e.router,
		activities.NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](ws))),
		capture.NewRegistry(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](ws)), nil, nil, nil),
		clockAt.Now,
	)
}

func (e *estEnv) seedWorkspace(t *testing.T) (ids.UUID, context.Context) {
	t.Helper()
	ctx := context.Background()
	ws := ids.NewV7()
	if _, err := e.owner.Exec(ctx,
		`INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, ws); err != nil {
		t.Fatal(err)
	}
	return ws, context.Background()
}

func (e *estEnv) seedUser(t *testing.T, ws ids.UUID) ids.UserID {
	t.Helper()
	uid := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Rep')`, uid, uid.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.UserKind](uid)
}

// seedConnection inserts a connected capture_connection for (provider, user) and
// returns its id.
func (e *estEnv) seedConnection(t *testing.T, user ids.UserID, provider string) ids.UUID {
	t.Helper()
	connID := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO capture_connection (id, provider, user_id, status)
		VALUES ($1, $2, $3, 'connected')`,
		connID, provider, user.UUID); err != nil {
		t.Fatal(err)
	}
	return connID
}

// seedBackfill inserts a completed capture_backfill run — the connection's
// representative yields.
func (e *estEnv) seedBackfill(t *testing.T, connID ids.UUID, windowMonths int, scanned, captured, contacts, companies int) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO capture_backfill (connection_id, window_months, after_date, status,
		  scanned, captured, contacts_created, companies_created, started_at, completed_at)
		VALUES ($1, $2, $3, 'done', $4, $5, $6, $7, now(), now())`,
		connID, windowMonths, rateDay, scanned, captured, contacts, companies); err != nil {
		t.Fatal(err)
	}
	// Stored mail is counted per message, so the run's captured messages exist
	// as stored imports received inside the window.
	if _, err := e.owner.Exec(context.Background(), `
		WITH a AS (
		  INSERT INTO activity (kind, source, captured_by)
		  SELECT 'email', 'gmail', 'system' FROM generate_series(1, $2::int) RETURNING id),
		n AS (SELECT id, row_number() OVER () AS n FROM a)
		INSERT INTO capture_import (activity_id, user_id, provider_received_at, provider_message_ids)
		SELECT n.id, c.user_id, now(), ARRAY[c.id::text || ':0:m' || n.n]
		FROM n, capture_connection c WHERE c.id = $1`, connID, captured); err != nil {
		t.Fatal(err)
	}
}

type callRow struct {
	task                                                ai.Task
	tier                                                ai.Tier
	provider, model                                     string
	tokensIn, tokensOut, cachedTokens, cacheWriteTokens int
	errorSentinel                                       string // "" ⇒ NULL (a clean served row)
}

// insertCall seeds one served ai_call row (occurred_at inWindow, no cache hit).
// errorSentinel defaults to NULL; set it to 'metering_failed' to seed a call the
// model served (tokens spent) whose only failure was the meter write.
func (e *estEnv) insertCall(t *testing.T, c callRow) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO ai_call (task, tier, provider, model_id,
		  tokens_in, tokens_out, cached_tokens, cache_write_tokens, cache_hit, occurred_at, logical_call_id, error_sentinel)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,false,$9,$10,NULLIF($11,''))`,
		string(c.task), string(c.tier), c.provider, c.model,
		c.tokensIn, c.tokensOut, c.cachedTokens, c.cacheWriteTokens, inWindow, ids.NewV7(), c.errorSentinel); err != nil {
		t.Fatalf("insert call %+v: %v", c, err)
	}
}

// insertLabeledActivity seeds one activity stamped with capture_labeled_at in
// the window — classify's exact observed-units denominator.
//
// The label rides with the stamp because the two are one fact
// (activity_capture_label_stamped): the denominator counts the stamp, but an
// activity carrying one and no label is a shape no writer produces, so seeding
// it would put this fixture outside what it is a fixture for.
func (e *estEnv) insertLabeledActivity(t *testing.T, ws ids.UUID) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity (kind, source, captured_by, capture_label, capture_labeled_at)
		VALUES ('email', 'gmail', 'system', 'other', $1)`, inWindow); err != nil {
		t.Fatal(err)
	}
}

// insertDeclinedActivity seeds one activity the classify pass settled without
// labelling: every rung declined it, so it carries the decline stamp and no label.
func (e *estEnv) insertDeclinedActivity(t *testing.T) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity (kind, source, captured_by, capture_label_declined_at, capture_label_declined_ruleset)
		VALUES ('email', 'gmail', 'system', $1, 'ruleset')`, inWindow); err != nil {
		t.Fatal(err)
	}
}

// insertRate seeds one ai_model_rate for a fake-provider model (every fixture
// here rates the offline fake router's bindings, so the provider is fixed).
func (e *estEnv) insertRate(t *testing.T, model string, in, out int64) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO ai_model_rate (provider, model_id, input_per_mtok_microusd,
		  output_per_mtok_microusd, cache_read_per_mtok_microusd, cache_write_per_mtok_microusd, effective_date)
		VALUES ($1,$2,$3,$4,0,0,$5)`,
		ai.ProviderFake, model, in, out, rateDay); err != nil {
		t.Fatal(err)
	}
}

// TestEstimatorPricesObservedHistory is the hand-computed cost proof: classify
// priced at cloud-model, embeddings at embed-model, enrich at a real $0
// local-model — every task observed and priced, yields present, over real PG.
//
// The fixture's contacts_created=10 / companies_created=2 is what a completed
// run that minted counterparties leaves behind; the zero-yield case, which
// floors the enrich estimate instead of pricing it, is
// TestEstimatorEnrichFloorsWhenContactsCreatedZero.
func TestEstimatorPricesObservedHistory(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 80, 10, 2)

	// Rates: cloud + embed priced, local a real $0.
	e.insertRate(t, "cloud-model", 1_000_000, 2_000_000)
	e.insertRate(t, "embed-model", 500_000, 0)
	e.insertRate(t, "local-model", 0, 0)

	// One served slice per task (Calls=1 each), plus four labeled messages.
	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 2_000_000, tokensOut: 200_000})
	e.insertCall(t, callRow{task: ai.TaskEnrich, tier: ai.TierLocalSmall, provider: ai.ProviderFake, model: "local-model", tokensIn: 500_000, tokensOut: 50_000})
	e.insertCall(t, callRow{task: ai.TaskEmbeddings, tier: ai.TierEmbedLane, provider: ai.ProviderFake, model: "embed-model", tokensIn: 1_000_000})
	// The verdict tasks need history too, or the estimate falls to their floors.
	for _, task := range []ai.Task{ai.TaskCaptureCounterpartyVerdict, ai.TaskCaptureConfidentialityVerdict} {
		e.insertCall(t, callRow{task: task, tier: ai.TierLocalSmall, provider: ai.ProviderFake, model: "local-model", tokensIn: 1_000})
	}
	for range 4 {
		e.insertLabeledActivity(t, ws)
	}

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 180, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}

	// classify: units = 100×80/100 = 80; denom = labeled = 4; pricedDenom = 4.
	classifyMicro := ai.PriceCall(ai.Usage{TokensIn: 2_000_000, TokensOut: 200_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000, OutputPerMTokMicroUSD: 2_000_000}) * 80 / 4
	// embeddings: units = 100×(80+10+2)/100 = 92; denom = 1 call; pricedDenom = 1.
	embedMicro := ai.PriceCall(ai.Usage{TokensIn: 1_000_000},
		ai.ModelRate{InputPerMTokMicroUSD: 500_000}) * 92 / 1
	// enrich prices at the real $0 local rate → adds nothing.
	wantMinor := (classifyMicro + embedMicro) / microsPerMinor

	if !got.HasCost {
		t.Fatal("HasCost = false, want true")
	}
	if got.Currency != "USD" {
		t.Fatalf("Currency = %q, want USD", got.Currency)
	}
	if got.Quality != QualityObserved {
		t.Fatalf("Quality = %s, want observed (all tasks priced from history + yields)", got.Quality)
	}
	if got.CostMinor != wantMinor {
		t.Fatalf("CostMinor = %d, want %d (classify + embed priced, enrich $0)", got.CostMinor, wantMinor)
	}
	if got.InputTokens <= 0 {
		t.Fatalf("InputTokens = %d, want > 0", got.InputTokens)
	}
}

// TestEstimatorClassifyDividesByEverySettledMessage: four messages were labeled
// and four declined, so the classify spend is spread over eight, not four.
func TestEstimatorClassifyDividesByEverySettledMessage(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 80, 10, 2)
	e.insertRate(t, "cloud-model", 1_000_000, 2_000_000)
	e.insertRate(t, "embed-model", 0, 0)
	e.insertRate(t, "local-model", 0, 0)

	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 2_000_000, tokensOut: 200_000})
	for range 4 {
		e.insertLabeledActivity(t, ws)
		e.insertDeclinedActivity(t)
	}

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 180, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	// units = 80; denom = 8 settled messages.
	want := ai.PriceCall(ai.Usage{TokensIn: 2_000_000, TokensOut: 200_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000, OutputPerMTokMicroUSD: 2_000_000}) * 80 / 8 / microsPerMinor
	if got.CostMinor != want {
		t.Fatalf("CostMinor = %d, want %d (spend over 8 settled messages)", got.CostMinor, want)
	}
}

// TestEstimatorEnrichFloorsWhenContactsCreatedZero covers a completed run that
// minted no counterparty of its own — its senders already known, suppressed,
// internal, or deferred to the verdict engine. Classify and embeddings price
// observed from that run; the zero-contacts enrich must force the whole estimate
// heuristic while leaving it priced.
func TestEstimatorEnrichFloorsWhenContactsCreatedZero(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 80, 0, 0) // contacts/companies 0: the run minted no counterparty

	e.insertRate(t, "cloud-model", 1_000_000, 2_000_000)
	e.insertRate(t, "embed-model", 500_000, 0)
	e.insertRate(t, "local-model", 1_000_000, 0) // enrich floor prices at the local head

	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 2_000_000, tokensOut: 200_000})
	e.insertCall(t, callRow{task: ai.TaskEnrich, tier: ai.TierLocalSmall, provider: ai.ProviderFake, model: "local-model", tokensIn: 500_000, tokensOut: 50_000})
	e.insertCall(t, callRow{task: ai.TaskEmbeddings, tier: ai.TierEmbedLane, provider: ai.ProviderFake, model: "embed-model", tokensIn: 1_000_000})
	for range 4 {
		e.insertLabeledActivity(t, ws)
	}

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 180, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if got.Quality != QualityHeuristic {
		t.Fatalf("Quality = %s, want heuristic (contacts_created=0 floors enrich)", got.Quality)
	}
	// A floored enrich still leaves the ESTIMATE priced — the whole preview never
	// falls to the suppressed-cost path because one task lost its ratio. That the
	// floor UNITS are the priced ones is pinned by the unit-lane sibling,
	// TestEstimateEnrichFloorsWhenContactsCreatedZero.
	if !got.HasCost {
		t.Fatal("HasCost = false, want true (a floored enrich must not suppress the whole estimate's cost)")
	}
	if got.CostMinor <= 0 {
		t.Fatalf("CostMinor = %d, want > 0", got.CostMinor)
	}
}

// TestEstimatorExcludesRatelessModelAndFlagsHeuristic: two classify slices on
// two tiers — local-model priced, cloud-model rate-less. The rate-less slice is
// excluded from the cost and the estimate is heuristic, but the priced slice
// still contributes.
func TestEstimatorExcludesRatelessModelAndFlagsHeuristic(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 100, 0, 0)

	// local-model priced; cloud-model deliberately UNrated.
	e.insertRate(t, "local-model", 1_000_000, 0)

	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierLocalSmall, provider: ai.ProviderFake, model: "local-model", tokensIn: 1_000_000, tokensOut: 0})
	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 4_000_000, tokensOut: 0})
	for range 2 {
		e.insertLabeledActivity(t, ws)
	}

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 200, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if got.Quality != QualityHeuristic {
		t.Fatalf("Quality = %s, want heuristic (a rate-less slice is in the mix)", got.Quality)
	}
	if !got.HasCost {
		t.Fatal("HasCost = false, want true (the local-model slice priced)")
	}
	// Cost reflects ONLY the priced local slice, spread over the FULL labeled
	// denominator — classify counts labeled MESSAGES, not calls, so a partly
	// unpriced mix is NOT call-reweighted (that would overquote): units = 100;
	// denom = labeled = 2; pricedDenom = 2; the unpriced cloud share falls to $0.
	wantMicro := ai.PriceCall(ai.Usage{TokensIn: 1_000_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000}) * 100 / 2
	// The verdict tasks have no history, so they price at the local head's floor.
	// That is one thread per captured message and senders at the cold density.
	wantMicro += int64(workShapeFloor(ai.TaskCaptureConfidentialityVerdict).TokensIn) * 100
	wantMicro += int64(workShapeFloor(ai.TaskCaptureCounterpartyVerdict).TokensIn) * 10
	if got.CostMinor != wantMicro/microsPerMinor {
		t.Fatalf("CostMinor = %d, want %d (only the priced local slice)", got.CostMinor, wantMicro/microsPerMinor)
	}
}

// TestEstimatorCountsMeteringFailedRows: a call whose meter write failed
// (error_sentinel='metering_failed') was still SERVED — the model answered and
// spent provider tokens (only the metering-DB write failed, callstore.go's
// errMeteringFailed). Excluding it would understate the next preview, so the
// served-row filter must count it. Here the ONLY classify slice is a
// metering_failed row: if it were dropped, classify would fall to the cheap
// work-shape floor and the cost would be a tiny floor figure instead of the
// large observed one this asserts.
func TestEstimatorCountsMeteringFailedRows(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 100, 0, 0)

	e.insertRate(t, "cloud-model", 1_000_000, 0)
	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 2_000_000, tokensOut: 0, errorSentinel: "metering_failed"})
	e.insertLabeledActivity(t, ws)

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 200, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	// The metering_failed slice is counted: units = 100, denom = labeled = 1,
	// pricedDenom = 1 (single priced classify slice). A dropped row would floor.
	wantMicro := ai.PriceCall(ai.Usage{TokensIn: 2_000_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000}) * 100 / 1
	if !got.HasCost {
		t.Fatal("HasCost = false, want true (the metering_failed slice still spent tokens)")
	}
	if got.CostMinor != wantMicro/microsPerMinor {
		t.Fatalf("CostMinor = %d, want %d — the metering_failed slice was dropped and classify fell to the floor", got.CostMinor, wantMicro/microsPerMinor)
	}
}

// TestEstimatorEnrichMeteringFailedRetryDoesNotInflateDenominator (#4): for a
// call-based denominator (enrich per contact) a metering_failed retry spent
// provider tokens — carried in the token sums — but completed no fresh contact.
// The SQL splits the two: Calls counts both served rows, CompletedCalls counts
// only the clean one. So an enrich contact with one clean call + one
// metering_failed retry projects the FULL doubled spend over ONE completed call,
// never dividing the retry cost back out. Enrich is isolated on cheap_cloud
// (the only rated model) so classify/embeddings floor unpriced and add no cost.
func TestEstimatorEnrichMeteringFailedRetryDoesNotInflateDenominator(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 100, 50, 0) // contacts_created=50 → observed enrich ratio

	// ONLY cloud-model is rated: enrich (served on cheap_cloud) prices; classify's
	// and embeddings' floor heads (local-model, embed-model) stay unrated → $0.
	e.insertRate(t, "cloud-model", 1_000_000, 0)

	// One clean enrich call + one metering_failed retry, same (tier, provider,
	// model) so they group into a single slice: TokensIn=1_000_000, Calls=2,
	// CompletedCalls=1.
	e.insertCall(t, callRow{task: ai.TaskEnrich, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 500_000, tokensOut: 0})
	e.insertCall(t, callRow{task: ai.TaskEnrich, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "cloud-model", tokensIn: 500_000, tokensOut: 0, errorSentinel: "metering_failed"})

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 200, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	// units = 100×50/100 = 50; denom = CompletedCalls = 1 (NOT 2). The doubled
	// spend of both rows is priced over the single completed call. Had the
	// metering_failed row inflated the denominator to 2, this figure would halve.
	wantMicro := ai.PriceCall(ai.Usage{TokensIn: 1_000_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000}) * 50 / 1
	if !got.HasCost {
		t.Fatal("HasCost = false, want true (the enrich slice priced at cloud-model)")
	}
	if got.CostMinor != wantMicro/microsPerMinor {
		t.Fatalf("CostMinor = %d, want %d — the metering_failed retry inflated the call denominator and cancelled its spend", got.CostMinor, wantMicro/microsPerMinor)
	}
}

// TestEstimatorRepricesSinceUnboundSlice: a classify slice served on a model
// that has since left the ladder reprices at cheap_cloud's CURRENT binding
// (which is rated), never the $0 local head — the cloud cost survives a swap.
func TestEstimatorRepricesSinceUnboundSlice(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	connID := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, connID, 6, 100, 100, 0, 0)

	// The router binds cheap_cloud → cloud-model (rated) and local → local-model
	// ($0). The served slice ran on old-cloud-model, now departed.
	e.insertRate(t, "cloud-model", 1_000_000, 0)
	e.insertRate(t, "local-model", 0, 0)
	e.insertCall(t, callRow{task: ai.TaskCaptureClassify, tier: ai.TierCheapCloud, provider: ai.ProviderFake, model: "old-cloud-model", tokensIn: 2_000_000, tokensOut: 0})
	e.insertLabeledActivity(t, ws)

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 200, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	// Repriced at cloud-model: units = 100, denom = labeled = 1, pricedDenom = 1.
	wantMicro := ai.PriceCall(ai.Usage{TokensIn: 2_000_000},
		ai.ModelRate{InputPerMTokMicroUSD: 1_000_000}) * 100 / 1
	if got.CostMinor != wantMicro/microsPerMinor {
		t.Fatalf("CostMinor = %d, want %d (repriced at cheap_cloud's current binding, not the $0 head)", got.CostMinor, wantMicro/microsPerMinor)
	}
	if got.CostMinor <= 0 {
		t.Fatal("cost vanished — the departed slice was mispriced at the $0 local head")
	}
}

// TestEstimatorNoHistoryUsesFloor: a workspace with a connection but no ai_call,
// no labeled activity and no backfill falls entirely to the work-shape floor.
func TestEstimatorNoHistoryUsesFloor(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)
	e.seedConnection(t, user, "gmail")
	// Rate the floor's classify head (local-model) so the floor prices honestly.
	e.insertRate(t, "local-model", 1_000_000, 0)

	got, err := e.newEstimator(ws).EstimateBackfill(wsCtx, capture.ProviderMailbox("gmail"), user, 200, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if got.Quality != QualityHeuristic {
		t.Fatalf("Quality = %s, want heuristic (no history → floor)", got.Quality)
	}
	if got.InputTokens <= 0 {
		t.Fatalf("InputTokens = %d, want > 0 (floor tokens surfaced)", got.InputTokens)
	}
}

// TestEstimatorConnectionScopedYields: two connections, only the first has a
// completed backfill. Previewing the SECOND must use floor units — never the
// first connection's yields (no cross-connection blend).
func TestEstimatorConnectionScopedYields(t *testing.T) {
	t.Parallel()
	e := setupEstimator(t)
	ws, wsCtx := e.seedWorkspace(t)
	user := e.seedUser(t, ws)

	gmailConn := e.seedConnection(t, user, "gmail")
	e.seedBackfill(t, gmailConn, 12, 1000, 900, 200, 50) // a rich yield on gmail
	e.seedConnection(t, user, "imap")                    // imap has NO completed run

	e.insertRate(t, "local-model", 1_000_000, 0)

	est := e.newEstimator(ws)
	imap, err := est.EstimateBackfill(wsCtx, capture.ProviderMailbox("imap"), user, 100, 6)
	if err != nil {
		t.Fatalf("EstimateBackfill(imap): %v", err)
	}
	if imap.Quality != QualityHeuristic {
		t.Fatalf("imap Quality = %s, want heuristic (no run → floor units)", imap.Quality)
	}
	// The imap preview's classify tokens must equal the FLOOR (units = scanned =
	// 100), not gmail's captured/scanned ratio — proof the yield did not bleed
	// across connections. classify floor tokens = floor.TokensIn × 100.
	wantFloorClassifyTokens := int64(workShapeFloor(ai.TaskCaptureClassify).TokensIn) * 100
	if imap.InputTokens < wantFloorClassifyTokens {
		t.Fatalf("imap InputTokens = %d, want ≥ %d (classify floor units, no cross-connection blend)", imap.InputTokens, wantFloorClassifyTokens)
	}
}
