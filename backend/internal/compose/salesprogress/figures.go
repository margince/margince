// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package salesprogress

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// metricAmount reads one figure of an evaluation as a progress amount. A
// measured zero is a known amount. A partly priced figure is partial, so no
// completion is claimed on it. Any other reading is withheld.
func metricAmount(evaluation reporting.Evaluation, metric commonapi.ReportingMetricID) reportsapi.SalesProgressAmount {
	for _, reading := range evaluation.Result.Metrics {
		if reading.Id != metric {
			continue
		}
		if reading.Coverage.Withheld || reading.Value == nil {
			return reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusWithheld}
		}
		amount := int64(*reading.Value)
		switch reading.Coverage.Status {
		case commonapi.ReportingStatusOk, commonapi.ReportingStatusNoData:
			return reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusOk, AmountMinor: &amount}
		case commonapi.ReportingStatusPartial, commonapi.ReportingStatusInsufficientSample:
			return reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusPartial, AmountMinor: &amount}
		}
	}
	return reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusWithheld}
}

func fillFigures(frame progressFrame, headline reporting.Evaluation, goals reporting.OwnerGoals, sellers reporting.GoalSellers, out *reportsapi.SalesProgress) {
	out.Goal = goals.Over(sellers.Owners, frame.months(), frame.period.yearly())
	out.Planned = metricAmount(headline, commonapi.ReportingMetricIDOpenPipeline)
	if frame.empty() {
		none := int64(0)
		out.Planned = reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusOk, AmountMinor: &none}
	}
	out.Closed = reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusNotStarted}
	out.Categories = reportsapi.SalesProgressCategories{Status: reportsapi.SalesProgressCategoriesStatusNotStarted, ProductItems: []string{}, ServiceItems: []string{}}
	if !frame.started() {
		return
	}
	out.Closed = metricAmount(headline, commonapi.ReportingMetricIDBookingsWon)
	if frame.empty() {
		none := int64(0)
		out.Closed = reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusOk, AmountMinor: &none}
	}
	out.Completion, out.DeltaMinor = compared(out.Closed, out.Goal)
	out.Categories.Status = reportsapi.SalesProgressCategoriesStatus(out.Closed.Status)
	if out.Closed.AmountMinor == nil {
		return
	}
	split := map[string]int64{}
	invalid := map[ids.UUID]bool{}
	for _, fact := range headline.Facts {
		if fact.Metric != commonapi.ReportingMetricIDBookingsMix || fact.ContextID != contextInterval || fact.Money == nil {
			continue
		}
		split[Category(fact.GroupKey)] += *fact.Money
		if strings.TrimPrefix(fact.GroupKey, "kind:") == InvalidKind {
			invalid[fact.SourceID] = true
		}
	}
	// The split is settled to each deal's value, so a gap is a deal the mix
	// could not read. It is unresolved, never a product or a service.
	if gap := *out.Closed.AmountMinor - split[Product] - split[Service] - split[Unresolved]; gap > 0 {
		split[Unresolved] += gap
	}
	out.Categories.ProductMinor, out.Categories.ServiceMinor, out.Categories.UnresolvedMinor = split[Product], split[Service], split[Unresolved]
	out.Categories.InvalidDeals = len(invalid)
}

// fillMonths adds the twelve calendar months of the selected year from the
// year's reading, each month's actuals placed by the close date's local month.
// A deal won before 1 January counts toward the year but sits in no month of it.
func fillMonths(frame progressFrame, year reporting.Evaluation, goals reporting.OwnerGoals, sellers reporting.GoalSellers, out *reportsapi.SalesProgress) {
	closed := map[int]int64{}
	status := metricAmount(year, commonapi.ReportingMetricIDBookingsWon).Status
	if frame.empty() {
		status = reportsapi.SalesProgressAmountStatusOk
	}
	for _, fact := range year.Facts {
		if fact.Metric == commonapi.ReportingMetricIDBookingsWon && fact.ContextID == contextInterval && fact.Money != nil && fact.At() != nil && !fact.At().Before(frame.calendar.StartAt) {
			closed[int(fact.At().In(frame.zone).Month())] += *fact.Money
		}
	}
	for month := 1; month <= 12; month++ {
		start := frame.calendar.StartAt.AddDate(0, month-1, 0)
		row := reportsapi.SalesProgressMonth{
			Month: month, Window: commonapi.ReportingWindow{StartAt: start, EndAt: start.AddDate(0, 1, 0)},
			State: reportsapi.SalesProgressMonthStateEnded, Goal: goals.Over(sellers.Owners, []int{month}, false),
			Closed: reportsapi.SalesProgressAmount{Status: reportsapi.SalesProgressAmountStatusNotStarted},
		}
		switch {
		case !start.Before(frame.now):
			row.State = reportsapi.SalesProgressMonthStateNotStarted
		case frame.now.Before(row.Window.EndAt):
			row.State = reportsapi.SalesProgressMonthStateCurrent
		}
		if row.State != reportsapi.SalesProgressMonthStateNotStarted {
			amount := closed[month]
			row.Closed = reportsapi.SalesProgressAmount{Status: status, AmountMinor: &amount}
			if status == reportsapi.SalesProgressAmountStatusWithheld {
				row.Closed.AmountMinor = nil
			}
			_, row.DeltaMinor = compared(row.Closed, row.Goal)
		}
		out.Months = append(out.Months, row)
	}
}

