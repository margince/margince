// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The workspace roster reads (A52 sharing needs a subject picker + name
// resolution): flat, row-scoped member/team lists, active seats by default.
// Keyset-paginated like every other list surface (storekit.EncodeCursor/
// DecodeCursor + ClampLimit) — the roster can grow past one page, unlike
// ListRecordGrants. The q filter and the unfiltered read are two fixed,
// explicitly parameterized query strings (never a concatenated WHERE) so
// no request-shaped input reaches the SQL as anything but a bind value.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ListUsersInput narrows and pages the roster; Q is a case-insensitive
// match over display_name/email (nil or empty = the whole roster).
type ListUsersInput struct {
	Q      *string
	Cursor *string
	Limit  *int
	// IncludeInactive ASKS to widen the roster to deactivated and suspended
	// members. It is a request and not an authorization: ListUsers honors it
	// only for a caller the user_admin grant admits, and serves everyone else
	// the active-only roster the share and assignee pickers read.
	//
	// The role keys and team memberships that ride the same widened view are
	// not a field here at all. They follow the same grant, decided in the same
	// place, because two ways to spell one authorization decision is how the
	// two come to disagree.
	IncludeInactive bool
	// IncludeInvited retains the deprecated roster option for older clients.
	IncludeInvited bool
	// Actor is the human asking, when one is. The management view carries each
	// member's allowed actions for a human caller only, because every member
	// verb is a human-session endpoint.
	Actor *Identity
}

type userRow struct {
	ID          ids.UUID
	Email       string
	DisplayName string
	Status      string
	IsAgent     bool
	SeatType    principal.SeatType
	// Roles are the member's assigned system role keys. NIL means the read did
	// not ask for them; EMPTY means it did and the member holds none. Keeping
	// those apart is what stops a caller that forgot the flag from reporting
	// "holds no role" — a false statement about someone's privileges — and it
	// is why the SQL returns NULL rather than '{}' on the unread path.
	Roles []string
	// TeamIDs are the live teams this user belongs to. NIL and EMPTY carry the
	// same distinction as Roles: not read, versus read and in no team. An
	// archived team is absent — every reader of team_membership joins a live
	// team, so a membership of an archived one resolves nothing and must not
	// read as one that does.
	TeamIDs []ids.UUID
	// LastActiveAt is nil when the read did not ask, the caller may not see it,
	// or the member never signed in.
	LastActiveAt *time.Time
	CreatedAt    time.Time
	// Usage says why a member is not unused; Unused is its negation.
	Usage memberUsage
	// InviteMailState is nil unless the read asked and an invitation was mailed.
	InviteMailState *string
	UpdatedAt       time.Time
	MergedFrom      []identityapi.SeatName
	// ServiceExtension names the extension unit a service member serves; nil
	// for every other seat.
	ServiceExtension *string
	// Assignable is whether the caller may name this member as an automation's
	// owner. That owner must lie inside the caller's write scope. Nil when unasked.
	Assignable *bool
	// CanOwnRecords is whether the seat may own records at all: the check a
	// record's owner change runs, the same for every caller.
	CanOwnRecords *bool
	// ConnectedMailboxes counts live capture connections; nil when not read.
	ConnectedMailboxes *int
	// AvatarKey is where the member's picture bytes live, nil when they have none.
	AvatarKey *string
}

// roleKeys aggregates the member's assigned role keys, sorted so a member
// holding more than one reads the same way on every request. Only an admin's
// response carries them, and the picker reads every other member makes would
// throw them away, so $1 gates the lookup: the ELSE arm makes the whole
// aggregate unevaluated work the row never does. It correlates to the UNALIASED
// app_user of the enclosing SELECT — every userColumns query spells it that
// way; an alias there would silently break the correlation.
const roleKeys = `CASE WHEN $1::boolean THEN
	  (SELECT COALESCE(array_agg(r.key ORDER BY r.key), '{}')
	     FROM role_assignment ra JOIN role r ON r.id = ra.role_id
	     WHERE ra.user_id = app_user.id)
	  ELSE NULL::text[] END`

