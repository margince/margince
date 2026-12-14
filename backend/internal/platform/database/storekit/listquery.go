// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// The list sort/filter vocabulary (data-model §13, CF-T05 AC-OPEN-1):
// the three record lists (contacts, companies, deals) validate their
// `sort` spec and cf_* equality filters against a closed per-resource
// vocabulary — a fixed core set each store declares plus the workspace's
// ACTIVE custom columns (fieldcatalog seam), so a retired or unknown
// cf_ field is refused with the contract's 422 codes, never guessed.
//
// V1 scope, deliberately (poc-1 parity, honest cursor): ONE sort field
// per request on top of the house (created_at, id) tie-breaker — the
// keyset cursor then extends to (sort key, created_at, id) with an exact
// NULLS-LAST continuation clause, so a sorted list paginates stably.
// poc-1 accepted multi-field sorts but kept its id-only cursor, which
// mis-pages every non-default sort; this repo refuses what it cannot
// paginate instead. Filters are equality-only, matching poc-1's
// cf_<name>=<value> list parameters.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// KindTimestamp types the core vocabulary entries the six fieldcatalog
// custom-column types do not cover: the timestamptz columns (created_at,
// updated_at, last_activity_at).
const KindTimestamp = "timestamptz"

// defaultSortSpelling is the contract's documented default sort. It IS
// the default, so the spelling is accepted and normalized to it — the
// one multi-field spec that means something under the house cursor.
const defaultSortSpelling = "-created_at,id"

// SortError is the typed sort-spec refusal; the transport maps it onto
// the httperr.Validation 422 shape (data-model §13.5's
// "anything else → 422"), keyed to the `sort` parameter.
type SortError struct {
	Code    string
	Message string
}

func (e *SortError) Error() string { return "sort: " + e.Message + " (" + e.Code + ")" }

// The SortError codes: the §13.5-documented refusal for a field outside
// the vocabulary, and the honest-scope refusal for the multi-field specs
// V1's keyset cursor cannot paginate.
const (
	CodeSortFieldNotAllowed = "sort_field_not_allowed"
	CodeSortUnsupported     = "sort_unsupported"
)

// SortField is one field a resource will order by: the kind its cursor key
// round-trips as, and — when the ordering is not the row's own column — the
// expression that renders it.
type SortField struct {
	Kind string
	// Expr renders the ORDER BY and cursor-key expression. Nil is the ordinary
	// case: the column of this field's own name.
	//
	// A FUNCTION rather than a string because the sorts that need one are
	// reference sorts, and a reference the caller may not read must not order
	// the page by a name it is refusing to show — so the expression asks the
	// caller's own row scope, which needs the context and binds parameters.
	//
	// Whatever it renders is used for the ordering AND for the keyset
	// continuation, so a page cannot be ordered by one expression and
	// continued by another.
	Expr func(ctx context.Context, arg func(any) int) (string, error)
	// With renders one CTE, `name AS MATERIALIZED (...)`, that Expr reads. The
	// expression lands in the select, the ORDER BY and the cursor term. A large
	// gate belongs here once, and Expr names it.
	With func(ctx context.Context, arg func(any) int) (string, error)
	// CursorField is what a page cursor records this sort as, when the wire
	// name once ordered by something else. A cursor minted under the old
	// ordering then names a different field and is refused. Comparing its key
	// against the new values would skip or repeat rows.
	CursorField string
}

// Column is the ordinary sortable field: the row's own column of that name.
func Column(kind string) SortField { return SortField{Kind: kind} }

// SortVocabulary merges a resource's fixed core sortable fields with the
// workspace's active custom columns, less a multiselect: its value is an array,
// which a one-value keyset cursor cannot continue. Retired columns left ActiveColumns, so
// they leave the vocabulary — and its 422 — for free.
func SortVocabulary(core map[string]SortField, active []fieldcatalog.Column) map[string]SortField {
	vocab := make(map[string]SortField, len(core)+len(active))
	maps.Copy(vocab, core)
	for _, c := range active {
		if c.Type == fieldcatalog.TypeMultiselect {
			continue
		}
		vocab[c.Name] = Column(c.Type)
	}
	return vocab
}

