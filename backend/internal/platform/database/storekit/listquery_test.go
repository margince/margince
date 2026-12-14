// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// The list sort/filter vocabulary mechanics (CF-T05 AC-OPEN-1): parsing
// and refusing sort specs against a per-resource vocabulary, the
// NULLS-LAST keyset clause a sorted page continues with, the sorted
// cursor round trip, and the cf_* equality filter clauses — every
// refusal a typed 422 code, every identifier quoted, every value a bind
// parameter.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

var testVocab = SortVocabulary(map[string]SortField{
	"created_at": Column(KindTimestamp),
	"full_name":  Column(fieldcatalog.TypeText),
}, []fieldcatalog.Column{
	{Name: "cf_score", Type: fieldcatalog.TypeNumber},
	{Name: "cf_strategic", Type: fieldcatalog.TypeBoolean},
})

// noArgs is the binder for a vocabulary of plain columns: nothing in it renders
// an expression, so nothing here binds a parameter. A call means the fixture
// grew a reference sort and this file has to say what it binds.
//
//craft:ignore naked-any the parameter type is ParseListSort's own binder shape, which takes any bind value
func noArgs(any) int { panic("a plain-column vocabulary binds no sort parameters") }

func TestParseListSort_DefaultSpellings(t *testing.T) {
	for _, spec := range []*string{nil, new(""), new("-created_at,id")} {
		got, err := ParseListSort(context.Background(), spec, testVocab, noArgs)
		if err != nil || got != nil {
			t.Fatalf("ParseListSort(context.Background(), %v) = %v, %v — want the nil default sort", spec, got, err)
		}
	}
}

func TestParseListSort_SingleField(t *testing.T) {
	asc, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil || asc == nil || asc.desc || asc.name != "cf_score" {
		t.Fatalf("ascending cf_score: got %+v, %v", asc, err)
	}
	desc, err := ParseListSort(context.Background(), new("-full_name"), testVocab, noArgs)
	if err != nil || desc == nil || !desc.desc || desc.name != "full_name" {
		t.Fatalf("descending full_name: got %+v, %v", desc, err)
	}
}

func TestParseListSort_OutOfVocabularyRefused(t *testing.T) {
	for _, spec := range []string{"owner_id", "cf_retired_or_unknown", "-cf_retired_or_unknown", "-"} {
		_, err := ParseListSort(context.Background(), new(spec), testVocab, noArgs)
		var sortErr *SortError
		if !errors.As(err, &sortErr) || sortErr.Code != CodeSortFieldNotAllowed {
			t.Fatalf("ParseListSort(context.Background(), %q) err = %v, want SortError %s", spec, err, CodeSortFieldNotAllowed)
		}
	}
}

func TestParseListSort_MultiFieldRefused(t *testing.T) {
	_, err := ParseListSort(context.Background(), new("-created_at,full_name"), testVocab, noArgs)
	var sortErr *SortError
	if !errors.As(err, &sortErr) || sortErr.Code != CodeSortUnsupported {
		t.Fatalf("multi-field sort err = %v, want SortError %s", err, CodeSortUnsupported)
	}
}

func TestListSort_OrderBy(t *testing.T) {
	var def *ListSort
	if got := def.OrderBy(); got != " ORDER BY created_at DESC, id DESC" {
		t.Fatalf("default OrderBy = %q", got)
	}
	asc, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := asc.OrderBy(); got != ` ORDER BY "cf_score" ASC NULLS LAST, created_at DESC, id DESC` {
		t.Fatalf("ascending OrderBy = %q", got)
	}
	desc, err := ParseListSort(context.Background(), new("-cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := desc.OrderBy(); got != ` ORDER BY "cf_score" DESC NULLS LAST, created_at DESC, id DESC` {
		t.Fatalf("descending OrderBy = %q", got)
	}
}

func TestListSort_CursorKeySuffix(t *testing.T) {
	var def *ListSort
	if got := def.CursorKeySuffix(); got != "" {
		t.Fatalf("default CursorKeySuffix = %q, want empty", got)
	}
	s, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.CursorKeySuffix(); got != `, ("cf_score")::text AS "__cursor_key"` {
		t.Fatalf("CursorKeySuffix = %q", got)
	}
}

// keysetArgs is the arg-registering closure every clause builder takes.
func keysetArgs() (func(any) int, *[]any) {
	args := &[]any{}
	return func(v any) int { *args = append(*args, v); return len(*args) }, args
}

func TestKeysetClause_DefaultCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	id := ids.NewV7()
	var def *ListSort
	token := mustEncodePageCursor(t, def, nil, at, id)

	arg, args := keysetArgs()
	clause, err := def.KeysetClause("list", token, arg)
	if err != nil {
		t.Fatal(err)
	}
	if clause != "(created_at, id) < ($1, $2)" {
		t.Fatalf("clause = %q", clause)
	}
	if len(*args) != 2 || !(*args)[0].(time.Time).Equal(at) || (*args)[1] != id {
		t.Fatalf("args = %v", *args)
	}
}

