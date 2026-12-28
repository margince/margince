// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package initiatives

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Membership is who belongs to an initiative, as the reader may see it. It
// holds the rule matches, the picked records and the deals promoted from
// member leads, less the exclusions. Launch is when the baseline was frozen;
// zero for a draft.
type Membership struct {
	Leads, Deals []ids.UUID
	// Reasons names why each included record belongs, keyed by record type: a
	// lead and a deal may share an id. A reason is rule, picked or carried.
	Reasons map[string]map[ids.UUID]string
	// Excluded are the records a hand took out, over a rule match or a pick,
	// keyed by record type.
	Excluded  map[string]map[ids.UUID]bool
	Truncated bool
	Launch    time.Time
}

// MembershipOf answers the membership for a reporting read under the caller's
// row scope. It is the one evaluation the report engine and the members list
// share, so the two never disagree about who belongs.
func (s *Store) MembershipOf(ctx context.Context, tx pgx.Tx, id ids.UUID) (Membership, error) {
	if err := auth.Require(ctx, object, principal.ActionRead); err != nil {
		return Membership{}, err
	}
	initiative, err := readInitiative(ctx, tx, id)
	if err != nil {
		return Membership{}, err
	}
	return s.membersTx(ctx, tx, initiative, boundedRead)
}

func (s *Store) membersTx(ctx context.Context, tx pgx.Tx, initiative reportsapi.SalesInitiative, read ruleRead) (Membership, error) {
	out := Membership{Reasons: map[string]map[ids.UUID]string{recordLead: {}, recordDeal: {}}, Excluded: map[string]map[ids.UUID]bool{recordLead: {}, recordDeal: {}}}
	if initiative.LaunchAt != nil {
		out.Launch = *initiative.LaunchAt
	}
	id := ids.UUID(initiative.Id)
	picked, err := storedMembers(ctx, tx, id, &out)
	if err != nil {
		return out, err
	}
	leads, deals, err := s.ruleMembers(ctx, tx, initiative, read, &out)
	if err != nil {
		return out, err
	}
	if out.Leads, err = s.include(ctx, tx, &out, leads, picked[recordLead], recordLead); err != nil {
		return out, err
	}
	// A deal promoted from a member lead carries the lead's membership, the
	// one downstream link a promotion records (lead.qualified_deal_id). The
	// promotion archives the lead, so a launched initiative also carries the
	// deals of the leads its dated rows held. The reader sees a carried deal
	// only when their row scope reaches it.
	carried, err := carriedDeals(ctx, tx, id, out.Launch, out.Leads)
	if err != nil {
		return out, err
	}
	if out.Deals, err = s.include(ctx, tx, &out, deals, picked[recordDeal], recordDeal); err != nil {
		return out, err
	}
	for _, deal := range carried {
		if out.Excluded[recordDeal][deal] || slices.Contains(out.Deals, deal) {
			continue
		}
		out.Deals = append(out.Deals, deal)
		out.Reasons[recordDeal][deal] = "carried"
	}
	return out, nil
}

// storedMembers reads the picks, by record type, and records the exclusions
// on out.
func storedMembers(ctx context.Context, tx pgx.Tx, id ids.UUID, out *Membership) (map[string][]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT record_type, record_id, reason FROM sales_initiative_member WHERE initiative_id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("read initiative members: %w", err)
	}
	defer rows.Close()
	picked := map[string][]ids.UUID{}
	for rows.Next() {
		var recordType, reason string
		var recordID ids.UUID
		if err := rows.Scan(&recordType, &recordID, &reason); err != nil {
			return nil, err
		}
		if reason == "excluded" {
			out.Excluded[recordType][recordID] = true
		} else {
			picked[recordType] = append(picked[recordType], recordID)
		}
	}
	return picked, rows.Err()
}

