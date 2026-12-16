// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The shared access check of a composed read against the gates it stands for,
// over the Home fixture and for every kind of reader. The comparison side is
// the statement that carries its own gate, which a read outside a snapshot
// still sends.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// accessReaders names readers the access rule answers differently.
func (h *homeFixture) accessReaders(t *testing.T) map[string]context.Context {
	t.Helper()
	readOnly := integration.AccountRepPerms
	readOnly.Objects = maps.Clone(readOnly.Objects)
	for object := range readOnly.Objects {
		readOnly.Objects[object] = principal.ObjectGrant{Read: true}
	}
	own := integration.AccountRepPerms
	own.RowScope = principal.RowScopeOwn
	teams := []ids.UUID{h.e.Team1}
	return map[string]context.Context{
		"deal owner":         h.e.As(h.e.Rep1, teams, integration.AccountRepPerms),
		"masked amounts":     h.maskedReader(),
		"own records only":   h.e.As(h.e.Rep1, nil, own),
		"teammate":           h.e.As(h.e.Rep2, teams, integration.AccountRepPerms),
		"member of another":  h.e.As(h.e.Rep3, []ids.UUID{h.e.Team2}, integration.AccountRepPerms),
		"read-only seat":     h.e.As(h.e.Rep2, teams, readOnly),
		"admin":              h.e.Admin(),
		"agent of the owner": h.e.AgentFor(t, h.e.Rep1, teams, integration.AccountRepPerms),
	}
}

// limitSome gives the fixture rows that the gates treat differently: limited
// to their participants, restricted, archived and filed on a private account.
func (h *homeFixture) limitSome(t *testing.T) {
	t.Helper()
	h.e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id IN (
		SELECT id FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM activity) a WHERE n % 4 = 0)`)
	h.restrict(t, `SELECT id FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM activity) a WHERE n % 9 = 1`)
	h.e.WsExec(t, `UPDATE activity SET archived_at = now() WHERE id IN (
		SELECT id FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM activity) a WHERE n % 9 = 2)`)
	h.e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id IN (
		SELECT id FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM contact) c WHERE n % 5 = 0)`)
}

// restrict holds back every activity the query names, as a retention hold does.
func (h *homeFixture) restrict(t *testing.T, named string, args ...any) {
	t.Helper()
	for _, id := range idsOf(t, h, named, args...) {
		h.e.RestrictActivity(t, id)
	}
}

