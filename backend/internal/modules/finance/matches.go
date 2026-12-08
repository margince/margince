// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

// Suggested links between the source's unlinked customers and companies, and
// the bulk confirmation that writes them. A suggestion writes nothing; only an
// administrator's confirmation makes a link (sourcecustomers.go).

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CompanyMatcher answers the companies one accounting customer may be, best
// first. Compose binds it to the company dedupe engine. So a suggestion here
// and a duplicate on the dedupe queue follow one set of rules.
type CompanyMatcher interface {
	MatchCompanies(ctx context.Context, tx pgx.Tx, name, domain string) ([]CompanyCandidate, error)
	// MatchKeys answers the strings one of which a customer's name or domain
	// contains, folded by matchKeySQL, whenever MatchCompanies may answer the
	// company for that customer. No keys means no customer may select it.
	MatchKeys(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) ([]string, error)
}

// CompanyCandidate is one company a customer may be, and why.
type CompanyCandidate struct {
	CompanyID ids.CompanyID
	Reason    crmcontracts.FinanceCustomerMatchReason
}

const (
	// matchScanLimit bounds the directory entries one page of suggestions
	// reads, so a directory with few matches answers in bounded time.
	matchScanLimit = 400
	// matchScanBatch is how many unlinked entries one read takes.
	matchScanBatch = 100
	// confirmLimit is the contract's maxItems for one bulk confirmation.
	confirmLimit = 100
)

// WithCompanyMatcher binds the engine suggestions are made with.
func (s *Store) WithCompanyMatcher(matcher CompanyMatcher) *Store {
	s.matcher = matcher
	return s
}

// unlinkedEntry is one directory entry with no live link.
type unlinkedEntry struct {
	externalID, name, domain string
}

func (e unlinkedEntry) match(company crmcontracts.FinanceLinkedCompany, reason crmcontracts.FinanceCustomerMatchReason) crmcontracts.FinanceCustomerMatch {
	out := crmcontracts.FinanceCustomerMatch{ExternalId: e.externalID, DisplayName: e.name, Company: company, Reason: reason}
	if e.domain != "" {
		out.Domain = &e.domain
	}
	return out
}

// requireMatchReader is the grant every suggestion read needs: the directory's,
// and the company grant, since a suggestion names a company.
func requireMatchReader(ctx context.Context) error {
	if err := auth.Require(ctx, objectIntegrations, principal.ActionRead); err != nil {
		return err
	}
	return auth.Require(ctx, "company", principal.ActionRead)
}

// SuggestMatches answers one page of suggestions over the unlinked directory
// in name order. The page ends at limit suggestions or after matchScanLimit
// entries, whichever comes first, and its cursor resumes after the last entry
// read.
func (s *Store) SuggestMatches(
	ctx context.Context, cursor *string, limit *int,
) ([]crmcontracts.FinanceCustomerMatch, crmcontracts.PageInfo, error) {
	if err := requireMatchReader(ctx); err != nil {
		return nil, crmcontracts.PageInfo{}, err
	}
	position, resumes, err := decodeDirectoryCursor(cursor)
	if err != nil {
		return nil, crmcontracts.PageInfo{}, err
	}
	var after *directoryPosition
	if resumes {
		after = &position
	}
	size := storekit.ClampLimit(limit)
	out := []crmcontracts.FinanceCustomerMatch{}
	var page crmcontracts.PageInfo
	err = s.matchTx(ctx, func(tx pgx.Tx) error {
		conn, connected, err := readConnection(ctx, tx)
		if err != nil || !connected {
			return err
		}
		scanned := 0
		return walkUnlinked(ctx, tx, conn.id, after, func(entry unlinkedEntry) (bool, error) {
			scanned++
			match, found, err := s.suggestionFor(ctx, tx, entry)
			if err != nil {
				return false, err
			}
			if found {
				out = append(out, match)
			}
			if len(out) < size && scanned < matchScanLimit {
				return false, nil
			}
			return true, nextPage(ctx, tx, conn.id, directoryPosition{Name: entry.name, ID: entry.externalID}, &page)
		})
	})
	return out, page, err
}

