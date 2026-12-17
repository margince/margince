// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package tasktaken_test

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// maskedAmountPerms is the assignee's role with the deal amount masked outside
// write authority.
func maskedAmountPerms() principal.Permissions {
	perms := assigneePerms
	perms.Objects = maps.Clone(assigneePerms.Objects)
	perms.Objects["pipeline"] = principal.ObjectGrant{Read: true}
	perms.Objects["installation_settings"] = principal.ObjectGrant{Read: true}
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	return perms
}

// amountSight is whether one reader reads one deal's amount on each surface
// that applies the mask. The deal record decides in Go; the others render the
// mask into their statement.
type amountSight struct{ record, companyPage, lines, aggregate bool }

// maskWorld is two deals of 250000 EUR on one company that Rep1 owns, both
// shared for writing with Rep3. A task Rep3 hands to Rep2 names only tasked.
type maskWorld struct {
	workWorld
	company        ids.UUID
	tasked, beside ids.UUID
}

func newMaskWorld(t *testing.T) maskWorld {
	t.Helper()
	w := maskWorld{workWorld: newWorkWorld(t)}
	e := w.e
	w.company = e.SeedCompany(t, "Harbor Freight", &e.Rep1)
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	for _, deal := range []*ids.UUID{&w.tasked, &w.beside} {
		*deal = e.SeedDeal(t, "Harbor renewal", pipeline, open, &e.Rep1)
		e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR', company_id = $2 WHERE id = $1`, *deal, w.company)
		w.shareWrite(t, "deal", *deal, e.Rep3)
	}
	return w
}

func (w maskWorld) sight(t *testing.T, reader ids.UUID, deal ids.UUID) amountSight {
	t.Helper()
	e := w.e
	ctx := testworkspace.OnSeat(e.As(reader, nil, maskedAmountPerms()), principal.SeatFull)
	var got amountSight

	figures, err := e.Deals.Figures(ctx, []ids.UUID{deal})
	if err != nil {
		t.Fatalf("reading the deal's figures: %v", err)
	}
	got.record = figures[deal].AmountMinor != nil

	page := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
	view, err := page.Assemble(ctx, ids.From[ids.CompanyKind](w.company))
	if err != nil {
		t.Fatalf("reading the company page: %v", err)
	}
	if view.Deals == nil {
		t.Fatal("the company page left out its deals band")
	}
	for _, row := range view.Deals.Data {
		if ids.UUID(row.DealId) == deal {
			got.companyPage = row.Amount != nil && row.Amount.AmountMinor != nil
		}
	}

	lines, err := e.Deals.GetDealLines(ctx, ids.From[ids.DealKind](deal))
	if err != nil {
		t.Fatalf("reading the deal's lines: %v", err)
	}
	got.lines = !lines.MoneyWithheld

	got.aggregate = summedUnderMask(ctx, t, e, deal)
	return got
}

// summedUnderMask is whether a sum taken under the caller's mask exclusions
// counts the deal, as a report total over deals does.
func summedUnderMask(ctx context.Context, t *testing.T, e *recordfixture.Env, deal ids.UUID) bool {
	t.Helper()
	var counted bool
	err := e.DB().Tx(ctx, func(tx pgx.Tx) error {
		args := []any{deal}
		arg := func(v any) int { args = append(args, v); return len(args) }
		clauses, err := auth.MaskExclusionClauses(ctx, tx, "deal", "d", arg)
		if err != nil {
			return err
		}
		where := strings.Join(append([]string{"d.id = $1"}, clauses...), " AND ")
		return tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(sum(d.amount_minor), 0) = 250000 FROM deal d WHERE %s`, where), args...).Scan(&counted)
	})
	if err != nil {
		t.Fatalf("summing under the mask: %v", err)
	}
	return counted
}

func (w maskWorld) requireSight(t *testing.T, when string, reader, deal ids.UUID, want bool) {
	t.Helper()
	all := amountSight{record: want, companyPage: want, lines: want, aggregate: want}
	if got := w.sight(t, reader, deal); got != all {
		t.Errorf("%s: the amount is readable on %+v, want %v on every surface", when, got, want)
	}
}

// Every surface that masks a deal's amount lifts the mask on the deal an open
// task lets the assignee edit. No other deal or reader gains it.
func TestAnAssigneeReadsTheTaskedDealsAmountOnEverySurface(t *testing.T) {
	t.Parallel()
	w := newMaskWorld(t)
	e := w.e
	w.requireSight(t, "before the task", e.Rep2, w.tasked, false)

	w.fileTaskOn(t, e.Rep3, e.Rep2, "deal", w.tasked)
	w.requireSight(t, "while the task is open", e.Rep2, w.tasked, true)
	w.requireSight(t, "a deal the task does not name", e.Rep2, w.beside, false)
	w.requireSight(t, "a member the task was not given to", e.AdminUser, w.tasked, false)
}

// The mask holds again once the task is done, on every surface at once.
func TestTheMaskHoldsAgainOnEverySurfaceOnceTheTaskIsDone(t *testing.T) {
	t.Parallel()
	w := newMaskWorld(t)
	e := w.e
	w.fileTaskOn(t, e.Rep3, e.Rep2, "deal", w.tasked)
	w.requireSight(t, "while the task is open", e.Rep2, w.tasked, true)

	task := ids.From[ids.ActivityKind](ids.UUID(w.openTaskOn(t, w.tasked)))
	w.patchTask(t, e.Rep2, task, activities.UpdateActivityInput{IsDone: new(true)})
	w.requireSight(t, "after the task is done", e.Rep2, w.tasked, false)
}

// openTaskOn is the id of the open task linked to the record.
func (w maskWorld) openTaskOn(t *testing.T, record ids.UUID) ids.UUID {
	t.Helper()
	id, err := ids.Parse(w.e.WsScalar(t, `SELECT a.id::text FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE l.deal_id = $1 AND a.kind = 'task' AND NOT a.is_done`, record))
	if err != nil {
		t.Fatalf("finding the open task: %v", err)
	}
	return id
}
