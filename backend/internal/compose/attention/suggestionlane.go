// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Deal Scout's open suggestions, the third source of the needs_you lane beside
// staged approvals and duplicate pairs: a deal the evidence says should exist,
// waiting for a rep to open it or say it is not one.

import (
	"context"
	"errors"
	"log/slog"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

const sourceDealSuggestion = "deal_suggestion"

// DealSuggestions reads the open suggestions this reader may see whose company
// owner is in owners, newest first, and how many there are. Both answer
// under the deals store's own visibility rule, so the count is never of
// suggestions the page could not show. Nil owners is unrestricted.
type DealSuggestions interface {
	// complete is whether the page holds every open suggestion, which is then the count.
	OpenSuggestions(ctx context.Context, owners *storekit.OwnerSet, limit int) (page []dealsapi.DealSuggestion, complete bool, err error)
	CountOpen(ctx context.Context, owners *storekit.OwnerSet) (int, error)
}

// WithDealSuggestions binds the suggestion reader. Unbound, the lane carries
// no suggestions and no count, which is what an installation without the
// scout honestly has.
func (s *Service) WithDealSuggestions(d DealSuggestions) *Service {
	s.suggestions = d
	return s
}

// suggestionLanes reads both suggestion producers and adds their totals and
// failures to count.
func (s *Service) suggestionLanes(ctx context.Context, depth int, count *laneCount) (deal, tag []briefapi.AttentionItem) {
	var failed, tagFailed *briefapi.WorklistSourceUnavailable
	deal, count.suggestions, failed = s.openSuggestionItems(ctx, depth)
	tag, count.tagSuggestions, tagFailed = s.openTagSuggestionItems(ctx, depth)
	for _, one := range []*briefapi.WorklistSourceUnavailable{failed, tagFailed} {
		if one != nil {
			count.failed = append(count.failed, one)
		}
	}
	for _, open := range []*int{count.suggestions, count.tagSuggestions} {
		if open != nil {
			count.items += *open
		}
	}
	return deal, tag
}

// openSuggestionItems renders up to depth deal suggestions and answers their
// total. The company owner decides a suggestion, so both reads are narrowed to
// the scope's owners the way the at-risk lane is. Mine with no human behind it
// is denied, which shows no suggestions and no count.
func (s *Service) openSuggestionItems(
	ctx context.Context, depth int,
) ([]briefapi.AttentionItem, *int, *briefapi.WorklistSourceUnavailable) {
	if s.suggestions == nil {
		return nil, nil, nil
	}
	var owners *storekit.OwnerSet
	return readSuggestionLane(ctx, s, sourceDealSuggestion,
		func(ctx context.Context) ([]dealsapi.DealSuggestion, bool, error) {
			var err error
			if owners, err = s.suggestionScope().recordOwners(ctx); err != nil {
				return nil, false, err
			}
			return s.suggestions.OpenSuggestions(ctx, owners, depth)
		}, func(ctx context.Context) (int, error) {
			return s.suggestions.CountOpen(ctx, owners)
		}, suggestionItem)
}

// suggestionScope is the service whose owners narrow the deal suggestions:
// the reader's own when the page answers for the reader alone.
func (s *Service) suggestionScope() *Service {
	if s.suggestionsOfReader {
		return s.forReader()
	}
	return s
}

// readSuggestionLane reads one suggestion producer's page and total.
//
// A reader who may not read suggestions is shown none and no total; the rest of
// the lane stays. A failed read is shown the same way and named as a failed
// source. A suggestion visibility clause is among the heaviest statements on the
// page, and a stall in it must cost the reader only their suggestions.
func readSuggestionLane[T any](
	ctx context.Context, s *Service, source string,
	list func(context.Context) ([]T, bool, error), count func(context.Context) (int, error),
	render func(T) briefapi.AttentionItem,
) ([]briefapi.AttentionItem, *int, *briefapi.WorklistSourceUnavailable) {
	var page []T
	var open int
	err := s.degradable(ctx, source, laneBudget, func(ctx context.Context) error {
		var complete bool
		var err error
		if page, complete, err = list(ctx); err != nil || complete {
			open = len(page)
			return err
		}
		open, err = count(ctx)
		return err
	})
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return nil, nil, nil
	case err != nil:
		slog.Log(ctx, laneFailureLevel(ctx), "a suggestion read failed", "source", source, "error", err)
		return nil, nil, &briefapi.WorklistSourceUnavailable{
			Source: source, Reason: briefapi.WorklistSourceUnavailableReasonFailed,
		}
	}
	items := make([]briefapi.AttentionItem, 0, len(page))
	for _, one := range page {
		items = append(items, render(one))
	}
	return items, &open, nil
}

// suggestionItem renders one suggestion. Its subject is the company, which is
// where `open` leads; `decide` opens the deal and `dismiss` records that it is
// not one. The company's current owner is its decider, so the scope filters
// route it to that owner. It carries no title: the client words the row from its source and
// the company's name, so the row repeats no text from the evidence.
func suggestionItem(suggestion dealsapi.DealSuggestion) briefapi.AttentionItem {
	kind := string(suggestion.Kind)
	confidence := suggestion.Confidence
	occurred := suggestion.CreatedAt
	return briefapi.AttentionItem{
		Id:         suggestion.Id.String(),
		Source:     briefapi.AttentionItemSource(sourceDealSuggestion),
		Kind:       &kind,
		Confidence: &confidence,
		OccurredAt: &occurred,
		Subject:    &commonapi.AttentionSubject{Type: subjectCompany, Id: suggestion.CompanyId},
		Actions: []briefapi.AttentionItemActions{
			briefapi.AttentionItemActionsDecide, actionDismiss, briefapi.AttentionItemActionsOpen,
		},
		RequestedDeciderId: suggestion.OwnerId,
	}
}

// interleave takes one item from each lane in turn, in the order given, up to
// limit, and keeps drawing from whichever lanes still have items once the
// others run dry.
//
// The alternation is what keeps a lane honest when one producer floods: a
// morning's import can raise a hundred duplicate pairs, and the reader still
// meets their staged decisions and suggestions on the first screen.
func interleave(limit int, lanes ...[]briefapi.AttentionItem) []briefapi.AttentionItem {
	out := make([]briefapi.AttentionItem, 0, limit)
	for i := 0; len(out) < limit; i++ {
		drew := false
		for _, lane := range lanes {
			if i < len(lane) && len(out) < limit {
				out = append(out, lane[i])
				drew = true
			}
		}
		if !drew {
			return out
		}
	}
	return out
}
