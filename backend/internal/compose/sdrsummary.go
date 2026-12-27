// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What an SDR is waiting on: handoffs that somebody else must decide, the ones
// sent back to them, and the meetings they have booked. The results are
// reporting metrics in the sdr preset, so this reads only what no metric does.

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/weekly"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	sdrHandoffPageDefault = 10
	sdrHandoffPageMax     = 50
)

// handoffCycleSQL joins each handoff to the event that began its state at as_of,
// under the alias cycle: its newest event by then. cycle.to_status is the state
// the answer counts, so a handoff accepted after as_of still waited at it. A
// resubmission writes a new submitted event, so a handoff sent back and
// submitted again waits from that event. It is credited to that event's
// submitter. A handoff with no event by as_of has no row.
func handoffCycleSQL(b *reportingBindings, at time.Time) string {
	return `FROM sdr_handoff h
 JOIN LATERAL (SELECT e.occurred_at,e.submitter_id_at_change,e.to_status,e.reason_id FROM sdr_handoff_event e
 WHERE e.handoff_id=h.id AND e.occurred_at<=` + b.add(at) + ` -- occurred_at raw: a handoff event's instant, not an activity day
 ORDER BY e.occurred_at DESC,e.id DESC LIMIT 1) cycle ON true
 LEFT JOIN app_user r ON r.id=h.assigned_to`
}

type sdrSummaryHandlers struct {
	db      *database.DB
	now     func() time.Time
	targets sdrTeamTargets
	// memberRows is how many member rows the team review reads and returns.
	memberRows int
}

func newSdrSummaryHandlers(db *database.DB, now func() time.Time) sdrSummaryHandlers {
	return sdrSummaryHandlers{db: db, now: now, memberRows: sdrTeamMemberRows}
}

// withTargets lets the team review hold members against their own targets.
// Without it the review reads no target at all.
func (h sdrSummaryHandlers) withTargets(targets sdrTeamTargets) sdrSummaryHandlers {
	h.targets = targets
	return h
}

