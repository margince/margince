// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// The right to work on a task's records follows the task. While an open task
// is assigned to a member, that member may change the records it is linked to.
// That is no more than the member who handed it over can change now.
//
// The activities module stores the giver on the link, in work_given_by.
// Every check asks for the giver's own right again. A giver who loses it ends
// the assignee's right at once. The database clears the stamp when the task is
// completed, reopened, archived or reassigned, or its assignee stops being live.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// taskLinkColumns names the activity_link column that points at each record
// type a task can be filed under.
var taskLinkColumns = map[string]string{
	tableContact: contactIDColumn,
	tableCompany: companyIDColumn,
	tableDeal:    dealIDColumn,
	tableLead:    leadIDColumn,
	tableProject: projectIDColumn,
}

// MemberPrincipals loads the live members' principals, leaving out any member
// who is not live.
type MemberPrincipals func(ctx context.Context, tx pgx.Tx, users []ids.UUID) (map[ids.UUID]principal.Principal, error)

var memberPrincipals atomic.Pointer[MemberPrincipals]

type taskWorkKey struct{}

// ownerClearField is how a field edit's Clear list names the owner, on every
// record type a task can be filed under.
const ownerClearField = "owner_id"

// ContentEdit marks a field edit as work on a record's content, which an open
// task may carry, unless the edit sets or clears the owner. Everything else
// keeps to the caller's standing authority. Changing the owner, archiving,
// merging, restoring and sharing decide who holds the record. A task gives its
// assignee the work on it and no say over that. An owner edit shadows any
// admission the context already carries, so a reused context cannot keep it.
func ContentEdit(ctx context.Context, setsOwner bool, clears []string) context.Context {
	if setsOwner || slices.Contains(clears, ownerClearField) {
		return context.WithValue(ctx, taskWorkKey{}, false)
	}
	return contentWrite(ctx)
}

func contentWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, taskWorkKey{}, true)
}

func taskWorkAdmitted(ctx context.Context) bool {
	admitted, _ := ctx.Value(taskWorkKey{}).(bool)
	return admitted
}

// maxWorkGivers bounds how many distinct givers one check asks about. Past it
// the check denies, because a predicate that grows with every giver would
// slow every write for a caller holding many handed-over tasks.
var maxWorkGivers = 50

// UseWorkGivers binds how a task giver's current authority is read. Without it
// no task grants anything, because a giver cannot be asked.
func UseWorkGivers(load MemberPrincipals) { memberPrincipals.Store(&load) }

// workGivers are the live principals of the members who handed the caller an
// open task, which is whose right the caller may use.
type workGivers struct {
	caller principal.Principal
	givers map[ids.UUID]principal.Principal
}

// loadWorkGivers reads who gave the caller the open tasks linked to the named
// rows of table, and asks for each giver's authority now. The loader holds the
// authorization lock, so a change to a giver's seat, roles or teams either waits
// for this transaction or is already seen. A giver who is not a live human with
// a full seat is left out, and so is every giver past the cap.
func loadWorkGivers(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, rowIDs []ids.UUID) (workGivers, error) {
	if len(rowIDs) == 0 {
		return workGivers{caller: p}, nil
	}
	return readWorkGivers(ctx, tx, p, table, func(column string, arg func(any) int) string {
		return fmt.Sprintf("tgl.%s = ANY($%d)", column, arg(rowIDs))
	})
}

// loadEveryWorkGiver is loadWorkGivers over every row of table, for a clause
// rendered before its statement knows which rows it reads.
func loadEveryWorkGiver(ctx context.Context, tx pgx.Tx, p principal.Principal, table string) (workGivers, error) {
	return readWorkGivers(ctx, tx, p, table, func(column string, _ func(any) int) string {
		return everyLinkedRow(column)
	})
}

func everyLinkedRow(column string) string { return "tgl." + column + " IS NOT NULL" }

// handedTaskColumn is the activity_link column that points at table, and
// whether a task can pass this caller a right over it at all.
func handedTaskColumn(p principal.Principal, table string) (string, bool) {
	column, linked := taskLinkColumns[table]
	return column, linked && memberPrincipals.Load() != nil && p.SeatType != principal.SeatRead && !p.UserID.IsZero()
}

func readWorkGivers(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, linkedRows func(column string, arg func(any) int) string) (workGivers, error) {
	none := workGivers{caller: p}
	load := memberPrincipals.Load()
	column, handed := handedTaskColumn(p, table)
	if load == nil || !handed {
		return none, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	query := fmt.Sprintf(`SELECT DISTINCT tgl.work_given_by %s LIMIT $%d`,
		handedTaskLinksSQL(p, linkedRows(column, arg), arg), arg(maxWorkGivers+1))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return none, fmt.Errorf("auth: reading who gave the caller their tasks: %w", err)
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return none, fmt.Errorf("auth: reading who gave the caller their tasks: %w", err)
	}
	if len(users) == 0 {
		return none, nil
	}
	if len(users) > maxWorkGivers {
		slog.WarnContext(ctx, "auth: too many task givers for one check; task rights deny", "table", table, "limit", maxWorkGivers)
		return none, nil
	}
	live, err := (*load)(ctx, tx, users)
	if err != nil {
		return none, err
	}
	return workGivers{caller: p, givers: live}, nil
}

// handedTaskLinksSQL is the links, aliased tgl, that a colleague stamped on an
// open task assigned to the caller, narrowed by linked.
func handedTaskLinksSQL(p principal.Principal, linked string, arg func(any) int) string {
	return fmt.Sprintf(`FROM activity_link tgl JOIN activity tga ON tga.id = tgl.activity_id
		 WHERE tgl.work_given_by IS NOT NULL AND %s AND %s`,
		linked, openAssignedTaskSQL("tga", memberIdentitySQL(arg(p.UserID))))
}

