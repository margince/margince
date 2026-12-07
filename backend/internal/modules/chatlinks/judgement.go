// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	judgementKey = "judgement"
	holdsKey     = "holds"

	judgementPostKey        = "judgement_post"
	judgementFingerprintKey = "judgement_fingerprint"
	// objectDetail reads an item's detail as an object: an event with no
	// facts stores JSON null.
	objectDetail = `(CASE WHEN jsonb_typeof(detail)='object' THEN detail ELSE '{}'::jsonb END)`
)

// Judgement is the answer to "does this email reach the channel". It is kept
// on the item so a delivery preview and the delivery after it give one answer.
// It holds the short outcome the post would show, never the email's own text.
// A posted item keeps all of it, so a rewrite of its post repeats the line.
// Withdraw, which erasure reaches too, removes all of it.
type Judgement struct {
	// Fingerprint names the source text and audience the answer was made for.
	Fingerprint string `json:"fp"`
	Post        bool   `json:"post"`
	Outcome     string `json:"outcome,omitempty"`
}

// JudgementOf reads the judgement an item carries.
func JudgementOf(detail map[string]any) (Judgement, bool) {
	raw, ok := detail[judgementKey]
	if !ok {
		return Judgement{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return Judgement{}, false
	}
	var out Judgement
	if json.Unmarshal(encoded, &out) != nil || out.Fingerprint == "" {
		return Judgement{}, false
	}
	return out, true
}

// SetItemJudgement records the judgement of a pending item of the link.
func (s *Store) SetItemJudgement(ctx context.Context, link, item ids.UUID, judgement Judgement) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The image holds the decision and fingerprint only: the outcome text
		// is a draft of the post and stays off the trail.
		var beforePost *bool
		var beforeFingerprint *string
		err := tx.QueryRow(ctx, `SELECT (detail->@key::text->>'post')::boolean, detail->@key::text->>'fp' FROM chat_post_item
			WHERE id=@id AND link_id=@link AND posted_at IS NULL AND withdrawn_at IS NULL FOR UPDATE`,
			pgx.StrictNamedArgs{keyKey: judgementKey, "id": item, linkKey: link}).Scan(&beforePost, &beforeFingerprint)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE chat_post_item SET detail = `+objectDetail+` || jsonb_build_object(@key::text, @judgement::jsonb) WHERE id=@id`,
			pgx.StrictNamedArgs{keyKey: judgementKey, "judgement": judgement, "id": item}); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "update", "chat_post_item", item,
			map[string]any{judgementPostKey: beforePost, judgementFingerprintKey: beforeFingerprint},
			map[string]any{judgementPostKey: judgement.Post, judgementFingerprintKey: judgement.Fingerprint})
		return err
	})
}
