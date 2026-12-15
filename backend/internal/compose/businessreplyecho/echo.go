// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package businessreplyecho joins comms' deliveries to activities' filing, so
// a business account's copy of a reply sent from Margince lands on that reply.
package businessreplyecho

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// New finds in comms' deliveries the reply that a business account's copy of
// a message was sent for. Activities then files that reply under the copy's key.
func New(now func() time.Time) capture.BusinessReplyEcho {
	return func(ctx context.Context, tx pgx.Tx, seat ids.UUID, network, conversation, providerMessageID, body string, copiedAt time.Time,
		key connector.NaturalKey,
	) (ids.ActivityID, bool, error) {
		send, err := comms.BusinessReplySentTx(ctx, tx, seat, network, conversation, providerMessageID, body, copiedAt, now())
		if err != nil || send.Activity.IsZero() {
			return ids.ActivityID{}, send.InFlight, err
		}
		adopted, err := activities.AdoptBusinessReplyEchoTx(ctx, tx, send.Activity, key)
		if err != nil || !adopted {
			return ids.ActivityID{}, false, err
		}
		if !send.Unnumbered.IsZero() {
			if err := copyRaced(comms.NumberBusinessReplyTx(ctx, tx, send.Unnumbered, providerMessageID, copiedAt)); err != nil {
				return ids.ActivityID{}, false, err
			}
		}
		return send.Activity, false, nil
	}
}

// copyRaced names a reply another copy already numbered, so the job files this
// copy again and the account is not marked failing.
func copyRaced(err error) error {
	if errors.Is(err, apperrors.ErrConflict) {
		return fmt.Errorf("%w: %w", capture.ErrBusinessReplyCopyRaced, err)
	}
	return err
}