// ListSort is one validated sort: a vocabulary field plus direction. The
// nil *ListSort is the default sort (-created_at, id) and every method
// answers its default shape, so stores thread one value through
// unconditionally.
type ListSort struct {
	name string
	kind string
	desc bool
	// cursorField is the name page cursors carry (SortField.CursorField, or
	// the wire name).
	cursorField string
	// expr is the rendered ordering expression, empty for a plain column.
	// Rendered ONCE, at parse time, because it may bind parameters and every
	// clause that orders or continues this page has to name the same ones.
	expr string
	// with is the rendered CTE the expression reads, empty when there is none.
	with string
}

// With is the CTE this sort's expression reads, or "" for a sort that reads none.
func (s *ListSort) With() string {
	if s == nil {
		return ""
	}
	return s.with
}

// ParseListSort validates a list's sort spec against the resource's
// vocabulary. nil/empty (and the documented default spelling) mean the
// default sort; anything the vocabulary does not name — or a multi-field
// spec the keyset cursor cannot continue — is a typed refusal.
//
//nolint:nilnil // the nil *ListSort IS the default sort by design: every ListSort method answers its default shape on a nil receiver, so callers thread one value unconditionally
func ParseListSort(ctx context.Context, spec *string, vocab map[string]SortField, arg func(any) int) (*ListSort, error) {
	if spec == nil {
		return nil, nil
	}
	raw := strings.TrimSpace(*spec)
	if raw == "" || raw == defaultSortSpelling {
		return nil, nil
	}
	if strings.Contains(raw, ",") {
		return nil, &SortError{
			Code:    CodeSortUnsupported,
			Message: "sort takes one field (the created_at,id tie-breaker is always appended); only the default \"-created_at,id\" spelling names two",
		}
	}
	name := strings.TrimPrefix(raw, "-")
	field, ok := vocab[name]
	if !ok || name == "" {
		return nil, &SortError{
			Code:    CodeSortFieldNotAllowed,
			Message: fmt.Sprintf("field %q is not sortable on this resource", name),
		}
	}
	sorted := &ListSort{name: name, kind: field.Kind, desc: strings.HasPrefix(raw, "-"), cursorField: name}
	if field.CursorField != "" {
		sorted.cursorField = field.CursorField
	}
	if field.Expr != nil {
		// A caller with no binder is one whose vocabulary is plain columns —
		// a fixed internal sort, not a client's. Reaching an expression there
		// is a wiring mistake, and saying so beats a nil call.
		if arg == nil {
			return nil, fmt.Errorf("storekit: sort %q renders an expression and this caller binds no parameters", name)
		}
		rendered, err := field.Expr(ctx, arg)
		if err != nil {
			return nil, err
		}
		sorted.expr = rendered
		if field.With != nil {
			if sorted.with, err = field.With(ctx, arg); err != nil {
				return nil, err
			}
		}
	}
	return sorted, nil
}

// sortKeyPrefixChars bounds a text sort's key. The cursor carries the last
// row's key and travels in a URL, so an unbounded one makes a long value's next
// page unrequestable. The ordering itself uses the bounded key, so the page and
// its continuation still agree exactly; rows that share this many leading
// characters order among themselves by the (created_at, id) tie-breaker.
const sortKeyPrefixChars = 256

// orderExpr is what this sort orders and continues by: the field's own
// expression, or the column of its name, cut to sortKeyPrefixChars when it is
// a single text value (an array or another kind is left whole).
func (s *ListSort) orderExpr() string {
	expr := s.expr
	if expr == "" {
		expr = quoteColumnIdentifier(s.name)
	}
	if s.kind == fieldcatalog.TypeText || s.kind == fieldcatalog.TypePicklist || s.kind == fieldcatalog.TypeURL {
		return fmt.Sprintf("left(%s, %d)", expr, sortKeyPrefixChars)
	}
	return expr
}

// Orders reports whether this sort is field in the given direction.
func (s *ListSort) Orders(field string, desc bool) bool {
	return s != nil && s.name == field && s.desc == desc
}

// OrderBy renders the ORDER BY clause: the sort field first (NULLS LAST
// under both directions, so the NULL tail sits at the end where the
// keyset continuation expects it), then the house (created_at, id)
// tie-breaker that makes every ordering total.
func (s *ListSort) OrderBy() string {
	if s == nil {
		return " ORDER BY created_at DESC, id DESC"
	}
	dir := "ASC"
	if s.desc {
		dir = "DESC"
	}
	return " ORDER BY " + s.orderExpr() + " " + dir + " NULLS LAST, created_at DESC, id DESC"
}