// teamIDs aggregates the live teams the user belongs to, gated by the same $1
// as roleKeys and correlated to the UNALIASED app_user the same way. It joins
// `team` rather than reading team_membership alone: an archived team resolves
// no scope and no share, so listing it here would show an admin a membership
// that grants nothing and offer them a remove that changes nothing.
const teamIDs = `CASE WHEN $1::boolean THEN
	  (SELECT COALESCE(array_agg(tm.team_id ORDER BY t.name), '{}')
	     FROM team_membership tm JOIN team t ON t.id = tm.team_id
	     WHERE tm.user_id = app_user.id AND t.archived_at IS NULL)
	  ELSE NULL::uuid[] END`

// lastActive is gated by the same $1 as roleKeys. app_user.last_active_at holds
// what the session reaper deleted; greatest ignores either side being NULL.
const lastActive = `CASE WHEN $1::boolean THEN
	  greatest(app_user.last_active_at,
	    (SELECT max(s.last_seen_at) FROM session s WHERE s.user_id = app_user.id))
	  ELSE NULL::timestamptz END`

var userColumns = `id, email, display_name, status, is_agent, seat_type, ` +
	roleKeys + `, ` + teamIDs + `, ` + lastActive + `, created_at, service_extension, updated_at, ` + mergedAccounts + `, ` + memberUsageColumns("app_user") +
	`, ` + inviteMailState + `, avatar_object_key`

// $1 is the "read role keys?" flag on every user query below, so the aggregate
// stays inside ONE fixed query string instead of two the caller picks between.
// The untaken CASE arm's subquery is not EXECUTED (EXPLAIN ANALYZE with the
// flag bound false shows no SubPlan running), so a non-admin page pays no
// per-row role lookup — it still carries the arm in its plan. NULL (not read)
// is deliberately not '{}' (read, holds none) — see userRow.Roles.
var listUsersQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE ` + LiveMemberSQL("") + `
	  AND ($2::timestamptz IS NULL OR (created_at, id) > ($2, $3))
	ORDER BY created_at, id
	LIMIT $4`

// memberMatchesQ is the roster search over $2: name or email, with the
// diacritics folded on both sides, so "Thắng" finds "Thang" and the reverse.
const memberMatchesQ = `(f_unaccent(display_name) ILIKE f_unaccent($2) OR f_unaccent(email) ILIKE f_unaccent($2))`

var listUsersFilteredQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE ` + LiveMemberSQL("") + `
	  AND ` + memberMatchesQ + `
	  AND ($3::timestamptz IS NULL OR (created_at, id) > ($3, $4))
	ORDER BY created_at, id
	LIMIT $5`

// The live members plus the invited seats. See ListUsersInput.IncludeInvited.
var listUsersInvitedQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE ` + ActivatableMemberSQL("") + `
	  AND ($2::timestamptz IS NULL OR (created_at, id) > ($2, $3))
	ORDER BY created_at, id
	LIMIT $4`

var listUsersInvitedFilteredQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE ` + ActivatableMemberSQL("") + `
	  AND ` + memberMatchesQ + `
	  AND ($3::timestamptz IS NULL OR (created_at, id) > ($3, $4))
	ORDER BY created_at, id
	LIMIT $5`

