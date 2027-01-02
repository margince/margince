// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// edgeBetween finds the case's pair joining two members.
func edgeBetween(t *testing.T, read contactsapi.ContactCase, a, b ids.UUID) contactsapi.ContactCaseEdge {
	t.Helper()
	for _, e := range read.Edges {
		left, right := ids.UUID(e.LeftId), ids.UUID(e.RightId)
		if (left == a && right == b) || (left == b && right == a) {
			return e
		}
	}
	t.Fatalf("the case holds no pair between %s and %s", a, b)
	return contactsapi.ContactCaseEdge{}
}

// caseHolds says whether the case read from one contact names another. A
// contact left in no open pair reads as no case.
func (c *caseEnv) caseHolds(ctx context.Context, t *testing.T, from, member ids.UUID) bool {
	t.Helper()
	got, err := c.store.GetContactCase(ctx, from)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the case: %v", err)
	}
	return slices.Contains(uuidsOf(memberIDs(got)), member)
}

// The case view offers the dismissal on the same rule as the pair route: an
// owner of either end, with shared merge reviews off.
func TestAnOwnerOfOneEndDismissesAColleaguesPair(t *testing.T) {
	t.Parallel()
	c := setupCases(t)
	members := c.seedCase(t, c.e.Rep1, c.e.Rep2, c.e.Rep3)
	rep, stranger := c.rep(c.e.Rep1), c.rep(c.e.Rep3)
	before := c.read(rep, t, members[0])
	pair := edgeBetween(t, before, members[0], members[1])

	if !pair.CanDismiss {
		t.Error("the pair does not read can_dismiss for an owner of one end")
	}
	if edgeBetween(t, c.read(stranger, t, members[2]), members[0], members[1]).CanDismiss {
		t.Error("the pair reads can_dismiss for a rep who owns neither end")
	}
	if _, err := c.store.DisposeDedupeCandidate(stranger, ids.UUID(pair.PairId), "not_a_duplicate", nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a dismissal by a rep who owns neither end = %v, want 403", err)
	}
	if _, err := c.store.DisposeDedupeCandidate(rep, ids.UUID(pair.PairId), "not_a_duplicate", nil); err != nil {
		t.Fatalf("an owner of one end dismissing: %v", err)
	}
	if c.caseHolds(rep, t, members[0], members[1]) {
		after := c.read(rep, t, members[0])
		if after.Revision == before.Revision || edgeBetween(t, after, members[0], members[1]).Status != contactsapi.ContactCaseEdgeStatusNotADuplicate {
			t.Error("after the dismissal the case still shows the pair open")
		}
	}

	if _, err := c.store.UndoDedupeDisposition(stranger, ids.UUID(pair.PairId)); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an undo by a rep who owns neither end = %v, want 403", err)
	}
	if _, err := c.store.UndoDedupeDisposition(rep, ids.UUID(pair.PairId)); err != nil {
		t.Fatalf("an owner of one end undoing: %v", err)
	}
	if !c.caseHolds(rep, t, members[0], members[1]) {
		t.Error("after the undo the case does not hold both contacts again")
	}
}

func TestAReadSeatOwnerMayNotDismissAColleaguesPair(t *testing.T) {
	t.Parallel()
	c := setupCases(t)
	members := c.seedCase(t, c.e.Rep1, c.e.Rep2)
	if _, err := integration.OwnerConn(t).Exec(context.Background(),
		`UPDATE app_user SET seat_type = 'read' WHERE id = $1`, c.e.Rep2); err != nil {
		t.Fatal(err)
	}
	ctx := c.rep(c.e.Rep2)
	p, _ := principal.Actor(ctx)
	p.SeatType = principal.SeatRead
	reader := principal.WithActor(ctx, p)

	pair := edgeBetween(t, c.read(reader, t, members[1]), members[0], members[1])
	if pair.CanDismiss {
		t.Error("a read seat reads can_dismiss on a colleague's pair")
	}
	if _, err := c.store.DisposeDedupeCandidate(reader, ids.UUID(pair.PairId), "not_a_duplicate", nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a read seat's dismissal = %v, want 403", err)
	}
}

// A group dismissal is all or none. A pair the caller may not decide leaves
// every pair open. An owner of one end of each pair dismisses them together.
func TestDismissingAGroupOfPairsIsAllOrNone(t *testing.T) {
	t.Parallel()
	c := setupCases(t)
	members := c.seedCase(t, c.e.Rep1, c.e.Rep1, c.e.Rep3)
	rep, stranger := c.rep(c.e.Rep1), c.rep(c.e.Rep3)
	before := c.read(rep, t, members[0])
	var pairs []ids.UUID
	for _, e := range before.Edges {
		pairs = append(pairs, ids.UUID(e.PairId))
	}
	if len(pairs) < 2 {
		t.Fatalf("the case holds %d pairs, want at least 2", len(pairs))
	}

	if err := c.store.DismissDedupeCandidates(stranger, pairs); !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a group dismissal by a rep who owns none of the pairs = %v, want 403 or 404", err)
	}
	if got := len(c.read(rep, t, members[0]).Edges); got != len(pairs) {
		t.Fatalf("a refused group dismissal changed the case: %d pairs, want %d", got, len(pairs))
	}
	if err := c.store.DismissDedupeCandidates(rep, pairs); err != nil {
		t.Fatalf("an owner dismissing the group: %v", err)
	}
	for _, e := range c.read(rep, t, members[0]).Edges {
		if e.Status != contactsapi.ContactCaseEdgeStatusNotADuplicate {
			t.Errorf("pair %s is still %s after the group dismissal", e.PairId, e.Status)
		}
	}
	if err := c.store.DismissDedupeCandidates(rep, pairs); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("dismissing the group again = %v, want a conflict", err)
	}
}
