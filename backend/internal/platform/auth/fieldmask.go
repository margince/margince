// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// Field masks: the columns a principal reads as withheld. Object RBAC answers
// whether a role may read a KIND of record, the row scope which ROWS; a mask
// narrows one column of a readable row. It is applied where a store maps a
// row onto the wire — the field goes out null and the record names it in
// masked_fields, so a reader can tell "withheld" from "empty" — and it is
// refused as a sort or filter key, since ordering by a value is reading it.

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CodeFieldMasked is the refusal code for a masked field named as a sort or
// filter key. It lives here because the read paths that owe the refusal are
// sibling modules that may not import one another, and a second spelling of the
// code is a client that handles the refusal on one surface and not the next.
const CodeFieldMasked = "field_masked"

// MaskedFields answers the columns of one object the principal reads as
// withheld on a row it may or may not change. An unbounded principal and the
// system principal read every column; a mask conditioned on write authority
// lifts on a row the caller could write.
//
// The answer is what the mask WITHHOLDS, not what it is configured as: a mask
// on the amount withholds the currency and the ARR beside it, and every caller
// here is deciding what to null or leave out. Expanding at the one place they
// all ask is what stopped four surfaces each answering a narrower question —
// see the fieldmask package.
//
// A crossing is answered under the object ASKED FOR, not the one configured: a
// partner's margin mask reaches the commission entry that republishes the tier,
// and the commissions read asks about its own object.
func MaskedFields(p principal.Principal, object string, writable bool) []string {
	return fieldmask.Withheld(object, configuredMasks(p, object, writable))
}

// configuredMasks is the raw set an administrator wrote, before the grouping.
// Nothing outside this file wants it: a caller asking which fields are masked
// is about to withhold them, and withholding the configured name alone is the
// defect this package exists to have fixed.
func configuredMasks(p principal.Principal, object string, writable bool) []string {
	if Unbounded(p) {
		return nil
	}
	// A condition lifts only where it can be ANSWERED. Write authority is a
	// question about an owner and a grant, which a non-shareable object's rows
	// do not carry, so a mask conditioned on it there names no row it could
	// lift on and withholds whatever the caller passes. MaskExcludedClause
	// resolves the same way: the wire rendering and the statement rendering of
	// one mask that disagreed would ship the value the SQL withheld.
	conditionLifts := writable && shareableObject(object)
	var out []string
	for _, m := range p.Permissions.FieldMasks {
		if m.Condition == principal.MaskOutsideWriteAuthority && conditionLifts {
			continue
		}
		for _, field := range reachedFields(m, object) {
			if !slices.Contains(out, field) {
				out = append(out, field)
			}
		}
	}
	return out
}

// MasksAnyRowOf reports whether the principal carries a mask reaching the field
// at all — the test a list applies before accepting a sort or filter over a
// maskable column: ordering by a value the caller may not read on some rows
// would disclose it through the order.
func MasksAnyRowOf(ctx context.Context, object, field string) (bool, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return false, err
	}
	// Masked on ANY row means either condition applies somewhere, so the
	// conditioned masks count too: one that lifts where the caller may write
	// still withholds everywhere they may not.
	return len(masksWithholding(p, object, field)) > 0, nil
}

// WritableSubset answers, in ONE statement, which of the given rows of a
// shareable table the caller may SEE and could CHANGE, as EnsureWritable does.
// A row the caller cannot see is absent whatever their write authority. An open
// task counts only where the context admits it, as for EnsureWritable. So a
// card offers a merge or a handover by the same rule the write applies.
func WritableSubset(ctx context.Context, tx pgx.Tx, table string, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	if !shareableTables[table] {
		return nil, fmt.Errorf("auth: %q is not a shareable table", table)
	}
	p, err := rbacActor(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]bool, len(rowIDs))
	// Masks must not expose fields through row ownership after the update grant is lost.
	// Require it before the unbounded shortcut, just as mutations do.
	if !hasUpdateGrant(p, table) {
		return out, nil
	}
	admitted := taskWorkAdmitted(ctx)
	standing, withTask, err := rowWriteSubsets(ctx, tx, p, table, rowIDs, admitted)
	if admitted {
		return withTask, err
	}
	return standing, err
}

