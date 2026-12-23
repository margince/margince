// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// Which direction went last on an account, and when, answered for a SET of
// companies in one statement. The page's last-touch section is this over a set
// of one; the ranked queue asks it for every company a page names, so a row and
// the account it opens cannot disagree about who wrote last.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// LastTouch is when the account last wrote to us and when we last wrote to it.
// Nil on either side means it never happened; a withheld answer is a refusal
// from LastTouchFor, never a zero in its map.
type LastTouch struct {
	InboundAt  *time.Time
	OutboundAt *time.Time
	// The precisions of the rows behind InboundAt and OutboundAt: "day" when
	// that row names only a date, empty when there is no row.
	InboundPrecision, OutboundPrecision string
	// Contact is the newest exchange of any direction that counts as contact
	// (relstrength.InteractionCountsSQL): a note is not contact, and neither is
	// a meeting called off. Nil when there was none.
	Contact *LastContact
}

// LastContact names the activity behind LastTouch.Contact, so a reader can
// point at the same row the date came from.
type LastContact struct {
	At         time.Time
	Kind       string
	ActivityID ids.ActivityID
	// Precision is "day" when At is only a date's anchor.
	Precision string
}

// lastTouchCompanyAlias is the company alias LastTouchFor's statement and its
// company row scope share.
const lastTouchCompanyAlias = "co"

// LastTouchFor answers the pair that replaced the header's 0-100 score
// (AC-company-2, ADR-0079 arc) for every company in the set the caller may
// read. A company the caller may not read, or one that is archived, is absent;
// a caller who may not read activity is refused outright.
//
// Two timestamps rather than one "last touch", because which side wrote last
// IS the question: an account we mailed a fortnight ago with no reply and one
// that wrote to us this morning have the same last-touch date and opposite
// meanings.
//
// It walks the links the timeline does, through the timeline predicate's set
// form, so the header can never disagree with the list under it. It carries the
// caller's activity row scope, so a rep sees the last message THEY may read
// rather than the account's true last one.
// A message that has not happened yet (occurredday.BegunSQL) is neither side's
// last word: a scheduled send must not hide the real last one.
func LastTouchFor(
	ctx context.Context, tx pgx.Tx, companyIDs []ids.CompanyID, now time.Time, opts AssembleOptions,
) (map[ids.CompanyID]LastTouch, error) {
	out := make(map[ids.CompanyID]LastTouch, len(companyIDs))
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var permitted []ids.UUID
	if len(companyIDs) == 1 {
		var err error
		if permitted, err = activities.CompanyReadableActivities(ctx, tx, companyIDs[0]); err != nil {
			return nil, err
		}
	}
	query, args, err := lastTouchQuery(ctx, companyIDs, now, opts, permitted)
	if err != nil {
		return nil, err
	}
	if len(companyIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanLastTouches(rows, out)
}

// lastTouchActivityColumns are the activity columns the walk's predicates read.
// They are named because activity gains custom-field columns at runtime, so a
// whole-row projection would break every cached plan (gates/runtimeddlwholerow).
// A predicate that reads another column fails the lasttouch tests at once.
const lastTouchActivityColumns = "id, archived_at, assignee_id, audience, bulk_mail_attested, calendar_method, call_outcome," +
	" captured_by, counterparty_email, direction, forwarded_to_self, internal_mail_authorization, kind, meeting_status," +
	" hidden_at, occurred_at, occurred_precision, origin, restricted_at, sender_is_machine, sent_by_colleague," +
	" source_activity_id, source_system"

// lastTouchQuery builds LastTouchFor's statement and its arguments, under the
// caller's row scope. permitted is the set lastTouchGate describes.
func lastTouchQuery(ctx context.Context, companyIDs []ids.CompanyID, now time.Time, opts AssembleOptions, permitted []ids.UUID) (string, []any, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return "", nil, err
	}
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return "", nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wantedPos := arg(companyIDs)
	visible, err := scopeClause(ctx, "company", lastTouchCompanyAlias, arg)
	if err != nil {
		return "", nil, err
	}
	scope, readable, err := lastTouchGate(ctx, permitted, arg)
	if err != nil {
		return "", nil, err
	}
	// The walk starts from the accounts and is aggregated once. Its cost is the
	// page's own activity, not how far back a quiet account's last message is.
	// The LIMIT keeps one keyed row lookup per reached activity. A plain join
	// could be planned the other way round and reread all of reach each time.
	touched := "FROM reach CROSS JOIN LATERAL (SELECT " + lastTouchActivityColumns + " FROM activity WHERE id = reach.activity_id LIMIT 1) a WHERE a.archived_at IS NULL" +
		" AND " + auth.ContentReadableMember("a.id", "readable_activity") + auth.ReaderlessAudience(ctx, "a")
	if scope != "" {
		touched += " AND " + scope
	}
	touched += opts.projectScope(arg) + opts.partyScope(arg)
	nowAt := fmt.Sprintf("$%d", arg(now))
	touched += " AND " + occurredday.HappenedSQL("a", nowAt)
	roster, err := employeeRoster(ctx, arg)
	if err != nil {
		return "", nil, err
	}
	// The direction clocks are the roll-up of the employees' own clocks, by the
	// contact page's rules: an employee wrote it, or it reached one. Activity
	// filed on the account alone moves only the last contact, and an inbound row
	// no employee can be shown to have written moves neither.
	theirs := employeeSQL(relstrength.TheyWroteSQL("emp.contact_id", "a"))
	return fmt.Sprintf(`
		WITH reach AS MATERIALIZED (`+activities.CompanyReachedActivities(wantedPos)+`),
		readable_activity AS MATERIALIZED (%[11]s), roster AS MATERIALIZED (%[12]s), touched AS (
		  SELECT reach.company_id, a.id, a.occurred_at, a.occurred_precision, a.kind,
		         %[7]s AS they_wrote, %[5]s AND %[8]s AS we_wrote,
		         %[6]s AS is_interaction
		  %[2]s
		), clocks AS (
		  SELECT company_id,
		         max(occurred_at) FILTER (WHERE they_wrote) AS inbound_at,
		         max(occurred_at) FILTER (WHERE we_wrote) AS outbound_at,
		         %[9]s AS inbound_precision,
		         %[10]s AS outbound_precision
		  FROM touched GROUP BY company_id
		), last_contact AS (
		  SELECT DISTINCT ON (company_id) company_id, id, occurred_at, occurred_precision, kind
		  FROM touched WHERE is_interaction
		  ORDER BY company_id, occurred_at DESC, id DESC
		)
		SELECT %[1]s.id, clocks.inbound_at, clocks.outbound_at,
		       coalesce(clocks.inbound_precision, ''), coalesce(clocks.outbound_precision, ''),
		       lc.id, lc.occurred_at, lc.kind, coalesce(lc.occurred_precision, '')
		FROM company %[1]s
		LEFT JOIN clocks ON clocks.company_id = %[1]s.id
		LEFT JOIN last_contact lc ON lc.company_id = %[1]s.id
		WHERE %[1]s.id = ANY($%[3]d) AND %[1]s.archived_at IS NULL AND (%[4]s)`,
		lastTouchCompanyAlias, touched, wantedPos, visible,
		relstrength.DirectionClockSQL("a", nowAt), relstrength.ExchangeSQL("a", nowAt, theirs),
		relstrength.HeardFromSQL("a", nowAt, theirs),
		employeeSQL(relstrength.WeWroteSQL("a")+" AND "+employeeReachedSQL),
		occurredday.LatestPrecisionSQL("", "they_wrote"), occurredday.LatestPrecisionSQL("", "we_wrote"), readable, roster), args, nil
}

