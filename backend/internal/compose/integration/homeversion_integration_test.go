// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

type dayVersions struct {
	e     *integration.Env
	seats map[string]ids.UUID
}

// read is each seat's counter; a seat with no row reads 0.
func (d dayVersions) read(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, id := range d.seats {
		out[name] = d.e.WsScalar(t, `SELECT ((SELECT COALESCE(sum(version), 0) FROM home_day_version WHERE seller_id = $1) + (SELECT COALESCE(sum(version), 0) FROM home_day_version_everyone))::text`, id)
	}
	return out
}

// moved is the seats whose counter differs between two reads, in name order.
func moved(before, after map[string]string) []string {
	var seats []string
	for name := range after {
		if before[name] != after[name] {
			seats = append(seats, name)
		}
	}
	slices.Sort(seats)
	return seats
}

func TestWhoseDayVersionMovesOnEachWrite(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	d := dayVersions{e: e, seats: map[string]ids.UUID{"admin": e.AdminUser, "rep1": e.Rep1, "rep2": e.Rep2, "rep3": e.Rep3}}
	deal := e.SeedDeal(t, "A deal of rep one", pipeline, open, &e.Rep1)
	company := e.SeedCompany(t, "An account of rep two", &e.Rep2)
	contact := e.SeedContact(t, "A contact of rep two", &e.Rep2)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)
	cases := []struct {
		name  string
		write func()
		want  []string
	}{
		{"a task assigned to another seat moves that seat only", func() {
			due := clocktest.Now(t).Add(24 * time.Hour)
			if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
				Kind: "task", Subject: new("Call back"), SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
				Source: provenance.RecordSourceManual, AssigneeID: new(ids.From[ids.UserKind](e.Rep3)), DueAt: &due,
			}); err != nil {
				t.Fatal(err)
			}
		}, []string{"rep3"}},
		{"a change of deal owner changes who may read the deal, so it moves every seller", func() {
			e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, deal, e.Rep3)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a change of account owner changes who may read the account, so it moves every seller", func() {
			e.WsExec(t, `UPDATE company SET owner_id = $2 WHERE id = $1`, company, e.Rep1)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a lead with no owner moves the seats of the live teams and not an admin outside them", func() {
			e.WsExec(t, `INSERT INTO lead (id, full_name, status, source, captured_by) VALUES ($1, 'An unowned lead', 'new', 'manual', 'human:x')`, ids.NewV7())
		}, []string{"rep1", "rep2", "rep3"}},
		{"a lead of one seller moves that seller only", func() {
			e.WsExec(t, `INSERT INTO lead (id, full_name, status, source, captured_by, owner_id) VALUES ($1, 'An owned lead', 'new', 'manual', 'human:x', $2)`, ids.NewV7(), e.Rep2)
		}, []string{"rep2"}},
		{"a change of one seller's language moves that seller only", func() {
			e.WsExec(t, `UPDATE app_user SET locale = 'de' WHERE id = $1`, e.Rep2)
		}, []string{"rep2"}},
		{"a change of a contact's name moves the contact's owner", func() {
			e.WsExec(t, `UPDATE contact SET full_name = 'Renamed contact' WHERE id = $1`, contact)
		}, []string{"rep2"}},
		{"a team change moves every seller", func() {
			e.WsExec(t, `UPDATE team SET archived_at = archived_at WHERE id = $1`, e.Team1)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a change of a role's permissions moves every seller", func() {
			e.WsExec(t, `UPDATE role SET permissions = permissions WHERE key = 'rep'`)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a change of a stage moves every seller", func() {
			e.WsExec(t, `UPDATE stage SET name = name WHERE id = $1`, open)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a change of an installation setting moves every seller", func() {
			e.WsExec(t, `UPDATE setting SET value = value WHERE key = 'installation.timezone'`)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
		{"a grant moves every seller", func() {
			e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
				VALUES ('deal', $1, 'user', $2, 'read', $3)`, deal, e.Rep2, e.AdminUser)
		}, []string{"admin", "rep1", "rep2", "rep3"}},
	}
	for _, c := range cases {
		before := d.read(t)
		c.write()
		if got := moved(before, d.read(t)); !slices.Equal(got, c.want) {
			t.Errorf("%s: moved %v, want %v", c.name, got, c.want)
		}
	}
}

// homeDealsGet is GET /v1/home/deals on handlers for the reader on ctx, with
// the tag it holds if any.
func homeDealsGet(ctx context.Context, handlers attention.Handlers, held string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/v1/home/deals", nil).WithContext(ctx)
	if held != "" {
		req.Header.Set("If-None-Match", held)
	}
	rec := httptest.NewRecorder()
	handlers.GetHomeDeals(rec, req)
	return rec
}

func TestTwoSellersWithIdenticalDataGetDifferentHomeTagsAndAPermissionChangeMovesThem(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	now := clocktest.Now(t)
	handlers := attention.NewHandlers(compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now }))
	get := func(ctx context.Context, held string) *httptest.ResponseRecorder {
		return homeDealsGet(ctx, handlers, held)
	}
	one := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	two := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	a, b := get(one, ""), get(two, "")
	if a.Header().Get("ETag") == "" || a.Header().Get("ETag") == b.Header().Get("ETag") {
		t.Fatalf("two sellers hold the tags %q and %q, want two different ones", a.Header().Get("ETag"), b.Header().Get("ETag"))
	}
	for _, rec := range []*httptest.ResponseRecorder{a, get(one, a.Header().Get("ETag"))} {
		if rec.Header().Get("Cache-Control") != "private, no-cache" || rec.Header().Get("Vary") != "Cookie, Authorization" {
			t.Fatalf("the answer %d carries Cache-Control %q and Vary %q", rec.Code, rec.Header().Get("Cache-Control"), rec.Header().Get("Vary"))
		}
	}
	e.WsExec(t, `UPDATE role_assignment SET user_id = user_id WHERE false`)
	if after := get(one, a.Header().Get("ETag")); after.Code != http.StatusOK || after.Header().Get("ETag") == a.Header().Get("ETag") {
		t.Fatalf("after a permission change Home answered %d with the tag it already held", after.Code)
	}
}

// A grant that runs out writes nothing, so the tag carries the reader's next
// expiry. A held tag from before the expiry must not answer 304 after it.
func TestAHeldHomeTagStopsAnswering304WhenAGrantExpires(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	// An hour holds whole backstop buckets, so every reading below shares one.
	hour := clocktest.Now(t).Truncate(time.Hour)
	now, expires := hour.Add(time.Minute), hour.Add(2*time.Minute)
	handlers := attention.NewHandlers(compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now }))
	company := e.SeedCompany(t, "Shared account", &e.Rep2)
	e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by, created_at, expires_at)
		VALUES ('company', $1, 'user', $2, 'read', $3, $4, $5)`, company, e.Rep1, e.AdminUser, now, expires)
	granted := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	ungranted := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	first, control := homeDealsGet(granted, handlers, ""), homeDealsGet(ungranted, handlers, "")
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" || control.Code != http.StatusOK {
		t.Fatalf("the first reads answered %d with the tag %q for the granted reader and %d for the other", first.Code, tag, control.Code)
	}
	if again := homeDealsGet(granted, handlers, tag); again.Code != http.StatusNotModified {
		t.Fatalf("an idle read before the expiry answered %d, want 304", again.Code)
	}
	now = expires.Add(time.Minute)
	if still := homeDealsGet(ungranted, handlers, control.Header().Get("ETag")); still.Code != http.StatusNotModified {
		t.Fatalf("a reader with no grant answered %d after the clock moved, want 304: the clock alone moved the tag", still.Code)
	}
	after := homeDealsGet(granted, handlers, tag)
	if next := after.Header().Get("ETag"); after.Code != http.StatusOK || next == tag || next == "" {
		t.Fatalf("after the grant ran out the held tag answered %d with the tag %q, want 200 and a new tag", after.Code, next)
	}
}

// Two writers that raise the same sellers in opposite order, and both raise
// every seller, must both commit. A shared counter row would make one wait for
// the other, or end in a deadlock.
func TestTwoWritersRaisingTheSameSellersInOppositeOrderBothCommit(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	first, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollBack(ctx, t, first)
	second, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollBack(ctx, t, second)

	before := dayVersions{e: e, seats: map[string]ids.UUID{"rep1": e.Rep1, "rep2": e.Rep2}}.read(t)
	steps := []struct {
		tx interface {
			Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
		}
		sql string
		a   []any
	}{
		{first, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, []any{e.Rep1}},
		{second, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, []any{e.Rep2}},
		{first, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, []any{e.Rep2}},
		{second, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, []any{e.Rep1}},
		{first, `SELECT bump_home_day_version_all()`, nil},
		{second, `SELECT bump_home_day_version_all()`, nil},
	}
	for i, s := range steps {
		if _, err := s.tx.Exec(ctx, s.sql, s.a...); err != nil {
			t.Fatalf("step %d waited or failed: %v", i, err)
		}
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatalf("the first writer failed to commit: %v", err)
	}
	if err := second.Commit(ctx); err != nil {
		t.Fatalf("the second writer failed to commit: %v", err)
	}
	after := dayVersions{e: e, seats: map[string]ids.UUID{"rep1": e.Rep1, "rep2": e.Rep2}}.read(t)
	for name := range before {
		if after[name] == before[name] {
			t.Errorf("%s: the version did not move after two writers raised it", name)
		}
	}
}

// rollBack ends a transaction a test left open. A transaction already
// committed is not an error.
func rollBack(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Errorf("rolling back: %v", err)
	}
}

