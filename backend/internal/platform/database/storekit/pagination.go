// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Page is a keyset-paginated result window.
type Page struct {
	NextCursor string
	HasMore    bool
	// Total is how many rows match, ignoring the cursor and the page size,
	// for the reads that count. Nil means this read did not count — never
	// that it counted zero, which is why it is a pointer: a plain 0 would
	// make "we do not know" and "there is nothing" the same wire value, and
	// a list that stopped counting would report itself empty.
	Total *int
}

// PageInfo answers the page as the contract spells it. An empty cursor is
// omitted, because an empty token is not a page a caller could ask for.
func (p Page) PageInfo() commonapi.PageInfo {
	info := commonapi.PageInfo{HasMore: p.HasMore, Total: p.Total}
	if p.NextCursor != "" {
		info.NextCursor = &p.NextCursor
	}
	return info
}

// Cursor is the opaque keyset token: the last row's (created_at, id) under the
// default -created_at,id sort. An offset page mints one when HasMore, so reading
// on walks the keyset. A non-default sort (listquery.go) adds the sort field, its
// direction and the last row's key as Postgres text, nil in the NULL tail. So a
// token can only continue the ordering it was minted under.
type Cursor struct {
	// Scope names the list that minted the token, so a token from another
	// list is refused instead of continuing an unrelated keyset.
	Scope     string    `json:"r,omitempty"`
	CreatedAt time.Time `json:"t"`
	ID        ids.UUID  `json:"id"`
	SortField string    `json:"s,omitempty"`
	SortDesc  bool      `json:"d,omitempty"`
	SortKey   *string   `json:"v,omitempty"`
}

// EncodeCursor mints the token that continues a page after this row.
//
// It ANSWERS an error rather than returning an empty token, because the caller
// pairs what comes back with HasMore: true. A position that cannot be written
// down would otherwise reach the client as "there is another page, and here is
// nothing to fetch it with" — a page they can ask for and never receive, silent
// on the server and permanent for that list.
//
// The failure is reachable. time.Time refuses to marshal an instant outside
// years 0000-9999, and Postgres timestamptz reaches year 294276, so a row with
// an absurd-but-storable created_at produces exactly this. Every caller is a
// store method that already answers an error, so there is a channel for it.
func EncodeCursor(scope string, createdAt time.Time, id ids.UUID) (string, error) {
	return EncodeOpaque(Cursor{Scope: scope, CreatedAt: createdAt, ID: id})
}

// SweepCursor is a position in one of several streams: which stream the page
// stopped in, and where inside that stream it stopped.
//
// The stream half lets a reader refuse a token minted for another stream
// rather than resume a keyset in the wrong table. The inner half stays opaque
// here, because this type carries a position, not a meaning.
type SweepCursor struct {
	Stream string `json:"s"`
	Inner  string `json:"c"`
}

// EncodeSweepCursor renders a resume position opaquely: a caller never builds
// or edits one.
//
// It answers an error rather than an empty token because the caller pairs the
// result with "there is more" — a silent empty cursor there would report a
// remainder with no way to reach it, which is the defect a resumable sweep
// exists to remove.
func EncodeSweepCursor(position SweepCursor) (string, error) { return EncodeOpaque(position) }

// DecodeSweepCursor reads a resume position back. An empty token is the start
// of the walk, not a fault.
//
// It answers MalformedCursorError for anything this package could not have
// minted. Whether the CALLER still walks the stream named is a different
// question with a different answer — a narrowed request, or a grant lost
// between pages, is not the caller mistyping a token — so it is left to the
// provider, which knows its own vocabulary.
func DecodeSweepCursor(token string) (SweepCursor, error) {
	if token == "" {
		return SweepCursor{}, nil
	}
	position, err := DecodeOpaque[SweepCursor](token)
	if err != nil {
		return SweepCursor{}, err
	}
	// Well-formed JSON is not yet a position: `{}` unmarshals cleanly and
	// leaves an unnamed stream, which would resume a sweep from nowhere.
	if position.Stream == "" {
		return SweepCursor{}, &MalformedCursorError{}
	}
	return position, nil
}

// MalformedCursorError is a client fault: the opaque keyset token is
// client-supplied input, so failing to decode it — or a decoded sort key
// that does not parse as the sort column's kind — maps to a 4xx at the
// transport (httperr), never a 500.
type MalformedCursorError struct{}

func (*MalformedCursorError) Error() string { return "store: malformed cursor" }