// CursorKeySuffix is the trailing SELECT expression a sorted list scans
// its cursor key from: the sort column in Postgres text form, which
// round-trips exactly through the typed bind cast on the next page
// (empty for the default sort — the house cursor needs no extra key).
// The alias keeps the output name distinct from the sort column itself,
// which the same SELECT already carries — without it, ORDER BY <column>
// would be ambiguous between the two.
func (s *ListSort) CursorKeySuffix() string {
	if s == nil {
		return ""
	}
	return ", (" + s.orderExpr() + `)::text AS "__cursor_key"`
}

// EncodePageCursor mints the next-page token: the house (created_at, id)
// tuple, extended under a non-default sort with the sort field, its
// direction, and the last row's key (nil = the row sits in the NULL
// tail) so the next page can only continue the SAME ordering.
func (s *ListSort) EncodePageCursor(scope string, sortKey *string, createdAt time.Time, id ids.UUID) (string, error) {
	if s == nil {
		return EncodeCursor(scope, createdAt, id)
	}
	return EncodeOpaque(Cursor{Scope: scope, CreatedAt: createdAt, ID: id, SortField: s.cursorField, SortDesc: s.desc, SortKey: sortKey})
}

// KeysetClause renders the WHERE fragment that continues the page after
// token under this sort. A token minted under a different sort (or
// direction) is a CursorSortMismatchError — its keyset tuple cannot
// order this list; a token whose sort key does not parse as the sort
// column's kind is malformed, refused here so a crafted key never
// reaches the typed bind cast where Postgres would fail the query. For a
// non-null key the continuation is exact — strictly past the key, OR
// equal-key rows past the (created_at, id) tie-breaker, OR the NULL tail
// that sorts after every key; once inside the NULL tail only the house
// tuple advances.
func (s *ListSort) KeysetClause(scope, token string, arg func(any) int) (string, error) {
	c, err := DecodeCursor(scope, token)
	if err != nil {
		return "", err
	}
	if s == nil {
		if c.SortField != "" {
			return "", &CursorSortMismatchError{}
		}
		return SQLf("(created_at, id) < ($%d, $%d)", arg(c.CreatedAt), arg(c.ID)), nil
	}
	if c.SortField != s.cursorField || c.SortDesc != s.desc {
		return "", &CursorSortMismatchError{}
	}

	col := s.orderExpr()
	if c.SortKey == nil {
		return SQLf("(%s IS NULL AND (created_at, id) < ($%d, $%d))", col, arg(c.CreatedAt), arg(c.ID)), nil
	}
	if !parsesAsKind(s.kind, *c.SortKey) {
		return "", &MalformedCursorError{}
	}
	cmp := ">"
	if s.desc {
		cmp = "<"
	}
	key := SQLf("$%d%s", arg(*c.SortKey), listBindCast(s.kind))
	return SQLf("(%s %s %s OR (%s = %s AND (created_at, id) < ($%d, $%d)) OR %s IS NULL)",
		col, cmp, key, col, key, arg(c.CreatedAt), arg(c.ID), col), nil
}

// CustomFilterClauses renders a list's cf_* equality filters (V1's whole
// filter grammar for custom columns — poc-1 parity; the typed-operator
// predicate engine stays the dynamic-list/export surface). Each filter
// must name an ACTIVE custom column and carry a value parseable as the
// column's type; refusals reuse the predicate engine's 422 codes. Clause
// order is sorted for a deterministic statement; every value binds as a
// parameter under the column's typed cast.
func CustomFilterClauses(active []fieldcatalog.Column, filters map[string]string, arg func(any) int) ([]string, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	byName := make(map[string]fieldcatalog.Column, len(active))
	for _, c := range active {
		byName[c.Name] = c
	}
	names := make([]string, 0, len(filters))
	for name := range filters {
		names = append(names, name)
	}
	sort.Strings(names)

	clauses := make([]string, 0, len(names))
	for _, name := range names {
		c, ok := byName[name]
		if !ok {
			return nil, &PredicateError{
				Field: name, Code: CodeFilterFieldNotAllowed,
				Message: fmt.Sprintf("field %q is not filterable on this resource", name),
			}
		}
		value := filters[name]
		if err := checkListFilterValue(c, value); err != nil {
			return nil, err
		}
		if c.Type == fieldcatalog.TypeMultiselect {
			var selected []string
			if err := json.Unmarshal([]byte(value), &selected); err != nil {
				return nil, fmt.Errorf("decode checked multiselect filter: %w", err)
			}
			column := quoteColumnIdentifier(c.Name)
			bind := arg(selected)
			clauses = append(clauses, SQLf("(%s @> $%d::text[] AND %s <@ $%d::text[])", column, bind, column, bind))
			continue
		}
		clauses = append(clauses, SQLf("%s = $%d%s", quoteColumnIdentifier(c.Name), arg(value), listBindCast(c.Type)))
	}
	return clauses, nil
}

