// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SalesPanels uses the attention queue to preserve the order sellers already see.
type SalesPanels struct {
	Pool *pgxpool.Pool
	Day  *attention.Service
}

// DealPanelItem keeps an exact offer separate from a deal estimate.
type DealPanelItem struct {
	Row            commonapi.HomeDealRow
	Owner, Task    ids.UUID
	Action         string
	Due            *commonapi.HomeDealDue
	Quote          *deals.HomeQuote
	Documents      []homereview.DealDocument
	QuoteRequested bool
	Unconfirmed    bool
}

func dealPanelItem(reader ids.UUID, owners map[ids.UUID]ids.UUID, row commonapi.HomeDealRow, quote *deals.HomeQuote) DealPanelItem {
	item := DealPanelItem{Row: row}
	if quote != nil && quote.Deal == ids.UUID(row.Id) {
		item.Quote = quote
	}
	src := row.Source
	if row.Action == nil || row.Action.TaskId == nil || src.Ref == nil || src.Ref.Type != commonapi.AttentionSubjectTypeActivity || src.Ref.Id != *row.Action.TaskId {
		return item
	}
	item.Task = ids.UUID(src.Ref.Id)
	item.Owner = owners[item.Task]
	if item.Owner != reader || reader.IsZero() {
		item.Row.Due = nil
		item.Row.Action = nil
		item.Row.Source.TaskInstructions = nil
		return item
	}
	if src.TaskInstructions != nil {
		item.Action = strings.TrimSpace(*src.TaskInstructions)
	}
	if item.Action == "" && src.TaskTitle != nil {
		item.Action = *src.TaskTitle
	}
	if row.Due != nil && row.Due.Owner == commonapi.HomeDealDueOwnerSeller {
		item.Due = row.Due
	}
	return item
}

// DealPanel retains the context shared by the ranked rows.
type DealPanel struct {
	Items  []DealPanelItem
	Failed []string
}

// RankedDeals includes a price only for a visible matching offer revision.
func (s SalesPanels) RankedDeals(ctx context.Context, refs map[ids.UUID]deals.HomeQuoteRef) (DealPanel, error) {
	reader, err := auth.OwnSeat(ctx)
	if err != nil {
		return DealPanel{}, err
	}
	preferences, err := s.dealPreferences(ctx, reader)
	if err != nil {
		return DealPanel{}, err
	}
	read, err := s.Day.DealPanel(ctx)
	if err != nil {
		return DealPanel{}, err
	}
	read.Rows, err = displayDeals(read.Rows, preferences, read.PanelReadAt)
	if err != nil {
		return DealPanel{}, err
	}
	out := DealPanel{Failed: read.Failed, Items: make([]DealPanelItem, 0, len(read.Rows))}
	keys := make([]ids.UUID, 0, len(read.Rows))
	selected := make(map[ids.UUID]deals.HomeQuoteRef)
	for _, row := range read.Rows {
		id := ids.UUID(row.Id)
		keys = append(keys, id)
		if ref, ok := refs[id]; ok {
			selected[id] = ref
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	var quotes map[ids.UUID]deals.HomeQuote
	var docs map[ids.UUID][]homereview.DealDocument
	optional, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if len(selected) > 0 {
		if err := database.WithTx(optional, s.Pool, func(tx pgx.Tx) error {
			var err error
			quotes, err = deals.NewStore(InstallationDB(s.Pool), DealsInstallation()).HomeQuotesTx(optional, tx, selected)
			return err
		}); err != nil {
			out.Failed = append(out.Failed, "offers")
			quotes = nil
		}
	}
	if err := database.WithTx(optional, s.Pool, func(tx pgx.Tx) error {
		var err error
		docs, err = activities.DealDocumentsTx(optional, tx, keys)
		return err
	}); err != nil {
		out.Failed = append(out.Failed, "documents")
		docs = nil
	}
	if err := ctx.Err(); err != nil {
		return DealPanel{}, err
	}
	for _, row := range read.Rows {
		id := ids.UUID(row.Id)
		var quote *deals.HomeQuote
		if q, ok := quotes[id]; ok {
			quote = &q
		}
		item := dealPanelItem(reader, read.TaskOwners, row, quote)
		item.Documents = docs[id]
		_, item.QuoteRequested = selected[id]
		item.Unconfirmed = item.QuoteRequested && quote == nil
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// Advice runs after the live rows, so even an unavailable review keeps its record.
func (s SalesPanels) Advice(ctx context.Context, line sellerday.AdviceLine, at sellerday.AdviceRead) (sellerday.AdviceVersion, error) {
	var result sellerday.AdviceVersion
	err := database.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		result, err = sellerday.CurrentAdvice(ctx, tx, line, at)
		return err
	})
	if err != nil {
		return sellerday.AdviceVersion{}, err
	}
	return result, nil
}
