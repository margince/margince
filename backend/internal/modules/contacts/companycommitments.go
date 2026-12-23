// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The open commitments between us and an account's contacts: ours, for the
// company page's moment card, and theirs, for the deal page's watch card.
//
// WHY AN ACCOUNT READ AND NOT THE CONTACT ONE REPEATED. A claim names a CONTACT,
// never a company, so an account's promises are its contacts' promises
// gathered up. Asking the per-contact read once per contact would be one query
// per row on a page whose cost may not grow with the size of the account, and
// it would give each contact its own bound — an account with forty contacts
// could hold forty capped lists and still not have the promise that matters.
//
// The employment edge is what makes a contact this account's: the same edge the
// company page already draws its contact list from, so the promises on the
// card belong to the contacts listed beneath it.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// employedAtAccount is the clause that makes a claim this account's, as the
// caller may see it: its contact is currently employed there, through an
// employment edge the caller may read. companyArg is the company's
// placeholder. Both scoped reads in this file ask it; the unscoped count
// below spells its own, because it deliberately reads past the edge gate.
func employedAtAccount(ctx context.Context, companyArg string, arg func(any) int) (string, error) {
	edgeScope, err := auth.EdgeReadScope(ctx, "r", arg)
	if err != nil {
		return "", err
	}
	if edgeScope == "" {
		edgeScope = sqlAlwaysVisible
	}
	return `EXISTS (
		         SELECT 1 FROM relationship r
		          WHERE r.contact_id = pr.id AND r.kind = 'employment'
		            AND r.company_id = ` + companyArg + `
		            AND ` + employment.IsCurrentSQL("r.ended_at") + ` AND r.archived_at IS NULL
		            AND (` + edgeScope + `))`, nil
}

// companyCommitmentsCap bounds one account's sweep. A card names one promise and
// the rung ranks over the set, so the cap has to be wide enough that the
// ranking is not decided by where the read stopped.
const companyCommitmentsCap = 200

// CompanyCommitment is one promise this workspace made to somebody at an account.
type CompanyCommitment struct {
	// ID is the claim's own identity, which is what tells two promises read out
	// of ONE message apart. They share a source row and a moment, so anything
	// keyed on the evidence alone collides.
	ID ids.UUID
	// ContactID and ContactName are who it was promised to, so the card can name
	// them and route a reader to the record it lives on.
	ContactID   ids.ContactID
	ContactName string
	// Body is the promise; SourceQuote is the sentence it was read from, and
	// ActivityID is the message a reader opens to check it.
	Body        string
	SourceQuote string
	ActivityID  ids.UUID
	// SourceKind is the activity kind it was read from, which decides how a
	// reader opens it.
	SourceKind string
	// DueAt is nil where the promise carries no date. Undated work is real and
	// is not yet late, which is the ranking's business rather than this read's.
	DueAt *time.Time
	// OccurredAt is when it was said, which breaks ties between two promises
	// sharing a due date. Precision says whether it names only a date.
	OccurredAt time.Time
	Precision  string
	// TakenBy is the colleague who took the promise over, nil when nobody did.
	TakenBy *ids.UUID
}

// OpenCommitmentsForCompany reads the open promises made to the contacts
// currently employed at one account.
//
// TWO GRANTS, because the row carries two things. The claim quotes a captured
// message and names a contact, and a caller holding neither object may have
// neither half. Row scope alone would not stop that: auth.ScopeClauseFor
// narrows a set an object grant has already opened and returns no predicate at
// all for an unbounded actor.
//
// COMPLETENESS IS REPORTED. A promise dropped because its contact sits outside
// the caller's row scope would leave the card silent, and a silent card reads
// as "this account owes nothing" — the one thing it must never say by
// accident. The caller is told instead, the way the sibling project read tells
// it.
func (s *Store) OpenCommitmentsForCompany(
	ctx context.Context, tx pgx.Tx, companyID ids.UUID, limit int,
) ([]CompanyCommitment, bool, error) {
	return openCompanyClaims(ctx, tx, companyID, limit, s.clock(), ourPromiseNotYetATask)
}

// theirPromiseOpen is a commitment the customer made that nobody has settled
// yet. Only a claim passing the current evidence checks states an obligation.
func theirPromiseOpen(asOf time.Time, arg func(any) int) string {
	return `c.kind = 'commitment_theirs' AND c.status = 'open' AND ` + currentCommitmentAdmission(asOf, arg)
}