// inSnapshot runs fn in one snapshot of the app pool. shared opens the memo a
// composed read opens, so its lists check access apart.
func (h *homeFixture) inSnapshot(ctx context.Context, t *testing.T, shared bool, fn func(context.Context, pgx.Tx) error) {
	t.Helper()
	err := database.WithSnapshot(ctx, h.e.Pool, func(ctx context.Context) error {
		return database.WithTx(ctx, h.e.Pool, func(tx pgx.Tx) error {
			if shared {
				remembering, release := snapshotreads.OpenAt(ctx, tx, pgx.RepeatableRead)
				defer release()
				ctx = remembering
			}
			return fn(ctx, tx)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// asJSON is a read's answer as it compares: every field, in order.
//
//craft:ignore naked-any every answer shape is compared as its JSON
func asJSON(t *testing.T, answer any) string {
	t.Helper()
	raw, err := json.MarshalIndent(answer, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheSharedCheckAnswersWhatEachGateAnswers(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	h.limitSome(t)
	all := idsOf(t, h, `SELECT id FROM activity ORDER BY id`)
	for name, reader := range h.accessReaders(t) {
		h.inSnapshot(reader, t, true, func(ctx context.Context, tx pgx.Tx) error {
			access, err := auth.ActivityAccessOf(ctx, tx, all)
			if err != nil {
				return err
			}
			found, readable := 0, 0
			for _, gate := range []struct {
				name   string
				render func(context.Context, string, func(any) int) (string, error)
				says   func(auth.ActivityAccess) bool
				count  *int
			}{
				{"discover", auth.ActivityDiscoverClause, func(a auth.ActivityAccess) bool { return a.Discover }, &found},
				{"content", auth.ActivityContentClause, func(a auth.ActivityAccess) bool { return a.Content }, &readable},
			} {
				var args []any
				clause, err := gate.render(ctx, "a", func(v any) int { args = append(args, v); return len(args) })
				if err != nil {
					return err
				}
				rows, err := tx.Query(ctx, `SELECT a.id, coalesce((`+clause+`), false) FROM activity a`, args...)
				if err != nil {
					return err
				}
				var id ids.UUID
				var admitted bool
				if _, err := pgx.ForEachRow(rows, []any{&id, &admitted}, func() error {
					if admitted {
						*gate.count++
					}
					if got := gate.says(access[id]); got != admitted {
						t.Errorf("%s: the shared check says %s=%t of %s, the gate says %t", name, gate.name, got, id, admitted)
					}
					return nil
				}); err != nil {
					return err
				}
			}
			if readable == 0 || found == len(all) {
				t.Errorf("%s: %d of %d rows found, %d readable: the fixture tells no row apart", name, found, len(all), readable)
			}
			return nil
		})
	}
}

func idsOf(t *testing.T, h *homeFixture, sql string, args ...any) []ids.UUID {
	t.Helper()
	var out []ids.UUID
	h.inSnapshot(h.e.Admin(), t, false, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	return out
}

// Every list answers the same rows, fields and order whether its gate is in
// its statement or in the shared check.
func TestAListAnswersTheSameWithItsGateApart(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	h.limitSome(t)
	dealIDs := slices.Collect(maps.Values(h.deal))
	three, page := 3, 5
	soonest := "due_at"
	lists := map[string]func(context.Context, pgx.Tx) (any, error){
		"timeline page": func(ctx context.Context, tx pgx.Tx) (any, error) {
			rows, next, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{Limit: &page, AsOf: new(homeNow)})
			return []any{rows, next}, err
		},
		"readable tasks": func(ctx context.Context, tx pgx.Tx) (any, error) {
			rows, next, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{
				Kinds: []string{"task"}, Sort: &soonest, ReadableOnly: true, Limit: &page, AsOf: new(homeNow),
			})
			return []any{rows, next}, err
		},
		"exchanges of each deal": func(ctx context.Context, tx pgx.Tx) (any, error) {
			return activities.ListActivitiesByDealTx(ctx, tx, dealIDs, activities.ListActivitiesInput{
				Kinds: []string{"call", "email", "meeting", "message"}, InteractionsAsOf: new(homeNow), Limit: &three, FactsAndCreatorsOnly: true,
			})
		},
	}
	for name, reader := range h.accessReaders(t) {
		for list, read := range lists {
			var answers [2]string
			for i, shared := range []bool{false, true} {
				h.inSnapshot(reader, t, shared, func(ctx context.Context, tx pgx.Tx) error {
					answer, err := read(ctx, tx)
					answers[i] = asJSON(t, answer)
					return err
				})
			}
			if answers[0] != answers[1] {
				t.Errorf("%s, %s: the answers differ\nin the statement: %s\napart: %s", name, list, answers[0], answers[1])
			}
		}
	}
}

// The planned lane's windows hold the rows, order and count that a list of
// each window alone holds.
func TestTheTaskWindowsAnswerWhatEachWindowAloneAnswers(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	for i := range 12 {
		h.sellerTask(t, fmt.Sprintf("Window %d", i), homeNow.Add(time.Duration(i-4)*12*time.Hour))
	}
	h.limitSome(t)
	today, later := homeNow.Add(15*time.Hour), homeNow.AddDate(0, 0, 14)
	for name, reader := range h.accessReaders(t) {
		three, two, page := 3, 2, 200
		open := activities.ListActivitiesInput{Kinds: []string{"task"}, OpenAndDueBy: &today, ReadableOnly: true, LinkedFactsOnly: true, AsOf: new(homeNow), Limit: &three}
		after := open
		after.OpenAndDueBy, after.OpenAndDueAfter, after.Limit = &later, &today, &two
		store := h.e.Activities.WithClock(func() time.Time { return homeNow })
		got, err := store.ListTaskWindows(reader, activities.TaskWindowsAsked{Tasks: open, LaterBy: later, LaterLimit: two})
		if err != nil {
			t.Fatal(err)
		}
		for window, rows := range map[string]struct {
			in   activities.ListActivitiesInput
			got  any
			held int
		}{"open": {open, got.Open, len(got.Open)}, "later": {after, got.Later, len(got.Later)}} {
			want, _, err := store.ListActivities(reader, rows.in)
			if err != nil {
				t.Fatal(err)
			}
			if a, b := asJSON(t, want), asJSON(t, rows.got); a != b && len(want)+rows.held > 0 {
				t.Errorf("%s, %s window:\nalone: %s\ntogether: %s", name, window, a, b)
			}
		}
		every := open
		every.Limit = &page
		all, _, err := store.ListActivities(reader, every)
		if err != nil {
			t.Fatal(err)
		}
		if got.OpenTotal != len(all) {
			t.Errorf("%s: the windows count %d open tasks, the list holds %d", name, got.OpenTotal, len(all))
		}
	}
}

// sellerTask files one open task of the seller's with a due time.
func (h *homeFixture) sellerTask(t *testing.T, subject string, due time.Time) ids.UUID {
	t.Helper()
	seller := ids.From[ids.UserKind](h.e.Rep1)
	task, _, err := h.e.Activities.LogActivity(h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, integration.AccountRepPerms),
		activities.LogActivityInput{Kind: "task", Subject: &subject, DueAt: &due, AssigneeID: &seller, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(task.Id)
}

// strangersTask files one open task of Rep3's on a contact only Rep3 sees.
func (h *homeFixture) strangersTask(t *testing.T, contact ids.UUID, subject string, due time.Time) {
	t.Helper()
	holder := ids.From[ids.UserKind](h.e.Rep3)
	if _, _, err := h.e.Activities.LogActivity(h.e.As(h.e.Rep3, nil, integration.AccountRepPerms), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, AssigneeID: &holder, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	}); err != nil {
		t.Fatal(err)
	}
}

// Rows the reader may not see are refused after the candidates are found, so a
// page refills past them and a count leaves them out.
func TestAPageRefillsPastMoreHiddenRowsThanItHolds(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	h.e.WsExec(t, `UPDATE activity SET archived_at = now() WHERE kind = 'task' AND archived_at IS NULL`)
	reader := h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	const hidden, shown = 40, 3
	private := h.e.SeedContact(t, "Private contact", &h.e.Rep3)
	h.e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id = $1`, private)
	for i := range hidden + shown {
		today, later := homeNow.Add(time.Duration(i)*time.Minute), homeNow.AddDate(0, 0, 2).Add(time.Duration(i)*time.Minute)
		// The hidden ones come first in the order of both windows.
		if i < hidden {
			h.strangersTask(t, private, fmt.Sprintf("Today %02d", i), today)
			h.strangersTask(t, private, fmt.Sprintf("Later %02d", i), later)
			continue
		}
		h.sellerTask(t, fmt.Sprintf("Today %02d", i), today)
		h.sellerTask(t, fmt.Sprintf("Later %02d", i), later)
	}

	two, until := 2, homeNow.Add(12*time.Hour)
	got, err := h.e.Activities.WithClock(func() time.Time { return homeNow }).ListTaskWindows(reader, activities.TaskWindowsAsked{
		Tasks:   activities.ListActivitiesInput{Kinds: []string{"task"}, OpenAndDueBy: &until, ReadableOnly: true, Limit: &two, AsOf: new(homeNow)},
		LaterBy: homeNow.AddDate(0, 0, 14), LaterLimit: two,
	})
	if err != nil {
		t.Fatal(err)
	}
	for window, rows := range map[string]struct {
		first string
		got   []string
	}{
		"Today": {"Today 40", subjectsOf(got.Open)},
		"Later": {"Later 40", subjectsOf(got.Later)},
	} {
		if len(rows.got) != two || rows.got[0] != rows.first {
			t.Errorf("the %s page lists %v, want a full page from %q", window, rows.got, rows.first)
		}
	}
	if got.OpenTotal != shown {
		t.Errorf("the count is %d, want the %d the reader may see", got.OpenTotal, shown)
	}
	h.inSnapshot(reader, t, true, func(ctx context.Context, tx pgx.Tx) error {
		sort := "due_at"
		rows, next, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{Kinds: []string{"task"}, Sort: &sort, Limit: &two, AsOf: new(homeNow)})
		if len(rows) != two || !next.HasMore || *rows[0].Subject != "Today 40" {
			t.Errorf("the list holds %v (more %t), want a full page from Today 40", subjectsOf(rows), next.HasMore)
		}
		return err
	})
}

// A deal whose newest rows are all hidden still lists the older ones, and the
// other deals of the batch keep theirs.
func TestADealsListRefillsPastItsHiddenRows(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	reader := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	deal, other := h.deal["quiet 1"], h.deal["quiet 2"]
	call := func(on ids.UUID, subject string, at time.Time) {
		if _, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
			Kind: "call", Subject: &subject, OccurredAt: &at, Source: "manual",
			Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: on}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 43 {
		call(deal, fmt.Sprintf("Call %02d", i), homeNow.Add(-time.Duration(i+1)*time.Minute))
	}
	call(other, "Other", homeNow.Add(-time.Hour))
	h.e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE subject ~ '^Call [0-9]+$' AND right(subject, 2) < '40'`)
	two := 2
	h.inSnapshot(reader, t, true, func(ctx context.Context, tx pgx.Tx) error {
		lists, err := activities.ListActivitiesByDealTx(ctx, tx, []ids.UUID{deal, other}, activities.ListActivitiesInput{
			Kinds: []string{"call"}, InteractionsAsOf: new(homeNow), ReadableOnly: true, Limit: &two, FactsAndCreatorsOnly: true,
		})
		if got := subjectsOf(lists[deal].Activities); !slices.Equal(got, []string{"Call 40", "Call 41"}) || !lists[deal].Truncated {
			t.Errorf("the deal lists %v (truncated %t), want Call 40 and Call 41 and more", got, lists[deal].Truncated)
		}
		if got := subjectsOf(lists[other].Activities); !slices.Equal(got, []string{"Other"}) {
			t.Errorf("the other deal lists %v", got)
		}
		return err
	})
}

// A row the reader may find and not read is listed without its words. A row
// restricted or archived after one read is gone from the next.
func TestAWithheldRowKeepsItsPlaceAndAClosedOneLeavesOnTheNextRead(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	reader := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	subject, at := "Terms of the offer", homeNow.Add(-time.Minute)
	logged, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, Body: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal["quiet 1"]}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.UUID(logged.Id)
	one := 1
	newest := func() (found bool, words string) {
		h.inSnapshot(reader, t, true, func(ctx context.Context, tx pgx.Tx) error {
			rows, _, err := activities.ListActivitiesTx(ctx, tx, activities.ListActivitiesInput{Kinds: []string{"call"}, Limit: &one, AsOf: new(homeNow)})
			for _, row := range rows {
				if ids.UUID(row.Id) == id {
					found, words = true, asJSON(t, []*string{row.Subject, row.Body})
				}
			}
			return err
		})
		return found, words
	}
	if found, words := newest(); !found || words != asJSON(t, []*string{&subject, &subject}) {
		t.Fatalf("before any limit the call is found=%t with %s", found, words)
	}
	h.e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, id)
	if found, words := newest(); !found || words != asJSON(t, []*string{nil, nil}) {
		t.Errorf("a call limited to others is found=%t with %s, want it listed without words", found, words)
	}
	h.e.WsExec(t, `UPDATE activity SET audience = 'workspace', archived_at = now() WHERE id = $1`, id)
	if found, _ := newest(); found {
		t.Error("an archived call is still listed")
	}
	h.e.WsExec(t, `UPDATE activity SET archived_at = NULL WHERE id = $1`, id)
	h.e.RestrictActivity(t, id)
	if found, _ := newest(); found {
		t.Error("a restricted call is still listed")
	}
}

// takesBack is a tracer that runs revoke once, after the first statement over
// activity rows has been read.
type takesBack struct {
	revoke func()
	once   sync.Once
}

type readsActivity struct{}

func (b *takesBack) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, readsActivity{}, strings.Contains(q.SQL, "FROM activity a"))
}

func (b *takesBack) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if reads, ok := ctx.Value(readsActivity{}).(bool); ok && reads {
		b.once.Do(b.revoke)
	}
}

