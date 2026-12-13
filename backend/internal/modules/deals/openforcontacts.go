// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Which of these contacts still has money resting on them.
//
// The question the other direction from Stakeholders: that one asks who sits on
// a deal, this asks whose silence costs something. The attention feed's decay
// lane needs it to tell a lapsed champion from a lapsed cc — the two read
// identically today, and a rep who cannot tell them apart stops reading the
// lane.
//
// Batched over the caller's whole candidate set rather than asked per contact.
// The lane derives at most decayCandidateCap contacts, and a per-contact read
// would be the N+1 the feed's own rules forbid.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// OpenDealContacts answers which of the given contacts sit on an open deal the
// caller can see.
//
// It carries THREE admissions, because they answer three different questions
// and none of them implies another.
//
// The deal OBJECT gate asks whether this caller may read deals at all. It is
// first, and it is the one this read originally omitted: a caller holding the
// edge grant and no deal grant was told which contacts carry an open deal, so
// the existence of the deal leaked through a contact they were entitled to read.
// Row scope does not cover it — `deal` is an identity table, so the own/team arm
// is TRUE for every seated actor and the clause narrows nothing on its own.
//
// The edge grant asks whether this caller may read stakeholder pairs. A seat is
// an edge, and knowing a deal does not license learning who is on it.
//
// The deal row scope asks WHICH deals count, for the tables where it bites.
//
// A contact absent from the answer is one with no open deal OR one whose deal
// this caller cannot see, and the caller cannot tell those apart. That is the
// same answer every other row-scoped read gives, and it is the right one here:
// the alternative discloses the deal by the shape of the refusal.
func OpenDealContacts(ctx context.Context, tx pgx.Tx, contacts []ids.ContactID) (map[ids.UUID]bool, error) {
	return readOpenDealContacts(ctx, tx, contacts, nil)
}

// OpenDealContactsOn is OpenDealContacts held to the named deals. Home asks it
// which contacts sit on the deals it lists, so a lead who is one of them is
// shown under that deal only.
func OpenDealContactsOn(ctx context.Context, tx pgx.Tx, contacts []ids.ContactID, dealIDs []ids.UUID) (map[ids.UUID]bool, error) {
	if len(dealIDs) == 0 {
		return map[ids.UUID]bool{}, nil
	}
	return readOpenDealContacts(ctx, tx, contacts, dealIDs)
}

// readOpenDealContacts is both questions: every visible open deal, or only the
// deals named in only.
func readOpenDealContacts(ctx context.Context, tx pgx.Tx, contacts []ids.ContactID, only []ids.UUID) (map[ids.UUID]bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	if len(contacts) == 0 {
		return map[ids.UUID]bool{}, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactsPos := arg(contacts)
	named := predicateAlways
	if only != nil {
		named = fmt.Sprintf("r.deal_id = ANY($%d)", arg(only))
	}
	bound, err := edgeBound(ctx, "r", arg)
	if err != nil {
		return nil, err
	}
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	visible := predicateAlways
	if scope != "" {
		visible = scope
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT DISTINCT r.contact_id
		  FROM relationship r
		  JOIN deal d ON d.id = r.deal_id AND d.archived_at IS NULL
		 WHERE %s
		   AND r.contact_id = ANY($%d)
		   AND d.status = 'open'
		   AND (%s)
		   AND (%s)
		   AND (%s)`, dealseat.CurrentSQL("r"), contactsPos, bound, visible, named), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[ids.UUID]bool, len(contacts))
	for rows.Next() {
		var contact ids.UUID
		if err := rows.Scan(&contact); err != nil {
			return nil, err
		}
		out[contact] = true
	}
	return out, rows.Err()
}
