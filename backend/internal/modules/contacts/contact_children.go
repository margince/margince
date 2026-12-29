// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// replaceContactEmails makes the contact's LIVE addresses mirror the given set.
// nil means "not supplied": existing rows stand.
//
// It ARCHIVES rather than deletes, which is the one place this differs from
// writeContactSocial above. contact_social carries no cross-record uniqueness
// and no history; contact_email carries both. uq_contact_email_dedupe is what
// makes an address name exactly one contact, and the dedupe ladder, the merge
// trail and every audit read filter on archived_at IS NULL. A hard DELETE would
// erase the evidence that a contact ever held an address — which is the thing a
// merge dispute is settled by.
//
// Order is load-bearing: archive first, then insert. The reverse would put two
// is_primary rows on the record while both are live, which the
// schema answers with a bare conflict.
//
//nolint:cyclop // the rename added no branch: this body is what it was under the old noun.
func replaceContactEmails(ctx context.Context, tx pgx.Tx, wsID ids.WorkspaceID, contactID ids.ContactID, source, by string, emails []ContactEmailInput, converting []ids.LeadID) error {
	if emails == nil {
		return nil
	}
	held, err := liveContactEmails(ctx, tx, contactID)
	if err != nil {
		return err
	}
	if err := refuseLongerList(contactEmailsField, "addresses", maxContactEmails, len(emails), len(held)); err != nil {
		return err
	}
	if err := parseContactHandles(emails, nil, held); err != nil {
		return err
	}
	// The claim check runs before anything is written and skips this contact's
	// own rows, so re-stating an address the contact already holds is not
	// refused by that contact's own row. Without it the unique index would still
	// refuse the insert, but the aborted transaction cannot re-query — so the
	// refusal would reach the caller with no incumbent id to name.
	if err := ensureContactEmailsUnclaimedExcept(ctx, tx, contactID, emails); err != nil {
		return err
	}

	keep := make([]string, 0, len(emails))
	fresh := make([]ContactEmailInput, 0, len(emails))
	for _, e := range emails {
		keep = append(keep, strings.ToLower(e.Email))
		if !held[strings.ToLower(e.Email)] {
			fresh = append(fresh, e)
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE contact_email SET archived_at = now()
		  WHERE contact_id = $1 AND archived_at IS NULL AND email <> ALL($2)`,
		contactID, keep); err != nil {
		return fmt.Errorf("archive contact emails: %w", err)
	}
	// Retained rows are re-placed BEFORE the new addresses land, and demotions
	// before promotions within that. uq_contact_email_primary allows one primary
	// per contact, and both movements meet it:
	//
	// A primary swap keeps both rows. Promoting the new one first leaves two
	// live primaries for one statement, and the index refuses that. A corrected
	// export, which demotes the stored primary, hits the same refusal.
	//
	// Demoting first frees the slot that the later promotions and inserts claim.
	place := func(e ContactEmailInput) error {
		// Safe to match on value here, unlike phones: uq_contact_email_dedupe makes
		// one address name at most one live row per contact, so this can never hit
		// two rows the way replaceContactPhones could (#4675).
		if _, err := tx.Exec(ctx,
			`UPDATE contact_email SET email_type = $3, is_primary = $4, position = $5
			  WHERE contact_id = $1 AND email = lower($2) AND archived_at IS NULL`,
			contactID, e.Email, e.EmailType, e.IsPrimary, e.Position); err != nil {
			if _, ok := storekit.UniqueViolation(err); ok {
				return apperrors.ErrConflict
			}
			return fmt.Errorf("update contact email placement: %w", err)
		}
		return nil
	}
	for _, e := range emails {
		if held[strings.ToLower(e.Email)] && !e.IsPrimary {
			if err := place(e); err != nil {
				return err
			}
		}
	}
	for _, e := range emails {
		if held[strings.ToLower(e.Email)] && e.IsPrimary {
			if err := place(e); err != nil {
				return err
			}
		}
	}
	// Only the addresses this contact does not already hold are inserted: a held
	// address would collide with its own live row on the unique index.
	return insertContactEmails(ctx, tx, wsID, contactID, source, by, fresh, storekit.RefuseErased, converting)
}

// liveContactEmails answers the addresses a contact currently holds, lowercased
// as the column stores them. Archived rows are excluded: they are history, and
// re-inserting one would collide with nothing while telling the caller it did.
func liveContactEmails(ctx context.Context, tx pgx.Tx, contactID ids.ContactID) (map[string]bool, error) {
	rows, err := tx.Query(ctx,
		`SELECT email FROM contact_email WHERE contact_id = $1 AND archived_at IS NULL`, contactID)
	if err != nil {
		return nil, fmt.Errorf("read contact emails: %w", err)
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			return nil, fmt.Errorf("scan contact email: %w", err)
		}
		held[email] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read contact emails: %w", err)
	}
	return held, nil
}

// parseContactContacts is parseContactHandles for a contact that holds no
// address yet.
func parseContactContacts(emails []ContactEmailInput, phones []ContactPhoneInput) error {
	return parseContactHandles(emails, phones, nil)
}

// parseContactHandles normalizes a contact's rows in place: addresses to the
// lowercase the dedupe index compares, phones to E.164. It refuses two primary
// rows of a kind before any write, where uq_contact_{email,phone}_primary would
// raise a bare conflict. An address in held is one the contact already holds:
// restating it writes nothing new, so it passes as stored. A refused row is
// named by its index in the list as sent, so a form can mark that one row.
func parseContactHandles(emails []ContactEmailInput, phones []ContactPhoneInput, held map[string]bool) error {
	for i, e := range emails {
		if stored := correspondence.Fold(e.Email); held[stored] {
			emails[i].Email = stored
			continue
		}
		parsed, err := values.ParseEmail(e.Email)
		if err == nil {
			err = refuseMachineAddress(parsed.String())
		}
		if err != nil {
			return refusedRow(err, emailRowField(i))
		}
		emails[i].Email = parsed.String()
	}
	if err := refuseRepeatedAddress(emails); err != nil {
		return err
	}
	for i, p := range phones {
		parsed, err := values.ParsePhone(p.Phone)
		if err != nil {
			return refusedRow(err, phoneRowField(i))
		}
		phones[i].Phone = parsed.String()
	}
	if err := ensureOnePrimary("address", emails, func(e ContactEmailInput) bool { return e.IsPrimary }); err != nil {
		return err
	}
	return ensureOnePrimary("phone number", phones, func(p ContactPhoneInput) bool { return p.IsPrimary })
}

// refuseRepeatedAddress refuses one normalized address sent twice, before the
// unique index answers it as a clash with some other record.
func refuseRepeatedAddress(emails []ContactEmailInput) error {
	first := make(map[string]int, len(emails))
	for i, e := range emails {
		if at, repeated := first[e.Email]; repeated {
			return &values.ParseError{
				Field: emailRowField(i), Code: "duplicate",
				Message: fmt.Sprintf("the same address is at emails[%d] and emails[%d]; send it once", at, i),
			}
		}
		first[e.Email] = i
	}
	return nil
}

func emailRowField(row int) string { return fmt.Sprintf("emails[%d].email", row) }

func phoneRowField(row int) string { return fmt.Sprintf("phones[%d].phone", row) }

// refusedRow names a value refusal by the request row that carried it. Any
// other error is not about the row's value and passes as it came.
func refusedRow(err error, field string) error {
	refused, ok := errors.AsType[*values.ParseError](err)
	if !ok {
		return err
	}
	named := *refused
	named.Field = field
	return &named
}

//nolint:unparam // the same shape as its siblings; see writeContactSocial.
func insertContactEmails(ctx context.Context, tx pgx.Tx, wsID ids.WorkspaceID, contactID ids.ContactID, source, by string, emails []ContactEmailInput, erasure storekit.ErasureAdmission, converting []ids.LeadID) error {
	// Identity locks and refusal probes must use the normalized spelling written below.
	addresses := make([]string, 0, len(emails))
	for i, e := range emails {
		parsed, err := values.ParseEmail(e.Email)
		if err != nil {
			return err
		}
		emails[i].Email = parsed.String()
		addresses = append(addresses, parsed.String())
	}
	// The public booking page's admission skips the refusal; storekit's
	// AdmitSelfBooking says why. It still takes the lock an erasure orders by.
	if erasure == storekit.AdmitSelfBooking {
		if err := storekit.LockSubjectKeys(ctx, tx, nil, addresses); err != nil {
			return err
		}
	} else if err := storekit.RefuseErasedEmails(ctx, tx, "emails", addresses); err != nil {
		return err
	}
	// Under the subject locks just taken, so a lead create of the same address
	// waits for this write or is seen by it.
	if err := refuseLeadHeldEmails(ctx, tx, addresses, converting); err != nil {
		return err
	}
	for _, e := range emails {
		// Capture, channel, promotion and booking reach this writer without
		// parseContactContacts, so the refusal is asked here too.
		if err := refuseMachineAddress(e.Email); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO contact_email (contact_id, email, email_type, is_primary, position, source, captured_by, from_correspondence, email_domain_folded)
			 VALUES ($1, lower($2), $3, $4, $5, $6, $7, $8, $9)`,
			contactID, e.Email, e.EmailType, e.IsPrimary, e.Position, source, by,
			!e.VouchedNotCorresponded, owndomain.StoredOfAddress(e.Email)); err != nil {
			if name, ok := storekit.UniqueViolation(err); ok {
				if name == "uq_contact_email_dedupe" {
					return &DuplicateEmailError{Email: e.Email}
				}
				return apperrors.ErrConflict
			}
			return fmt.Errorf("insert contact email: %w", err)
		}
	}
	return nil
}

