// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/contactaddress"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeContact is a contact as a Home row names it: the name and whether a
// phone number and an address are on file.
type HomeContact struct {
	ID       ids.UUID
	Name     string
	HasPhone bool
	// Phone is the main number the row shows beside the call control. It is
	// empty when the contact has none or the reader's field mask withholds it;
	// HasPhone does not change with the mask.
	Phone    string
	HasEmail bool
	// Country is the ISO code of the contact's own address, else of the
	// current employer's address the reader may read. Empty when neither is set.
	Country string
}

// HomeContactsTx reads the name and the means of reaching each contact the
// reader may open, in one statement. A contact the reader may not open, or that
// is archived, is absent.
func HomeContactsTx(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID]HomeContact, error) {
	out := map[ids.UUID]HomeContact{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsArg := arg(contactIDs)
	scope, err := auth.ScopeClauseFor(ctx, contactEntity, "r", arg)
	if err != nil {
		return nil, err
	}
	where := fmt.Sprintf("r.id = ANY($%d) AND r.archived_at IS NULL", idsArg)
	if scope != "" {
		where += " AND (" + scope + ")"
	}
	own, err := auth.MaskedColumnSQL(ctx, tx, contactEntity, "address_country", "r", "address_country", arg)
	if err != nil {
		return nil, err
	}
	employer, err := employerCountrySQL(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	phone, err := homePhoneSQL(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT r.id, coalesce(r.full_name, ''),
			EXISTS (SELECT 1 FROM contact_phone p WHERE p.contact_id = r.id AND p.archived_at IS NULL),
			coalesce(`+phone+`, ''),
			EXISTS (SELECT 1 FROM contact_email e WHERE e.contact_id = r.id AND e.archived_at IS NULL),
			coalesce(nullif(btrim(`+own+`), ''), `+employer+`, '')
		FROM contact r WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read the contacts a Home row names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c HomeContact
		if err := rows.Scan(&c.ID, &c.Name, &c.HasPhone, &c.Phone, &c.HasEmail, &c.Country); err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}

// homePhoneSQL is the subexpression that reads the contact's main number, the
// one the contact page lists first, inside the statement that already reads the
// contact. It passes the same field masks as the contact's number list does:
// a reader who may not see a contact's phone numbers gets NULL.
func homePhoneSQL(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	phone := `(SELECT pp.phone FROM contact_phone pp
		WHERE pp.contact_id = r.id AND pp.archived_at IS NULL` + contactaddress.ReachablePhoneOrder + ` LIMIT 1)`
	phone, err := auth.MaskedExpressionSQL(ctx, tx, contactEntity, fieldPhone, "r", phone, arg)
	if err != nil {
		return "", err
	}
	return auth.MaskedExpressionSQL(ctx, tx, contactEntity, contactPhonesField, "r", phone, arg)
}

// employerCountrySQL is the subquery that reads the country of the contact's
// current employer. It shares the employer gates and row scope of every other
// contact read, and the company's field mask. A reader who may not see the
// employer gets NULL, so the contact's own country is all they see.
func employerCountrySQL(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	from, visible, err := currentEmployerFrom(ctx, "rel.contact_id = r.id", arg)
	if err != nil || !visible {
		return "NULL", err
	}
	country, err := auth.MaskedColumnSQL(ctx, tx, companyEntity, "address_country", "company", "address_country", arg)
	if err != nil {
		return "", err
	}
	return "(SELECT nullif(btrim(" + country + "), '')" + from + ")", nil
}