func TestKeysetClause_SortedCursorRoundTrip(t *testing.T) {
	s, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	id := ids.NewV7()
	key := "42.5"
	token := mustEncodePageCursor(t, s, &key, at, id)

	arg, args := keysetArgs()
	clause, err := s.KeysetClause("list", token, arg)
	if err != nil {
		t.Fatal(err)
	}
	want := `("cf_score" > $1::numeric OR ("cf_score" = $1::numeric AND (created_at, id) < ($2, $3)) OR "cf_score" IS NULL)`
	if clause != want {
		t.Fatalf("clause = %q, want %q", clause, want)
	}
	if len(*args) != 3 || (*args)[0] != "42.5" {
		t.Fatalf("args = %v", *args)
	}
}

func TestKeysetClause_DescendingComparesBelow(t *testing.T) {
	s, err := ParseListSort(context.Background(), new("-cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	key := "10"
	token := mustEncodePageCursor(t, s, &key, time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC), ids.NewV7())
	arg, _ := keysetArgs()
	clause, err := s.KeysetClause("list", token, arg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, `"cf_score" < $1::numeric`) {
		t.Fatalf("descending clause must continue BELOW the key, got %q", clause)
	}
}

func TestKeysetClause_NullKeyContinuesInsideNullTail(t *testing.T) {
	s, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	token := mustEncodePageCursor(t, s, nil, time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC), ids.NewV7())
	arg, _ := keysetArgs()
	clause, err := s.KeysetClause("list", token, arg)
	if err != nil {
		t.Fatal(err)
	}
	if clause != `("cf_score" IS NULL AND (created_at, id) < ($1, $2))` {
		t.Fatalf("null-key clause = %q", clause)
	}
}

// A cursor minted under one sort must not continue a differently-sorted
// list — the keyset tuple would be meaningless, so the token is refused
// with the mismatch's own type (the contract's cursor_param_mismatch,
// distinct from an undecodable token) rather than silently misordering
// the page.
func TestKeysetClause_SortMismatchIsTypedMismatch(t *testing.T) {
	sorted, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	descending, err := ParseListSort(context.Background(), new("-cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	var def *ListSort
	key := "1"
	at, id := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC), ids.NewV7()

	cases := map[string]struct {
		mintedBy *ListSort
		readBy   *ListSort
	}{
		"sorted cursor on a default list":       {sorted, def},
		"default cursor on a sorted list":       {def, sorted},
		"ascending cursor on a descending sort": {sorted, descending},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			token := mustEncodePageCursor(t, c.mintedBy, &key, at, id)
			arg, _ := keysetArgs()
			_, err := c.readBy.KeysetClause("list", token, arg)
			if _, ok := errors.AsType[*CursorSortMismatchError](err); !ok {
				t.Fatalf("err = %v, want CursorSortMismatchError", err)
			}
		})
	}
}