// HandedTaskSQL holds when the caller has an open task, handed over by a
// colleague, linked to some row of table. Where it is false, WithAttachTaskWork
// finds no giver. So a statement can ask it alongside its own rows and load the
// givers only when it holds.
func HandedTaskSQL(ctx context.Context, table string, arg func(any) int) (string, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return "", err
	}
	column, handed := handedTaskColumn(p, table)
	if !handed {
		return sqlNoRow, nil
	}
	return "EXISTS (SELECT 1 " + handedTaskLinksSQL(p, everyLinkedRow(column), arg) + ")", nil
}

// openAssignedTaskSQL holds for an open, unarchived task assigned to one of the
// members the assignees query names.
func openAssignedTaskSQL(alias, assignees string) string {
	return fmt.Sprintf(`%[1]s.kind = 'task' AND NOT %[1]s.is_done AND %[1]s.archived_at IS NULL AND %[1]s.assignee_id IN (%[2]s)`,
		alias, assignees)
}

// giverAuthority is what a giver may change under their own authority. Their
// seat must write, their role must update the record type, and the row must be
// theirs by owner, team or share. A right held through a task is left out, so a
// task never passes on what another task gave.
func giverAuthority(g principal.Principal, table, alias string, arg func(any) int) string {
	if g.Type != principal.PrincipalHuman || !g.SeatType.CanMutate() || !g.Permissions.Allows(table, principal.ActionUpdate) {
		return sqlNoRow
	}
	if Unbounded(g) {
		return truePredicate
	}
	return writeAuthorityPredicateAs(g, table, alias, arg)
}

// taskReach selects which of a giver's rights an open task passes on. One is
// the right to edit the row, the other the narrower right to add to it.
type taskReach bool

const (
	reachEdit   taskReach = false
	reachAttach taskReach = true
)

func (r taskReach) authority(g principal.Principal, table, alias string, arg func(any) int) string {
	if r == reachAttach {
		return giverAttachAuthority(g, table, alias, arg)
	}
	return giverAuthority(g, table, alias, arg)
}

// giverAttachAuthority is giverAuthority for adding to the row, as
// EnsureAttachTarget asks it. The giver must also see the row without a
// read-only share. So a contact kept private to its owner passes on only
// through a write share.
func giverAttachAuthority(g principal.Principal, table, alias string, arg func(any) int) string {
	own := giverAuthority(g, table, alias, arg)
	if own == sqlNoRow || UnboundedFor(g, table) {
		return own
	}
	return "(" + own + " AND " + predicateFor(g, table, arg, withCapturePrivacy, asClassified, writeShare)(alias) + ")"
}

// stampedTaskSQL holds for the row aliased alias when an open task assigned to
// the caller carries a stamp on it, whoever the giver is. It is FALSE where no
// task can reach, so a page no task touches reads as before.
func stampedTaskSQL(p principal.Principal, table, alias string, arg func(any) int) string {
	column, linked := taskLinkColumns[table]
	if !linked || p.SeatType == principal.SeatRead || p.UserID.IsZero() {
		return sqlNoRow
	}
	return "EXISTS (SELECT 1 " + handedTaskLinksSQL(p, fmt.Sprintf("tgl.%s = %s.id", column, alias), arg) + ")"
}

// reaches is whether any loaded giver could pass on a right over table.
func (w workGivers) reaches(table string) bool {
	_, linked := taskLinkColumns[table]
	if !linked {
		return false
	}
	for _, g := range w.givers {
		if giverAuthority(g, table, table, func(any) int { return 0 }) != sqlNoRow {
			return true
		}
	}
	return false
}

// arm holds when the caller has an open task whose giver holds reach over the
// row aliased alias. It is empty when no such task can exist for the record
// type.
func (w workGivers) arm(table, alias string, arg func(any) int, reach taskReach) string {
	column, linked := taskLinkColumns[table]
	if !linked || len(w.givers) == 0 {
		return ""
	}
	order := make([]ids.UUID, 0, len(w.givers))
	for id := range w.givers {
		order = append(order, id)
	}
	slices.SortFunc(order, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) })
	var parts []string
	for _, id := range order {
		if own := reach.authority(w.givers[id], table, alias, arg); own != sqlNoRow {
			parts = append(parts, fmt.Sprintf(`(tgl.work_given_by = $%d AND %s)`, arg(id), own))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf(`EXISTS (
		   SELECT 1 FROM activity_link tgl JOIN activity tga ON tga.id = tgl.activity_id
		   WHERE tgl.%[1]s = %[2]s.id AND %[3]s AND (%[4]s))`,
		column, alias, openAssignedTaskSQL("tga", memberIdentitySQL(arg(w.caller.UserID))), strings.Join(parts, " OR "))
}

// withTaskWork adds the right an open task brings to a clause over the named
// rows of table. reach says which of the giver's rights the task passes on.
func withTaskWork(ctx context.Context, tx pgx.Tx, p principal.Principal, table, standing string, rowIDs []ids.UUID, arg func(any) int, reach taskReach) (string, error) {
	givers, err := loadWorkGivers(ctx, tx, p, table, rowIDs)
	if err != nil {
		return "", err
	}
	if arm := givers.arm(table, table, arg, reach); arm != "" {
		return "(" + standing + " OR " + arm + ")", nil
	}
	return standing, nil
}

// TaskLinkGiverClause answers, for one activity_link row aliased alias, whether
// the caller may change the record it points at now. A task's giver is asked
// this when the task changes hands, and the answer decides which links are
// stamped with them.
func TaskLinkGiverClause(ctx context.Context, alias string, arg func(any) int) (string, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return "", err
	}
	return linkTargetWritableBy(p, alias, arg, giverAuthority), nil
}