func hasUpdateGrant(p principal.Principal, table string) bool {
	return p.Permissions.Allows(table, principal.ActionUpdate) || p.Type == principal.PrincipalSystem
}

// rowWriteSubset is WritableSubset's row half without the update grant: the
// archive asks it for a delete holder, who may hold no update verb. It answers
// the caller's standing authority only.
func rowWriteSubset(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	standing, _, err := rowWriteSubsets(ctx, tx, p, table, rowIDs, false)
	return standing, err
}

// rowWriteSubsets answers the rows the caller may change by standing authority,
// and the rows they may change once their open tasks count. One statement reads
// both: the standing answer per row, and whether a task stamp reaches the row.
// A second statement runs only for rows a task might admit, so a page no task
// reaches costs what it did before. Without withTasks neither task read runs,
// and withTask is the standing answer.
func rowWriteSubsets(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, rowIDs []ids.UUID, withTasks bool) (standing, withTask map[ids.UUID]bool, err error) {
	if UnboundedFor(p, table) && Unbounded(p) {
		all := make(map[ids.UUID]bool, len(rowIDs))
		for _, id := range rowIDs {
			all[id] = true
		}
		return all, all, nil
	}
	if len(rowIDs) == 0 {
		empty := map[ids.UUID]bool{}
		return empty, empty, nil
	}
	standing = make(map[ids.UUID]bool, len(rowIDs))
	var candidates []ids.UUID
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsPos := arg(rowIDs)
	own := writeAuthorityPredicate(p, table, arg)
	tasked := "false"
	if withTasks {
		tasked = stampedTaskSQL(p, table, table, arg)
	}
	visible := VisiblePredicate(p, table, arg)("")
	// A row with no owner makes an owner comparison NULL, which reads as no.
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id, coalesce(%[4]s, false), coalesce(%[5]s, false) FROM %[1]s WHERE id = ANY($%[2]d) AND %[3]s AND (%[4]s OR %[5]s)`,
		table, idsPos, visible, own, tasked), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var ownIt, viaTask bool
		if err := rows.Scan(&id, &ownIt, &viaTask); err != nil {
			return nil, nil, err
		}
		if ownIt {
			standing[id] = true
		} else if viaTask {
			candidates = append(candidates, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	withTask, err = addTaskGrants(ctx, tx, p, table, standing, candidates)
	if err != nil {
		return nil, nil, err
	}
	return standing, withTask, nil
}

// addTaskGrants is standing plus the candidates a task giver's own right
// still reaches.
func addTaskGrants(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, standing map[ids.UUID]bool, candidates []ids.UUID) (map[ids.UUID]bool, error) {
	if len(candidates) == 0 {
		return standing, nil
	}
	givers, err := loadWorkGivers(ctx, tx, p, table, candidates)
	if err != nil || !givers.reaches(table) {
		return standing, err
	}
	granted, err := writeSubsetWhere(ctx, tx, p, table, candidates, func(arg func(any) int) string {
		return givers.arm(table, table, arg)
	})
	if err != nil {
		return nil, err
	}
	withTask := maps.Clone(standing)
	maps.Copy(withTask, granted)
	return withTask, nil
}

// writeSubsetWhere is one statement over the named rows: visible to the caller,
// and passing the write arm the builder renders.
func writeSubsetWhere(ctx context.Context, tx pgx.Tx, p principal.Principal, table string, rowIDs []ids.UUID, write func(arg func(any) int) string) (map[ids.UUID]bool, error) {
	out := make(map[ids.UUID]bool, len(rowIDs))
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsPos := arg(rowIDs)
	clause := VisiblePredicate(p, table, arg)("") + " AND " + write(arg)
	rows, err := tx.Query(ctx,
		fmt.Sprintf(`SELECT id FROM %[1]s WHERE id = ANY($%[2]d) AND %[3]s`, table, idsPos, clause), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// sqlNoRow is the clause that admits nothing, for an arm that is closed to
// this caller outright.
const sqlNoRow = "FALSE"

// MaskedColumnSQL renders one maskable column for a SELECT list, with the
// caller's masks applied in the STATEMENT: the bare column when no mask names
// it, NULL on every row when a mask always withholds it, and a CASE that nulls
// it on the rows the caller could not change when the mask is conditioned on
// write authority.
//
// The third shape of the same decision, and it exists because the other two do
// not fit a row surface that has no id list. MaskExcludedClause filters rows
// out, which is right for an AGGREGATE — a sum must not include a value the row
// would withhold — and wrong for a card, where dropping the deal would say the
// account has no business rather than that the figure is not yours. The
// export's maskedRowSelects nulls the column, which is right, but it resolves
// write authority through WritableSubset over ids the caller already holds, and
// a section selecting rows by account has none to pass.
//
// So this composes the predicate MaskExcludedClause already renders, inline, as
// a projection guard. One decision, three renderings, and the reason each one
// exists is that the caller's shape differs — not the rule.
//
// The FIELD is what a mask names; the COLUMN is what gets rendered, and they
// are separate arguments because they are not always the same thing. A deal's
// money is stored twice — `amount_minor` in its own currency and
// `amount_minor_base` converted — and only the first is a mask's subject. They
// are one fact, so a mask on the field has to withhold both columns, and a
// caller summing across currencies asks for the base column under the field's
// mask. Passing the same string for both is the ordinary case.
//
// The alias names the row like the caller's FROM clause does. Both field and
// column are formatted into SQL, so each must be a compile-time literal or a
// catalog name, never a string off a request body.
//
// ALIAS THE RESULT where the column's NAME is read again. A masked rendering is
// an expression, and Postgres gives an unaliased expression a placeholder name
// — so a derived table selecting this and an outer query reading the column by
// name resolves nothing, and the masked caller gets an error instead of a
// withheld figure. `%s AS amount_minor` costs nothing where the name is not
// read, and `sum(...)` cannot take an alias at all, so this is the caller's
// call rather than something to bake in here.
func MaskedColumnSQL(ctx context.Context, tx pgx.Tx, object, field, alias, column string, arg func(any) int) (string, error) {
	qualified := column
	if alias != "" {
		qualified = alias + "." + column
	}
	return MaskedExpressionSQL(ctx, tx, object, field, alias, qualified, arg)
}

// MaskedExpressionSQL is MaskedColumnSQL over a value the caller has already
// rendered — a fold, a conversion, a CASE of its own — rather than over a
// column this function can qualify for them.
//
// The alias still names the row, because the mask's own predicate is about the
// ROW and not about the expression: write authority is decided by the deal's
// owner and team, whatever arithmetic the projection does to its money. So the
// two arguments answer different questions, and a caller with a rendered
// expression has no column for the first one.
//
// The deal's base-currency value is the case it was written for: the fold lives
// in a builder shared by several statements, the money inside it is a mask's
// subject, and a caller composing the builder has nothing for MaskedColumnSQL
// to qualify. Splitting here rather than inlining the CASE at that call site
// keeps ONE spelling of the masked rendering — the sibling that copied it would
// have been the second writer of the untyped-NULL reasoning below.
func MaskedExpressionSQL(ctx context.Context, tx pgx.Tx, object, field, alias, expr string, arg func(any) int) (string, error) {
	clause, masked, err := MaskExcludedClause(ctx, tx, object, field, alias, arg)
	if err != nil {
		return "", err
	}
	if !masked {
		return expr, nil
	}
	// One rendering for both masked cases, including the always-masked one
	// where the clause is FALSE. A bare NULL would be untyped and Postgres
	// refuses to infer a type for one in a UNION leg or an aggregate; the CASE
	// takes its type from the THEN branch whether or not that branch can ever
	// be reached, so the column types the expression without being read.
	return "CASE WHEN " + clause + " THEN " + expr + " ELSE NULL END", nil
}

// MaskExcludedClause renders the predicate for the rows on which the caller
// may READ one maskable column — the filter an AGGREGATE over that column
// applies, so a sum never includes a value the row itself would withhold and
// the drill-through that explains the sum shows exactly the rows inside it.
// Returns ("", false) when no mask reaches the (object, field) pair for this
// caller; "FALSE" when a mask withholds the column on every row. The alias
// names the row like the caller's FROM clause does.
func MaskExcludedClause(ctx context.Context, tx pgx.Tx, object, field, alias string, arg func(any) int) (string, bool, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return "", false, err
	}
	masked := false
	// A mask reaches this column when it WITHHOLDS it, not only when it names
	// it: an aggregate over the amount is taken over figures the reader may not
	// read if a mask on the ARR beside it is matched by spelling.
	for _, m := range masksWithholding(p, object, field) {
		masked = true
		if narrowsToNoRow(p, m, object) {
			return sqlNoRow, true, nil
		}
	}
	if !masked {
		return "", false, nil
	}
	clause, err := maskLiftSQL(ctx, tx, p, object, alias, arg)
	return clause, true, err
}

// maskLiftSQL renders the rows on which a mask conditioned on write authority
// lifts: those the caller may change by standing authority or through an open
// task. It is MaskLiftSubset as a clause, so a sum and the record it sums agree.
// Past maxWorkGivers givers the task arm is left out and the mask holds.
func maskLiftSQL(ctx context.Context, tx pgx.Tx, p principal.Principal, object, alias string, arg func(any) int) (string, error) {
	givers, err := loadEveryWorkGiver(ctx, tx, p, object)
	if err != nil {
		return "", err
	}
	standing := writeAuthorityPredicateAs(p, object, alias, arg)
	if arm := givers.arm(object, alias, arg); arm != "" {
		return "(" + standing + " OR " + arm + ")", nil
	}
	return standing, nil
}

// narrowsToNoRow reports whether this mask leaves the caller no row of the
// object to aggregate, as against the rows they could write.
//
// Three ways in. MaskAlways — and any future stricter condition this does not
// know — withholds the column on every row. Write authority is a question only
// a shareable object's rows can answer, and a condition that cannot be answered
// withholds rather than erroring the read, which is the direction that cannot
// leak. And write authority is the object's update verb AND the row arm, so a
// caller whose role lost the verb holds none anywhere, however many rows the
// row arm alone would name.
func narrowsToNoRow(p principal.Principal, m principal.FieldMask, object string) bool {
	return m.Condition != principal.MaskOutsideWriteAuthority ||
		!shareableObject(object) ||
		!p.Permissions.Allows(object, principal.ActionUpdate)
}

// MaskExclusionClauses renders what an aggregate over the object must AND in to
// leave out the rows whose columns this caller reads as withheld — every mask
// REACHING the object, not only those configured on it, because a fact
// republished on another record is disclosed by a total just as completely.
//
// At most one clause: the masks that reach one object narrow it the same two
// ways, and the stricter of them decides. Nothing is bound until the answer is
// known, so a caller's argument slice never carries a placeholder the rendered
// statement does not name.
func MaskExclusionClauses(ctx context.Context, tx pgx.Tx, object, alias string, arg func(any) int) ([]string, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return nil, err
	}
	if Unbounded(p) {
		return nil, nil
	}
	reaching := false
	for _, m := range p.Permissions.FieldMasks {
		if !maskReaches(m, object) {
			continue
		}
		if narrowsToNoRow(p, m, object) {
			return []string{sqlNoRow}, nil
		}
		reaching = true
	}
	if !reaching {
		return nil, nil
	}
	clause, err := maskLiftSQL(ctx, tx, p, object, alias, arg)
	if err != nil {
		return nil, err
	}
	return []string{clause}, nil
}

// maskReaches reports whether the mask withholds any field of the object — its
// own, or one its group names on another record.
func maskReaches(m principal.FieldMask, object string) bool {
	return len(reachedFields(m, object)) > 0
}

// archivedAmong answers which of the rows the caller holds authority over are
// not live. ONE statement for the page, like everything else on this path, and
// it reports rather than edits: the authority map its caller passes in is also
// that caller's return value, and a helper that struck rows out of it would be
// deciding the masks on its way past.
func archivedAmong(ctx context.Context, tx pgx.Tx, table string,
	writable map[ids.UUID]bool,
) (map[ids.UUID]bool, error) {
	authorized := make([]ids.UUID, 0, len(writable))
	for id, may := range writable {
		if may {
			authorized = append(authorized, id)
		}
	}
	archived := map[ids.UUID]bool{}
	if len(authorized) == 0 {
		return archived, nil
	}
	rows, err := tx.Query(ctx,
		fmt.Sprintf(`SELECT id FROM %s WHERE id = ANY($1) AND archived_at IS NOT NULL`, table), authorized)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		archived[id] = true
	}
	return archived, rows.Err()
}