// A token whose JSON decodes but whose sort key does not parse as the
// sort column's kind is a malformed cursor — a crafted key must answer
// the client-fault type, never reach the typed bind cast where Postgres
// would fail the whole query (22P02 → 500).
func TestKeysetClause_UnparseableSortKeyIsMalformed(t *testing.T) {
	vocab := SortVocabulary(map[string]SortField{
		"created_at": Column(KindTimestamp),
	}, []fieldcatalog.Column{
		{Name: "cf_score", Type: fieldcatalog.TypeNumber},
		{Name: "cf_budget", Type: fieldcatalog.TypeCurrency},
		{Name: "cf_renewal", Type: fieldcatalog.TypeDate},
		{Name: "cf_strategic", Type: fieldcatalog.TypeBoolean},
	})
	at, id := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC), ids.NewV7()

	for field, badKey := range map[string]string{
		"cf_score":     "abc",
		"cf_budget":    "12.50",
		"cf_renewal":   "July 11",
		"cf_strategic": "maybe",
		"created_at":   "yesterday",
	} {
		t.Run(field, func(t *testing.T) {
			s, err := ParseListSort(context.Background(), new(field), vocab, noArgs)
			if err != nil {
				t.Fatal(err)
			}
			token := mustEncodeOpaque(t, Cursor{Scope: "list", CreatedAt: at, ID: id, SortField: field, SortKey: &badKey})
			arg, _ := keysetArgs()
			_, err = s.KeysetClause("list", token, arg)
			if _, ok := errors.AsType[*MalformedCursorError](err); !ok {
				t.Fatalf("sort key %q under %s: err = %v, want MalformedCursorError", badKey, field, err)
			}
		})
	}
}

// The timestamptz core columns are a kind the custom-column grammar does not
// cover. Their cursor keys take Postgres's text form and bind under their own
// cast, so a minted token round-trips.
func TestKeysetClause_CoreKindKeysRoundTrip(t *testing.T) {
	vocab := SortVocabulary(map[string]SortField{
		"updated_at": Column(KindTimestamp),
	}, nil)
	at, id := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC), ids.NewV7()

	for field, tc := range map[string]struct{ key, wantCast string }{
		"updated_at": {key: "2026-07-11 12:00:00.123456+00", wantCast: "::timestamptz"},
	} {
		t.Run(field, func(t *testing.T) {
			s, err := ParseListSort(context.Background(), new(field), vocab, noArgs)
			if err != nil {
				t.Fatal(err)
			}
			key := tc.key
			token := mustEncodePageCursor(t, s, &key, at, id)
			arg, _ := keysetArgs()
			clause, err := s.KeysetClause("list", token, arg)
			if err != nil {
				t.Fatalf("KeysetClause(%s key %q): %v", field, key, err)
			}
			if !strings.Contains(clause, "$1"+tc.wantCast) {
				t.Fatalf("clause = %q, want the %s bind cast", clause, tc.wantCast)
			}
		})
	}
}

func TestCustomFilterClauses_EqualityPerType(t *testing.T) {
	active := []fieldcatalog.Column{
		{Name: "cf_tier", Type: fieldcatalog.TypeText},
		{Name: "cf_score", Type: fieldcatalog.TypeNumber},
		{Name: "cf_strategic", Type: fieldcatalog.TypeBoolean},
		{Name: "cf_budget", Type: fieldcatalog.TypeCurrency},
		{Name: "cf_renewal", Type: fieldcatalog.TypeDate},
	}
	arg, args := keysetArgs()
	clauses, err := CustomFilterClauses(active, map[string]string{
		"cf_tier": "gold", "cf_score": "42.5", "cf_strategic": "true",
		"cf_budget": "129900", "cf_renewal": "2026-07-11",
	}, arg)
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic (sorted) clause order, quoted identifiers, typed casts.
	want := []string{
		`"cf_budget" = $1::bigint`,
		`"cf_renewal" = $2::date`,
		`"cf_score" = $3::numeric`,
		`"cf_strategic" = $4::boolean`,
		`"cf_tier" = $5::text`,
	}
	if strings.Join(clauses, " AND ") != strings.Join(want, " AND ") {
		t.Fatalf("clauses = %v, want %v", clauses, want)
	}
	if len(*args) != 5 || (*args)[4] != "gold" {
		t.Fatalf("args = %v", *args)
	}
}

func TestCustomFilterClauses_UnknownOrRetiredRefused(t *testing.T) {
	arg, _ := keysetArgs()
	_, err := CustomFilterClauses([]fieldcatalog.Column{{Name: "cf_tier", Type: fieldcatalog.TypeText}},
		map[string]string{"cf_retired_or_unknown": "x"}, arg)
	var pred *PredicateError
	if !errors.As(err, &pred) || pred.Code != CodeFilterFieldNotAllowed {
		t.Fatalf("err = %v, want PredicateError %s", err, CodeFilterFieldNotAllowed)
	}
}