func homeVersionRowsOf(t *testing.T, e *integration.Env, seller ids.UUID) string {
	t.Helper()
	return e.WsScalar(t, `SELECT COALESCE(string_agg(backend::text || ':' || version, ',' ORDER BY backend), '') FROM home_day_version WHERE seller_id = $1`, seller)
}

func TestFoldingDeadBackendsKeepsEverySumAndLeavesLiveBackendsAlone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := context.Background()
	seats := map[string]ids.UUID{"rep1": e.Rep1, "rep2": e.Rep2}
	// Issuing test passports can leave counters on live pool connections.
	e.WsExec(t, `DELETE FROM home_day_version WHERE seller_id IN (@one, @two)`, pgx.NamedArgs{"one": e.Rep1, "two": e.Rep2})
	// Two backends that no longer run, one for a seller and one for everyone.
	e.WsExec(t, `INSERT INTO home_day_version (seller_id, backend, version) VALUES ($1, 2000000001, 5), ($1, 2000000002, 3), ($2, 2000000001, 2)`, e.Rep1, e.Rep2)
	e.WsExec(t, `INSERT INTO home_day_version_everyone (backend, version) VALUES (2000000001, 4), (2000000002, 6)`)
	// A backend that still runs, with a committed raise of its own.
	live, err := e.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Release()
	if _, err := live.Exec(ctx, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, e.Rep1); err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := live.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	before := dayVersions{e: e, seats: seats}.read(t)
	if err := compose.CompactHomeDayVersion(ctx, e.Pool); err != nil {
		t.Fatal(err)
	}
	after := dayVersions{e: e, seats: seats}.read(t)
	for name := range before {
		if before[name] != after[name] {
			t.Errorf("%s: the version was %s before the fold and %s after, a held tag would change", name, before[name], after[name])
		}
	}
	if rows := homeVersionRowsOf(t, e, e.Rep1); rows != "0:8,"+strconv.Itoa(pid)+":1" {
		t.Errorf("rep1 rows = %q, want the base row 0:8 and the live backend's own row %d:1", rows, pid)
	}
	if rows := homeVersionRowsOf(t, e, e.Rep2); rows != "0:2" {
		t.Errorf("rep2 rows = %q, want only the base row 0:2", rows)
	}
	if rows := e.WsScalar(t, `SELECT string_agg(backend::text || ':' || version, ',' ORDER BY backend) FROM home_day_version_everyone WHERE backend >= 2000000000 OR backend = 0`); rows != "0:10" {
		t.Errorf("everyone rows = %q, want only the base row 0:10", rows)
	}

	// A second fold changes nothing, and a new raise still moves the tag.
	if err := compose.CompactHomeDayVersion(ctx, e.Pool); err != nil {
		t.Fatal(err)
	}
	if again := (dayVersions{e: e, seats: seats}).read(t); again["rep1"] != before["rep1"] {
		t.Errorf("a second fold moved rep1 from %s to %s", before["rep1"], again["rep1"])
	}
	e.WsExec(t, `SELECT bump_home_day_version(ARRAY[$1::uuid])`, e.Rep1)
	if raised := (dayVersions{e: e, seats: seats}).read(t); raised["rep1"] == before["rep1"] || raised["rep2"] != before["rep2"] {
		t.Errorf("after a fold a raise for rep1 gave rep1 %s (was %s) and rep2 %s (was %s)", raised["rep1"], before["rep1"], raised["rep2"], before["rep2"])
	}
}

