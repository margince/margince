// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The tag scout's open suggestions sit beside Deal Scout's in the needs_you
// lane. Each proposes a suggestible tag on a contact or company and waits for
// somebody to accept or dismiss it.

import (
	"context"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	tagsapi "github.com/margince/margince/backend/internal/contracts/tags"
)

const sourceTagSuggestion = "tag_suggestion"

// TagSuggestions reads the open tag suggestions the reader may see, newest
// first, and how many there are, both under the collections visibility rule.
type TagSuggestions interface {
	OpenTagSuggestions(ctx context.Context, limit int) ([]tagsapi.TagSuggestion, error)
	CountOpenTagSuggestions(ctx context.Context) (int, error)
}

// WithTagSuggestions binds the tag suggestion reader. Unbound, the lane carries
// none and no count.
func (s *Service) WithTagSuggestions(t TagSuggestions) *Service {
	s.tagSuggestions = t
	return s
}

func (s *Service) openTagSuggestionItems(
	ctx context.Context, depth int,
) ([]briefapi.AttentionItem, *int, *briefapi.WorklistSourceUnavailable) {
	if s.tagSuggestions == nil || !s.unassignedDecisions() {
		return nil, nil, nil
	}
	return readSuggestionLane(ctx, s, sourceTagSuggestion,
		func(ctx context.Context) ([]tagsapi.TagSuggestion, bool, error) {
			page, err := s.tagSuggestions.OpenTagSuggestions(ctx, depth)
			return page, false, err
		}, s.tagSuggestions.CountOpenTagSuggestions, tagSuggestionItem)
}

// tagSuggestionItem renders one suggestion. Its subject is the record the tag
// would go on, which is where `open` leads; `decide` accepts it. It carries no
// title: the client words the row, and its card reads the tag and evidence.
func tagSuggestionItem(suggestion tagsapi.TagSuggestion) briefapi.AttentionItem {
	subject := commonapi.AttentionSubjectType(subjectContact)
	if suggestion.EntityType == tagsapi.TagSuggestionEntityTypeCompany {
		subject = commonapi.AttentionSubjectType(subjectCompany)
	}
	occurred := suggestion.CreatedAt
	return briefapi.AttentionItem{
		Id:         suggestion.Id.String(),
		Source:     briefapi.AttentionItemSource(sourceTagSuggestion),
		OccurredAt: &occurred,
		Subject:    &commonapi.AttentionSubject{Type: subject, Id: suggestion.EntityId},
		Actions: []briefapi.AttentionItemActions{
			briefapi.AttentionItemActionsDecide, actionDismiss, briefapi.AttentionItemActionsOpen,
		},
	}
}