func TestCustomFilterClauses_MalformedValueRefused(t *testing.T) {
	active := []fieldcatalog.Column{
		{Name: "cf_score", Type: fieldcatalog.TypeNumber},
		{Name: "cf_strategic", Type: fieldcatalog.TypeBoolean},
		{Name: "cf_budget", Type: fieldcatalog.TypeCurrency},
		{Name: "cf_renewal", Type: fieldcatalog.TypeDate},
	}
	for name, bad := range map[string]string{
		"cf_score": "not-a-number", "cf_strategic": "maybe",
		"cf_budget": "12.50", "cf_renewal": "July 11",
	} {
		arg, _ := keysetArgs()
		_, err := CustomFilterClauses(active, map[string]string{name: bad}, arg)
		var pred *PredicateError
		if !errors.As(err, &pred) || pred.Code != CodeFilterValueInvalid {
			t.Fatalf("%s=%q err = %v, want PredicateError %s", name, bad, err, CodeFilterValueInvalid)
		}
	}
}

func TestCustomFilterClauses_EmptyFilterIsNoClause(t *testing.T) {
	arg, _ := keysetArgs()
	clauses, err := CustomFilterClauses(nil, nil, arg)
	if err != nil || clauses != nil {
		t.Fatalf("empty filters: got %v, %v", clauses, err)
	}
}

// The refusal a log line and a debugging session actually read. A SortError
// that printed only its machine code would name what went wrong without
// naming what it went wrong ON, which is the whole of the remedy: the field
// came off the caller's own query string.
//
// Here rather than through a store, which is where it used to be asserted: the
// formatting is a pure function of two strings, and reaching it through a
// booted app and a migrated Postgres proved nothing about it that this does
// not.
func TestSortError_NamesTheFieldAndTheCode(t *testing.T) {
	err := &SortError{Message: "not_a_real_field is not sortable", Code: CodeSortFieldNotAllowed}

	msg := err.Error()
	if !strings.Contains(msg, "not_a_real_field") {
		t.Errorf("Error() = %q and does not name the field — the remedy is to change that field", msg)
	}
	if !strings.Contains(msg, CodeSortFieldNotAllowed) {
		t.Errorf("Error() = %q and does not carry %q, which is what a caller matches on",
			msg, CodeSortFieldNotAllowed)
	}
}

// A token that does not decode at all, as against one that decodes to a
// position the sort cannot continue. Both are the client's fault and both must
// be refused before the query, but they fail at different steps and only one
// of them was covered: DecodeCursor rejects this one before KeysetClause has a
// sort to compare against, so a nil ListSort reaches it too.
func TestKeysetClause_UndecodableTokenIsMalformed(t *testing.T) {
	sorted, err := ParseListSort(context.Background(), new("cf_score"), testVocab, noArgs)
	if err != nil {
		t.Fatal(err)
	}
	var def *ListSort

	for name, s := range map[string]*ListSort{"default list": def, "sorted list": sorted} {
		t.Run(name, func(t *testing.T) {
			arg, _ := keysetArgs()
			_, err := s.KeysetClause("list", "not-a-valid-base64url-token!!", arg)
			if _, ok := errors.AsType[*MalformedCursorError](err); !ok {
				t.Fatalf("err = %v, want MalformedCursorError — an undecodable token must not reach "+
					"the query, where Postgres would answer a 500 for a caller's typo", err)
			}
		})
	}
}

// mustEncodePageCursor mints a token the test needs to exist. A refusal here is
// the FIXTURE being wrong — the instants are fixed, in-range ones — so it fails
// the test rather than leaving an empty token to be asserted against.
func mustEncodePageCursor(t *testing.T, s *ListSort, sortKey *string, at time.Time, id ids.UUID) string {
	t.Helper()
	token, err := s.EncodePageCursor("list", sortKey, at, id)
	if err != nil {
		t.Fatalf("minting a page cursor: %v", err)
	}
	return token
}

func mustEncodeOpaque(t *testing.T, c Cursor) string {
	t.Helper()
	token, err := EncodeOpaque(c)
	if err != nil {
		t.Fatalf("minting a cursor: %v", err)
	}
	return token
}

