// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	dealScopeUnit    = "scope"
	todayDealsFilter = "today"
	dealRankOrder    = "rank"
	dealFilterField  = "filter"
	dealOrderField   = "order"
	dealHistoryField = "history"
	dealRowLimit     = "limit"
	dealHistoryDays  = "days"
	dealNameOrder    = "name"
	allDealsFilter   = "all"
)

func dealFields() []extension.HomeSetting {
	fields := []extension.HomeSetting{
		{Name: dealRowLimit, Unit: "rows", Type: integerField, Max: 100, Default: "0"},
		{Name: dealHistoryField, Unit: dealHistoryDays, Type: integerField, Max: 365, Default: "0"},
		{Name: dealOrderField, Unit: dealOrderField, Type: choiceField, Choices: []string{dealRankOrder, dealNameOrder}, Default: dealRankOrder},
		{Name: dealFilterField, Unit: dealScopeUnit, Type: choiceField, Choices: []string{allDealsFilter, todayDealsFilter}, Default: allDealsFilter},
	}
	for i := range fields {
		f := &fields[i]
		f.Owner, f.Version = string(extension.HomeSectionPipeline), 1
		f.LabelKey, f.HelpKey = "deals-"+f.Name, "deals-"+f.Name+"-help"
		f.Scope, f.Effect, f.Read, f.Write = personalScope, displayEffect, homeFieldRead, homeFieldRead
	}
	return fields
}

// Zero keeps the existing window. Filter the display copy before loading details.
func displayDeals(rows []commonapi.HomeDealRow, p HomePreferences, at time.Time) ([]commonapi.HomeDealRow, error) {
	if _, ok := p.Fields["pipeline."+dealRowLimit]; !ok {
		return nil, apperrors.ErrPermissionDenied
	}
	limit, err := strconv.Atoi(p.Fields["pipeline."+dealRowLimit].Effective)
	if err != nil {
		return nil, err
	}
	days, err := strconv.Atoi(p.Fields["pipeline."+dealHistoryField].Effective)
	if err != nil {
		return nil, err
	}
	today := p.Fields["pipeline."+dealFilterField].Effective == todayDealsFilter
	visible := slices.Clone(rows)
	cutoff := at.AddDate(0, 0, -days)
	visible = slices.DeleteFunc(visible, func(r commonapi.HomeDealRow) bool {
		return today && !r.CountsForToday || days > 0 && r.Source.At != nil && r.Source.At.Before(cutoff)
	})
	if p.Fields["pipeline."+dealOrderField].Effective == dealNameOrder {
		slices.SortStableFunc(visible, func(a, b commonapi.HomeDealRow) int { return strings.Compare(a.Name, b.Name) })
	}
	if limit > 0 && limit < len(visible) {
		visible = visible[:limit]
	}
	return visible, nil
}

func (s SalesPanels) dealPreferences(ctx context.Context, reader ids.UUID) (HomePreferences, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return HomePreferences{}, err
	}
	view := HomePreferences{Fields: map[string]HomeValue{}}
	err := database.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		live, active, err := seatAuthorityTx(ctx, tx, reader)
		if err != nil {
			return err
		}
		if !active || !auth.Allows(live, "deal", principal.ActionRead) {
			return apperrors.ErrPermissionDenied
		}
		_, saved, err := loadOverrides(live, tx, reader)
		if err != nil {
			return err
		}
		view.addSettings(ctx, "deal", dealFields(), saved)
		return nil
	})
	return view, err
}

type homeDealList struct {
	Deals      []homeDealLink `json:"deals"`
	Incomplete bool           `json:"incomplete"`
}
type homeDealLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Rank int    `json:"rank"`
}

func (e homeEvaluation) dealView(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	if err := datasource.StrictDecode(raw, &struct{}{}); err != nil {
		return nil, apperrors.ErrInvalidArgument
	}
	pool := e.layouts.DB.Pool()
	panels := SalesPanels{Pool: pool, Day: newAttentionService(pool, NewApprovalsService(e.layouts.DB), time.Now)}
	panel, err := panels.RankedDeals(ctx, nil)
	if err != nil {
		return nil, err
	}
	list := homeDealList{Deals: make([]homeDealLink, 0, len(panel.Items)), Incomplete: len(panel.Failed) > 0}
	for _, item := range panel.Items {
		list.Deals = append(list.Deals, homeDealLink{ID: item.Row.Id.String(), Name: item.Row.Name, Rank: item.Row.Rank})
	}
	return json.Marshal(list)
}