// fillBeforeJanuary adds what a year that counts from before 1 January won
// before it, in total and for each seller. The year's closed revenue already
// holds it, so the figure is a part of that total and never an addition.
func fillBeforeJanuary(frame progressFrame, headline reporting.Evaluation, out *reportsapi.SalesProgress) {
	if !frame.beforeJanuary() || !frame.started() {
		return
	}
	var total int64
	bySeller := map[ids.UUID]int64{}
	for _, fact := range headline.Facts {
		if fact.Metric != commonapi.ReportingMetricIDBookingsWon || fact.ContextID != contextInterval || fact.Money == nil || fact.At() == nil || !fact.At().Before(frame.calendar.StartAt) {
			continue
		}
		total += *fact.Money
		if !fact.OwnerWithheld {
			bySeller[fact.OwnerID] += *fact.Money
		}
	}
	before := memberAmount(out.Closed.Status, total)
	out.BeforeJanuary = &before
	for index := range out.Members {
		member := memberAmount(out.Closed.Status, bySeller[ids.UUID(out.Members[index].OwnerId)])
		out.Members[index].BeforeJanuary = &member
	}
}

// fillMembers lists a team's members one by one, each with the facts the
// headline counted for them, in name order.
func (h Reading) fillMembers(ctx context.Context, tx pgx.Tx, frame progressFrame, headline reporting.Evaluation, goals reporting.OwnerGoals, sellers reporting.GoalSellers, out *reportsapi.SalesProgress) error {
	out.MembersWithheld = sellers.Team && sellers.Withheld
	if !sellers.Team || len(sellers.Owners) == 0 {
		return nil
	}
	names, err := seatNames(ctx, tx, sellers.Owners)
	if err != nil {
		return err
	}
	closed, planned := map[ids.UUID]int64{}, map[ids.UUID]int64{}
	for _, fact := range headline.Facts {
		if fact.Money == nil || fact.OwnerWithheld {
			continue
		}
		switch {
		case fact.Metric == commonapi.ReportingMetricIDBookingsWon && fact.ContextID == contextInterval:
			closed[fact.OwnerID] += *fact.Money
		case fact.Metric == commonapi.ReportingMetricIDOpenPipeline && fact.ContextID == contextState && !frame.empty():
			planned[fact.OwnerID] += *fact.Money
		}
	}
	for _, owner := range sellers.Owners {
		member := reportsapi.SalesProgressMember{
			OwnerId: openapi_types.UUID(owner), Name: names[owner],
			Goal:   goals.Over([]ids.UUID{owner}, frame.months(), frame.period.yearly()),
			Closed: memberAmount(out.Closed.Status, closed[owner]), Planned: memberAmount(out.Planned.Status, planned[owner]),
		}
		_, member.DeltaMinor = compared(member.Closed, member.Goal)
		out.Members = append(out.Members, member)
	}
	slices.SortStableFunc(out.Members, func(a, b reportsapi.SalesProgressMember) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.OwnerId.String(), b.OwnerId.String()))
	})
	return nil
}

func memberAmount(status reportsapi.SalesProgressAmountStatus, amount int64) reportsapi.SalesProgressAmount {
	if status == reportsapi.SalesProgressAmountStatusWithheld || status == reportsapi.SalesProgressAmountStatusNotStarted {
		return reportsapi.SalesProgressAmount{Status: status}
	}
	return reportsapi.SalesProgressAmount{Status: status, AmountMinor: &amount}
}

func seatNames(ctx context.Context, tx pgx.Tx, owners []ids.UUID) (map[ids.UUID]string, error) {
	rows, err := tx.Query(ctx, "SELECT id,COALESCE(display_name,'') FROM app_user WHERE id=ANY($1)", owners)
	if err != nil {
		return nil, err
	}
	out := map[ids.UUID]string{}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// fillItems names what was sold in each category, most revenue first, from
// the product each settled line carries.
func (h Reading) fillItems(ctx context.Context, tx pgx.Tx, headline reporting.Evaluation, out *reportsapi.SalesProgress) error {
	revenue := map[string]map[ids.UUID]int64{Product: {}, Service: {}}
	var products []ids.UUID
	for _, fact := range headline.Facts {
		category := Category(fact.GroupKey)
		if fact.Metric != commonapi.ReportingMetricIDBookingsMix || fact.ContextID != contextInterval || fact.Money == nil || category == Unresolved {
			continue
		}
		_, part, _ := strings.Cut(fact.Row.Key, ":")
		product, err := ids.Parse(part)
		if err != nil {
			continue
		}
		revenue[category][product] += *fact.Money
		products = append(products, product)
	}
	if len(products) == 0 {
		return nil
	}
	names, err := productNames(ctx, tx, products)
	if err != nil {
		return err
	}
	out.Categories.ProductItems = rankedNames(revenue[Product], names)
	out.Categories.ServiceItems = rankedNames(revenue[Service], names)
	return nil
}

func rankedNames(revenue map[ids.UUID]int64, names map[ids.UUID]string) []string {
	sold := make([]ids.UUID, 0, len(revenue))
	for product := range revenue {
		sold = append(sold, product)
	}
	slices.SortFunc(sold, func(a, b ids.UUID) int {
		return cmp.Or(cmp.Compare(revenue[b], revenue[a]), cmp.Compare(names[a], names[b]), cmp.Compare(a.String(), b.String()))
	})
	out := make([]string, 0, min(len(sold), 50))
	for _, product := range sold[:min(len(sold), 50)] {
		out = append(out, names[product])
	}
	return out
}

func productNames(ctx context.Context, tx pgx.Tx, products []ids.UUID) (map[ids.UUID]string, error) {
	rows, err := tx.Query(ctx, "SELECT id,name FROM product WHERE id=ANY($1)", products)
	if err != nil {
		return nil, err
	}
	out := map[ids.UUID]string{}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
