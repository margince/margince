// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecipientSuggestions reads the current reader’s eligible recipient decisions.
type RecipientSuggestions func(context.Context) ([]briefapi.AttentionItem, bool, error)

// WithRecipientSuggestions connects recipient decisions to the worklist.
func (s *Service) WithRecipientSuggestions(read RecipientSuggestions) *Service {
	s.recipientSuggestions = read
	return s
}

func classifyRecipientSuggestion(item briefapi.AttentionItem, asOf time.Time) ranked {
	row := base(item, levelRoutine, "decisions", "data_drifts")
	row.Because = []briefapi.WorklistReason{reason("routine", nil)}
	return ranked{item: row, occurredAt: occurredOf(item, asOf), ownerRef: ownedByWhoeverIsReading()}
}

// RecipientSuggestionItem builds a recipient decision for its source email.
func RecipientSuggestionItem(id ids.UUID, subject string, at time.Time, recipients []commonapi.ConversationSuggestion) briefapi.AttentionItem {
	return briefapi.AttentionItem{Id: id.String(), Source: "recipient_suggestion", Title: &subject, OccurredAt: &at, ConversationSuggestions: &recipients, Actions: []briefapi.AttentionItemActions{briefapi.AttentionItemActionsDecide}, Subject: subjectOf("activity", id)}
}

func (s *Service) recipientLane(ctx context.Context, out *briefapi.Attention) optionalLane {
	return optionalLane{
		name: "recipient_suggestions", bound: s.recipientSuggestions != nil,
		read: func() ([]briefapi.AttentionItem, error) {
			items, more, err := s.recipientSuggestions(ctx)
			if err == nil {
				out.RecipientSuggestionsMoreAvailable = &more
			}
			return items, err
		},
		into: &out.RecipientSuggestions, count: &out.Counts.RecipientSuggestions,
	}
}
