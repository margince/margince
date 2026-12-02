// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// What is commercially at stake with this contact, and who else is in the room.
//
// The deal-roles section beside this one lists every seat this contact holds;
// this answers the different question the page opens with — which ONE deal
// matters now, what money is on it, and who else has to be convinced.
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

// commercialSection reads the one open deal that matters and the committee
// around it.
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
	commercial := crmcontracts.Contact360Commercial{Committee: []crmcontracts.Contact360CommitteeMember{}}
	seat, found, err := s.leadingDealSeat(ctx, tx, contactID, pinned)
	if err != nil {
		return err
	}
	if !found {
		out.Commercial = &commercial
		return nil
	}
	commercial.Deal = &seat.deal
	commercial.Role = seat.role
	committee, err := s.committeeFor(ctx, tx, contactID, seat.dealID)
	if err != nil {
		return err
	}
	commercial.Committee = committee
	out.Commercial = &commercial
	return nil
}

// dealSeat is one contact's seat on one deal, with the deal's own figures.
type dealSeat struct {
	dealID ids.UUID
	// role is nil when the seat was recorded without one: a stakeholder edge
	// may carry no role at all, and the page then says nothing about the seat
	// rather than failing to render.
	role *string
	deal crmcontracts.Contact360CommercialDeal
}

// leadingDealSeat picks the open deal this contact sits on that the page should
// lead with: the one closing soonest, because a date is the only ordering the
// data supports without inventing a relevance score.
//
// "Open" is spelled the way every other surface spells it — status open, not
// archived — so a deal this card names can never be one the deals page would
// refuse to show.
func (s *Service) leadingDealSeat(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, pinned *ids.DealID) (dealSeat, bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactPos := arg(contactID)
	onDeal := "true"
	if pinned != nil {
		onDeal = fmt.Sprintf("d.id = $%d", arg(pinned.UUID))
	}
	// The seat edge's own bound. commercialSection already asked the object
	// grant, so this cannot refuse here — what it adds is the endpoint
	// conjunction, which the deal scope alone does not give: a seat is bounded
	// by BOTH records it names, and scoping on the deal end alone would show a
	// seat held by a contact this caller may not read.
	edgeBound, err := edgeScope(ctx, arg)
	if err != nil {
		return dealSeat{}, false, err
	}
	dealScope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if err != nil {
		return dealSeat{}, false, err
	}
	if dealScope == "" {
		dealScope = scopeAll
	}
	var seat dealSeat
	var stage, currency *string
	var amount *int64
	// The close date is scanned as a time, not as the wire's Date: pgx has no
	// binary decoder for DATE into the generated **Date, and a wrapper type the
	// driver does not know fails at runtime rather than at compile time.
	var closeDate *time.Time
	// The card prints the deal's figure, so a mask that withholds it on the
	// deal list has to withhold it here: the commercial band of a contact page
	// is the same number on a different screen. A masked row keeps its name and
	// stage and loses the amount, which is what the list does too.
	amountSQL, err := auth.MaskedColumnSQL(ctx, "deal", "amount_minor", "d", "amount_minor", arg)
	if err != nil {
		return dealSeat{}, false, err
	}
	stageName := labeltranslation.SQL(ctx, "s.name", "s.name_translations", arg)
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT d.id, r.role, d.name, %[5]s, %[4]s, d.currency, d.expected_close_date
		FROM relationship r
		JOIN deal d ON d.id = r.deal_id AND d.status = 'open' AND d.archived_at IS NULL
		LEFT JOIN stage s ON s.id = d.stage_id
		WHERE %[6]s AND r.contact_id = $%[1]d
		  AND (%[2]s) AND (%[3]s) AND %[7]s
		ORDER BY d.expected_close_date NULLS LAST, d.id
		LIMIT 1`, contactPos, edgeBound, dealScope, amountSQL, stageName, dealseat.CurrentSQL("r"), onDeal), args...).
		Scan(&seat.dealID, &seat.role, &seat.deal.Title, &stage, &amount, &currency, &closeDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return dealSeat{}, false, nil
	}
	if err != nil {
		return dealSeat{}, false, fmt.Errorf("read the leading deal seat: %w", err)
	}
	seat.deal.DealId = openapi_types.UUID(seat.dealID)
	seat.deal.Stage = stage
	seat.deal.AmountMinor = amount
	seat.deal.Currency = currency
	if closeDate != nil {
		seat.deal.CloseDate = &openapi_types.Date{Time: *closeDate}
	}
	return seat, true, nil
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
