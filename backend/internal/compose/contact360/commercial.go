// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// What is commercially at stake with this contact, and who else is in the room.
//
// The deal-roles section beside this one lists every seat this contact holds.
// This one lists the open deals the contact is part of, with their money and
// who else has to be convinced.
//
// The role is always what the relationship edge RECORDS. It is never inferred
// from a job title: a CFO is not automatically the economic buyer, and a page
// that guessed would be asserting a fact about someone's authority that nobody
// wrote down.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// committeeCap bounds who else is shown. Past a handful this is a company chart,
// and the question the card answers is "who else do I have to convince".
const committeeCap = 8

// scopeAll is the permissive predicate a row-scope clause reduces to when the
// caller's grants add no restriction of their own. Spelled once so a reader
// grepping for the scope seam finds every site.
const scopeAll = "true"

// relatedDealCap bounds the related deals shown. The Deals tabs list the rest.
const relatedDealCap = 5

// commercialSection reads the open deals related to this contact and, when
// they hold a seat on one, that deal and the committee around it.
//
// Absent and empty are different answers here, and the section is careful to
// produce the right one: a caller with no deal grant gets the section OMITTED
// and named, while a caller who may see deals and has none gets the section
// present with a null deal. "No open deal" and "you may not see deals" would
// otherwise render identically, which is the disclosure the omit-and-name
// discipline exists to prevent.
func (s *Service) commercialSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, pinned *ids.DealID, out *crmcontracts.Contact360) error {
	if err := requireRead(ctx, "relationship"); err != nil {
		return err
	}
	if err := requireRead(ctx, "deal"); err != nil {
		return err
	}
	commercial := crmcontracts.Contact360Commercial{
		Committee: []crmcontracts.Contact360CommitteeMember{}, RelatedDeals: []crmcontracts.Contact360RelatedDeal{},
	}
	related, err := s.relatedDeals(ctx, tx, contactID, pinned)
	if err != nil {
		return err
	}
	commercial.RelatedDeals = related
	// Seats sort first, so a seated deal leads when there is one. The moments,
	// briefs and drafts read `deal` as a deal the contact sits on. A deal tied
	// only by a shared meeting or task is not named there.
	if len(related) == 0 || related[0].Basis != crmcontracts.Contact360RelatedDealBasisStakeholder {
		out.Commercial = &commercial
		return nil
	}
	commercial.Deal = &related[0].Deal
	commercial.Role = related[0].Role
	committee, err := s.committeeFor(ctx, tx, contactID, ids.UUID(related[0].Deal.DealId))
	if err != nil {
		return err
	}
	commercial.Committee = committee
	out.Commercial = &commercial
	return nil
}

// Each basis's rank: a seat wins over a meeting, a meeting over a task.
var relatedDealBases = []crmcontracts.Contact360RelatedDealBasis{
	crmcontracts.Contact360RelatedDealBasisStakeholder,
	crmcontracts.Contact360RelatedDealBasisMeeting,
	crmcontracts.Contact360RelatedDealBasisTask,
}