// readContactRow resolves one contact row. active names the custom-field
// columns to carry. It is nil for an internal read that never reaches the wire.
func readContactRow(ctx context.Context, tx pgx.Tx, id ids.ContactID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (commonapi.Contact, error) {
	return readContactProjection(ctx, tx, id, archived, active, false)
}

func readContactProjection(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, archived storekit.ArchivedFilter,
	active []fieldcatalog.Column, withChannelIdentities bool,
) (commonapi.Contact, error) {
	// The id binds first, so the gate's own parameters count from there.
	args := []any{id}
	arg := func(v any) int { args = append(args, v); return len(args) }
	columns, err := contactColumns(ctx, tx, id, arg)
	if err != nil {
		return commonapi.Contact{}, err
	}
	columns += storekit.SelectSuffix(active)
	var extra []any
	var identities []commonapi.ContactChannelIdentity
	if withChannelIdentities {
		identityColumns, err := contactChannelDetailsSQL(ctx, tx, arg)
		if err != nil {
			return commonapi.Contact{}, err
		}
		columns += ", " + identityColumns
		extra = append(extra, &identities)
	}
	q := `SELECT ` + columns + ` FROM contact WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += ` AND archived_at IS NULL`
	}
	row := tx.QueryRow(ctx, q, args...)
	p, err := scanContact(row, active, extra...)
	if errors.Is(err, pgx.ErrNoRows) {
		return commonapi.Contact{}, apperrors.ErrNotFound
	}
	if err != nil {
		return commonapi.Contact{}, err
	}

	if len(identities) != 0 {
		p.ChannelIdentities = &identities
	}
	contacts := []commonapi.Contact{p}
	if err := attachContactChildren(ctx, tx, contacts); err != nil {
		return commonapi.Contact{}, err
	}
	if err := attachBoughtFields(ctx, tx, &contacts[0]); err != nil {
		return commonapi.Contact{}, err
	}
	return contacts[0], nil
}

// scanContact scans core + active custom columns; extra receives any
// trailing expressions the caller's SELECT appended (the sorted list's
// cursor key).
func scanContact(row pgx.Row, active []fieldcatalog.Column, extra ...any) (commonapi.Contact, error) {
	var p commonapi.Contact
	var id ids.UUID
	var ownerID, mergedInto, fromLead *ids.UUID
	var addr commonapi.Address
	var resolvedCountries []string
	var version int64
	var visibility string
	var authorName, authorSeatName *string
	var authorID *ids.UUID
	var mark, greetingRegister *string
	// Null where the contact was typed, and null where the reader may not open
	// the record it was read from. The query cannot tell those apart, and a
	// reader is owed the same answer either way.
	var createdFrom *ids.UUID
	var warnedAt *time.Time
	var warnedFor *string

	dests := []any{
		&id, &p.FullName, &p.FirstName, &p.LastName, &p.Title, &ownerID, &visibility,
		&addr.Line1, &addr.Line2, &addr.City, &addr.Region, &addr.PostalCode, &addr.Country,
		&resolvedCountries,
		&mergedInto, &fromLead, &p.Source, &p.CapturedBy,
		&p.SourceSystem, &authorID, &authorName, &authorSeatName,
		&version, &p.CreatedAt, &p.UpdatedAt, &p.ArchivedAt, &p.LastActivityAt, &p.LegalHold,
		&mark, &greetingRegister, &p.Salutation, &warnedAt, &warnedFor, &createdFrom,
	}
	cf := storekit.ScanDests(active)
	if err := row.Scan(append(append(dests, cf...), extra...)...); err != nil {
		return p, err
	}
	if values := storekit.ExtractValues(active, cf); len(values) > 0 {
		p.AdditionalProperties = values
	}

	p.Id = openapi_types.UUID(id)
	p.CreatedFromActivityId = (*openapi_types.UUID)(createdFrom)
	p.OwnerId = (*openapi_types.UUID)(ownerID)
	if v := commonapi.ContactVisibility(visibility); v != "" {
		p.Visibility = &v
	}
	p.MergedIntoId = (*openapi_types.UUID)(mergedInto)
	p.ConvertedFromLeadId = (*openapi_types.UUID)(fromLead)
	if a := addressOrNil(addr); a != nil {
		p.Address = a
	}
	p.AddressCountryMismatch = addressCountryMismatch(addr.Country, resolvedCountries)
	p.Version = &version
	if mark != nil {
		m := commonapi.ContactRelationshipMark(*mark)
		p.RelationshipMark = &m
	}
	if greetingRegister != nil {
		g := commonapi.ContactGreetingRegister(*greetingRegister)
		p.GreetingRegister = &g
	}
	p.ImpersonationWarning = impersonationWarningOf(warnedAt, warnedFor)
	p.Author = sourceAuthorOf(authorID, authorSeatName, authorName, p.SourceSystem)
	p.ImportedFrom = provenance.ImportedFrom(p.SourceSystem)
	return p, nil
}

// attachContactChildren attaches the same child facts to lists and record reads.
func attachContactChildren(ctx context.Context, tx pgx.Tx, contacts []commonapi.Contact) error {
	if len(contacts) == 0 {
		return nil
	}
	if _, err := auth.StampRecordAffordances(ctx, tx, auth.ContactArchive, contacts,
		func(p commonapi.Contact) ids.UUID { return ids.UUID(p.Id) },
		func(p *commonapi.Contact, may bool) { p.Writable = &may },
		func(p *commonapi.Contact, may bool) { p.Archivable = &may }, func(row *commonapi.Contact, reason *string) { row.WriteRefusal = reason }); err != nil {
		return err
	}
	if err := stampContactAttachable(ctx, tx, contacts); err != nil {
		return err
	}
	idx := make(map[openapi_types.UUID]*commonapi.Contact, len(contacts))
	contactIDs := make([]ids.UUID, len(contacts))
	for i := range contacts {
		idx[contacts[i].Id] = &contacts[i]
		contactIDs[i] = ids.UUID(contacts[i].Id)
	}
	if err := attachContactChannels(ctx, tx, idx, contactIDs); err != nil {
		return err
	}
	if err := attachContactEmployers(ctx, tx, idx, contactIDs); err != nil {
		return err
	}
	return storekit.AttachRowTags(ctx, tx, contactEntity, contacts,
		func(p commonapi.Contact) ids.UUID { return ids.UUID(p.Id) },
		func(p *commonapi.Contact, tags []storekit.RowTag) { p.Tags = wireRowTags(tags) })
}

func attachContactPhones(phoneRows pgx.Rows, idx map[openapi_types.UUID]*commonapi.Contact) error {
	for phoneRows.Next() {
		var contactID, phoneID ids.UUID
		var ph commonapi.ContactPhone
		if err := phoneRows.Scan(&contactID, &phoneID, &ph.Phone, &ph.PhoneType, &ph.IsPrimary, &ph.Position, &ph.Source, &ph.CapturedBy); err != nil {
			return err
		}
		ph.Id = openapi_types.UUID(phoneID)
		p := idx[openapi_types.UUID(contactID)]
		if p.Phones == nil {
			p.Phones = &[]commonapi.ContactPhone{}
		}
		*p.Phones = append(*p.Phones, ph)
	}
	return phoneRows.Err()
}

func attachContactSocial(socialRows pgx.Rows, idx map[openapi_types.UUID]*commonapi.Contact) error {
	for socialRows.Next() {
		var contactID ids.UUID
		var platform, handle string
		if err := socialRows.Scan(&contactID, &platform, &handle); err != nil {
			return err
		}
		p := idx[openapi_types.UUID(contactID)]
		if p.Social == nil {
			p.Social = &map[string]any{}
		}
		(*p.Social)[platform] = handle
		if platform == SocialLinkedIn {
			p.LinkedinUrl = &handle
		}
	}
	return socialRows.Err()
}

// attachContactReachability loads the reachability projection (design §6.6):
// {provider, reachable, since}, never the raw channel_user_id — an opaque
// third-party account identifier belongs in a governed read, not this broad
// one. A blocked identity is still a live row (archived_at IS NULL), so it
// still appears here, with reachable=false — the record must keep showing
// that a conversation exists even when a reply cannot currently be delivered.
func attachContactReachability(rows pgx.Rows, idx map[openapi_types.UUID]*commonapi.Contact) error {
	for rows.Next() {
		var contactID ids.UUID
		var provider string
		var blockedAt, createdAt time.Time
		var blockedAtPtr *time.Time
		if err := rows.Scan(&contactID, &provider, &blockedAtPtr, &createdAt); err != nil {
			return err
		}
		since := createdAt
		if blockedAtPtr != nil {
			blockedAt = *blockedAtPtr
			since = blockedAt
		}
		r := commonapi.ContactReachability{
			Provider:  provider,
			Reachable: blockedAtPtr == nil,
			Since:     since,
		}
		p := idx[openapi_types.UUID(contactID)]
		if p.Reachability == nil {
			p.Reachability = &[]commonapi.ContactReachability{}
		}
		*p.Reachability = append(*p.Reachability, r)
	}
	return rows.Err()
}