// The tables and their counter columns come from the catalog, so a counter
// added later fails here until the fold carries it.
func TestFoldingDeadBackendsKeepsTheSumOfEveryCounterColumn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := context.Background()
	seedDeadBackends := map[string]func(){
		"home_day_version": func() {
			e.WsExec(t, `INSERT INTO home_day_version (seller_id, backend) VALUES ($1, 2000000001), ($1, 2000000002), ($2, 2000000001)`, e.Rep1, e.Rep2)
		},
		"home_day_version_everyone": func() {
			e.WsExec(t, `INSERT INTO home_day_version_everyone (backend) VALUES (2000000001), (2000000002)`)
		},
	}
	tables := strings.Split(e.WsScalar(t, `SELECT string_agg(table_name::text, ',' ORDER BY table_name) FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'backend' AND table_name::text LIKE 'home_day_version%'`), ",")
	if len(tables) != len(seedDeadBackends) {
		t.Fatalf("per-backend counter tables = %v, this test seeds %d", tables, len(seedDeadBackends))
	}
	sums := map[string]string{}
	readSums := func(table string, columns []string, key string) map[string]string {
		out := map[string]string{}
		for _, column := range columns {
			out[column] = e.WsScalar(t, `SELECT COALESCE(string_agg(k || ':' || s, ',' ORDER BY k), '') FROM (SELECT (`+key+`)::text AS k, sum(`+
				pgx.Identifier{column}.Sanitize()+`)::text AS s FROM `+pgx.Identifier{table}.Sanitize()+` GROUP BY 1) x`)
		}
		return out
	}
	type counterTable struct {
		columns []string
		key     string
	}
	counters := map[string]counterTable{}
	for _, table := range tables {
		seed, ok := seedDeadBackends[table]
		if !ok {
			t.Fatalf("table %s has a backend column, and this test does not seed it", table)
		}
		seed()
		columns := strings.Split(e.WsScalar(t, `SELECT string_agg(column_name::text, ',' ORDER BY column_name) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND data_type = 'bigint' AND column_name <> 'backend'`, table), ",")
		key := `''`
		if owner := e.WsScalar(t, `SELECT COALESCE(string_agg(a.attname::text, ',' ORDER BY a.attname), '') FROM pg_index i
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
			WHERE i.indrelid = $1::regclass AND i.indisprimary AND a.attname <> 'backend'`, table); owner != "" {
			key = pgx.Identifier{owner}.Sanitize()
		}
		for step, column := range columns {
			e.WsExec(t, `UPDATE `+pgx.Identifier{table}.Sanitize()+` SET `+pgx.Identifier{column}.Sanitize()+` = `+
				pgx.Identifier{column}.Sanitize()+` + $1 WHERE backend >= 2000000000`, step+3)
		}
		counters[table] = counterTable{columns: columns, key: key}
		for column, sum := range readSums(table, columns, key) {
			sums[table+"."+column] = sum
		}
	}

	if err := compose.CompactHomeDayVersion(ctx, e.Pool); err != nil {
		t.Fatal(err)
	}
	for table, counter := range counters {
		if left := e.WsCount(t, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()+` WHERE backend >= 2000000000`); left != 0 {
			t.Errorf("%s keeps %d rows of backends that no longer run", table, left)
		}
		for column, sum := range readSums(table, counter.columns, counter.key) {
			if sums[table+"."+column] != sum {
				t.Errorf("%s.%s summed to %s before the fold and %s after", table, column, sums[table+"."+column], sum)
			}
		}
	}
}

