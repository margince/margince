// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The meetings an SDR has booked for the next two weeks. The count on the
// summary and the list behind it read one predicate, so the pages hold the
// counted meetings and no others.

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/weekly"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	opt "github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// sqlNoRecord is a join condition no linked record meets.
const sqlNoRecord = "false"

// upcomingDays is how many calendar days the upcoming count covers, today
// included.
const upcomingDays = 14

// upcomingWindow runs from at to midnight at the start of the fourteenth day
// after today, in the reporting zone.
func upcomingWindow(ctx context.Context, tx pgx.Tx, at time.Time) (reportsapi.SdrUpcomingWindow, error) {
	name, err := identity.TimezoneAppliedTx(ctx, tx)
	if err != nil {
		return reportsapi.SdrUpcomingWindow{}, err
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return reportsapi.SdrUpcomingWindow{}, err
	}
	day := at.In(zone)
	end := time.Date(day.Year(), day.Month(), day.Day()+upcomingDays, 0, 0, 0, 0, zone)
	return reportsapi.SdrUpcomingWindow{StartAt: at, EndAt: end.UTC(), Timezone: name}, nil
}

// upcomingMeetingSQL is the filter, over activity alias a, of an open customer
// meeting credited to the scope. It has not happened by the window's start and
// starts before its end.
func upcomingMeetingSQL(ctx context.Context, tx pgx.Tx, requested RequestedScope, window reportsapi.SdrUpcomingWindow, b *reportingBindings) (string, error) {
	_, credited, err := analyticsPopulationExpression(ctx, tx, requested, "credit.id", b.arg, unownedIsExcluded)
	if err != nil {
		return "", err
	}
	population := sqlUnnarrowed
	if credited != "" {
		population = "EXISTS (SELECT 1 FROM " + storekit.MeetingCreditedSeatsSQL("a") + " WHERE " + credited + ")"
	}
	visible, err := auth.ActivityContentClause(ctx, "a", b.arg)
	if err != nil {
		return "", err
	}
	fieldScope, _, err := reportingFieldScope(ctx, tx, string(recordTypeActivity), "a", reportingMeetingFields(), b)
	if err != nil {
		return "", err
	}
	upcoming, err := activities.UpcomingMeetingClause(ctx, window.StartAt, b.arg)
	if err != nil {
		return "", err
	}
	return `a.kind='meeting' AND a.created_at<=` + b.add(window.StartAt) + ` AND ` + upcoming + ` AND ` + occurredday.BeforeSQL("a", b.add(window.EndAt)) + `
 AND ` + population + ` AND ` + orUnnarrowed(visible) + ` AND ` + fieldScope, nil
}

