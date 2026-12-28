// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func attentionRecipientSuggestions(pool *pgxpool.Pool, configs ...CaptureConfig) attention.RecipientSuggestions {
	var cfg CaptureConfig
	if len(configs) > 0 {
		cfg = configs[0]
	}
	sink := sync.OnceValue(func() *capture.Sink { return newCaptureSink(pool, cfg) })
	return func(ctx context.Context) ([]briefapi.AttentionItem, bool, error) {
		suggestions, err := sink().WorklistRecipientSuggestions(ctx, recipientSuggestionOmissions(pool))
		if err != nil {
			return nil, false, err
		}
		out := make([]briefapi.AttentionItem, 0, len(suggestions.Data))
		for _, mail := range suggestions.Data {
			recipients := make([]commonapi.ConversationSuggestion, 0, len(mail.Recipients))
			for _, recipient := range mail.Recipients {
				recipients = append(recipients, commonapi.ConversationSuggestion{Address: recipient.Address, DisplayName: recipient.DisplayName, ActivityId: openapi_types.UUID(recipient.Activity.UUID)})
			}
			out = append(out, attention.RecipientSuggestionItem(mail.Activity.ID.UUID, mail.Subject, mail.OccurredAt, recipients))
		}
		return out, suggestions.ScanLimited, nil
	}
}

func recipientSuggestionOmissions(pool *pgxpool.Pool) capture.SuggestionOmissions {
	store := activities.NewStore(InstallationDB(pool))
	return func(ctx context.Context, tx pgx.Tx, keys []ids.ActivityID) (map[ids.ActivityID]bool, error) {
		refs := make([]activities.WorklistRowRef, 0, len(keys))
		for _, id := range keys {
			refs = append(refs, activities.WorklistRowRef{Source: "recipient_suggestion", RowID: id.String()})
		}
		done, err := store.DoneRows(ctx, tx, refs)
		if err != nil {
			return nil, err
		}
		out := map[ids.ActivityID]bool{}
		for _, id := range keys {
			_, out[id] = done[activities.WorklistRowRef{Source: "recipient_suggestion", RowID: id.String()}]
		}
		return out, nil
	}
}
