// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Showing an initials-only address as its local part on contacts capture named
// before the parser kept "dv@" as "dv". A guess from the address and a folded
// header "DV" both store "Dv". Only the headers of the mails capture read as it
// created the contact can tell them apart. A name stays unless every readable
// one of them gave the address no name.

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// InitialsNamePageTx inspects up to limit live contacts with an address, after
// the given id, and answers which may show capture's initials guess. Its three
// statements read only those contacts, however few need a repair.
func InitialsNamePageTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) (NameRepairPage, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return NameRepairPage{}, err
	}
	if err := auth.Require(ctx, entityContact, principal.ActionRead); err != nil {
		return NameRepairPage{}, err
	}
	rows, err := tx.Query(ctx, `
		SELECT c.id FROM contact c
		 WHERE c.archived_at IS NULL AND c.id > $1
		   AND EXISTS (SELECT 1 FROM contact_email e WHERE e.contact_id = c.id AND e.archived_at IS NULL)
		 ORDER BY c.id
		 LIMIT $2`, after, limit)
	if err != nil {
		return NameRepairPage{}, fmt.Errorf("contacts: paging contacts for the initials repair: %w", err)
	}
	scanned, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil || len(scanned) == 0 {
		return NameRepairPage{Scanned: scanned}, err
	}
	rule := displayRule{unsplitMaxLen: maxInitialsDisplayLen, among: scanned}
	guessed, err := captureGuessedDisplayNamesTx(ctx, tx, nil, nil, rule, len(scanned))
	if err != nil || len(guessed) == 0 {
		return NameRepairPage{Scanned: scanned}, err
	}
	candidates, err := mailsLinkedAtCreateTx(ctx, tx, guessed)
	return NameRepairPage{Scanned: scanned, Candidates: candidates}, err
}

// RepairInitialsDisplayNameTx shows the local part of the candidate's address
// in place of capture's guess. headerNames are the display names its readable
// originals gave that address, and every one must name nobody. It answers
// whether it wrote. Every check is asked again under the row lock, so a name
// typed since the page was read stays.
func RepairInitialsDisplayNameTx(
	ctx context.Context, tx pgx.Tx, candidate NameRepairCandidate, headerNames []string,
) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	if err := auth.Require(ctx, entityContact, principal.ActionUpdate); err != nil {
		return false, err
	}
	var previous string
	var split bool
	err := tx.QueryRow(ctx, `
		SELECT full_name, first_name IS NOT NULL OR last_name IS NOT NULL
		  FROM contact WHERE id = $1 FOR UPDATE`, candidate.ContactID).Scan(&previous, &split)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("contacts: reading the name contact %s shows: %w", candidate.ContactID, err)
	}
	if split || utf8.RuneCountInString(previous) > maxInitialsDisplayLen {
		return false, nil
	}
	local, ok := initialsDisplayReplacement(previous, headerNames, candidate.Address)
	if !ok {
		return false, nil
	}
	rule := displayRule{unsplitMaxLen: maxInitialsDisplayLen}
	guessed, err := captureGuessedDisplayNamesTx(ctx, tx, &candidate.ContactID, nil, rule, 1)
	if err != nil || len(guessed) != 1 {
		return false, err
	}
	if stands, err := evidenceStandsTx(ctx, tx, candidate); err != nil || !stands {
		return false, err
	}
	return rewriteFullNameTx(ctx, tx, candidate.ContactID, previous, local)
}