// nextPage points the page past the last entry read. The page is the last one
// only when no unlinked entry follows; a later page may still suggest nothing.
func nextPage(
	ctx context.Context, tx pgx.Tx, connectionID ids.UUID, last directoryPosition, page *crmcontracts.PageInfo,
) error {
	following, err := readUnlinkedEntries(ctx, tx, connectionID, &last, 1)
	if err != nil || len(following) == 0 {
		return err
	}
	next, err := storekit.EncodeOpaque(last)
	if err != nil {
		return err
	}
	*page = crmcontracts.PageInfo{HasMore: true, NextCursor: &next}
	return nil
}

// decodeDirectoryCursor answers the position a cursor resumes after, and
// false for the first page.
func decodeDirectoryCursor(cursor *string) (directoryPosition, bool, error) {
	if cursor == nil || *cursor == "" {
		return directoryPosition{}, false, nil
	}
	position, err := storekit.DecodeOpaque[directoryPosition](*cursor)
	if err != nil || position.ID == "" {
		return directoryPosition{}, false, fmt.Errorf("%w: the cursor is not one this list issued", apperrors.ErrInvalidArgument)
	}
	return position, true, nil
}

// suggestionFor is the entry's one suggestion, if any: the best candidate the
// caller may link onto. Both pages ask it, so they agree on every pair. A
// company the caller sees but may not write is passed over, because confirming
// it would be refused (linkInTx).
func (s *Store) suggestionFor(
	ctx context.Context, tx pgx.Tx, entry unlinkedEntry,
) (crmcontracts.FinanceCustomerMatch, bool, error) {
	candidates, err := s.matcher.MatchCompanies(ctx, tx, entry.name, entry.domain)
	if err != nil || len(candidates) == 0 {
		return crmcontracts.FinanceCustomerMatch{}, false, err
	}
	visible, err := visibleCompanies(ctx, tx, candidates)
	if err != nil {
		return crmcontracts.FinanceCustomerMatch{}, false, err
	}
	for _, candidate := range candidates {
		company, ok := visible[candidate.CompanyID]
		if !ok {
			continue
		}
		writable, err := auth.WritableBy(ctx, tx, "company", candidate.CompanyID.UUID)
		if err != nil {
			return crmcontracts.FinanceCustomerMatch{}, false, err
		}
		if writable {
			return entry.match(company, candidate.Reason), true, nil
		}
	}
	return crmcontracts.FinanceCustomerMatch{}, false, nil
}

func readUnlinkedEntries(
	ctx context.Context, tx pgx.Tx, connectionID ids.UUID, after *directoryPosition, limit int,
) ([]unlinkedEntry, error) {
	args := []any{connectionID, limit}
	keyset := ""
	if after != nil {
		args = append(args, after.Name, after.ID)
		keyset = "AND (c.display_name, c.external_customer_id) > ($3, $4)"
	}
	return scanUnlinked(tx.Query(ctx, `
		SELECT c.external_customer_id, c.display_name, coalesce(c.domain, '')
		  FROM finance_external_customer c
		 WHERE c.connection_id = $1 `+keyset+`
		   AND `+unlinkedSQL+`
		 ORDER BY c.display_name, c.external_customer_id
		 LIMIT $2`, args...))
}

// unlinkedSQL holds for a directory entry c with no live link.
const unlinkedSQL = `NOT EXISTS (SELECT 1 FROM finance_customer_link l
		                    WHERE l.connection_id = c.connection_id
		                      AND l.external_customer_id = c.external_customer_id
		                      AND l.archived_at IS NULL)`

// matchKeySQL folds a name or domain for a match key comparison. It composes
// compatibility forms as the CJK matcher does. It lowers the case, folds the
// final sigma, and drops accents, spaces and punctuation. Both sides of the
// comparison are folded by it. idx_finance_external_customer_match_key holds
// it over directoryMatchText, so a key is found by its trigrams.
func matchKeySQL(expr string) string {
	return `regexp_replace(replace(f_unaccent(lower(normalize(` + expr + `, NFKC))), 'ς', 'σ'), '[^[:alnum:]]+', '', 'g')`
}

// directoryMatchText is a directory entry's name and domain as one string.
const directoryMatchText = `c.display_name || ' ' || coalesce(c.domain, '')`

// readKeyedUnlinked answers the unlinked entries whose name or domain contains
// one of the keys, in name order. A key that folds to nothing matches nothing.
func readKeyedUnlinked(ctx context.Context, tx pgx.Tx, connectionID ids.UUID, keys []string) ([]unlinkedEntry, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	query, args := keyedUnlinkedQuery(connectionID, keys)
	return scanUnlinked(tx.Query(ctx, query, args...))
}