// GetSdrSummary implements GET /analytics/sdr-summary.
func (h sdrSummaryHandlers) GetSdrSummary(w http.ResponseWriter, r *http.Request, params reportsapi.GetSdrSummaryParams) {
	requested := RequestedScope{ID: (*ids.UUID)(params.ScopeId)}
	if params.ScopeKind != nil {
		requested.Kind = string(*params.ScopeKind)
	}
	at, err := sdrAnswerInstant(h.now(), params.AsOf)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	ctx := r.Context()
	var out reportsapi.SdrSummary
	// One snapshot, so the counts and the seats the floor checks are read at one instant.
	err = h.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		var err error
		out, err = readSdrSummary(ctx, tx, requested, at)
		return err
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListSdrWaitingHandoffs implements GET /analytics/sdr-summary/handoffs.
func (h sdrSummaryHandlers) ListSdrWaitingHandoffs(w http.ResponseWriter, r *http.Request, params reportsapi.ListSdrWaitingHandoffsParams) {
	requested := RequestedScope{ID: (*ids.UUID)(params.ScopeId)}
	if params.ScopeKind != nil {
		requested.Kind = string(*params.ScopeKind)
	}
	limit, after, err := sdrPageDials("sdr_waiting_handoffs", params.Limit, params.Cursor)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	at, err := sdrAnswerInstant(h.now(), params.AsOf)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	status := contacts.HandoffSubmitted
	if params.State != nil && *params.State == reportsapi.ListSdrWaitingHandoffsParamsStateReturned {
		status = contacts.HandoffRecycled
	}
	out := reportsapi.SdrWaitingHandoffPage{Rows: []reportsapi.SdrWaitingHandoff{}}
	ctx := r.Context()
	// One snapshot, so the rows and the seats the floor checks are read at one instant.
	err = h.db.TxIsolated(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		var err error
		out.AsOf = at
		out.Rows, out.NextCursor, err = readWaitingHandoffs(ctx, tx, requested, handoffPage{status: status, at: out.AsOf, after: after, limit: limit})
		if err != nil {
			return err
		}
		return requireFlooredHandoffs(ctx, tx, requested, at)
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func readSdrSummary(ctx context.Context, tx pgx.Tx, requested RequestedScope, at time.Time) (reportsapi.SdrSummary, error) {
	out := reportsapi.SdrSummary{AsOf: at, Workflow: reportsapi.SdrSummaryWorkflowQualification}
	resolved, err := ResolveAnalyticsScope(ctx, tx, requested)
	if err != nil {
		return out, err
	}
	out.Scope = scopeToWire(resolved)
	template, err := reporting.FrameworkTemplate(ctx, tx)
	if err != nil {
		return out, err
	}
	if template == commonapi.ReportingFrameworkInputTemplateSdr {
		out.Workflow = reportsapi.SdrSummaryWorkflowHandoff
	}
	// While the switch is off, the seats behind each count meet the floor.
	allowed, err := individualPerformance(ctx, tx)
	if err != nil {
		return out, err
	}
	var contributors [][]ids.UUID
	// Each count answers to its own grant, the rule the team review keeps.
	switch {
	case out.Workflow != reportsapi.SdrSummaryWorkflowHandoff:
	case !mayReadHandoffs(ctx):
		withheld := true
		out.HandoffsWithheld = &withheld
	default:
		totals, err := readHandoffTotals(ctx, tx, requested, at)
		if err != nil {
			return out, err
		}
		out.Handoffs = &totals
		if !allowed {
			seats, err := readWaitingSubmitters(ctx, tx, requested, at)
			if err != nil {
				return out, err
			}
			contributors = append(contributors, seats...)
		}
	}
	if contributors, err = readSdrUpcoming(ctx, tx, requested, at, &out, contributors); err != nil {
		return out, err
	}
	if allowed {
		return out, nil
	}
	if err := requireOneSnapshot(ctx, tx); err != nil {
		return out, err
	}
	return out, requireFlooredTotals(ctx, tx, resolved, contributors)
}

// readSdrUpcoming puts the upcoming meetings on the summary when the reader may
// read meetings, and adds the seats credited with them to contributors.
func readSdrUpcoming(ctx context.Context, tx pgx.Tx, requested RequestedScope, at time.Time, out *reportsapi.SdrSummary, contributors [][]ids.UUID) ([][]ids.UUID, error) {
	if !weekly.MayReadMeetings(ctx) {
		return contributors, nil
	}
	window, err := upcomingWindow(ctx, tx, at)
	if err != nil {
		return contributors, err
	}
	upcoming, seats, err := readUpcomingMeetings(ctx, tx, requested, window)
	if err != nil {
		return contributors, err
	}
	out.UpcomingMeetings, out.UpcomingWindow = &upcoming, &window
	return append(contributors, seats), nil
}

// requireFlooredHandoffs holds the handoff rows to the floor the summary holds
// their counts to, so a list cannot show what the total refuses.
func requireFlooredHandoffs(ctx context.Context, tx pgx.Tx, requested RequestedScope, at time.Time) error {
	allowed, err := individualPerformance(ctx, tx)
	if err != nil || allowed {
		return err
	}
	if err := requireOneSnapshot(ctx, tx); err != nil {
		return err
	}
	resolved, err := ResolveAnalyticsScope(ctx, tx, requested)
	if err != nil {
		return err
	}
	seats, err := readWaitingSubmitters(ctx, tx, requested, at)
	if err != nil {
		return err
	}
	return requireFlooredTotals(ctx, tx, resolved, seats)
}

// readHandoffTotals counts the scope's open handoffs in one statement.
func readHandoffTotals(ctx context.Context, tx pgx.Tx, requested RequestedScope, at time.Time) (reportsapi.SdrHandoffTotals, error) {
	var b reportingBindings
	_, population, err := analyticsPopulationExpression(ctx, tx, requested, "cycle.submitter_id_at_change", b.arg, unownedIsExcluded)
	if err != nil {
		return reportsapi.SdrHandoffTotals{}, err
	}
	waiting := "cycle.to_status=" + b.add(contacts.HandoffSubmitted)
	query := `SELECT count(*) FILTER (WHERE ` + waiting + `),
 count(*) FILTER (WHERE ` + waiting + ` AND h.assigned_to IS NULL),
 count(*) FILTER (WHERE ` + waiting + ` AND h.assigned_to IS NOT NULL AND NOT (` + identity.LiveMemberSQL("r") + `)),
 count(*) FILTER (WHERE cycle.to_status=` + b.add(contacts.HandoffRecycled) + `),
 min(cycle.occurred_at) FILTER (WHERE ` + waiting + `)
 ` + handoffCycleSQL(&b, at) + `
 WHERE cycle.to_status IN (` + b.add(contacts.HandoffSubmitted) + `,` + b.add(contacts.HandoffRecycled) + `) AND ` + orUnnarrowed(population)
	var out reportsapi.SdrHandoffTotals
	err = tx.QueryRow(ctx, query, b.values...).Scan(&out.Waiting, &out.Unassigned, &out.Blocked, &out.Returned, &out.OldestWaitingSince)
	return out, err
}

// readUpcomingMeetings counts the meetings listUpcomingMeetings lists, by the
// one predicate both read, and names the seats credited with them.
func readUpcomingMeetings(ctx context.Context, tx pgx.Tx, requested RequestedScope, window reportsapi.SdrUpcomingWindow) (int, []ids.UUID, error) {
	var b reportingBindings
	where, err := upcomingMeetingSQL(ctx, tx, requested, window, &b)
	if err != nil {
		return 0, nil, err
	}
	var count int
	var seats []ids.UUID
	err = tx.QueryRow(ctx, `SELECT count(DISTINCT a.id),COALESCE(array_remove(array_agg(DISTINCT credit.id),NULL),'{}')
 FROM activity a LEFT JOIN LATERAL `+storekit.MeetingCreditedSeatsSQL("a")+` ON true WHERE `+where, b.values...).Scan(&count, &seats)
	return count, seats, err
}

// handoffPage is one page of open handoffs in one status: submitted and
// waiting on a recipient, or recycled and waiting on the submitter.
type handoffPage struct {
	status string
	at     time.Time
	after  *storekit.Cursor
	limit  int
}

// readWaitingHandoffs reads one page of open handoffs, oldest wait first.
// The prospect's name is read under the prospect's own row scope and field
// mask, so a prospect the seat may not read comes back restricted.
func readWaitingHandoffs(ctx context.Context, tx pgx.Tx, requested RequestedScope, p handoffPage) ([]reportsapi.SdrWaitingHandoff, *string, error) {
	at, after, limit := p.at, p.after, p.limit
	if err := auth.Require(ctx, contacts.HandoffObject, principal.ActionRead); err != nil {
		return nil, nil, err
	}
	var b reportingBindings
	_, population, err := analyticsPopulationExpression(ctx, tx, requested, "cycle.submitter_id_at_change", b.arg, unownedIsExcluded)
	if err != nil {
		return nil, nil, err
	}
	leadVisible, err := subjectVisibleSQL(ctx, tx, string(recordTypeLead), "l", leadNameFields, &b)
	if err != nil {
		return nil, nil, err
	}
	contactVisible, err := subjectVisibleSQL(ctx, tx, tableContact, "c", []string{fieldFullName}, &b)
	if err != nil {
		return nil, nil, err
	}
	page := ""
	if after != nil {
		page = " AND (cycle.occurred_at,h.id)>(" + b.add(after.CreatedAt) + "," + b.add(after.ID) + ")"
	}
	label, err := leadLabelSQL(ctx, tx, &b, "''")
	if err != nil {
		return nil, nil, err
	}
	subject := "CASE WHEN h.lead_id IS NOT NULL AND " + leadVisible + " THEN 'lead' WHEN h.contact_id IS NOT NULL AND " + contactVisible + " THEN 'contact' END"
	query := `SELECT h.id,cycle.occurred_at,cycle.submitter_id_at_change,
 (SELECT count(*) FROM sdr_handoff_event s WHERE s.handoff_id=h.id AND s.to_status=` + b.add(contacts.HandoffSubmitted) + `
   AND s.occurred_at<=` + b.add(at) + `)>1,
 sv.kind,CASE sv.kind WHEN 'lead' THEN l.id WHEN 'contact' THEN c.id END,
 CASE sv.kind WHEN 'lead' THEN ` + label + ` WHEN 'contact' THEN c.full_name ELSE '' END,
 h.assigned_to,COALESCE(r.display_name,''),COALESCE(` + identity.LiveMemberSQL("r") + `,false),reason.label
 ` + handoffCycleSQL(&b, at) + `
 LEFT JOIN lead l ON l.id=h.lead_id LEFT JOIN contact c ON c.id=h.contact_id
 LEFT JOIN sdr_handoff_reason reason ON reason.id=cycle.reason_id AND cycle.to_status=` + b.add(contacts.HandoffRecycled) + `
 CROSS JOIN LATERAL (SELECT ` + subject + ` AS kind) sv
 WHERE cycle.to_status=` + b.add(p.status) + ` AND ` + orUnnarrowed(population) + page + `
 ORDER BY cycle.occurred_at,h.id LIMIT ` + b.add(limit+1)
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return nil, nil, err
	}
	out, err := pgx.CollectRows(rows, scanWaitingHandoff)
	if err != nil {
		return nil, nil, err
	}
	if err := withoutColleagueSubmitters(ctx, tx, out); err != nil {
		return nil, nil, err
	}
	if len(out) <= limit {
		return out, nil, nil
	}
	out = out[:limit]
	last := out[limit-1]
	next, err := storekit.EncodeCursor("sdr_waiting_handoffs", last.WaitingSince, ids.UUID(last.Id))
	if err != nil {
		return nil, nil, err
	}
	return out, &next, nil
}

// withoutColleagueSubmitters drops who submitted each row while the
// installation shows no individual performance, unless it was the reader.
// Counted by submitter, a team's list would rebuild each colleague's figure.
func withoutColleagueSubmitters(ctx context.Context, tx pgx.Tx, rows []reportsapi.SdrWaitingHandoff) error {
	allowed, err := individualPerformance(ctx, tx)
	if err != nil || allowed {
		return err
	}
	own, err := auth.OwnSeat(ctx)
	if err != nil {
		return err
	}
	for index := range rows {
		if submitter := rows[index].SubmitterId; submitter != nil && ids.UUID(*submitter) != own {
			rows[index].SubmitterId = nil
		}
	}
	return nil
}

// leadNameFields are the columns leadLabelSQL reads, so the label is built only
// from fields whose mask was checked.
var leadNameFields = []string{fieldFullName, companyNameField}

// subjectVisibleSQL is whether this seat may read the prospect under alias by
// name. It checks the row scope and the mask on each column the label reads.
func subjectVisibleSQL(ctx context.Context, tx pgx.Tx, table, alias string, nameFields []string, b *reportingBindings) (string, error) {
	rowScope, err := auth.ScopeClauseFor(ctx, table, alias, b.arg)
	if err != nil {
		return "", err
	}
	fieldScope, _, err := reportingFieldScope(ctx, tx, table, alias, nameFields, b)
	if err != nil {
		return "", err
	}
	return "(" + orUnnarrowed(rowScope) + " AND " + fieldScope + ")", nil
}

func scanWaitingHandoff(row pgx.CollectableRow) (reportsapi.SdrWaitingHandoff, error) {
	var out reportsapi.SdrWaitingHandoff
	var submitter, subjectID, recipient *ids.UUID
	var subjectType *string
	var label, recipientLabel string
	var active bool
	if err := row.Scan(&out.Id, &out.WaitingSince, &submitter, &out.Resubmitted, &subjectType, &subjectID, &label, &recipient, &recipientLabel, &active, &out.Reason); err != nil {
		return out, err
	}
	if submitter != nil {
		out.SubmitterId = ptrUUID(*submitter)
	}
	out.Restricted = subjectType == nil || subjectID == nil
	if !out.Restricted {
		out.Subject = &reportsapi.SdrHandoffSubject{Type: reportsapi.SdrHandoffSubjectType(*subjectType), Id: *ptrUUID(*subjectID), Label: label}
	}
	if recipient != nil {
		out.Recipient = &reportsapi.SdrHandoffRecipient{Id: *ptrUUID(*recipient), Label: recipientLabel, Active: active}
	}
	return out, nil
}

// sdrAsOfWindow is how far back an SDR read may be pinned. The recipient,
// team membership and meeting status keep no history. An older instant would
// read them as they stand now while claiming to be that moment.
const sdrAsOfWindow = 15 * time.Minute

// sdrAnswerInstant is the instant an SDR read answers at: the one asked for, or
// now. A summary and the rows beside it then describe one moment. A future
// instant is refused, since nothing has happened by then to count. So is one
// older than sdrAsOfWindow.
func sdrAnswerInstant(now time.Time, asked *time.Time) (time.Time, error) {
	at := now.UTC()
	if asked == nil {
		return at, nil
	}
	if asked.After(at) {
		return time.Time{}, httperr.Validation("as_of", "future", "choose an instant no later than now")
	}
	if at.Sub(*asked) > sdrAsOfWindow {
		return time.Time{}, httperr.Validation("as_of", "too_old",
			"choose an instant within the last 15 minutes, or omit as_of to count now")
	}
	return asked.UTC(), nil
}