// ruleMembers is the lead and deal rule matches, less the ones created after
// the launch of an initiative that closed its doors to later matches.
func (s *Store) ruleMembers(ctx context.Context, tx pgx.Tx, initiative reportsapi.SalesInitiative, read ruleRead, out *Membership) (leads, deals []ids.UUID, err error) {
	if leads, err = s.ruleMatches(ctx, tx, recordLead, initiative.LeadRule, read, out); err != nil {
		return nil, nil, err
	}
	if deals, err = s.ruleMatches(ctx, tx, recordDeal, initiative.DealRule, read, out); err != nil {
		return nil, nil, err
	}
	if initiative.LaunchAt == nil || initiative.IncludeFuture {
		return leads, deals, nil
	}
	if leads, err = createdBefore(ctx, tx, recordLead, leads, out.Launch); err != nil {
		return nil, nil, err
	}
	deals, err = createdBefore(ctx, tx, recordDeal, deals, out.Launch)
	return leads, deals, err
}

// Members lists the membership with labels, for the editor and the review.
func (s *Store) Members(ctx context.Context, id ids.UUID, recordType *string) (reportsapi.SalesInitiativeMembers, error) {
	if err := auth.Require(ctx, object, principal.ActionRead); err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	out := reportsapi.SalesInitiativeMembers{Data: []reportsapi.SalesInitiativeMember{}}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		membership, err := s.MembershipOf(ctx, tx, id)
		if err != nil {
			return err
		}
		out.Leads, out.Deals, out.Truncated = len(membership.Leads), len(membership.Deals), membership.Truncated
		companies := map[ids.UUID]bool{}
		if recordType == nil || *recordType == recordLead {
			rows, err := leadRows(ctx, tx, membership, companies)
			if err != nil {
				return err
			}
			out.Data = append(out.Data, rows...)
		}
		if recordType == nil || *recordType == recordDeal {
			rows, err := dealRows(ctx, tx, membership, companies)
			if err != nil {
				return err
			}
			out.Data = append(out.Data, rows...)
		}
		out.Companies, err = visibleCompanies(ctx, tx, companies)
		return err
	})
	return out, err
}

// visibleCompanies counts the companies the reader may open, as the deal read
// withholds a company id it may not. The count only shapes the answer, so it
// records no company check: a reader without the grant counts none.
func visibleCompanies(ctx context.Context, tx pgx.Tx, companies map[ids.UUID]bool) (int, error) {
	if !auth.ReadGranted(ctx, "company") {
		return 0, nil
	}
	quiet, err := auth.Unrecorded(ctx, "company", principal.ActionRead)
	if err != nil {
		return 0, err
	}
	visible, err := auth.VisibleSubset(quiet, tx, "company", slices.Collect(maps.Keys(companies)))
	return len(visible), err
}

// memberRead is the clause every member row read carries: the wanted ids,
// live rows only, and the reader's row scope on the record type. A company
// name is read only through the company grant and its own row scope.
func memberRead(ctx context.Context, recordType, alias string, wanted []ids.UUID) (where, companyLabel string, args []any, err error) {
	args = []any{wanted}
	arg := func(value any) int {
		args = append(args, value)
		return len(args)
	}
	scope, err := auth.ScopeClauseFor(ctx, recordType, alias, arg)
	if err != nil {
		return "", "", nil, err
	}
	if scope == "" {
		scope = unscoped
	}
	companyLabel = "NULL::text"
	if auth.ReadGranted(ctx, "company") {
		if companyLabel, err = storekit.LinkedCompanyColumn(ctx, alias+".company_id", "display_name", arg); err != nil {
			return "", "", nil, err
		}
	}
	return alias + ".id = ANY($1) AND " + alias + ".archived_at IS NULL AND " + scope, companyLabel, args, nil
}

func leadRows(ctx context.Context, tx pgx.Tx, membership Membership, companies map[ids.UUID]bool) ([]reportsapi.SalesInitiativeMember, error) {
	wanted := append(slices.Clone(membership.Leads), excludedOf(membership, recordLead)...)
	if len(wanted) == 0 || !auth.ReadGranted(ctx, recordLead) {
		return nil, nil
	}
	where, companyLabel, args, err := memberRead(ctx, recordLead, "l", wanted)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT l.id, COALESCE(NULLIF(l.full_name,''), NULLIF(l.company_name,''), ''), l.company_id, `+companyLabel+`, l.status, l.created_at
		FROM lead l WHERE `+where+` ORDER BY l.created_at DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("read member leads: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportsapi.SalesInitiativeMember, error) {
		var id ids.UUID
		var company *ids.UUID
		var member reportsapi.SalesInitiativeMember
		var status string
		if err := row.Scan(&id, &member.Label, &company, &member.CompanyLabel, &status, &member.CreatedAt); err != nil {
			return member, err
		}
		member.RecordType, member.RecordId, member.Status = recordLead, openapi_types.UUID(id), &status
		memberReason(&member, recordLead, id, membership)
		if member.Included && company != nil {
			companies[*company] = true
		}
		return member, nil
	})
}