// Only a single text value is cut to the key bound: an array column has no
// left(), and every other kind keeps its own ordering.
func TestListSort_OnlySingleTextValuesAreCutToTheKeyBound(t *testing.T) {
	vocab := map[string]SortField{
		"title":  Column(fieldcatalog.TypeText),
		"stage":  Column(fieldcatalog.TypePicklist),
		"tags":   Column(fieldcatalog.TypeMultiselect),
		"score":  Column(fieldcatalog.TypeNumber),
		"opened": Column(KindTimestamp),
	}
	cut := map[string]bool{"title": true, "stage": true}
	for name := range vocab {
		sorted, err := ParseListSort(context.Background(), new(name), vocab, noArgs)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if got := strings.Contains(sorted.OrderBy(), "left("); got != cut[name] {
			t.Errorf("sorting by %s: cut to the key bound = %v, want %v (%s)", name, got, cut[name], sorted.OrderBy())
		}
	}
}

// A multiselect column holds an array, which a one-value keyset cursor cannot
// continue, so the vocabulary refuses it as a sort rather than answering a
// first page and failing the second.
func TestSortVocabularyOmitsAnArrayColumn(t *testing.T) {
	vocab := SortVocabulary(nil, []fieldcatalog.Column{
		{Name: "cf_tags", Type: fieldcatalog.TypeMultiselect},
		{Name: "cf_title", Type: fieldcatalog.TypeText},
	})
	if _, ok := vocab["cf_tags"]; ok {
		t.Error("a multiselect column is offered as a sort, so its second page cannot be requested")
	}
	if _, ok := vocab["cf_title"]; !ok {
		t.Error("a text column is missing from the sort vocabulary")
	}
	_, err := ParseListSort(context.Background(), new("cf_tags"), vocab, noArgs)
	var refused *SortError
	if !errors.As(err, &refused) || refused.Code != CodeSortFieldNotAllowed {
		t.Errorf("sorting by a multiselect answered %v, want the %s refusal", err, CodeSortFieldNotAllowed)
	}
}

func TestAMultiselectListFilterComparesSetsWithOneTypedParameter(t *testing.T) {
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	columns := []fieldcatalog.Column{{Name: "cf_tags", Type: fieldcatalog.TypeMultiselect}}
	clauses, err := CustomFilterClauses(columns, map[string]string{"cf_tags": `["North","West"]`}, arg)
	if err != nil {
		t.Fatal(err)
	}
	if len(clauses) != 1 || clauses[0] != `("cf_tags" @> $1::text[] AND "cf_tags" <@ $1::text[])` {
		t.Fatalf("clauses=%v", clauses)
	}
	if !reflect.DeepEqual(args, []any{[]string{"North", "West"}}) {
		t.Fatalf("args=%#v", args)
	}
	for _, bad := range []string{`North`, `null`, `[]`, `[1]`, `{"North":true}`} {
		if _, err := CustomFilterClauses(columns, map[string]string{"cf_tags": bad}, arg); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestASortCarriesTheCTEItsExpressionReadsOnce(t *testing.T) {
	vocab := map[string]SortField{
		"due": {
			Kind: KindTimestamp,
			Expr: func(context.Context, func(any) int) (string, error) { return "(SELECT max(d) FROM gated)", nil },
			With: func(_ context.Context, arg func(any) int) (string, error) {
				return "gated AS MATERIALIZED (SELECT d FROM t WHERE owner = $" + string(rune('0'+arg("me"))) + ")", nil
			},
		},
		"created_at": Column(KindTimestamp),
	}
	var bound []any
	arg := func(v any) int { bound = append(bound, v); return len(bound) }
	spec := "-due"
	sorted, err := ParseListSort(context.Background(), &spec, vocab, arg)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sorted.With(), "gated AS MATERIALIZED (SELECT d FROM t WHERE owner = $1)"; got != want {
		t.Errorf("With() = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(bound, []any{"me"}) {
		t.Errorf("bound %v, want the CTE's own argument once", bound)
	}
	plain := "created_at"
	if got := mustParse(t, &plain, vocab, arg).With(); got != "" {
		t.Errorf("a sort with no CTE rendered %q", got)
	}
	var none *ListSort
	if none.With() != "" {
		t.Error("the default sort carries a CTE")
	}
}

func mustParse(t *testing.T, spec *string, vocab map[string]SortField, arg func(any) int) *ListSort {
	t.Helper()
	sorted, err := ParseListSort(context.Background(), spec, vocab, arg)
	if err != nil {
		t.Fatal(err)
	}
	return sorted
}
