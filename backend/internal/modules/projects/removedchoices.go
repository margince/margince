// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"context"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// RemoveCustomChoices clears choices an admin removed from a project field off
// every project that holds one. Each project announces it as project.updated,
// as an edit of the field does.
func RemoveCustomChoices(ctx context.Context, tx pgx.Tx, column fieldcatalog.Column, removed []string) (int, error) {
	return storekit.ClearRemovedChoices(ctx, tx, projectObject, column, removed, func(changed map[string]any) events.Payload {
		return eventsapi.PublicEventProjectUpdated{ChangedFields: changed}
	})
}