// Outside a snapshot the rows and the check are two statements. Access taken
// back between them hides the row from the same read.
func TestAccessTakenBackBetweenTheReadAndTheCheckHidesTheRow(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	subject, at := "Terms of the offer", homeNow.Add(-time.Minute)
	logged, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal["quiet 1"]}},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := []ids.UUID{ids.UUID(logged.Id)}
	reader := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	for name, read := range map[string]func(*activities.Store, *database.DB) (int, error){
		"labels": func(store *activities.Store, _ *database.DB) (int, error) {
			found, err := store.ActivityLabels(reader, call)
			return len(found), err
		},
		"moments": func(store *activities.Store, _ *database.DB) (int, error) {
			found, err := store.ActivityOccurredAt(reader, call)
			return len(found), err
		},
		"home sources": func(_ *activities.Store, db *database.DB) (found int, err error) {
			err = db.Tx(reader, func(tx pgx.Tx) error {
				sources, err := activities.HomeSourcesTx(reader, tx, call)
				found = len(sources)
				return err
			})
			return found, err
		},
	} {
		for audience, want := range map[string]int{"workspace": 1, "participants": 0} {
			h.e.WsExec(t, `UPDATE activity SET audience = 'workspace' WHERE id = $1`, call[0])
			cfg := h.e.Pool.Config()
			cfg.ConnConfig.Tracer = &takesBack{revoke: func() {
				h.e.WsExec(t, `UPDATE activity SET audience = $2 WHERE id = $1`, call[0], audience)
			}}
			pool, err := testdb.OwnPoolFromConfig(reader, cfg)
			if err != nil {
				t.Fatal(err)
			}
			db := database.BindTo(pool, ids.From[ids.WorkspaceKind](h.e.WS))
			found, err := read(activities.NewStore(db), db)
			pool.Close()
			if err != nil || found != want {
				t.Errorf("%s, audience turned to %s in the middle: %d rows (%v), want %d", name, audience, found, err, want)
			}
		}
	}
}

func subjectsOf(rows []crmcontracts.Activity) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Subject != nil {
			out = append(out, *row.Subject)
		}
	}
	return out
}
