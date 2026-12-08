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

// MasksAnyFieldOf is MasksAnyRowOf over several fields: whether a mask
// withholds any of them on some row.
func MasksAnyFieldOf(ctx context.Context, object string, fields []string) (bool, error) {
	for _, field := range fields {
		masked, err := MasksAnyRowOf(ctx, object, field)
		if masked || err != nil {
			return masked, err
		}
	}
	return false, nil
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
// caller's masks applied in the statement. It is the bare column when no mask
// names it, and a CASE that nulls it on the rows the mask withholds otherwise.
//
// It exists beside MaskExcludedClause because a card must keep the row and lose
// only the figure. Dropping the deal would say the account has no business.
//
// The field is what a mask names; the column is what gets rendered. A deal's
// money is stored as `amount_minor` and as `amount_minor_base`, and a mask on the
// field withholds both. Both are formatted into SQL, so each must be a
// compile-time literal or a catalog name.
//
// Alias the result where an outer query reads the column by name. A masked
// rendering is an expression, and Postgres names it with a placeholder.
func MaskedColumnSQL(ctx context.Context, tx pgx.Tx, object, field, alias, column string, arg func(any) int) (string, error) {
	qualified := column
	if alias != "" {
		qualified = alias + "." + column
	}
	return MaskedExpressionSQL(ctx, tx, object, field, alias, qualified, arg)
}

// MaskedExpressionSQL is MaskedColumnSQL over a value the caller has already
// rendered, such as the deal's base-currency fold. The alias still names the
// row, because write authority is decided by the row and not by the value.
func MaskedExpressionSQL(ctx context.Context, tx pgx.Tx, object, field, alias, expr string, arg func(any) int) (string, error) {
	return maskedExpressionOf(ctx, tx, object, []string{field}, alias, expr, arg)
}

// MaskedDerivedSQL is MaskedExpressionSQL over a value computed from several
// maskable fields, such as a deal's base-currency fold. The column names the
// stored copy in fieldmask's registry. A mask on any of its inputs withholds
// the value, since beside a visible amount the rate gives a masked currency
// away.
func MaskedDerivedSQL(ctx context.Context, tx pgx.Tx, object, column, alias, expr string, arg func(any) int) (string, error) {
	inputs, err := derivedInputs(object, column)
	if err != nil {
		return "", err
	}
	return maskedExpressionOf(ctx, tx, object, inputs, alias, expr, arg)
}

// MaskDerivedExcludedClause is MaskExcludedClause for a derived column: the
// rows on which the caller may read every input of the stored value. A sum
// in the base currency filters by it.
func MaskDerivedExcludedClause(ctx context.Context, tx pgx.Tx, object, column, alias string, arg func(any) int) (string, bool, error) {
	inputs, err := derivedInputs(object, column)
	if err != nil {
		return "", false, err
	}
	return maskExcludedClauseOf(ctx, tx, object, inputs, alias, arg)
}

func derivedInputs(object, column string) ([]string, error) {
	inputs, derived := fieldmask.DerivedInputs(object, column)
	if !derived {
		return nil, fmt.Errorf("auth: %s %s is computed from no maskable field, so mask it as the field itself", object, column)
	}
	return inputs, nil
}

func maskedExpressionOf(ctx context.Context, tx pgx.Tx, object string, fields []string, alias, expr string, arg func(any) int) (string, error) {
	clause, masked, err := maskExcludedClauseOf(ctx, tx, object, fields, alias, arg)
	if err != nil {
		return "", err
	}
	if !masked {
		return expr, nil
	}
	// A bare NULL is untyped, and Postgres refuses one in a UNION leg or an
	// aggregate. The CASE takes its type from the expression, even under FALSE.
	return "CASE WHEN " + clause + " THEN " + expr + " ELSE NULL END", nil
}

// MaskExcludedClause renders the predicate for the rows on which the caller
// may read one maskable column. An aggregate filters by it, so a sum never
// holds a value the row would withhold. It returns ("", false) when no mask
// reaches the pair, and "FALSE" when a mask withholds the column on every row.
// The alias names the row like the caller's `FROM` clause does.
func MaskExcludedClause(ctx context.Context, tx pgx.Tx, object, field, alias string, arg func(any) int) (string, bool, error) {
	return maskExcludedClauseOf(ctx, tx, object, []string{field}, alias, arg)
}

// maskExcludedClauseOf is MaskExcludedClause over the rows on which the caller
// may read every one of the fields. The lift clause depends on the row alone,
// so the strictest mask over all of them decides and one clause answers.
func maskExcludedClauseOf(ctx context.Context, tx pgx.Tx, object string, fields []string, alias string, arg func(any) int) (string, bool, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return "", false, err
	}
	masked := false
	// A mask reaches this column when it WITHHOLDS it, not only when it names
	// it: an aggregate over the amount is taken over figures the reader may not
	// read if a mask on the ARR beside it is matched by spelling.
	for _, field := range fields {
		for _, m := range masksWithholding(p, object, field) {
			masked = true
			if narrowsToNoRow(p, m, object) {
				return sqlNoRow, true, nil
			}
		}
	}
	if !masked {
		return "", false, nil
	}
	clause, err := maskLiftSQL(ctx, tx, p, object, alias, arg)
	return clause, true, err
}

// maskLiftSQL renders the rows on which a mask on write authority lifts. They
// are the rows the caller may change, by standing authority or an open task.
// It is MaskLiftSubset as a clause, so a sum and the record it sums agree.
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
// leave out the rows this caller reads as withheld. It counts every mask that
// reaches the object, because a total discloses a republished fact too.
//
// It returns at most one clause, since the stricter mask decides. Nothing is
// bound until the answer is known, so no placeholder goes unnamed.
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