// lastTouchGate returns the discover test on the activity row and the query for
// the reached activities the caller may read. A permitted set already passed
// both gates, so it needs no test on the row. Nil keeps both gates in SQL.
//
// These dates drive one reader's follow-up, so a message counts when this
// reader may open it, as on the contact page. One they may only discover
// moves no date.
func lastTouchGate(ctx context.Context, permitted []ids.UUID, arg func(any) int) (scope, readable string, err error) {
	if permitted != nil {
		return "", fmt.Sprintf("SELECT unnest($%d::uuid[]) AS id", arg(permitted)), nil
	}
	if scope, err = auth.ActivityDiscoverClause(ctx, "a", arg); err != nil {
		return "", "", err
	}
	readable, err = auth.ContentReadableActivitiesSQL(ctx, "SELECT r.activity_id FROM reach r", arg)
	return scope, readable, err
}

// scanLastTouches reads LastTouchFor's rows into out, one company each.
func scanLastTouches(rows pgx.Rows, out map[ids.CompanyID]LastTouch) (map[ids.CompanyID]LastTouch, error) {
	defer rows.Close()
	for rows.Next() {
		var companyID ids.CompanyID
		var touch LastTouch
		var contactID *ids.ActivityID
		var contactAt *time.Time
		var contactKind *string
		var contactPrecision string
		if err := rows.Scan(&companyID, &touch.InboundAt, &touch.OutboundAt,
			&touch.InboundPrecision, &touch.OutboundPrecision,
			&contactID, &contactAt, &contactKind, &contactPrecision); err != nil {
			return nil, err
		}
		if contactID != nil && contactAt != nil && contactKind != nil {
			touch.Contact = &LastContact{At: *contactAt, Kind: *contactKind, ActivityID: *contactID, Precision: contactPrecision}
		}
		out[companyID] = touch
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// employeeRoster is the employees this caller may read for each company the
// walk reaches, built once per company so no activity row rebuilds it. A
// caller refused it reads no employee, so a hidden one moves no clock.
func employeeRoster(ctx context.Context, arg func(any) int) (string, error) {
	roster, err := contacts.CompanyRosterSQL(ctx, "rc.company_id", arg)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return `SELECT NULL::uuid AS company_id, NULL::uuid AS contact_id WHERE false`, nil
	}
	if err != nil {
		return "", err
	}
	return `SELECT rc.company_id, emp.contact_id FROM (SELECT DISTINCT company_id FROM reach) rc
		CROSS JOIN LATERAL (` + roster + `) emp`, nil
}

// employeeSQL admits a row when the predicate holds for one employee of the
// row's company in the roster CTE.
func employeeSQL(predicate string) string {
	return `EXISTS (SELECT 1 FROM roster emp WHERE emp.company_id = reach.company_id AND ` + predicate + `)`
}

// employeeReachedSQL is the contact page's reach for emp.contact_id: the
// activity is linked to them, or they are on it.
const employeeReachedSQL = `(EXISTS (SELECT 1 FROM activity_link el WHERE el.activity_id = a.id AND el.contact_id = emp.contact_id)
		    OR EXISTS (SELECT 1 FROM activity_participant ep WHERE ep.activity_id = a.id AND ep.contact_id = emp.contact_id))`

// QueueLastTouches fills out when the caller closes the page batch.
func QueueLastTouches(ctx context.Context, batch *pgx.Batch, want []ids.CompanyID, now time.Time, out map[ids.CompanyID]LastTouch) error {
	query, args, err := lastTouchQuery(ctx, want, now, AssembleOptions{}, nil)
	if err != nil {
		return err
	}
	batch.Queue(query, args...).Query(func(rows pgx.Rows) error {
		_, err := scanLastTouches(rows, out)
		return err
	})
	return nil
}
