// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// A function rather than a var: the created-from projection is gated by the
// reader's own activity grant and audience. Both need the context and a
// placeholder. The projection is named: a bare `src.id` subselect reaches the
// caller as `id`. The list's `ORDER BY "id"` is then ambiguous.
func contactColumns(ctx context.Context, tx pgx.Tx, id ids.ContactID, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "contact") || !auth.ReadGranted(ctx, "activity") {
		return contactListColumns(ctx, arg)
	}
	need := "SELECT created_from_activity_id FROM contact WHERE id=$1 AND created_from_activity_id IS NOT NULL"
	scope, err := auth.ActivityContentAmong(ctx, tx, "src", need, []any{id}, arg)
	if err != nil {
		return "", err
	}
	source := sourceProjection(scope)
	return contactColumnsWith(ctx, arg, source)
}

// contactListColumns leaves the source column to attachContactCreatedFrom.
// A page sorted by next task gates activities in a CTE already. The source
// column's own gate would be a second copy.
func contactListColumns(ctx context.Context, arg func(any) int) (string, error) {
	return contactColumnsWith(ctx, arg, "NULL::uuid")
}

func contactColumnsWith(ctx context.Context, arg func(any) int, source string) (string, error) {
	lastActivity, err := contactLastActivitySQL(ctx, arg)
	if err != nil {
		return "", err
	}
	return `id, full_name, first_name, last_name, title, owner_id, visibility,
	address_line1, address_line2, address_city, address_region, address_postal_code, address_country,
	` + addressCountriesSQL("contact") + `,
	merged_into_id, converted_from_lead_id, source, captured_by,
	source_system, source_author_id, source_author_name,
	` + sourceAuthorSeatNameSQL("contact") + `,
	version, created_at, updated_at, archived_at, ` + lastActivity + `, legal_hold, relationship_mark, greeting_register, salutation,
	` + impersonationWarningColumns + `,
	` + source + ` AS created_from_activity_id`, nil
}

// createdFromSQL is the source column a reader may see. It reads null to a
// reader without the activity read grant or outside the record's audience,
// rather than refusing the contact. An id would say the record exists.
func createdFromSQL(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "activity") {
		return `NULL::uuid`, nil
	}
	audience, err := auth.ActivityContentClause(ctx, "src", arg)
	if err != nil {
		return "", err
	}
	return sourceProjection(audience), nil
}

func sourceProjection(audience string) string {
	return `(SELECT src.id FROM activity src
	  WHERE src.id = contact.created_from_activity_id
	    AND src.archived_at IS NULL AND ` + audience + `)`
}

// The shared clock remains safe for every reader. A held business message can
// move only the reading of a member who can open that message.
func contactLastActivitySQL(ctx context.Context, arg func(any) int) (string, error) {
	const shared = "contact.last_activity_at"
	if !auth.ReadGranted(ctx, "activity") {
		return shared, nil
	}
	readable, err := auth.ActivityMessageContentClause(ctx, "chat", arg)
	if err != nil {
		return "", err
	}
	return `greatest(` + shared + `, (
		SELECT max(chat.occurred_at)
		FROM activity_link filing
		JOIN activity chat ON chat.id = filing.activity_id
		WHERE filing.contact_id = contact.id AND chat.kind = 'message'
			AND chat.archived_at IS NULL AND chat.audience <> 'workspace'
			AND EXISTS (
				SELECT 1 FROM capture_import ci JOIN capture_connection seat ON seat.id = ci.connection_id
				WHERE ci.activity_id = chat.id AND seat.user_id IS NULL
					AND seat.provider IN ('telegram_business', 'whatsapp', 'zalo_oa')
			)
			AND ` + relstrength.LastActivityCountsSQL("chat", "now()") + `
			AND (` + readable + `)
	))`, nil
}

// attachContactCreatedFrom fills the source record of a page of contacts, with
// the gate createdFromSQL gives the single read, in one statement for the page.
func attachContactCreatedFrom(ctx context.Context, tx pgx.Tx, contacts []commonapi.Contact) error {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return err
	}
	if len(contacts) == 0 || !auth.ReadGranted(ctx, "activity") {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactIDs := make([]ids.UUID, len(contacts))
	for i, c := range contacts {
		contactIDs[i] = ids.UUID(c.Id)
	}
	pageIDs := arg(contactIDs)
	source, err := createdFromSQL(ctx, arg)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT contact.id, `+source+` FROM contact WHERE contact.id = ANY($`+fmt.Sprint(pageIDs)+`::uuid[])`, args...)
	if err != nil {
		return fmt.Errorf("read the contacts' source records: %w", err)
	}
	defer rows.Close()
	found := make(map[openapi_types.UUID]*ids.UUID, len(contacts))
	for rows.Next() {
		var id ids.UUID
		var from *ids.UUID
		if err := rows.Scan(&id, &from); err != nil {
			return err
		}
		found[openapi_types.UUID(id)] = from
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range contacts {
		contacts[i].CreatedFromActivityId = (*openapi_types.UUID)(found[contacts[i].Id])
	}
	return nil
}
