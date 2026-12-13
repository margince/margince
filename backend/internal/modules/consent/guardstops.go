// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// stopBindingContact is the stop that holds a contact as a whole for a purpose.
//
// A stop held against the contact binds. A stop held against an address binds
// the contact only when it binds every live address the contact has: a hard
// bounce on a stale mailbox does not make a contact with another mailbox
// unreachable, but a contact whose only address is stopped is. perAddress holds
// the stops that reach each live address, one entry per address. The contact
// page, the Home batch and the send path's contact-wide question all use it.
func stopBindingContact(contactStops []liveStop, perAddress [][]liveStop, purpose PurposeRow) (liveStop, bool, error) {
	if stop, binds, err := stopBindingPurpose(contactStops, purpose); err != nil || binds {
		return stop, binds, err
	}
	if len(perAddress) == 0 {
		return liveStop{}, false, nil
	}
	var first liveStop
	for i, stops := range perAddress {
		stop, binds, err := stopBindingPurpose(stops, purpose)
		if err != nil {
			return liveStop{}, false, err
		}
		if !binds {
			return liveStop{}, false, nil
		}
		if i == 0 {
			first = stop
		}
	}
	return first, true, nil
}

// liveStopsOfContact reads the stops held against the contact and, for each of
// its live addresses, the stops that reach that address.
func liveStopsOfContact(ctx context.Context, tx pgx.Tx, contactID string) ([]liveStop, [][]liveStop, error) {
	contactStops, err := liveSuppression(ctx, tx, contactID, connector.Recipient{})
	if err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, `SELECT email FROM contact_email WHERE contact_id = $1 AND archived_at IS NULL`, contactID)
	if err != nil {
		return nil, nil, fmt.Errorf("consent: read the addresses of a contact: %w", err)
	}
	var addresses []string
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			rows.Close()
			return nil, nil, err
		}
		addresses = append(addresses, email)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	perAddress := make([][]liveStop, 0, len(addresses))
	for _, address := range addresses {
		stops, err := liveSuppression(ctx, tx, ids.Nil.String(), connector.Recipient{Email: address})
		if err != nil {
			return nil, nil, err
		}
		perAddress = append(perAddress, stops)
	}
	return contactStops, perAddress, nil
}