// checkListFilterValue validates one query-parameter filter value (text
// on the wire) against its column's type before it may bind under that
// type's cast — a malformed value answers the typed 422, never a query
// execution error.
func checkListFilterValue(c fieldcatalog.Column, value string) error {
	if parsesAsKind(c.Type, value) {
		return nil
	}
	return &PredicateError{
		Field: c.Name, Code: CodeFilterValueInvalid,
		Message: fmt.Sprintf("filtering the %s field %q takes %s", c.Type, c.Name, kindOperandShape(c.Type)),
	}
}

// parsesAsKind reports whether a text-form value (a cf_* query parameter
// or a cursor's sort key) parses as the vocabulary kind, so it may bind
// under the kind's typed cast without risking a query execution error.
// text and picklist accept any string.
func parsesAsKind(kind, value string) bool {
	switch kind {
	case fieldcatalog.TypeMultiselect:
		var selected []string
		return strings.HasPrefix(strings.TrimSpace(value), "[") && json.Unmarshal([]byte(value), &selected) == nil && len(selected) > 0
	case fieldcatalog.TypeNumber:
		_, err := strconv.ParseFloat(value, 64)
		return err == nil
	case fieldcatalog.TypeCurrency:
		_, err := strconv.ParseInt(value, 10, 64)
		return err == nil
	case fieldcatalog.TypeDate:
		return isStorableCalendarDay(value)
	case fieldcatalog.TypeBoolean:
		return value == "true" || value == "false"
	case KindTimestamp:
		return parsesAsTimestamptz(value)
	default: // text, picklist
		return true
	}
}

// pgTimestamptzTextLayouts cover Postgres's timestamptz text output —
// the form a sorted cursor key round-trips through — with and without
// fractional seconds, under whole-hour (`+00`) and minute (`+05:30`)
// session-timezone offsets, plus the RFC 3339 spelling for good measure.
var pgTimestamptzTextLayouts = []string{
	"2006-01-02 15:04:05.999999-07",
	"2006-01-02 15:04:05.999999-07:00",
	time.RFC3339Nano,
}

func parsesAsTimestamptz(value string) bool {
	for _, layout := range pgTimestamptzTextLayouts {
		if _, err := time.Parse(layout, value); err == nil {
			return true
		}
	}
	return false
}

// kindOperandShape names the text form a kind's values take — the
// actionable half of a value-invalid refusal.
func kindOperandShape(kind string) string {
	switch kind {
	case fieldcatalog.TypeNumber:
		return "a number"
	case fieldcatalog.TypeCurrency:
		return "an integer minor-unit amount"
	case fieldcatalog.TypeDate:
		return "an ISO date (YYYY-MM-DD)"
	case fieldcatalog.TypeBoolean:
		return "true or false"
	case KindTimestamp:
		return "a timestamp"
	default: // text, picklist
		return "a string"
	}
}

// listBindCast is the explicit bind cast per vocabulary kind, so a
// text-form value (cursor key or query parameter) compares under the
// column's own type — never as text.
func listBindCast(kind string) string {
	switch kind {
	case fieldcatalog.TypeNumber:
		return "::numeric"
	case fieldcatalog.TypeDate:
		return "::date"
	case fieldcatalog.TypeBoolean:
		return "::boolean"
	case fieldcatalog.TypeCurrency:
		return "::bigint"
	case KindTimestamp:
		return "::timestamptz"
	default: // text, picklist
		return "::text"
	}
}

// TrailingColumns scans the columns a paged SELECT appends after the published
// ones — the sort's cursor key, a row id the projection does not carry — so the
// row scanner every other caller uses does not have to know they are there.
//
// Here rather than in one store because two lists already need it and the third
// would have copied it: a scanner that forgot a trailing destination fails at
// runtime with a column count nobody reads twice.
type TrailingColumns struct {
	Row  pgx.Row
	Dest []any
}

// Scan appends this page's own destinations to the caller's.
func (t TrailingColumns) Scan(dest ...any) error { return t.Row.Scan(append(dest, t.Dest...)...) }