// OpenTheirCommitmentsForCompany reads the open commitments the contacts
// currently employed at one account made to us: what the deal page watches.
// Same gates, same ranking and same completeness count as the read of ours.
func (s *Store) OpenTheirCommitmentsForCompany(
	ctx context.Context, tx pgx.Tx, companyID ids.UUID, limit int,
) ([]CompanyCommitment, bool, error) {
	return openCompanyClaims(ctx, tx, companyID, limit, s.clock(), theirPromiseOpen)
}

// openCompanyClaims is the read both sides share. `side` is one of this
// file's compile-time predicates, never anything off a request.
func openCompanyClaims(
	ctx context.Context, tx pgx.Tx, companyID ids.UUID, limit int, asOf time.Time, side func(time.Time, func(any) int) string,
) ([]CompanyCommitment, bool, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, false, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, false, err
	}
	// The employment edge decides which promises are this account's. It names
	// an endpoint pair (this contact works here), which relationship.read
	// governs; the contact and activity grants above do not cover it.
	employed := func(arg func(any) int) (string, error) {
		return employedAtAccount(ctx, fmt.Sprintf("$%d", arg(companyID)), arg)
	}
	sources, err := companyClaimSources(ctx, tx, companyID)
	if err != nil {
		return nil, false, err
	}
	if sources != nil && len(sources) == 0 {
		return nil, true, nil
	}
	out, admitted, err := rankedClaims(ctx, tx, employed, sources, limit, asOf, side)
	if err != nil {
		return nil, false, err
	}
	// Completeness is a second count, not a flag on a row: a promise this
	// caller may not see never becomes a row. Fewer admitted than exist means
	// something was withheld, so the card can say it speaks about less than
	// the account.
	total, err := countCompanyCommitments(ctx, tx, companyID, asOf, side)
	if err != nil {
		return nil, false, err
	}
	return out, admitted >= total, nil
}

type companyClaimKey struct{ company ids.UUID }

// The completeness count includes hidden claims. Only an empty unscoped
// set lets both sides and the health count skip their reads.
func companyClaimReach(companyArg string) string {
	return ` FROM conversation_claim c
		  JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL
		  JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
		 WHERE EXISTS (
		         SELECT 1 FROM relationship r
		          WHERE r.contact_id = pr.id AND r.kind = 'employment'
		            AND r.company_id = ` + companyArg + `
		            AND ` + employment.IsCurrentSQL("r.ended_at") + ` AND r.archived_at IS NULL)`
}

func companyClaimSources(ctx context.Context, tx pgx.Tx, company ids.UUID) ([]ids.UUID, error) {
	if err := auth.EdgeReadAdmitted(ctx); err != nil {
		return nil, err
	}
	if !snapshotreads.Active(ctx, tx) {
		return nil, nil
	}
	return snapshotreads.Read(ctx, tx, companyClaimKey{company}, func() ([]ids.UUID, error) {
		args := []any{company}
		return auth.BoundedActivityIDs(ctx, tx, "SELECT a.id"+companyClaimReach(fmt.Sprintf("$%d", len(args))), args)
	})
}

func claimSourceScope(ctx context.Context, tx pgx.Tx, sources []ids.UUID, arg func(any) int) (string, error) {
	if sources == nil {
		return claimContentClause(ctx, arg)
	}
	source, err := auth.ActivityContentForIDs(ctx, tx, "a", sources, arg)
	if err != nil {
		return "", err
	}
	return claimEvidence(ctx, source, arg)
}

