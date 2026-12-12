// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Readiness is one thing a buyer said that shows readiness to buy, as the
// extractor stored it on a deal's signal.
type Readiness struct {
	SignalID ids.UUID
	DealID   ids.UUID
	// ActivityID is the message the words came from. Two readiness rows from
	// one message are one piece of evidence to the reader of this list.
	ActivityID ids.UUID
	Kind       string
	Passage    string
	// BuyerContactID is absent when the extractor could not verify the buyer's contact.
	BuyerContactID *ids.UUID
	At             time.Time
}

// ReadinessByDealTx lists the open readiness signals on these deals that the
// reader may read, newest first. A dismissed or archived signal is not read.
// Rows whose kind is not a known readiness kind are left out.
func ReadinessByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID][]Readiness, error) {
	out := map[ids.UUID][]Readiness{}
	if len(dealIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "signal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	deals, kind := arg(dealIDs), arg(buyerreadiness.SignalKind)
	scope, err := auth.SignalScopeClause(ctx, "s", arg)
	if err != nil {
		return nil, err
	}
	where := fmt.Sprintf(`s.entity_type = 'deal' AND s.entity_id = ANY($%d) AND s.kind = $%d
		AND s.status = 'open' AND s.archived_at IS NULL`, deals, kind)
	if scope != "" {
		where += " AND " + scope
	}
	rows, err := tx.Query(ctx, `SELECT s.id, s.entity_id, s.evidence, s.detected_at FROM signal s
		WHERE `+where+` ORDER BY s.detected_at DESC, s.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("read the readiness signals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row Readiness
		var evidence []byte
		if err := rows.Scan(&row.SignalID, &row.DealID, &evidence, &row.At); err != nil {
			return nil, err
		}
		if cited, ok := readinessOf(evidence); ok {
			cited.SignalID, cited.DealID, cited.At = row.SignalID, row.DealID, row.At
			out[row.DealID] = append(out[row.DealID], cited)
		}
	}
	return out, rows.Err()
}

type readinessCite struct {
	Snippet        string `json:"snippet"`
	SourceID       string `json:"source_id"`
	BuyerContactID string `json:"buyer_contact_id"`
	Fields         struct {
		Kind    string `json:"readiness_kind"`
		Passage string `json:"passage"`
	} `json:"fields"`
}

// readinessOf reads the first cite that names a known readiness kind and an activity.
func readinessOf(evidence []byte) (Readiness, bool) {
	var cites []readinessCite
	if json.Unmarshal(evidence, &cites) != nil {
		return Readiness{}, false
	}
	for _, cite := range cites {
		activity, err := ids.Parse(cite.SourceID)
		if err != nil || !buyerreadiness.Valid(cite.Fields.Kind) {
			continue
		}
		found := Readiness{ActivityID: activity, Kind: cite.Fields.Kind, Passage: cite.Fields.Passage}
		if found.Passage == "" {
			found.Passage = cite.Snippet
		}
		if buyer, err := ids.Parse(cite.BuyerContactID); err == nil {
			found.BuyerContactID = &buyer
		}
		return found, true
	}
	return Readiness{}, false
}