func TestAnIdleHomeAnswers304FromOneStatementAndACapturedMailChangesTheTag(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := clocktest.Now(t)
	deal := e.SeedDeal(t, "Open inquiry", pipeline, open, &e.Rep1)
	mail := newHomeMail(t, e, e.Rep1)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	handlers := attention.NewHandlers(svc)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	get := func(ctx context.Context, held string) *httptest.ResponseRecorder {
		return homeDealsGet(ctx, handlers, held)
	}
	first := get(reader, "")
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" {
		t.Fatalf("the first read answered %d with the tag %q", first.Code, tag)
	}
	counters, ok := strings.CutPrefix(tag, `W/"home-10-`)
	if !ok {
		t.Fatalf("missing Home version in %q", tag)
	}
	// Earlier pages can lack lead arrival dates, the last readable priorities or a win chance.
	for _, prefix := range []string{`W/"home-3-`, `W/"home-4-`, `W/"home-5-`, `W/"home-6-`, `W/"home-7-`, `W/"home-8-`, `W/"home-9-`} {
		if refreshed := get(reader, prefix+counters); refreshed.Code != http.StatusOK || refreshed.Header().Get("ETag") != tag {
			t.Fatalf("cached Home %q got %d, want a fresh response", prefix, refreshed.Code)
		}
	}
	database.ForgetInstallationProof(e.Pool)
	metered, meter := database.WithStatementMeter(reader)
	idle := get(metered, tag)
	if idle.Code != http.StatusNotModified || idle.Body.Len() != 0 {
		t.Fatalf("an idle Home answered %d with %d bytes, want 304 and none", idle.Code, idle.Body.Len())
	}
	if cost := meter.Cost(); cost.Statements != 1 {
		t.Fatalf("an idle Home cost %d statements, want 1", cost.Statements)
	}
	versions := dayVersions{e: e, seats: map[string]ids.UUID{"rep1": e.Rep1, "rep2": e.Rep2}}
	before := versions.read(t)
	if err := e.DB().Tx(reader, func(tx pgx.Tx) error {
		return runner.RecordDecisionTx(reader, tx, runner.HomeReviewSpec().Name, runner.GrantStateDeclined, nil)
	}); err != nil {
		t.Fatal(err)
	}
	if got := moved(before, versions.read(t)); !slices.Equal(got, []string{"rep1"}) {
		t.Fatalf("declining the review moved %v, want only rep1", got)
	}
	changed := get(reader, tag)
	if changed.Code != http.StatusOK || changed.Header().Get("ETag") == tag {
		t.Fatalf("declining the review left the old Home in place: %d", changed.Code)
	}
	tag = changed.Header().Get("ETag")
	mail.ask(deal, "I have one more question.", now.Add(-time.Minute))
	if changed := get(reader, tag); changed.Code != http.StatusOK || changed.Header().Get("ETag") == tag {
		t.Fatalf("after a captured mail Home answered %d with the tag %q it already held", changed.Code, changed.Header().Get("ETag"))
	}
}