// rankedClaims reads the open claims `belongs` admits, as the caller may see
// them, and how many it admitted. `belongs` is a compile-time clause over the
// claim `c` and its contact `pr`.
func rankedClaims(
	ctx context.Context, tx pgx.Tx, belongs func(arg func(any) int) (string, error),
	sources []ids.UUID, limit int, asOf time.Time, side func(time.Time, func(any) int) string,
) ([]CompanyCommitment, int, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, 0, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	owned, err := belongs(arg)
	if err != nil {
		return nil, 0, err
	}
	activityScope, err := claimSourceScope(ctx, tx, sources, arg)
	if err != nil {
		return nil, 0, err
	}
	if activityScope == "" {
		activityScope = sqlAlwaysVisible
	}
	contactScope, err := auth.ScopeClauseFor(ctx, "contact", "pr", arg)
	if err != nil {
		return nil, 0, err
	}
	if contactScope == "" {
		contactScope = sqlAlwaysVisible
	}
	// Contact scope FILTERS here rather than being projected beside each row.
	// The edge gate above already excludes a promise whose contact this caller
	// may not see — auth.RelationshipEndpointScope requires the endpoint be
	// visible — so a projected "visible" column would be true on every row it
	// ever saw, and would read like a safety net that has never fired.
	// Filtering says the same thing honestly; the count below is what tells the
	// caller something was withheld.
	//
	// THE ORDER IS THE RANKING'S, NOT A DISPLAY'S, because the LIMIT below
	// decides what the ranking can see. Overdue first, latest slip at the top
	// — which is the promise the card names — then the rest by nearest
	// deadline. Ordered the other way, an account owing more than one page of
	// late promises would truncate away the one that slipped yesterday and
	// keep the ancient ones, so the card would name the least recoverable
	// promise on the record and the read would look like it worked.
	//
	// `now()` rather than a bound instant: this clause only SEPARATES late
	// from not-late for the sort, and the caller re-judges every row against
	// one instant of its own. A row landing on the wrong side of the split at
	// the boundary changes its position in an over-long list, never the
	// verdict shown.
	//
	// DISTINCT ON (c.id) is not needed — a claim is one row — but a contact
	// with two live employment edges at one account would duplicate it, so the
	// edge is existence-tested rather than joined.
	query := fmt.Sprintf(`
		SELECT c.id, c.contact_id, coalesce(pr.full_name, ''), c.body, c.source_quote,
		       c.source_activity_id, a.kind, c.due_at, a.occurred_at, a.occurred_precision,
		       c.taken_by_user_id, count(*) OVER () AS admitted
		  FROM conversation_claim c
		  JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL
		  JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
		 WHERE `+side(asOf, arg)+`
		   AND (%[3]s)
		   AND (%[2]s) AND (%[1]s)
		 ORDER BY (c.due_at IS NOT NULL AND c.due_at < now()) DESC,
		          CASE WHEN c.due_at < now() THEN c.due_at END DESC,
		          c.due_at ASC NULLS LAST, a.occurred_at ASC, c.id
		 LIMIT %[4]d`,
		contactScope, activityScope, owned, companyCommitmentsLimit(limit))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("read the open commitments: %w", err)
	}
	defer rows.Close()

	var out []CompanyCommitment
	admitted := 0
	for rows.Next() {
		var row CompanyCommitment
		if err := rows.Scan(&row.ID, &row.ContactID, &row.ContactName, &row.Body, &row.SourceQuote,
			&row.ActivityID, &row.SourceKind, &row.DueAt, &row.OccurredAt, &row.Precision, &row.TakenBy, &admitted); err != nil {
			return nil, 0, fmt.Errorf("scan an open commitment: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the open commitments: %w", err)
	}
	return out, admitted, nil
}

// countCompanyCommitments is how many open promises this account carries, asked
// WITHOUT the caller's row scope.
//
// Deliberately unscoped, and it returns a NUMBER and nothing else — no name, no
// body, no quote, no id. Comparing it with what the scoped read admitted is the
// only way to tell "this account owes nothing" from "you may not see what it
// owes", and those two must never render the same. The cost is that the number
// weakly reflects that promises exist the reader cannot open, which is exactly
// what the card has to admit to avoid claiming an account is clear.
func countCompanyCommitments(ctx context.Context, tx pgx.Tx, companyID ids.UUID, asOf time.Time, side func(time.Time, func(any) int) string) (int, error) {
	var total int
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	query := "SELECT count(*)" + companyClaimReach(fmt.Sprintf("$%d", arg(companyID))) + " AND (" + side(asOf, arg) + ")"
	err := tx.QueryRow(ctx, query, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count the account's open commitments: %w", err)
	}
	return total, nil
}

// companyCommitmentsLimit bounds one sweep, the way every sibling read bounds its
// own. A caller asking for nothing sane gets the default rather than an
// unbounded read: the limit is formatted into the statement, so an unchecked
// zero would be a syntax error at the database.
func companyCommitmentsLimit(asked int) int {
	if asked <= 0 || asked > companyCommitmentsCap {
		return companyCommitmentsCap
	}
	return asked
}