// The admin management roster: every non-archived member regardless of status,
// so a deactivated member is visible to reactivate.
var listUsersAllQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE archived_at IS NULL AND removed_at IS NULL
	  AND ($2::timestamptz IS NULL OR (created_at, id) > ($2, $3))
	ORDER BY created_at, id
	LIMIT $4`

var listUsersAllFilteredQuery = `
	SELECT ` + userColumns + `
	FROM app_user
	WHERE archived_at IS NULL AND removed_at IS NULL
	  AND ` + memberMatchesQ + `
	  AND ($3::timestamptz IS NULL OR (created_at, id) > ($3, $4))
	ORDER BY created_at, id
	LIMIT $5`

func scanUser(r pgx.Row) (userRow, error) {
	var u userRow
	err := r.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Status, &u.IsAgent, &u.SeatType,
		&u.Roles, &u.TeamIDs, &u.LastActiveAt, &u.CreatedAt, &u.ServiceExtension, &u.UpdatedAt, &u.MergedFrom, &u.Usage.PasswordSet, &u.Usage.SignedIn, &u.Usage.ProviderLinked,
		&u.InviteMailState, &u.AvatarKey)
	return u, err
}

var getUserQuery = `SELECT ` + userColumns + ` FROM app_user
	WHERE id = $2 AND archived_at IS NULL AND removed_at IS NULL`

// GetUser reads one member by id regardless of status — the read every member
// administration write returns after a mutation, so it always asks for the role
// keys. ErrNotFound when absent or archived.
//
// Gated on user_admin because of what it discloses, not because of who calls
// it: it serves role keys, team memberships and a deactivated seat's status
// unconditionally, which is the management view. The handlers that call it
// admit on the same grant first; this is the check that survives the next
// caller, who will not remember to.
//
// ANY verb on that object, not read specifically, because this is the tail of
// every member-administration write and the verbs are grantable apart. A role
// carrying user_admin.delete without user_admin.read may deactivate a seat, so
// demanding read here would commit the deactivation and then answer 403 — the
// account changed and the response says it did not.
func (s *Service) GetUser(ctx context.Context, actor Identity, userID ids.UserID) (userRow, error) {
	if err := auth.RequireAny(ctx, objectUserAdmin,
		principal.ActionRead, principal.ActionCreate,
		principal.ActionUpdate, principal.ActionDelete); err != nil {
		return userRow{}, err
	}
	var u userRow
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		u, err = readMemberTx(ctx, tx, s.rbac, actor, userID)
		return err
	})
	return u, err
}

// ListUsers returns one keyset page of the installation's members, optionally
// filtered by in.Q. Active seats only, unless the caller may administer members
// and asked for the rest.
//
// TWO decisions, both taken here rather than by the caller. Membership is the
// boundary on the roster itself: everybody who works here may see who else
// does, because a share or assignee picker that only some seats could read
// would be a broken feature rather than a narrower one. The user_admin grant is
// the boundary on the MANAGEMENT view — role keys, team memberships, and seats
// that are no longer active — because that view says who can do what, which is
// an administrator's answer.
//
// A grant and not the literal admin role, so an installation that delegates
// member administration gets the view that goes with it.
func (s *Service) ListUsers(ctx context.Context, in ListUsersInput) (RosterPage, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return RosterPage{}, err
	}
	mayManage := auth.Allows(ctx, objectUserAdmin, principal.ActionRead)
	plain, filtered := listUsersQuery, listUsersFilteredQuery
	switch {
	case mayManage && in.IncludeInactive:
		plain, filtered = listUsersAllQuery, listUsersAllFilteredQuery
	case in.IncludeInvited:
		plain, filtered = listUsersInvitedQuery, listUsersInvitedFilteredQuery
	}
	rows, page, err := listRosterPage(ctx, s.db, in.Q, in.Cursor, in.Limit, rosterQuery[userRow]{
		scope:     "users",
		plain:     plain,
		filtered:  filtered,
		leadArgs:  []any{mayManage},
		scan:      scanUser,
		cursorKey: func(u userRow) (time.Time, ids.UUID) { return u.CreatedAt, u.ID },
	})
	if err == nil {
		err = s.markAssignable(ctx, rows)
	}
	if err != nil || !mayManage || in.Actor == nil {
		withholdActivity(ctx, nil, rows, nil)
		return RosterPage{Users: rows, Page: page, Management: mayManage}, err
	}
	var actions map[ids.UUID]memberOffer
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		grants, err := loadGrantsFor(ctx, tx, s.rbac, rowIDs(rows))
		if err != nil {
			return err
		}
		withholdActivity(ctx, in.Actor, rows, grants)
		if err := s.markConnectedMailboxesTx(ctx, tx, rows); err != nil {
			return err
		}
		actions, err = s.allowedMemberActions(ctx, tx, *in.Actor, rows, grants)
		return err
	})
	return RosterPage{Users: rows, Page: page, Management: true, Actions: actions}, err
}

// withholdActivity clears last-active wherever the caller could not list the member's sessions:
// no human caller, no user_admin read, or a target beyond ListUserSessions' ceiling.
func withholdActivity(ctx context.Context, actor *Identity, rows []userRow, grants map[ids.UUID]seatGrants) {
	mayList := actor != nil && auth.Allows(ctx, objectUserAdmin, principal.ActionRead)
	for i := range rows {
		if !mayList || callerOutranks(*actor, grants[rows[i].ID], reachDenial) != nil {
			rows[i].LastActiveAt = nil
		}
	}
}

// RosterPage is one roster read: the rows, the keyset position, and WHICH VIEW
// the service served.
//
// Management rides along because the wire mapping has to agree with the SQL,
// and the caller cannot re-derive the answer reliably. The HTTP handler asks
// through a human Identity, which an agent request does not carry, so an agent
// holding its granting human's user_admin read got the widened rows and the
// narrow mapping — inactive seats disclosed, role keys stripped, neither view
// whole. One decision, taken where the query is chosen, and reported.
type RosterPage struct {
	Users []userRow
	Page  storekit.Page
	// Management is true when this page is the administration view: it carries
	// role keys, team memberships, and seats that are no longer active.
	Management bool
	// Actions are the verbs the caller would be admitted to on each member, nil
	// when the page is not the management view or nobody human asked.
	Actions map[ids.UUID]memberOffer
}

// ListTeamsInput narrows and pages the team list; Q is a case-insensitive
// match over the team name (nil or empty = every team). IncludeArchived adds
// the archived teams, which only a team administrator may list.
type ListTeamsInput struct {
	Q               *string
	Cursor          *string
	Limit           *int
	IncludeArchived bool
}

type teamRow struct {
	ID          ids.UUID
	Name        string
	MemberCount int
	CreatedAt   time.Time
	ArchivedAt  *time.Time
}

// teamMemberCountSQL counts a team's active and invited human seats, so the count
// agrees with the Members page. Suspended and deactivated seats never count.
// It reads the team as `t`.
var teamMemberCountSQL = `(SELECT count(*) FROM team_membership tm
	   JOIN app_user u ON u.id = tm.user_id AND ` + TeamSeatSQL("u") + `
	  WHERE tm.team_id = t.id)`

var teamColumns = `t.id, t.name, ` + teamMemberCountSQL + ` AS member_count, t.created_at, t.archived_at`

var listTeamsQuery = `
	SELECT ` + teamColumns + `
	FROM team t
	WHERE ($1::boolean OR t.archived_at IS NULL)
	  AND ($2::timestamptz IS NULL OR (t.created_at, t.id) > ($2, $3))
	ORDER BY t.created_at, t.id
	LIMIT $4`

var listTeamsFilteredQuery = `
	SELECT ` + teamColumns + `
	FROM team t
	WHERE ($1::boolean OR t.archived_at IS NULL) AND f_unaccent(t.name) ILIKE f_unaccent($2)
	  AND ($3::timestamptz IS NULL OR (t.created_at, t.id) > ($3, $4))
	ORDER BY t.created_at, t.id
	LIMIT $5`

func scanTeam(r pgx.Row) (teamRow, error) {
	var tm teamRow
	err := r.Scan(&tm.ID, &tm.Name, &tm.MemberCount, &tm.CreatedAt, &tm.ArchivedAt)
	return tm, err
}

// ListTeams returns one keyset page of the installation's teams, with each
// team's active-and-invited membership count, optionally filtered by in.Q.
// Archived teams are listed only when asked for, so an admin can restore one.
//
// No workspace predicate anywhere in it: ADR-0091 §8 phase D has taken the
// tenant column off team and, with this slice, off app_user too. The member
// count is the installation's, which is the only count there is.
func (s *Service) ListTeams(ctx context.Context, in ListTeamsInput) ([]teamRow, storekit.Page, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return nil, storekit.Page{}, err
	}
	if in.IncludeArchived {
		if err := auth.Require(ctx, objectTeamAdmin, principal.ActionRead); err != nil {
			return nil, storekit.Page{}, err
		}
	}
	return listRosterPage(ctx, s.db, in.Q, in.Cursor, in.Limit, rosterQuery[teamRow]{
		scope:     "teams",
		plain:     listTeamsQuery,
		filtered:  listTeamsFilteredQuery,
		leadArgs:  []any{in.IncludeArchived},
		scan:      scanTeam,
		cursorKey: func(tm teamRow) (time.Time, ids.UUID) { return tm.CreatedAt, tm.ID },
	})
}

// rosterCursor is the decoded keyset position both roster lists page from: the
// house (created_at, id) tuple, nil when the caller sent no cursor — the
// `::timestamptz IS NULL` branch then matches every row. Its bind NUMBER differs
// per list (the user queries spend $1 on the role-key flag), which is exactly
// why this says which branch rather than which parameter.
type rosterCursor struct {
	createdAt *time.Time
	id        *ids.UUID
}

func decodeRosterCursor(scope string, token *string) (rosterCursor, error) {
	if token == nil || *token == "" {
		return rosterCursor{}, nil
	}
	c, err := storekit.DecodeCursor(scope, *token)
	if err != nil {
		return rosterCursor{}, err
	}
	createdAt, id := c.CreatedAt, c.ID
	return rosterCursor{createdAt: &createdAt, id: &id}, nil
}

// rosterQuery bundles the per-row-type plumbing listRosterPage needs so the
// shared pager takes one spec instead of four positional callbacks: the two
// fixed query strings (unfiltered + q-filtered), the row scanner, and the
// keyset-cursor extractor.
type rosterQuery[T userRow | teamRow] struct {
	// scope names the list in the cursors it mints, so a user cursor never
	// continues the team list.
	scope    string
	plain    string
	filtered string
	// leadArgs bind BEFORE the pager's own cursor/limit args, so a row type
	// that needs its own parameter — the user roster's "read role keys?" flag —
	// declares it here and takes $1, leaving the pager's numbering identical
	// for a list that declares none.
	leadArgs  []any
	scan      func(pgx.Row) (T, error)
	cursorKey func(T) (time.Time, ids.UUID)
}

// listRosterPage is the one shared shape both roster lists (users, teams)
// run: decode the cursor, run the q-filtered or unfiltered fixed query
// (never a concatenated WHERE), and truncate the (limit+1)-row window into
// a page + continuation cursor. Generic over the row type so ListUsers and
// ListTeams share this instead of carrying two copies of the same plumbing.
func listRosterPage[T userRow | teamRow](
	ctx context.Context, db *database.DB,
	q, cursor *string, limitIn *int,
	spec rosterQuery[T],
) ([]T, storekit.Page, error) {
	limit := storekit.ClampLimit(limitIn)
	after, err := decodeRosterCursor(spec.scope, cursor)
	if err != nil {
		return nil, storekit.Page{}, err
	}

	var pageRows []T
	err = db.Tx(ctx, func(tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if q != nil && *q != "" {
			args := append(append([]any{}, spec.leadArgs...), "%"+storekit.EscapeLike(*q)+"%", after.createdAt, after.id, limit+1)
			rows, err = tx.Query(ctx, spec.filtered, args...)
		} else {
			args := append(append([]any{}, spec.leadArgs...), after.createdAt, after.id, limit+1)
			rows, err = tx.Query(ctx, spec.plain, args...)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			row, err := spec.scan(rows)
			if err != nil {
				return err
			}
			pageRows = append(pageRows, row)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, storekit.Page{}, err
	}
	if len(pageRows) <= limit {
		return pageRows, storekit.Page{}, nil
	}
	pageRows = pageRows[:limit]
	createdAt, id := spec.cursorKey(pageRows[len(pageRows)-1])
	next, err := storekit.EncodeCursor(spec.scope, createdAt, id)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	return pageRows, storekit.Page{HasMore: true, NextCursor: next}, nil
}