func TestHomeLeadBatchInvalidatesEachSellerOnce(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	d := dayVersions{e: e, seats: map[string]ids.UUID{"admin": e.AdminUser, "one": e.Rep1, "two": e.Rep2}}
	e.WsExec(t, `INSERT INTO lead(full_name, status, source, captured_by, owner_id)
	 SELECT 'Batch ' || i, 'new','manual','human:x',CASE WHEN i%2=0 THEN $1::uuid END FROM generate_series(1,100) i`, e.Rep1)
	before := d.read(t)
	e.WsExec(t, `UPDATE lead SET score=score, updated_at=now(), industry='Software' WHERE full_name LIKE 'Batch %'`)
	if got := moved(before, d.read(t)); len(got) != 0 {
		t.Fatalf("unchanged cards invalidated %v", got)
	}
	e.WsExec(t, `UPDATE lead SET score=score+1 WHERE full_name LIKE 'Batch %'`)
	check := func(old map[string]string) map[string]string {
		t.Helper()
		after := d.read(t)
		for seat, prior := range old {
			n, err := strconv.Atoi(prior)
			if err != nil {
				t.Fatal(err)
			}
			if seat != "admin" {
				n++
			}
			if after[seat] != strconv.Itoa(n) {
				t.Fatalf("%s: got version %s, want %d", seat, after[seat], n)
			}
		}
		return after
	}
	before = check(before)
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		for _, suffix := range []string{"1", "2", "3", "4"} {
			if _, err := tx.Exec(e.Admin(), `UPDATE lead SET score=score+1 WHERE full_name='Batch '||$1`, suffix); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before = check(before)
	e.WsExec(t, `INSERT INTO lead_score_history(lead_id,score,score_computed,raw_sum,rounded_sum,factors)
	SELECT id,score,score,score,score,'[]' FROM lead WHERE full_name LIKE 'Batch %'`)
	before = check(before)
	e.WsExec(t, `INSERT INTO lead_manual_signal(lead_id,factor,band,points,signal_kind,reason,set_by)
 SELECT id,'web_traffic','low',0,'fact','Observed',$1 FROM lead WHERE full_name LIKE 'Batch %'`, e.Rep1)
	before = check(before)
	e.WsExec(t, `UPDATE lead_manual_signal SET reason='Reworded'`)
	if got := moved(before, d.read(t)); len(got) != 0 {
		t.Fatalf("signal wording invalidated %v", got)
	}
	e.WsExec(t, `UPDATE lead_manual_signal SET superseded_at=now(),superseded_by='test'`)
	check(before)
}

func TestHomePinChangesOnlyTheReadersConditionalResponse(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := clocktest.Now(t)
	deal := e.SeedDeal(t, "Price request", pipeline, open, &e.Rep1)
	mail := newHomeMail(t, e, e.Rep1).ask(deal, "Please confirm pricing.", now.Add(-time.Hour))
	handlers := attention.NewHandlers(compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now }))
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	other := e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AdminPerms)
	get := func(ctx context.Context, held string, want int) string {
		t.Helper()
		response := homeDealsGet(ctx, handlers, held)
		tag := response.Header().Get("ETag")
		if response.Code != want || want == http.StatusOK && (tag == "" || tag == held) {
			t.Fatalf("Home got %d, want %d, changed=%t", response.Code, want, tag != held)
		}
		return tag
	}
	row := activities.WorklistRowRef{Source: "customer_waiting", RowID: mail.String()}
	tag, untouched := get(reader, "", http.StatusOK), get(other, "", http.StatusOK)
	if err := e.Activities.PinWorklistRow(reader, row); err != nil {
		t.Fatal(err)
	}
	pinned := get(reader, tag, http.StatusOK)
	get(reader, pinned, http.StatusNotModified)
	get(other, untouched, http.StatusNotModified)
	if err := e.Activities.UnpinWorklistRow(reader, row); err != nil {
		t.Fatal(err)
	}
	get(reader, pinned, http.StatusOK)
	get(other, untouched, http.StatusNotModified)
}