func dealRows(ctx context.Context, tx pgx.Tx, membership Membership, companies map[ids.UUID]bool) ([]reportsapi.SalesInitiativeMember, error) {
	wanted := append(slices.Clone(membership.Deals), excludedOf(membership, recordDeal)...)
	if len(wanted) == 0 || !auth.ReadGranted(ctx, recordDeal) {
		return nil, nil
	}
	where, companyLabel, args, err := memberRead(ctx, recordDeal, "d", wanted)
	if err != nil {
		return nil, err
	}
	arg := func(value any) int {
		args = append(args, value)
		return len(args)
	}
	amount, err := auth.MaskedDerivedSQL(ctx, tx, "deal", "amount_minor_base", "d", "d.amount_minor_base", arg)
	if err != nil {
		return nil, err
	}
	// The company and its name answer to the deal's company mask, as the deal read does.
	readable, masked, err := auth.MaskExcludedClause(ctx, tx, "deal", "company_id", "d", arg)
	if err != nil {
		return nil, err
	}
	company := "d.company_id"
	if masked {
		company = "CASE WHEN " + readable + " THEN d.company_id ELSE NULL END"
		companyLabel = "CASE WHEN " + readable + " THEN " + companyLabel + " ELSE NULL END"
	}
	rows, err := tx.Query(ctx, `SELECT d.id, d.name, `+company+`, `+companyLabel+`, d.status, `+amount+`, d.created_at
		FROM deal d WHERE `+where+` ORDER BY d.created_at DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("read member deals: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportsapi.SalesInitiativeMember, error) {
		var id ids.UUID
		var company *ids.UUID
		var member reportsapi.SalesInitiativeMember
		var status string
		if err := row.Scan(&id, &member.Label, &company, &member.CompanyLabel, &status, &member.AmountMinorBase, &member.CreatedAt); err != nil {
			return member, err
		}
		member.RecordType, member.RecordId, member.Status = recordDeal, openapi_types.UUID(id), &status
		memberReason(&member, recordDeal, id, membership)
		if member.Included && company != nil {
			companies[*company] = true
		}
		return member, nil
	})
}

func memberReason(member *reportsapi.SalesInitiativeMember, recordType string, id ids.UUID, membership Membership) {
	if membership.Excluded[recordType][id] {
		member.Reason, member.Included = reportsapi.SalesInitiativeMemberReasonExcluded, false
		return
	}
	member.Reason, member.Included = reportsapi.SalesInitiativeMemberReason(membership.Reasons[recordType][id]), true
}

func excludedOf(membership Membership, recordType string) []ids.UUID {
	out := make([]ids.UUID, 0, len(membership.Excluded[recordType]))
	for id := range membership.Excluded[recordType] {
		out = append(out, id)
	}
	return out
}

// ReplaceMembers sets the picked and the excluded records. The rule rows are
// never written: a match is evaluated live, and an exclusion stands over it.
func (s *Store) ReplaceMembers(ctx context.Context, id ids.UUID, picked, excluded []reportsapi.SalesInitiativeMemberRef) (reportsapi.SalesInitiativeMembers, error) {
	if err := auth.Require(ctx, object, principal.ActionUpdate); err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	if err := refuseTooManyRefs(picked, excluded); err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	if err := refusePickedAndExcluded(picked, excluded); err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		before, err := lockInitiative(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := ensureVisibleRefs(ctx, tx, picked, excluded); err != nil {
			return err
		}
		if err := clearReadableMembers(ctx, tx, id); err != nil {
			return err
		}
		if err := writeMembers(ctx, tx, id, by, picked, excluded); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE sales_initiative SET version = version + 1, updated_at = now() WHERE id = $1 AND version = $2`, id, versionOf(before))
		if err != nil {
			return fmt.Errorf("bump initiative: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apperrors.ErrVersionSkew
		}
		after, err := readInitiative(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := recordChange(ctx, tx, after, &before, []string{"members"}); err != nil {
			return err
		}
		_, err = s.observeEnrolmentTx(ctx, tx, after)
		return err
	})
	if err != nil {
		return reportsapi.SalesInitiativeMembers{}, err
	}
	return s.Members(ctx, id, nil)
}

