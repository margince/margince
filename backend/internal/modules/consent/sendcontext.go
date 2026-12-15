// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// withSendFacts completes a message about to be staged or previewed. It names
// the entity it goes out for, the caller's or else the sender's, and reads
// whether its authored words make an offer. Transmit reads both from staging.
func withSendFacts(ctx context.Context, tx pgx.Tx, req commsauthz.Request) (commsauthz.Request, error) {
	anchorSubject, err := anchorSubjectOf(ctx, tx, req.AnchorActivityID)
	if err != nil {
		return commsauthz.Request{}, err
	}
	req = withAuthoredOffer(req, anchorSubject)
	req.SendingMember, req.Addressees = storekit.SenderOf(ctx), len(req.Recipients)
	if !req.SendingEntity.IsZero() {
		return req, nil
	}
	entity, err := sendingEntityOf(ctx, tx)
	if err != nil {
		return commsauthz.Request{}, err
	}
	req.SendingEntity = entity
	return req, nil
}

// anchorSubjectOf reads the subject of the message a send answers, empty
// when it answers none or the sender may not read it. Empty leaves the
// subject read as the rep's own words.
func anchorSubjectOf(ctx context.Context, tx pgx.Tx, anchor ids.UUID) (string, error) {
	if anchor.IsZero() {
		return "", nil
	}
	args := []any{anchor}
	visible, err := auth.ActivityContentClause(ctx, "a", func(value any) int {
		args = append(args, value)
		return len(args)
	})
	if err != nil {
		return "", err
	}
	var subject string
	err = tx.QueryRow(ctx, `SELECT coalesce(a.subject, '') FROM activity a
		 WHERE a.id = $1 AND a.archived_at IS NULL AND (`+visible+`)`, args...).Scan(&subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consent: reading the subject of the message answered: %w", err)
	}
	return subject, nil
}

// groundNotice, groundOffer and groundSoldAt are the existing-customer ground a
// decision row stores, NULL when the message did not go out on it.
func groundNotice(d commsauthz.Decision) *ids.UUID {
	if d.ExistingCustomer == nil {
		return nil
	}
	return &d.ExistingCustomer.NoticeID
}

func groundOffer(d commsauthz.Decision) *ids.UUID {
	if d.ExistingCustomer == nil {
		return nil
	}
	return &d.ExistingCustomer.OfferID
}

func groundSoldAt(d commsauthz.Decision) *time.Time {
	if d.ExistingCustomer == nil {
		return nil
	}
	return &d.ExistingCustomer.SoldAt
}

// deliverySendingMember is the member whose mailbox sends a delivery, read from
// the delivery row and never from who is asking. A queued delivery is decided
// again under a system principal, and a recheck may run as another member, so
// neither of those can name the sender. Zero for a delivery with no member
// behind it (a controller send) and for one that does not exist.
func deliverySendingMember(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID) (ids.UUID, error) {
	var member *ids.UUID
	err := tx.QueryRow(ctx, `SELECT user_id FROM comms_outbound WHERE id = $1`, deliveryID).Scan(&member)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && member == nil) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("consent: read the delivery's sending member: %w", err)
	}
	return *member, nil
}
