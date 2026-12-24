// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

const (
	dealSubject  = "deal"
	offerSubject = "offer"
)

// rowsForOwners renders one delivery row per candidate, each body withholding
// what that owner's field masks hide on the record. A candidate whose masks
// cannot be read gets no row, and the error asks the bus to redeliver.
func (d *Deliverer) rowsForOwners(ctx context.Context, wire crmcontracts.PublicEventEnvelope, body []byte, cands []subCandidate) ([]enqueueRow, error) {
	var rows []enqueueRow
	var failed error
	for _, c := range cands {
		own, err := d.bodyForOwner(ctx, wire, body, c.ownerID)
		// An owner who stopped being a member gets nothing, and no redelivery
		// could change that.
		if errors.Is(err, apperrors.ErrNotFound) {
			continue
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("owner %s: %w", c.ownerID, err))
			continue
		}
		rows = append(rows, renderFor([]subCandidate{c}, own)...)
	}
	return rows, failed
}

// bodyForOwner answers body, or a copy without the keys of the event data that
// reading the record would withhold from this owner. Only a deal and its offers
// carry maskable values.
func (d *Deliverer) bodyForOwner(ctx context.Context, wire crmcontracts.PublicEventEnvelope, body []byte, ownerID ids.UUID) ([]byte, error) {
	subject := wire.Entity.Type
	if subject != dealSubject && subject != offerSubject {
		return body, nil
	}
	owner, err := authz.MemberPrincipal(ctx, d.resolver, ownerID)
	if err != nil {
		return nil, err
	}
	withheld, err := d.store.withheldDealFields(principal.WithActor(ctx, owner), subject, ids.UUID(wire.Entity.Id))
	if err != nil || len(withheld) == 0 {
		return body, err
	}
	var data any
	decoder := json.NewDecoder(bytes.NewReader(wire.Data))
	// Numbers pass through as written, not through float64.
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return nil, fmt.Errorf("decoding the event data: %w", err)
	}
	dropWithheld(data, subject, withheld)
	if wire.Data, err = json.Marshal(data); err != nil {
		return nil, fmt.Errorf("encoding the event data: %w", err)
	}
	return json.Marshal(wire)
}

// withheldDealFields answers the deal fields ctx's principal may not read on
// this subject's deal. An offer answers to the amount mask alone, as its read
// does.
func (s *Store) withheldDealFields(ctx context.Context, subject string, id ids.UUID) ([]string, error) {
	var out []string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		dealID := id
		if subject == offerSubject {
			if err := tx.QueryRow(ctx, `SELECT deal_id FROM offer WHERE id = $1`, id).Scan(&dealID); err != nil {
				return fmt.Errorf("reading the offer's deal: %w", err)
			}
		}
		for _, field := range fieldmask.Maskable(fieldmask.Deal) {
			if subject == offerSubject && field != fieldmask.DealAmountMinor {
				continue
			}
			args := []any{dealID}
			clause, masked, err := auth.MaskExcludedClause(ctx, tx, dealSubject, field, "deal", func(v any) int {
				args = append(args, v)
				return len(args)
			})
			if err != nil {
				return err
			}
			if !masked {
				continue
			}
			var readable bool
			if err := tx.QueryRow(ctx, `SELECT `+clause+` FROM deal WHERE deal.id = $1`, args...).Scan(&readable); err != nil {
				return fmt.Errorf("reading the deal's %s mask: %w", field, err)
			}
			if !readable {
				out = append(out, fieldmask.Withheld(fieldmask.Deal, []string{field})...)
			}
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	return out, err
}

// dropWithheld removes every key at any depth that carries a withheld value.
// A withheld amount takes all money figures with it, since each rebuilds it.
//
//craft:ignore naked-any an event's data is a free-form JSON object
func dropWithheld(node any, subject string, withheld []string) {
	switch value := node.(type) {
	case []any:
		for _, child := range value {
			dropWithheld(child, subject, withheld)
		}
	case map[string]any:
		for key, child := range value {
			if carriesWithheld(key, subject, withheld) {
				delete(value, key)
				continue
			}
			dropWithheld(child, subject, withheld)
		}
	}
}

func carriesWithheld(key, subject string, withheld []string) bool {
	// An offer keeps its currency, which the contract requires and its read shows.
	if subject == offerSubject && key == fieldmask.DealCurrency {
		return false
	}
	if slices.Contains(withheld, key) || slices.Contains(fieldmask.DerivedFrom(fieldmask.Deal, withheld), key) {
		return true
	}
	if slices.Contains(withheld, fieldmask.DealAmountMinor) && (strings.Contains(key, "_minor") || strings.HasPrefix(key, "fx_rate")) {
		return true
	}
	return slices.Contains(withheld, fieldmask.DealCurrency) && strings.HasPrefix(key, fieldmask.DealCurrency)
}
