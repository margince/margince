// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Emptying a first name that holds only a title, on contacts capture named
// before the parser dropped every leading title. "Prof Dr Weiss" left "Dr" as
// the first name.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TitleNamePageTx inspects up to limit live contacts with an address, after the
// given id. Its candidates have a title for a first name and a display name
// that is still capture's guess.
func TitleNamePageTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) (InitialsNamePage, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return InitialsNamePage{}, err
	}
	if err := auth.Require(ctx, entityContact, principal.ActionRead); err != nil {
		return InitialsNamePage{}, err
	}
	rows, err := tx.Query(ctx, `
		SELECT c.id, coalesce(c.first_name, '') FROM contact c
		 WHERE c.archived_at IS NULL AND c.id > @after
		   AND EXISTS (SELECT 1 FROM contact_email e WHERE e.contact_id = c.id AND e.archived_at IS NULL)
		 ORDER BY c.id
		 LIMIT @limit`, pgx.StrictNamedArgs{"after": after, "limit": limit})
	if err != nil {
		return InitialsNamePage{}, fmt.Errorf("contacts: paging contacts for the title repair: %w", err)
	}
	var page InitialsNamePage
	var titled []ids.UUID
	var id ids.UUID
	var first string
	if _, err := pgx.ForEachRow(rows, []any{&id, &first}, func() error {
		page.Scanned = append(page.Scanned, id)
		if isOnlyATitle(first) {
			titled = append(titled, id)
		}
		return nil
	}); err != nil {
		return page, fmt.Errorf("contacts: paging contacts for the title repair: %w", err)
	}
	if len(titled) == 0 {
		return page, nil
	}
	guessed, err := captureGuessedDisplayNamesTx(ctx, tx, nil, nil, displayRule{among: titled}, len(titled))
	if err != nil || len(guessed) == 0 {
		return page, err
	}
	page.Candidates, err = mailsLinkedAtCreateTx(ctx, tx, guessed)
	return page, err
}

// RepairTitleNameTx gives the candidate the name today's parser reads from
// headerNames, the names its readable originals gave its address. It answers
// whether it wrote. Mails that disagree, or none that can be read, change nothing.
func RepairTitleNameTx(
	ctx context.Context, tx pgx.Tx, candidate InitialsNameCandidate, headerNames []string,
) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	if err := auth.Require(ctx, entityContact, principal.ActionUpdate); err != nil {
		return false, err
	}
	reading, agreed := agreedReading(headerNames, candidate.Address)
	if !agreed {
		return false, nil
	}
	err := auth.HoldWritableLive(ctx, tx, entityContact, candidate.ContactID.UUID)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var stored contactNameColumns
	if err := tx.QueryRow(ctx, `SELECT full_name, first_name, last_name FROM contact WHERE id = $1`, candidate.ContactID).
		Scan(&stored.full, &stored.first, &stored.last); err != nil {
		return false, fmt.Errorf("contacts: reading the name of contact %s: %w", candidate.ContactID, err)
	}
	if !stored.losesOnlyItsTitle(reading) {
		return false, nil
	}
	display, err := captureGuessedDisplayNamesTx(ctx, tx, &candidate.ContactID, nil, displayRule{}, 1)
	if err != nil || len(display) != 1 {
		return false, err
	}
	if split, err := splitNameIsCapturesGuessTx(ctx, tx, candidate.ContactID); err != nil || !split {
		return false, err
	}
	if stands, err := evidenceStandsTx(ctx, tx, candidate); err != nil || !stands {
		return false, err
	}
	return rewriteNameTx(ctx, tx, candidate.ContactID, stored,
		contactNameColumns{full: reading.Full, first: nameColumn(reading.First), last: nameColumn(reading.Last)})
}

// agreedReading is the name today's parser reads from every header name and the
// address. It answers false when there is none or two of them differ.
func agreedReading(headerNames []string, address string) (ParsedName, bool) {
	var agreed ParsedName
	for i, header := range headerNames {
		reading := ParseContactName(header, address)
		if i > 0 && reading != agreed {
			return ParsedName{}, false
		}
		agreed = reading
	}
	return agreed, len(headerNames) > 0
}

// contactNameColumns is a contact's name as its three columns hold it.
type contactNameColumns struct {
	full        string
	first, last *string
}

// losesOnlyItsTitle reports whether reading is the stored name without its title. A
// stored name with other words came from elsewhere, and reading says nothing of it.
func (n contactNameColumns) losesOnlyItsTitle(reading ParsedName) bool {
	first, last := derefString(n.first), derefString(n.last)
	if !isOnlyATitle(first) || reading.First == first {
		return false
	}
	words := func(name string) string { return " " + NormalizeContactName(strings.ReplaceAll(name, ".", " ")) }
	return words(n.full) == words(JoinNameParts(first, last)) && strings.HasSuffix(words(n.full), words(reading.Full))
}

func (n contactNameColumns) image() map[string]any {
	return map[string]any{fieldFullName: n.full, columnFirstName: n.first, columnLastName: n.last}
}

// rewriteNameTx moves a contact's three name columns from stored to next, with
// the audit row and event. It answers whether the row still showed stored.
func rewriteNameTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, stored, next contactNameColumns) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE contact SET full_name = @full, first_name = @first, last_name = @last
		 WHERE id = @id AND archived_at IS NULL AND full_name = @stored_full
		   AND first_name IS NOT DISTINCT FROM @stored_first AND last_name IS NOT DISTINCT FROM @stored_last`,
		pgx.StrictNamedArgs{
			"id": contactID, "full": next.full, "first": next.first, "last": next.last,
			"stored_full": stored.full, "stored_first": stored.first, "stored_last": stored.last,
		})
	if err != nil {
		return false, fmt.Errorf("contacts: rewriting the name of contact %s: %w", contactID, err)
	}
	if tag.RowsAffected() != 1 {
		return false, nil
	}
	before, after := storekit.ChangedColumns(stored.image(), next.image())
	auditID, err := storekit.Audit(ctx, tx, "update", entityContact, contactID.UUID, before, after)
	if err != nil {
		return false, err
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, contactID.UUID,
		eventsapi.PublicEventContactUpdated{ChangedFields: after}); err != nil {
		return false, err
	}
	return true, nil
}
