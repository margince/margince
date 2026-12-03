// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// The ATTACH direction of the row question: hanging a child row onto a record.
// The child is an activity, a note, a task, a file or a record link.
//
// Every reader of the record will now see the attached row. So it is a write
// to the record and needs write authority. The caller owns it, shares a team
// with its owner, or holds a live `write` grant. Seeing the record is not
// enough. Naming a visible record in a row of the caller's own (a company on a
// new deal) is a REFERENCE and asks EnsureLinkTarget alone. The test a call
// site applies is: whose record changes?
//
// The system principal holds write authority over every row, so automatic
// filing that runs as the system is unaffected.

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// shareLevel selects which record_grant rows the visibility predicate's share
// arm admits. Reading takes any live grant; changing or adding to an
// owner-private row takes a `write` grant (narrowedWriteArm), and a read seat
// takes none.
type shareLevel int

const (
	anyShare shareLevel = iota
	writeShare
	noShare
)

// EnsureAttachTarget is EnsureLinkTarget for the attach direction: the record
// must exist, be live, be visible, and be the caller's to change.
//
// An invisible record answers not found. A visible one the caller may not
// change answers AttachAuthorityError, a 403, because the caller already
// knows the record exists.
func EnsureAttachTarget(ctx context.Context, tx pgx.Tx, table string, id ids.UUID) error {
	// Visibility first, and it also takes the FOR SHARE lock every caller of
	// this probe needs before it writes.
	if err := EnsureLinkTarget(ctx, tx, table, id); err != nil {
		return err
	}
	err := ensureWriteAuthority(contentWrite(ctx), tx, table, id)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return attachRefusal(ctx, table)
	}
	return err
}

// attachRefusal notes the refusal as a row gate's, as refuseRowChange does.
func attachRefusal(ctx context.Context, table string) error {
	return RefuseRow(ctx, table, &AttachAuthorityError{Kind: table})
}

// AttachClauseFor is EnsureAttachTarget as a clause, for a list that marks
// which rows the caller may attach to. It joins the visibility clause and the
// write authority clause, and counts the open tasks WithAttachTaskWork loaded.
// Empty means no narrowing, as ScopeClauseFor's does.
func AttachClauseFor(ctx context.Context, table, alias string, arg func(any) int) (string, error) {
	visible, err := ScopeClauseFor(ctx, table, alias, arg)
	if err != nil {
		return "", err
	}
	writable, err := WriteAuthorityClauseFor(ctx, table, alias, arg)
	if err != nil {
		return "", err
	}
	row := alias
	if row == "" {
		row = table
	}
	// ensureWriteAuthority admits a merge's admitted rows, so the list does too.
	if admitted := admittedCaseMembers(ctx, table); writable != "" && len(admitted) > 0 {
		writable = fmt.Sprintf("(%s OR %s.id = ANY($%d))", writable, row, arg(admitted))
	}
	var standing string
	switch {
	case visible == "":
		standing = writable
	case writable == "":
		standing = visible
	default:
		standing = "(" + visible + " AND " + writable + ")"
	}
	if standing == "" {
		return "", nil
	}
	return addAttachTaskWork(ctx, table, alias, row, standing, arg)
}

type attachGiversKey struct{ table string }

// WithAttachTaskWork loads who handed the caller an open task on rows of table,
// all of them when rowIDs is nil, so AttachClauseFor counts those tasks. A list
// that renders the clause calls it once in its transaction; one that does not
// offers only what the caller's own right admits.
func WithAttachTaskWork(ctx context.Context, tx pgx.Tx, table string, rowIDs []ids.UUID) (context.Context, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return ctx, err
	}
	var givers workGivers
	if rowIDs == nil {
		givers, err = loadEveryWorkGiver(ctx, tx, p, table)
	} else {
		givers, err = loadWorkGivers(ctx, tx, p, table, rowIDs)
	}
	if err != nil || !givers.reaches(table) {
		return ctx, err
	}
	return context.WithValue(ctx, attachGiversKey{table}, givers), nil
}

// addAttachTaskWork adds the loaded tasks to the standing attach clause. The
// task arm stands in for both of its halves, because giverAuthority holds the
// giver to both. Seeing the row stays the caller's own question.
func addAttachTaskWork(ctx context.Context, table, alias, row, standing string, arg func(any) int) (string, error) {
	givers, loaded := ctx.Value(attachGiversKey{table}).(workGivers)
	if !loaded {
		return standing, nil
	}
	p, err := rbacActor(ctx)
	if err != nil || p.UserID != givers.caller.UserID {
		return standing, err
	}
	tasked := givers.arm(table, row, arg)
	visible, err := ScopeClauseFor(ctx, table, alias, arg)
	if err != nil || tasked == "" {
		return standing, err
	}
	if visible != "" {
		tasked = visible + " AND " + tasked
	}
	return "(" + standing + " OR (" + tasked + "))", nil
}

// AttachableSubset is EnsureAttachTarget over many live rows. Absent means
// refused, for whatever reason. The open tasks are read only for the rows the
// caller's own right refused, so a page with none costs one statement.
func AttachableSubset(ctx context.Context, tx pgx.Tx, table string, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	standing, err := attachableRows(ctx, tx, table, rowIDs)
	if err != nil {
		return nil, err
	}
	var refused []ids.UUID
	for _, id := range rowIDs {
		if !standing[id] {
			refused = append(refused, id)
		}
	}
	if len(refused) == 0 {
		return standing, nil
	}
	withTasks, err := WithAttachTaskWork(ctx, tx, table, refused)
	if _, loaded := withTasks.Value(attachGiversKey{table}).(workGivers); err != nil || !loaded {
		return standing, err
	}
	tasked, err := attachableRows(withTasks, tx, table, refused)
	maps.Copy(standing, tasked)
	return standing, err
}

func attachableRows(ctx context.Context, tx pgx.Tx, table string, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	terms := []string{fmt.Sprintf("id = ANY($%d)", arg(rowIDs)), "archived_at IS NULL"}
	clause, err := AttachClauseFor(ctx, table, "", arg)
	if err != nil {
		return nil, err
	}
	if clause != "" {
		terms = append(terms, clause)
	}
	return idsWhere(ctx, tx, table, "id", terms, args)
}

// AttachAuthorityError refuses an attach to a record the caller can read but
// not change, and says who can fix it, on every transport.
type AttachAuthorityError struct{ Kind string }

func (e *AttachAuthorityError) Error() string {
	code, message := e.MessageFault()
	return code + ": " + message
}

// Unwrap keeps the refusal on the sentinel table's 403 row.
func (e *AttachAuthorityError) Unwrap() error { return apperrors.ErrPermissionDenied }

// MessageFault names the kind of record and the remedy.
func (e *AttachAuthorityError) MessageFault() (code, message string) {
	return "permission_denied", fmt.Sprintf(
		"You can see this %s but cannot add to it. Only its owner, their team, or someone it is shared with "+
			"for editing can. Ask the owner to share it with you with edit access.", e.Kind)
}