// maxMemberRefs is the contract's maxItems for picked and for excluded.
const (
	maxMemberRefs = 500
	pickedField   = "picked"
)

func refuseTooManyRefs(picked, excluded []reportsapi.SalesInitiativeMemberRef) error {
	for field, refs := range map[string][]reportsapi.SalesInitiativeMemberRef{pickedField: picked, "excluded": excluded} {
		if len(refs) > maxMemberRefs {
			return httperr.Validation(field, "out_of_range",
				fmt.Sprintf("%s names at most %d records; this request names %d", field, maxMemberRefs, len(refs)))
		}
	}
	return nil
}

// refusePickedAndExcluded refuses a save that both picks and excludes one
// record, since the two reasons contradict each other.
func refusePickedAndExcluded(picked, excluded []reportsapi.SalesInitiativeMemberRef) error {
	for _, ref := range picked {
		for _, other := range excluded {
			if ref.RecordType == other.RecordType && ref.RecordId == other.RecordId {
				return httperr.Validation("excluded", "conflict", "a record is picked and excluded at once")
			}
		}
	}
	return nil
}

// writeMembers inserts the picked and excluded rows of one save.
func writeMembers(ctx context.Context, tx pgx.Tx, id ids.UUID, by string, picked, excluded []reportsapi.SalesInitiativeMemberRef) error {
	for reason, refs := range map[string][]reportsapi.SalesInitiativeMemberRef{"picked": picked, "excluded": excluded} {
		for _, ref := range refs {
			if _, err := tx.Exec(ctx, `INSERT INTO sales_initiative_member (initiative_id, record_type, record_id, reason, captured_by) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
				id, string(ref.RecordType), ids.UUID(ref.RecordId), reason, by); err != nil {
				return fmt.Errorf("write initiative member: %w", err)
			}
		}
	}
	return nil
}

// clearReadableMembers deletes the member rows the editor can read, which are
// the only ones a save replaces. A row on a record outside their row scope was
// never shown to them, so leaving it out of the save cannot mean removing it.
func clearReadableMembers(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	for _, recordType := range []string{recordLead, recordDeal} {
		rows, err := tx.Query(ctx, `SELECT record_id FROM sales_initiative_member WHERE initiative_id = $1 AND record_type = $2`, id, recordType)
		if err != nil {
			return fmt.Errorf("read initiative members: %w", err)
		}
		stored, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return fmt.Errorf("read initiative members: %w", err)
		}
		readable, err := visibleRecords(ctx, tx, recordType, stored)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sales_initiative_member WHERE initiative_id = $1 AND record_type = $2 AND record_id = ANY($3)`, id, recordType, readable); err != nil {
			return fmt.Errorf("clear initiative members: %w", err)
		}
	}
	return nil
}

// ensureVisibleRefs refuses, as not found, a pick or exclusion of a record
// the caller cannot read. So a guessed id neither joins nor leaves an
// initiative.
func ensureVisibleRefs(ctx context.Context, tx pgx.Tx, picked, excluded []reportsapi.SalesInitiativeMemberRef) error {
	named := map[string][]ids.UUID{}
	for _, ref := range append(slices.Clone(picked), excluded...) {
		named[string(ref.RecordType)] = append(named[string(ref.RecordType)], ids.UUID(ref.RecordId))
	}
	for recordType, wanted := range named {
		visible, err := visibleRecords(ctx, tx, recordType, wanted)
		if err != nil {
			return err
		}
		for _, id := range wanted {
			if !slices.Contains(visible, id) {
				return fmt.Errorf("%s %s is not a record you can read: %w", recordType, id, apperrors.ErrNotFound)
			}
		}
	}
	return nil
}
