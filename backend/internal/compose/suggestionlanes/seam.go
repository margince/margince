// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package suggestionlanes binds the Worklist's deal and tag suggestion lanes,
// and their scroll tails, to the stores that own the suggestions.
package suggestionlanes

import (
	"context"

	"github.com/margince/margince/backend/internal/compose/attention"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	tagsapi "github.com/margince/margince/backend/internal/contracts/tags"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// Deals binds the needs_you lane's suggestion source to the
// deals store, whose list and count carry the suggestion visibility rule. The
// rows are shaped by the same wire mapping GET /deal-suggestions answers with.
//
// Both suggestion sources reuse their generic plans (database.ReuseGenericPlans).
// Their statements bind visibility values, owners, limits and keyset positions.
// The open state is a literal, so one plan serves every reader.
type Deals struct{ Store *deals.Store }

// OpenSuggestions is complete when its shared list/count predicate has no next page.
func (a Deals) OpenSuggestions(
	ctx context.Context, owners *storekit.OwnerSet, limit int,
) ([]dealsapi.DealSuggestion, bool, error) {
	var list []deals.Suggestion
	var next string
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		list, next, err = a.Store.ListSuggestions(ctx, deals.SuggestionQuery{ScopeOwners: owners, Limit: limit})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]dealsapi.DealSuggestion, 0, len(list))
	for _, suggestion := range list {
		out = append(out, deals.SuggestionWire(suggestion))
	}
	return out, next == "", nil
}

// SuggestionsAfter continues the lane's read past its depth through the list's
// own keyset, under the same owners and visibility rule.
func (a Deals) SuggestionsAfter(
	ctx context.Context, owners *storekit.OwnerSet, after string, limit int,
) ([]attention.Positioned[dealsapi.DealSuggestion], bool, error) {
	var list []deals.Suggestion
	var next string
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		list, next, err = a.Store.ListSuggestions(ctx, deals.SuggestionQuery{ScopeOwners: owners, Cursor: after, Limit: limit})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]attention.Positioned[dealsapi.DealSuggestion], len(list))
	for i, suggestion := range list {
		position, err := deals.SuggestionPositionAfter(suggestion.CreatedAt, suggestion.ID)
		if err != nil {
			return nil, false, err
		}
		out[i] = attention.Positioned[dealsapi.DealSuggestion]{Row: deals.SuggestionWire(suggestion), After: position}
	}
	return out, next != "", nil
}

// CountOpen counts the suggestions admitted by the list predicate.
func (a Deals) CountOpen(ctx context.Context, owners *storekit.OwnerSet) (int, error) {
	var open int
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		open, err = a.Store.CountOpenSuggestions(ctx, deals.SuggestionQuery{ScopeOwners: owners})
		return err
	})
	return open, err
}

// Tags binds the needs_you lane's tag suggestions to the
// collections store that owns them.
type Tags struct{ Store *collections.Store }

// OpenTagSuggestions reads the newest open tags under their visibility rule.
func (a Tags) OpenTagSuggestions(ctx context.Context, limit int) ([]tagsapi.TagSuggestion, error) {
	var list []collections.TagSuggestion
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		list, err = a.Store.OpenTagSuggestions(ctx, limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]tagsapi.TagSuggestion, 0, len(list))
	for _, suggestion := range list {
		out = append(out, collections.WireTagSuggestion(suggestion))
	}
	return out, nil
}

// TagSuggestionsAfter continues the lane's read past its depth through the
// store's keyset, under the same visibility rule.
func (a Tags) TagSuggestionsAfter(
	ctx context.Context, after string, limit int,
) ([]attention.Positioned[tagsapi.TagSuggestion], bool, error) {
	var list []collections.TagSuggestion
	var more bool
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		list, more, err = a.Store.OpenTagSuggestionsAfter(ctx, after, limit)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	out := make([]attention.Positioned[tagsapi.TagSuggestion], len(list))
	for i, suggestion := range list {
		position, err := collections.TagSuggestionPositionAfter(suggestion.CreatedAt, suggestion.ID)
		if err != nil {
			return nil, false, err
		}
		out[i] = attention.Positioned[tagsapi.TagSuggestion]{Row: collections.WireTagSuggestion(suggestion), After: position}
	}
	return out, more, nil
}

// CountOpenTagSuggestions counts the tags admitted by the list predicate.
func (a Tags) CountOpenTagSuggestions(ctx context.Context) (int, error) {
	var open int
	err := database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		var err error
		open, err = a.Store.CountOpenTagSuggestions(ctx)
		return err
	})
	return open, err
}