// keyedUnlinkedQuery is readKeyedUnlinked's statement, one arm for each key.
func keyedUnlinkedQuery(connectionID ids.UUID, keys []string) (string, []any) {
	args := []any{connectionID}
	arms := make([]string, 0, len(keys))
	for _, key := range keys {
		args = append(args, key)
		arms = append(arms, matchKeySQL(directoryMatchText)+
			` LIKE '%' || `+storekit.EscapeLikeSQL(`nullif(`+matchKeySQL("$"+strconv.Itoa(len(args)))+`, '')`)+` || '%'`)
	}
	return `
		SELECT c.external_customer_id, c.display_name, coalesce(c.domain, '')
		  FROM finance_external_customer c
		 WHERE c.connection_id = $1
		   AND (` + strings.Join(arms, " OR ") + `)
		   AND ` + unlinkedSQL + `
		 ORDER BY c.display_name, c.external_customer_id`, args
}

func scanUnlinked(rows pgx.Rows, err error) ([]unlinkedEntry, error) {
	if err != nil {
		return nil, fmt.Errorf("read the unlinked customers: %w", err)
	}
	defer rows.Close()
	var out []unlinkedEntry
	for rows.Next() {
		var each unlinkedEntry
		if err := rows.Scan(&each.externalID, &each.name, &each.domain); err != nil {
			return nil, fmt.Errorf("scan an unlinked customer: %w", err)
		}
		out = append(out, each)
	}
	return out, rows.Err()
}