// CursorSortMismatchError is the other cursor client fault. The token
// decodes fine but was minted under a different sort or for a different list.
// The contract promises 422 cursor_param_mismatch for it, so it stays apart
// from MalformedCursorError. The caller drops the cursor or restores the sort.
type CursorSortMismatchError struct{}

func (*CursorSortMismatchError) Error() string {
	return "store: cursor was minted under a different sort"
}

// DecodeCursor reads a token the list named by scope minted. A token from
// another list, or one minted before tokens carried a scope, is a
// CursorSortMismatchError: the caller restarts the walk without a cursor.
func DecodeCursor(scope, token string) (Cursor, error) {
	c, err := DecodeOpaque[Cursor](token)
	if err != nil {
		return Cursor{}, err
	}
	// Well-formed JSON is not yet a position. `null` and `{}` both unmarshal
	// cleanly and leave the keyset at its zero value, which every caller reads
	// as the TOP of the list — so a token nobody minted would silently restart
	// the walk rather than being refused. Both halves of the tuple have to be
	// there: an absent id is the tell on one side, and a zero instant on the
	// other would order before every real row.
	if c.CreatedAt.IsZero() || c.ID == (ids.UUID{}) {
		return Cursor{}, &MalformedCursorError{}
	}
	if c.Scope != scope {
		return Cursor{}, &CursorSortMismatchError{}
	}
	return c, nil
}

// idCursor is the position of a page an id keyset walks. It holds the last id
// of the page before, and the scope of the paging that minted it. A token from
// another filter or list names a different scope, so it is refused rather
// than starting an arbitrary tail.
type idCursor struct {
	Scope string   `json:"s"`
	After ids.UUID `json:"a"`
}

