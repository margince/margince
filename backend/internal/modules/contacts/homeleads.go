// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The open leads Home lists for one reader: the leads they own, and the
// unassigned leads whose first reply is overdue. Every seat that may
// take a lead sees those. One statement over the lead table, plus the one that
// snapshots the mail seats the open-task rule reads.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// homeLeadRows bounds the unassigned arm, which is the only one that grows with
// the team and not with the reader. The owned arm is never cut.
const homeLeadRows = 500

// HomeLead is one open lead as Home draws it.
type HomeLead struct {
	ID      ids.UUID
	Version int64
	Name    string
	Company *string
	Status  string
	Score   int
	OwnerID *ids.UUID
	// Source is the channel the lead arrived by, Origin the label of its origin.
	Source    string
	Origin    *string
	CreatedAt time.Time
	HasEmail  bool
	HasPhone  bool
	// OwesReply says the lead wrote in and nobody has answered. Deadline and
	// SLAState are the reply clock, set only then.
	OwesReply bool
	Deadline  *time.Time
	SLAState  *crmcontracts.LeadSlaState
	// LastInboundAt and LastOutboundAt are the newest message each way.
	LastInboundAt  *time.Time
	LastOutboundAt *time.Time
	// NextTaskSubject and NextTaskDueAt describe the earliest open task.
	NextTaskSubject *string
	NextTaskDueAt   *time.Time
	NextTaskHasTime bool
	// ContactIDs are the contacts that hold this lead's address.
	ContactIDs []ids.UUID
}

// HomeLeadsTx lists the leads Home shows the reader, under the reader's own
// row scope. now is the instant the reply clock is judged at.
func (s *Store) HomeLeadsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) ([]HomeLead, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); err != nil {
		return nil, err
	}
	ctx = withPinnedSLANow(ctx, now)
	policy, err := loadLeadSLAPolicy(ctx, tx, config.Bound(ctx))
	if err != nil {
		return nil, err
	}
	ctx, err = withLeadTaskIdentities(ctx, tx)
	if err != nil {
		return nil, err
	}
	args := []any{reader}
	arg := func(v any) int { args = append(args, v); return len(args) }
	work, err := leadTaskWorkSQL(ctx, arg)
	if err != nil {
		return nil, err
	}
	scope, err := auth.ScopeClauseFor(ctx, leadEntity, "", arg)
	if err != nil {
		return nil, err
	}
	where := "TRUE"
	if scope != "" {
		where = "(" + scope + ")"
	}
	query := `SELECT id, version,
			COALESCE(NULLIF(btrim(full_name), ''), NULLIF(company_name, ''), email, ''), NULLIF(company_name, ''),
			status, score, owner_id, source, ` + leadOriginLabelSQL + `, created_at,
			COALESCE(email, '') <> '', COALESCE(phone, '') <> '',
			` + leadOwesAReplySQL + `, routed_at, first_response_at,
			` + homeLeadMailAtSQL("inbound") + `, ` + homeLeadMailAtSQL("outbound") + `,
			` + leadTaskSummarySQL(work) + `,
			ARRAY(SELECT ce.contact_id FROM contact_email ce
			       WHERE ce.email = lead.email AND ce.archived_at IS NULL)
		FROM lead
		WHERE ` + where + ` AND ` + homeLeadWhere(policy, auth.Allows(ctx, leadEntity, principal.ActionUpdate), arg) + `
		ORDER BY id`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read the leads Home lists: %w", err)
	}
	defer rows.Close()
	var out []HomeLead
	for rows.Next() {
		l, err := scanHomeLead(rows, policy, now, systemtext.Locale(ctx))
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// homeLeadWhere is the open lead the reader owns, or the unassigned one whose
// reply is overdue when the reader may take it. $1 is the reader. The
// unassigned arm keeps the oldest homeLeadRows deadlines.
func homeLeadWhere(policy leadSLAPolicy, mayTake bool, arg func(any) int) string {
	const open = `archived_at IS NULL AND merged_into_id IS NULL AND status IN ('new', 'contacted', 'engaged')`
	pool := "FALSE"
	if policy.enabled && mayTake {
		start := "COALESCE(routed_at, created_at)"
		pool = fmt.Sprintf(`(owner_id IS NULL AND id IN (SELECT id FROM lead WHERE `+open+` AND owner_id IS NULL AND %s
			AND `+start+` + $%d * interval '1 minute' < $%d ORDER BY `+start+`, id LIMIT %d))`,
			leadOwesAReplySQL, arg(policy.targetMinutes()), arg(policy.asOf), homeLeadRows)
	}
	return `(` + open + ` AND (owner_id = $1 OR ` + pool + `))`
}

// homeLeadMailAtSQL is the newest mail of one direction the reader's audience
// may see on the lead.
func homeLeadMailAtSQL(direction string) string {
	return `(SELECT max(a.occurred_at) FROM activity_link l JOIN activity a ON a.id = l.activity_id
	   WHERE l.lead_id = lead.id AND a.kind = 'email' AND a.direction = '` + direction + `'
	     AND a.archived_at IS NULL AND a.restricted_at IS NULL` + auth.AudienceWorkspaceOnly("a") + `)`
}

func scanHomeLead(rows pgx.Rows, policy leadSLAPolicy, now time.Time, reader textlang.Lang) (HomeLead, error) {
	var l HomeLead
	var routedAt, firstResponseAt *time.Time
	var openTasks int
	var nextTask []byte
	var dueAt *time.Time
	if err := rows.Scan(&l.ID, &l.Version, &l.Name, &l.Company, &l.Status, &l.Score, &l.OwnerID, &l.Source, &l.Origin, &l.CreatedAt,
		&l.HasEmail, &l.HasPhone, &l.OwesReply, &routedAt, &firstResponseAt, &l.LastInboundAt, &l.LastOutboundAt,
		pgtype.CompositeFields{&openTasks, &nextTask, &dueAt}, &l.ContactIDs); err != nil {
		return l, err
	}
	if l.OwesReply {
		l.Deadline, l.SLAState = leadSLAFields(now, policy, routedAt, l.CreatedAt, firstResponseAt, nil)
	}
	var task crmcontracts.Lead
	task.NextTaskDueAt = dueAt
	if err := nameNextTask(&task, nextTask, reader); err != nil {
		return l, err
	}
	l.NextTaskSubject, l.NextTaskDueAt = task.NextTaskSubject, dueAt
	l.NextTaskHasTime = task.NextTaskDueHasTime != nil && *task.NextTaskDueHasTime
	return l, nil
}