// visibleCompanies answers the live candidates the caller's row scope reaches.
func visibleCompanies(
	ctx context.Context, tx pgx.Tx, candidates []CompanyCandidate,
) (map[ids.CompanyID]crmcontracts.FinanceLinkedCompany, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, err
	}
	wanted := make([]ids.UUID, 0, len(candidates))
	for _, candidate := range candidates {
		wanted = append(wanted, candidate.CompanyID.UUID)
	}
	args := []any{wanted}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, "company", "o", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		scope = "AND " + scope
	}
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.display_name FROM company o
		 WHERE o.id = ANY($1) AND o.archived_at IS NULL `+scope, args...)
	if err != nil {
		return nil, fmt.Errorf("read the suggested companies: %w", err)
	}
	defer rows.Close()
	out := map[ids.CompanyID]crmcontracts.FinanceLinkedCompany{}
	for rows.Next() {
		var id ids.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan a suggested company: %w", err)
		}
		out[ids.From[ids.CompanyKind](id)] = crmcontracts.FinanceLinkedCompany{Id: openapi_types.UUID(id), DisplayName: name}
	}
	return out, rows.Err()
}

// CompanyMatches answers the settings page's suggestions whose company is this
// one, and none when the caller may not write it. The matcher's keys narrow
// the unlinked directory to the entries that may select this company. The
// matcher decides each of those as the settings page does.
func (s *Store) CompanyMatches(ctx context.Context, companyID ids.CompanyID) ([]crmcontracts.FinanceCustomerMatch, error) {
	if err := requireMatchReader(ctx); err != nil {
		return nil, err
	}
	out := []crmcontracts.FinanceCustomerMatch{}
	err := s.matchTx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, "company", companyID.UUID); err != nil {
			return err
		}
		writable, err := auth.WritableBy(ctx, tx, "company", companyID.UUID)
		if err != nil || !writable {
			return err
		}
		conn, connected, err := readConnection(ctx, tx)
		if err != nil || !connected {
			return err
		}
		keys, err := s.matcher.MatchKeys(ctx, tx, companyID)
		if err != nil {
			return err
		}
		entries, err := readKeyedUnlinked(ctx, tx, conn.id, keys)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			match, found, err := s.suggestionFor(ctx, tx, entry)
			if err != nil {
				return err
			}
			if found && ids.UUID(match.Company.Id) == companyID.UUID {
				out = append(out, match)
			}
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b crmcontracts.FinanceCustomerMatch) int {
		return cmp.Compare(reasonRank(a.Reason), reasonRank(b.Reason))
	})
	return out, err
}

// matchTx bounds every statement of a suggestion read, because a member waits
// on it. The matcher runs several statements for each entry it is asked about.
func (s *Store) matchTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.Bounded(database.CallerPredicateBudget).Tx(ctx, fn)
}

// walkUnlinked visits the unlinked directory in name order after the
// position, until visit asks to stop or the directory ends.
func walkUnlinked(
	ctx context.Context, tx pgx.Tx, connectionID ids.UUID, after *directoryPosition,
	visit func(unlinkedEntry) (bool, error),
) error {
	for {
		entries, err := readUnlinkedEntries(ctx, tx, connectionID, after, matchScanBatch)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if stop, err := visit(entry); stop || err != nil {
				return err
			}
		}
		if len(entries) < matchScanBatch {
			return nil
		}
		tail := entries[len(entries)-1]
		after = &directoryPosition{Name: tail.name, ID: tail.externalID}
	}
}

func reasonRank(reason crmcontracts.FinanceCustomerMatchReason) int {
	if reason == crmcontracts.FinanceCustomerMatchReasonDomain {
		return 0
	}
	return 1
}

// ConfirmMatches writes every link in one transaction. Each one passes the
// gates a single link passes, so a refusal on one leaves none written. A
// suggestion links an unlinked customer only: one another administrator linked
// elsewhere since the page was read is refused, never moved.
func (s *Store) ConfirmMatches(
	ctx context.Context, matches []crmcontracts.FinanceCustomerMatchConfirmation,
) ([]crmcontracts.FinanceSourceCustomer, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, objectIntegrations, principal.ActionUpdate); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, err
	}
	ordered, err := confirmationOrder(matches)
	if err != nil {
		return nil, err
	}
	out := make([]crmcontracts.FinanceSourceCustomer, 0, len(ordered))
	err = s.tx(ctx, func(tx pgx.Tx) error {
		for _, each := range ordered {
			companyID := ids.From[ids.CompanyKind](ids.UUID(each.CompanyId))
			if err := s.refuseLinkedElsewhere(ctx, tx, each.ExternalId, companyID); err != nil {
				return err
			}
			linked, err := s.linkInTx(ctx, tx, each.ExternalId, companyID)
			if err != nil {
				return err
			}
			out = append(out, linked)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// refuseLinkedElsewhere answers ErrConflict when the customer's live link names
// another company. It holds the entry's write lock, which linkInTx takes again
// in the same transaction, so no link can land between the check and the write.
func (s *Store) refuseLinkedElsewhere(ctx context.Context, tx pgx.Tx, externalID string, companyID ids.CompanyID) error {
	conn, _, err := s.lockDirectoryEntry(ctx, tx, externalID)
	if err != nil {
		return err
	}
	var elsewhere bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM finance_customer_link
		                WHERE connection_id = $1 AND external_customer_id = $2
		                  AND archived_at IS NULL AND company_id <> $3)`,
		conn, externalID, companyID).Scan(&elsewhere); err != nil {
		return fmt.Errorf("read the customer link: %w", err)
	}
	if elsewhere {
		return fmt.Errorf("%w: customer %q was linked to a company meanwhile; reload the suggestions", apperrors.ErrConflict, externalID)
	}
	return nil
}

// confirmationOrder validates the batch and orders it by customer, so two
// confirmations that share customers take their locks in one order.
func confirmationOrder(
	matches []crmcontracts.FinanceCustomerMatchConfirmation,
) ([]crmcontracts.FinanceCustomerMatchConfirmation, error) {
	if len(matches) == 0 || len(matches) > confirmLimit {
		return nil, httperr.Validation("matches", "out_of_range",
			fmt.Sprintf("confirm between 1 and %d matches at once", confirmLimit))
	}
	ordered := slices.Clone(matches)
	slices.SortFunc(ordered, func(a, b crmcontracts.FinanceCustomerMatchConfirmation) int {
		return cmp.Compare(a.ExternalId, b.ExternalId)
	})
	for i, each := range ordered {
		if err := httperr.RequireBodyID("company_id", ids.UUID(each.CompanyId)); err != nil {
			return nil, err
		}
		if i > 0 && ordered[i-1].ExternalId == each.ExternalId {
			return nil, httperr.Validation("matches", "duplicate",
				fmt.Sprintf("customer %q is named twice; a customer belongs to one company", each.ExternalId))
		}
	}
	return ordered, nil
}