// ListSdrUpcomingMeetings implements GET /analytics/sdr-summary/meetings.
func (h sdrSummaryHandlers) ListSdrUpcomingMeetings(w http.ResponseWriter, r *http.Request, params reportsapi.ListSdrUpcomingMeetingsParams) {
	requested := RequestedScope{ID: (*ids.UUID)(params.ScopeId)}
	if params.ScopeKind != nil {
		requested.Kind = string(*params.ScopeKind)
	}
	limit, after, err := sdrPageDials("sdr_meetings", params.Limit, params.Cursor)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := reportsapi.SdrUpcomingMeetingPage{Rows: []reportsapi.SdrUpcomingMeeting{}}
	ctx := r.Context()
	err = h.db.Tx(ctx, func(tx pgx.Tx) error {
		out.AsOf = h.now().UTC()
		resolved, err := ResolveAnalyticsScope(ctx, tx, requested)
		if err != nil {
			return err
		}
		allowed, err := mayReadIndividualWork(ctx, tx, resolved)
		if err != nil {
			return err
		}
		if !allowed {
			return apperrors.ErrPermissionDenied
		}
		if !weekly.MayReadMeetings(ctx) {
			return apperrors.ErrPermissionDenied
		}
		if out.Window, err = requestedWindow(ctx, tx, params.WindowStart, params.WindowEnd, after != nil, out.AsOf); err != nil {
			return err
		}
		out.Rows, out.NextCursor, err = readUpcomingMeetingPage(ctx, tx, requested, out.Window, after, limit)
		return err
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// requestedWindow is the window a page is read in: the summary's, when the
// request names it, so every page holds the population the summary counted.
// A named window must be one a summary could declare: it starts no later than
// now and ends where its start says. A cursor is only read inside one.
func requestedWindow(ctx context.Context, tx pgx.Tx, start, end *time.Time, paging bool, at time.Time) (reportsapi.SdrUpcomingWindow, error) {
	if start == nil && end == nil {
		if paging {
			return reportsapi.SdrUpcomingWindow{}, httperr.Validation("window_start", "required", "Send the window the first page was read in with its cursor.")
		}
		return upcomingWindow(ctx, tx, at)
	}
	if start == nil || end == nil || start.After(at) {
		return reportsapi.SdrUpcomingWindow{}, httperr.Validation("window_start", "invalid", "Send the summary's upcoming window, start and end, as it was given.")
	}
	window, err := upcomingWindow(ctx, tx, start.UTC())
	if err != nil {
		return window, err
	}
	if !window.EndAt.Equal(*end) {
		return window, httperr.Validation("window_end", "invalid", "Send the summary's upcoming window, start and end, as it was given.")
	}
	return window, nil
}

// sdrPageDials reads the page size and cursor every SDR summary list takes.
func sdrPageDials(scope string, requested *int, cursor *string) (int, *storekit.Cursor, error) {
	limit := sdrHandoffPageDefault
	if requested != nil {
		limit = *requested
	}
	if limit < 1 || limit > sdrHandoffPageMax {
		return 0, nil, httperr.Validation("limit", "out_of_range", fmt.Sprintf("Ask for 1 to %d rows a page.", sdrHandoffPageMax))
	}
	if cursor == nil || *cursor == "" {
		return limit, nil, nil
	}
	position, err := storekit.DecodeCursor(scope, *cursor)
	if err != nil {
		return 0, nil, err
	}
	return limit, &position, nil
}

// readUpcomingMeetingPage reads one page of the meetings readUpcomingMeetings
// counts, soonest first. Each names the first linked customer record the seat
// may read, by that record's own row scope and name mask.
func readUpcomingMeetingPage(ctx context.Context, tx pgx.Tx, requested RequestedScope, window reportsapi.SdrUpcomingWindow, after *storekit.Cursor, limit int) ([]reportsapi.SdrUpcomingMeeting, *string, error) {
	var b reportingBindings
	where, err := upcomingMeetingSQL(ctx, tx, requested, window, &b)
	if err != nil {
		return nil, nil, err
	}
	record, err := meetingRecordSQL(ctx, tx, &b)
	if err != nil {
		return nil, nil, err
	}
	page := ""
	if after != nil {
		page = " AND (a.occurred_at,a.id)>(" + b.add(after.CreatedAt) + "," + b.add(after.ID) + ")"
	}
	query := `SELECT a.id,a.occurred_at,a.occurred_precision,COALESCE(a.subject,''),rec.kind,rec.id,rec.label
 FROM activity a LEFT JOIN LATERAL (` + record + `) rec ON true
 WHERE ` + where + page + ` ORDER BY a.occurred_at,a.id LIMIT ` + b.add(limit+1)
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return nil, nil, err
	}
	out, err := pgx.CollectRows(rows, scanUpcomingMeeting)
	if err != nil || len(out) <= limit {
		return out, nil, err
	}
	out = out[:limit]
	last := out[limit-1]
	next, err := storekit.EncodeCursor("sdr_meetings", last.StartsAt, ids.UUID(last.Id))
	if err != nil {
		return nil, nil, err
	}
	return out, &next, nil
}

// meetingRecordSQL picks, for the meeting under alias a, the first linked lead,
// contact or company the seat may read by name, in that order. A kind the seat
// holds no read grant for is never picked, so the row degrades to restricted.
func meetingRecordSQL(ctx context.Context, tx pgx.Tx, b *reportingBindings) (string, error) {
	leadVisible, contactVisible, companyVisible := sqlNoRecord, sqlNoRecord, sqlNoRecord
	var err error
	if auth.ReadGranted(ctx, string(recordTypeLead)) {
		if leadVisible, err = subjectVisibleSQL(ctx, tx, string(recordTypeLead), "l", leadNameFields, b); err != nil {
			return "", err
		}
	}
	if auth.ReadGranted(ctx, tableContact) {
		if contactVisible, err = subjectVisibleSQL(ctx, tx, tableContact, "c", []string{fieldFullName}, b); err != nil {
			return "", err
		}
	}
	if auth.ReadGranted(ctx, tableCompany) {
		if companyVisible, err = subjectVisibleSQL(ctx, tx, tableCompany, "co", []string{companyDisplayName}, b); err != nil {
			return "", err
		}
	}
	label, err := leadLabelSQL(ctx, tx, b, "''")
	if err != nil {
		return "", err
	}
	return `SELECT CASE WHEN l.id IS NOT NULL THEN 'lead' WHEN c.id IS NOT NULL THEN 'contact' ELSE 'company' END AS kind,
 COALESCE(l.id,c.id,co.id) AS id,
 CASE WHEN l.id IS NOT NULL THEN ` + label + ` WHEN c.id IS NOT NULL THEN c.full_name ELSE co.display_name END AS label
 FROM activity_link al
 LEFT JOIN lead l ON l.id=al.lead_id AND ` + leadVisible + `
 LEFT JOIN contact c ON c.id=al.contact_id AND ` + contactVisible + `
 LEFT JOIN company co ON co.id=al.company_id AND ` + companyVisible + `
 WHERE al.activity_id=a.id AND COALESCE(l.id,c.id,co.id) IS NOT NULL
 ORDER BY (l.id IS NULL),(c.id IS NULL),COALESCE(l.id,c.id,co.id) LIMIT 1`, nil
}

func scanUpcomingMeeting(row pgx.CollectableRow) (reportsapi.SdrUpcomingMeeting, error) {
	var out reportsapi.SdrUpcomingMeeting
	var kind, label *string
	var record *ids.UUID
	var precision string
	if err := row.Scan(&out.Id, &out.StartsAt, &precision, &out.Title, &kind, &record, &label); err != nil {
		return out, err
	}
	out.StartsPrecision = reportsapi.SdrUpcomingMeetingStartsPrecision(precision)
	out.Restricted = kind == nil || record == nil
	if !out.Restricted {
		out.Record = &reportsapi.SdrMeetingRecord{Type: reportsapi.SdrMeetingRecordType(*kind), Id: *ptrUUID(*record), Label: opt.OrEmpty(label)}
	}
	return out, nil
}
