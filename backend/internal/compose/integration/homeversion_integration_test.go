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
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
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

func TestTwoSellersWithIdenticalDataGetDifferentHomeTagsAndAPermissionChangeMovesThem(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	handlers := attention.NewHandlers(compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now }))
	get := func(ctx context.Context, held string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/home/deals", nil).WithContext(ctx)
		if held != "" {
			req.Header.Set("If-None-Match", held)
		}
		rec := httptest.NewRecorder()
		handlers.GetHomeDeals(rec, req)
		return rec
	}
	one := w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, w.x.perms)
	two := w.e.As(w.e.Rep2, []ids.UUID{w.e.Team1}, w.x.perms)
	a, b := get(one, ""), get(two, "")
	if a.Header().Get("ETag") == "" || a.Header().Get("ETag") == b.Header().Get("ETag") {
		t.Fatalf("two sellers hold the tags %q and %q, want two different ones", a.Header().Get("ETag"), b.Header().Get("ETag"))
	}
	for _, rec := range []*httptest.ResponseRecorder{a, get(one, a.Header().Get("ETag"))} {
		if rec.Header().Get("Cache-Control") != "private, no-cache" || rec.Header().Get("Vary") != "Cookie, Authorization" {
			t.Fatalf("the answer %d carries Cache-Control %q and Vary %q", rec.Code, rec.Header().Get("Cache-Control"), rec.Header().Get("Vary"))
		}
	}
	w.e.WsExec(t, `UPDATE role_assignment SET user_id = user_id WHERE false`)
	if after := get(one, a.Header().Get("ETag")); after.Code != http.StatusOK || after.Header().Get("ETag") == a.Header().Get("ETag") {
		t.Fatalf("after a permission change Home answered %d with the tag it already held", after.Code)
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