// OpenCommitmentsAcrossWorkspace reads the promises WE made, wherever they were
// made, most urgent first.
//
// FOR THE REVIEW SURFACE, which asks the workspace-wide question the two reads
// above ask of one record. It is the same rows under the same gates; only the
// subject widens, from "this account" or "this contact" to "everything the
// caller may see".
//
// NO EDGE GATE, unlike the account read. That one reaches through the
// employment edge to decide which promises belong to a company, which discloses
// an endpoint pair. This one asks for the caller's visible promises directly:
// the claim names its contact, the contact row scope decides whether that contact
// is theirs to see, and no relationship row is read at all.
//
// The order is the ranking's, for the reason the account read states: overdue
// first with the latest slip at the top, so a bound cannot truncate away the
// promise the answer is about.
func (s *Store) OpenCommitmentsAcrossWorkspace(
	ctx context.Context, tx pgx.Tx, limit int,
) ([]CompanyCommitment, bool, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, false, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, false, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	activityScope, err := claimContentClause(ctx, arg)
	if err != nil {
		return nil, false, err
	}
	if activityScope == "" {
		activityScope = sqlAlwaysVisible
	}
	contactScope, err := auth.ScopeClauseFor(ctx, "contact", "pr", arg)
	if err != nil {
		return nil, false, err
	}
	if contactScope == "" {
		contactScope = sqlAlwaysVisible
	}
	capped := companyCommitmentsLimit(limit)
	query := fmt.Sprintf(`
		SELECT c.id, c.contact_id, coalesce(pr.full_name, ''), c.body, c.source_quote,
		       c.source_activity_id, c.due_at, a.occurred_at
		  FROM conversation_claim c
		  JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL
		  JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
		 WHERE `+ourPromiseNotYetATask(s.clock(), arg)+`
		   AND (%[1]s) AND (%[2]s)
		 ORDER BY (c.due_at IS NOT NULL AND c.due_at < now()) DESC,
		          CASE WHEN c.due_at < now() THEN c.due_at END DESC,
		          c.due_at ASC NULLS LAST, a.occurred_at ASC, c.id
		 LIMIT %[3]d`,
		activityScope, contactScope, capped+1)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("read the workspace's open commitments: %w", err)
	}
	defer rows.Close()

	var out []CompanyCommitment
	for rows.Next() {
		var row CompanyCommitment
		if err := rows.Scan(&row.ID, &row.ContactID, &row.ContactName, &row.Body, &row.SourceQuote,
			&row.ActivityID, &row.DueAt, &row.OccurredAt); err != nil {
			return nil, false, fmt.Errorf("scan a workspace commitment: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("read the workspace's open commitments: %w", err)
	}
	// One row past the cap was fetched to ANSWER whether more exist, and it is
	// dropped rather than served: a caller asking for fifty gets fifty, and is
	// told there are more. Counting the rows returned against the cap cannot
	// tell "exactly fifty" from "fifty and more".
	if len(out) > capped {
		return out[:capped], true, nil
	}
	return out, false, nil
}

// openCommitmentEitherSide is an open commitment either side made that no task
// holds yet: ours not yet a task, or the customer's still owed.
func openCommitmentEitherSide(asOf time.Time, arg func(any) int) string {
	return `((` + ourPromiseNotYetATask(asOf, arg) + `) OR (` + theirPromiseOpen(asOf, arg) + `))`
}

// CountAccountCommitments is how many open commitments either side made with
// the contacts currently employed at one account, as far as this caller may see
// them. It answers readable=false rather than zero for a caller who may not
// read contacts or activities: zero would say the account owes nothing, which
// is a claim about the account rather than about the reader.
func (s *Store) CountAccountCommitments(ctx context.Context, tx pgx.Tx, companyID ids.UUID) (int, bool, error) {
	if !auth.ReadGranted(ctx, "contact") || !auth.ReadGranted(ctx, "activity") {
		return 0, false, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	// The employment edge decides which commitments are this account's, so it
	// is read under relationship.read like the sibling reads above.
	employed, err := employedAtAccount(ctx, fmt.Sprintf("$%d", companyPos), arg)
	if err != nil {
		return 0, false, err
	}
	sources, err := companyClaimSources(ctx, tx, companyID)
	if err != nil {
		return 0, false, err
	}
	if sources != nil && len(sources) == 0 {
		return 0, true, nil
	}
	activityScope, err := claimSourceScope(ctx, tx, sources, arg)
	if err != nil {
		return 0, false, err
	}
	if activityScope == "" {
		activityScope = sqlAlwaysVisible
	}
	contactScope, err := auth.ScopeClauseFor(ctx, "contact", "pr", arg)
	if err != nil {
		return 0, false, err
	}
	if contactScope == "" {
		contactScope = sqlAlwaysVisible
	}
	var total int
	query := fmt.Sprintf(`
		SELECT count(*)
		  FROM conversation_claim c
		  JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL
		  JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
		 WHERE `+openCommitmentEitherSide(s.clock(), arg)+`
		   AND (%[4]s)
		   AND (%[2]s) AND (%[3]s)`, companyPos, activityScope, contactScope, employed)
	if err := tx.QueryRow(ctx, query, args...).Scan(&total); err != nil {
		return 0, false, fmt.Errorf("count the account's open commitments: %w", err)
	}
	return total, true, nil
}
