// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// What a morning email holds about the leads it names.

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// MailedLeadsTx answers which of the mailed leads Home still lists for the
// seat, each with a fingerprint of what puts it there. It asks Home's own read,
// so the send and Home share one rule. A seat that may not read leads has none.
func MailedLeadsTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, mailed []ids.UUID, now time.Time, onTeam string) (map[ids.UUID]int64, error) {
	listed, err := HomeLeadsTx(ctx, tx, seat, now, onTeam)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]int64, len(mailed))
	for _, lead := range listed {
		if slices.Contains(mailed, lead.ID) {
			out[lead.ID] = lead.mailFingerprint()
		}
	}
	return out, nil
}

// mailFingerprint covers the words of a mailed lead line and what decides
// whether the lead is due: its row, its mail and its next task.
func (l HomeLead) mailFingerprint() int64 {
	company, owner := "", ""
	if l.Company != nil {
		company = *l.Company
	}
	if l.OwnerID != nil {
		owner = l.OwnerID.String()
	}
	sum := fnv.New64a()
	// A hash never fails a write.
	_, _ = fmt.Fprintf(sum, "%d %q %q %q %q %t", l.Version, owner, l.Name, company, l.Status, l.OwesReply)
	for _, at := range []*time.Time{l.LastInboundAt, l.LastOutboundAt, l.NextTaskDueAt} {
		if at == nil {
			_, _ = fmt.Fprint(sum, " none")
			continue
		}
		_, _ = fmt.Fprintf(sum, " %d", at.UnixMicro())
	}
	return int64(sum.Sum64()) //nolint:gosec // A fingerprint is compared for equality only, so a wrapped sign loses nothing.
}

// HoldMailedLeadTx takes a share lock on the lead, so a change of its owner or
// state waits for the send's reservation.
func HoldMailedLeadTx(ctx context.Context, tx pgx.Tx, lead ids.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM lead WHERE id = $1 FOR SHARE`, lead); err != nil {
		return fmt.Errorf("contacts: holding a lead a morning names: %w", err)
	}
	return nil
}