// CursorScope names one paging: the thing paged and what narrows it, such as
// a resource and its filter, or a list. JSON writes a map's keys in order, so
// one filter spelt in two key orders is one scope.
//
//craft:ignore naked-any a scope is built from whichever values name the paging
func CursorScope(parts ...any) (string, error) {
	raw, err := json.Marshal(parts)
	if err != nil {
		return "", fmt.Errorf("store: naming a cursor scope: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:12]), nil
}

// DecodeIDCursor reads the cursor of a page Query.SelectPage walks, for the
// paging scope names. An empty token reads the first page.
func DecodeIDCursor(scope, token string) (*ids.UUID, error) {
	if token == "" {
		return nil, nil //nolint:nilnil // no cursor is the first page, the after SelectPage reads as nil
	}
	position, err := DecodeOpaque[idCursor](token)
	if err != nil {
		return nil, err
	}
	if position.Scope != scope || position.After == (ids.UUID{}) {
		return nil, &MalformedCursorError{}
	}
	return &position.After, nil
}

// IDPage is the Page that continues a Query.SelectPage answer within scope,
// whose cursor DecodeIDCursor reads back.
func IDPage(scope string, matched []ids.UUID, more bool) (Page, error) {
	if !more || len(matched) == 0 {
		return Page{}, nil
	}
	token, err := EncodeOpaque(idCursor{Scope: scope, After: matched[len(matched)-1]})
	if err != nil {
		return Page{}, err
	}
	return Page{HasMore: true, NextCursor: token}, nil
}

// SQLf keeps store-side SQL assembly lines readable; arguments are
// always positional parameters or fixed identifiers, never user input.
func SQLf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

// ClampLimit applies the contract's CAP-PAGE bounds (default 50, max 200).
func ClampLimit(limit *int) int {
	switch {
	case limit == nil:
		return 50
	case *limit < 1:
		return 1
	case *limit > 200:
		return 200
	default:
		return *limit
	}
}

// QuickFindQuery is a list's q without its outer spaces, and false when nothing
// is left: a box holding only spaces asks for no filter.
func QuickFindQuery(q *string) (string, bool) {
	if q == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(*q)
	return trimmed, trimmed != ""
}

// QuickFindClause renders the list-q predicate: the full-text match
// (websearch syntax, accent-folded) OR a trigram contains-match on the
// entity's name expression — the as-you-type quick-find ("Rech" finds
// "Rechnung GmbH", "Muller" finds "Müller") that token-based tsquery
// cannot serve. The contains-match folds apostrophes on both sides
// ("oreilly" finds "Tim O'Reilly"; f_unaccent maps the typographic ’
// to ' first, so every spelling collapses the same way). nameExpr must
// mirror the expression of the entity's *_name_trgm index so the LIKE
// stays indexed. The query is a bind parameter with its LIKE
// metacharacters escaped: `%` and `_` search for themselves.
func QuickFindClause(pos int, nameExpr string) string {
	return QuickFindClauseWith(pos, nameExpr, Identifier{})
}

// Identifier is a record's identifier table — the addresses and domains contacts
// paste in when they are not typing a name.
//
// Table is joined by FK to the row's own id, and Column stores lower-cased
// values under a CHECK. The exact arm uses the unique index on the value. The
// contains arm reads a trigram index on f_fold_apostrophes(lower(Column)).
type Identifier struct {
	Table  string
	FK     string
	Column string
}

// QuickFindClauseWith is QuickFindClause plus the identifier arm.
//
// A rep who pastes an address into the contact search was told "no contacts
// match these filters" for somebody plainly in the CRM, because the query only
// ever read the name index. The address lives one table away and is the thing
// most often copied out of a mail client, so it is the identifier a search has
// to answer for.
func QuickFindClauseWith(pos int, nameExpr string, id Identifier) string {
	clause := fmt.Sprintf(`search_tsv @@ websearch_to_tsquery('simple', f_unaccent($%[1]d))
	   OR f_fold_apostrophes(lower(%[2]s)) LIKE '%%' || %[3]s || '%%'`,
		pos, nameExpr, EscapeLikeSQL(fmt.Sprintf("f_fold_apostrophes(lower($%d))", pos)))
	if id.Table != "" {
		clause += "\n\t   OR " + id.MatchSQL(pos, "id")
	}
	return "(" + clause + ")"
}

// The identifier columns of the record types a pasted handle names. The
// contact, company and lead lists and the cross-object search all read them here.
var (
	ContactEmails  = Identifier{Table: "contact_email", FK: "contact_id", Column: "email"}
	CompanyDomains = Identifier{Table: "company_domain", FK: "company_id", Column: "domain"}
	LeadEmails     = Identifier{Table: "lead", FK: "id", Column: "email"}
)

// DomainTerm is the part of a pasted address after the "@", or the query as it
// is when there is none. A company is found by its domain, so a sender's
// address finds the account as readily as the bare domain does.
func DomainTerm(q string) string {
	if _, domain, found := strings.Cut(q, "@"); found && domain != "" {
		return domain
	}
	return q
}

// ExactSQL is true when a live identifier row of the record equals the query at
// pos. The ARRAY is built once, so the primary key joins the bitmap union over
// the name indexes. `IN (SELECT ...)` or EXISTS runs per row and scans the table.
// Ranking uses this arm for whole identifiers and PrefixSQL for typed address prefixes.
func (id Identifier) ExactSQL(pos int, idColumn string) string {
	return id.arraySQL(idColumn, fmt.Sprintf("%s = lower(btrim($%d))", id.Column, pos))
}

// ContainsSQL is true when a live identifier row of the record contains the
// query at pos. It spells the expression the identifier's trigram index holds,
// and escapes the query so `%` and `_` search for themselves.
func (id Identifier) ContainsSQL(pos int, idColumn string) string {
	return id.arraySQL(idColumn, fmt.Sprintf("f_fold_apostrophes(lower(%s)) LIKE '%%' || %s || '%%'",
		id.Column, EscapeLikeSQL(fmt.Sprintf("f_fold_apostrophes(lower(btrim($%d)))", pos))))
}

// PrefixSQL matches a literal identifier prefix using the same folding as discovery.
func (id Identifier) PrefixSQL(pos int, idColumn string) string {
	return id.arraySQL(idColumn, fmt.Sprintf("f_fold_apostrophes(lower(%s)) LIKE %s || '%%'", id.Column, EscapeLikeSQL(fmt.Sprintf("f_fold_apostrophes(lower(btrim($%d)))", pos))))
}

// MatchSQL finds a record by a whole identifier or by a fragment of one.
func (id Identifier) MatchSQL(pos int, idColumn string) string {
	return id.ExactSQL(pos, idColumn) + " OR " + id.ContainsSQL(pos, idColumn)
}

func (id Identifier) arraySQL(idColumn, predicate string) string {
	return fmt.Sprintf(`%s = ANY (ARRAY(SELECT %s FROM %s
	              WHERE archived_at IS NULL AND %s))`, idColumn, id.FK, id.Table, predicate)
}