// relatedDeals reads the open deals tied to this contact by a current seat, or
// by a meeting or task filed to both records. A deal tied by both keeps the
// seat, because only a seat records a role.
//
// "Open" means status open and not archived, as on every other surface. Seats
// come first, then the deal closing soonest: a date is the only order the data
// supports without a relevance score. A pinned deal narrows the read to it.
func (s *Service) relatedDeals(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, pinned *ids.DealID) ([]crmcontracts.Contact360RelatedDeal, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactPos := arg(contactID)
	onDeal := "true"
	if pinned != nil {
		onDeal = fmt.Sprintf("d.id = $%d", arg(pinned.UUID))
	}
	// The seat edge's own bound. It adds what the deal scope alone does not:
	// a seat is bounded by both records it names.
	edgeBound, err := edgeScope(ctx, arg)
	if err != nil {
		return nil, err
	}
	shared, err := sharedActivityDeals(ctx, contactPos, arg)
	if err != nil {
		return nil, err
	}
	dealScope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if err != nil {
		return nil, err
	}
	if dealScope == "" {
		dealScope = scopeAll
	}
	// The card prints the deal's figure, so a mask that withholds it on the
	// deal list has to withhold it here. A masked row keeps its name and stage
	// and loses the amount, which is what the list does too.
	amountSQL, err := auth.MaskedColumnSQL(ctx, tx, "deal", "amount_minor", "d", "amount_minor", arg)
	if err != nil {
		return nil, err
	}
	// The currency answers to its own mask and to the amount's. Beside a visible
	// amount, a masked currency is the fact the deal read withholds.
	currencySQL, err := auth.MaskedColumnSQL(ctx, tx, "deal", "currency", "d", "currency", arg)
	if err != nil {
		return nil, err
	}
	currencySQL, err = auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", currencySQL, arg)
	if err != nil {
		return nil, err
	}
	stageName := labeltranslation.SQL(ctx, "s.name", "s.name_translations", arg)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH tie AS (
			SELECT r.deal_id, r.role, 0 AS basis FROM relationship r
			WHERE %[1]s AND r.contact_id = $%[2]d AND (%[3]s)
			%[4]s
		), best AS (
			SELECT DISTINCT ON (deal_id) deal_id, role, basis FROM tie
			ORDER BY deal_id, basis, role NULLS LAST
		)
		SELECT d.id, b.role, b.basis, d.name, %[5]s, %[6]s, %[10]s, d.expected_close_date
		FROM best b
		JOIN deal d ON d.id = b.deal_id AND d.status = 'open' AND d.archived_at IS NULL
		LEFT JOIN stage s ON s.id = d.stage_id
		WHERE (%[7]s) AND %[9]s
		ORDER BY b.basis > 0, d.expected_close_date NULLS LAST, d.id
		LIMIT %[8]d`, dealseat.CurrentSQL("r"), contactPos, edgeBound, shared, stageName, amountSQL, dealScope, relatedDealCap, onDeal, currencySQL), args...)
	if err != nil {
		return nil, fmt.Errorf("read the related deals: %w", err)
	}
	defer rows.Close()
	related := make([]crmcontracts.Contact360RelatedDeal, 0, relatedDealCap)
	for rows.Next() {
		entry, err := scanRelatedDeal(rows)
		if err != nil {
			return nil, err
		}
		related = append(related, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the related deals: %w", err)
	}
	return related, nil
}

// sharedActivityDeals is the UNION arm of relatedDeals for a meeting or task
// filed to both records. It is empty for a caller who may not read activities.
// The activity passes the discover gate of the contact's timeline, so a tie
// never rests on a row this reader cannot see.
func sharedActivityDeals(ctx context.Context, contactPos int, arg func(any) int) (string, error) {
	if err := requireRead(ctx, "activity"); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return "", nil
		}
		return "", err
	}
	scope, err := activityDiscoverScope(ctx, arg)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`UNION ALL
			SELECT on_deal.deal_id, NULL, CASE a.kind WHEN 'meeting' THEN 1 ELSE 2 END
			FROM activity_link on_contact
			JOIN activity_link on_deal ON on_deal.activity_id = on_contact.activity_id AND on_deal.entity_type = 'deal'
			JOIN activity a ON a.id = on_contact.activity_id
			WHERE on_contact.contact_id = $%d AND a.archived_at IS NULL
			  AND (a.kind = 'task' OR (a.kind = 'meeting' AND coalesce(a.meeting_status,'') NOT IN ('canceled','no_show','rescheduled')))
			  AND (%s)`, contactPos, scope), nil
}

// scanRelatedDeal reads one row of relatedDeals.
func scanRelatedDeal(rows pgx.Rows) (crmcontracts.Contact360RelatedDeal, error) {
	var entry crmcontracts.Contact360RelatedDeal
	var dealID ids.UUID
	var basis int
	// The close date is scanned as a time, not as the wire's Date: pgx has no
	// binary decoder for DATE into the generated **Date.
	var closeDate *time.Time
	if err := rows.Scan(&dealID, &entry.Role, &basis, &entry.Deal.Title, &entry.Deal.Stage,
		&entry.Deal.AmountMinor, &entry.Deal.Currency, &closeDate); err != nil {
		return entry, fmt.Errorf("scan a related deal: %w", err)
	}
	if basis < 0 || basis >= len(relatedDealBases) {
		return entry, fmt.Errorf("a related deal has basis rank %d, which names no basis", basis)
	}
	entry.Basis = relatedDealBases[basis]
	entry.Deal.DealId = openapi_types.UUID(dealID)
	if closeDate != nil {
		entry.Deal.CloseDate = &openapi_types.Date{Time: *closeDate}
	}
	return entry, nil
}

// committeeFor reads the other stakeholders on the same deal.
//
// Each row carries the contact row-scope predicate: a colleague the caller may
// not see is not disclosed by being listed here, and an empty committee is
// then honestly "nobody else I can show you" rather than "single-threaded".
func (s *Service) committeeFor(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, dealID ids.UUID) ([]crmcontracts.Contact360CommitteeMember, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	dealPos := arg(dealID)
	contactPos := arg(contactID)
	edgeBound, err := edgeScope(ctx, arg)
	if err != nil {
		return nil, err
	}
	contactScope, err := auth.ScopeClauseFor(ctx, "contact", "p", arg)
	if err != nil {
		return nil, err
	}
	if contactScope == "" {
		contactScope = scopeAll
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT p.id, p.full_name, r.role, p.photo_object_key
		FROM relationship r
		JOIN contact p ON p.id = r.contact_id AND p.archived_at IS NULL
		WHERE %s AND r.deal_id = $%d
		  AND r.contact_id <> $%d AND (%s) AND (%s)
		ORDER BY p.full_name, p.id
		LIMIT %d`, dealseat.CurrentSQL("r"), dealPos, contactPos, edgeBound, contactScope, committeeCap), args...)
	if err != nil {
		return nil, fmt.Errorf("read the buying committee: %w", err)
	}
	defer rows.Close()

	committee := make([]crmcontracts.Contact360CommitteeMember, 0, committeeCap)
	for rows.Next() {
		var member crmcontracts.Contact360CommitteeMember
		var id ids.UUID
		var role, photoKey *string
		if err := rows.Scan(&id, &member.FullName, &role, &photoKey); err != nil {
			return nil, fmt.Errorf("scan a committee member: %w", err)
		}
		// A colleague seated without a role is still on the committee; the
		// wire field is required, so an unrecorded role travels as empty.
		if role != nil {
			member.Role = *role
		}
		member.ContactId = openapi_types.UUID(id)
		member.PhotoUrl = contactPhotoURL(id, photoKey)
		committee = append(committee, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the buying committee: %w", err)
	}
	return committee, nil
}

// contactPhotoURL points at the stream endpoint when a photo was uploaded, and
// nowhere when one was not — the client draws its deterministic monogram,
// which is the no-photo face rather than a broken image.
func contactPhotoURL(contactID ids.UUID, objectKey *string) *string {
	if objectKey == nil || *objectKey == "" {
		return nil
	}
	url := fmt.Sprintf("/v1/contacts/%s/photo", contactID)
	return &url
}
