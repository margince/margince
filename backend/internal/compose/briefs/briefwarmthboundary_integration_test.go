// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefs

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Warmth and its evidence come from the stakeholders of the deal's own seller.
// Two sellers, two deals each. One contact sits on two of the first seller's
// deals. Neither seller's queue may carry the other's warmth or evidence.
func TestWarmthAndEvidenceStayWithTheSellerAndTheContact(t *testing.T) {
	t.Parallel()
	b := setupBrief(t)
	owner := testworkspace.OwnerConn(t)

	shared := recordfixture.SeedStakeholder(t, b.Env, owner, b.dealA, "inbound", "outbound")
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO relationship (kind, contact_id, deal_id, source, captured_by)
		 VALUES ('deal_stakeholder', $1, $2, 'manual', 'human:x')`, shared, b.dealB); err != nil {
		t.Fatal(err)
	}
	dealD := b.seedBriefDeal(t, owner, "Deal D", b.stageA, nil, closeOn(briefClock, 5), &b.Rep2)
	theirs := recordfixture.SeedStakeholder(t, b.Env, owner, dealD, "inbound")

	mine, err := b.Contacts.ContactStrength(b.repCtx, ids.From[ids.ContactKind](shared), briefClock)
	if err != nil {
		t.Fatal(err)
	}
	rep2Ctx := b.As(b.Rep2, []ids.UUID{b.Team1}, testworkspace.AdminPerms)
	other, err := b.Contacts.ContactStrength(rep2Ctx, ids.From[ids.ContactKind](theirs), briefClock)
	if err != nil {
		t.Fatal(err)
	}
	if mine.Strength == 0 || other.Strength == 0 || len(mine.ContributingIDs) == 0 || len(other.ContributingIDs) == 0 {
		t.Fatal("fixture broken: both stakeholders need a strength and evidence")
	}

	first, err := b.engine.Rank(b.repCtx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.engine.Rank(rep2Ctx, briefClock)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range second.Queue {
		if item.DealID != dealD {
			t.Fatalf("the second seller's queue holds deal %s, which is not theirs", item.DealID)
		}
	}
	if len(second.Queue) != 1 {
		t.Fatalf("second seller's queue has %d items, want 1", len(second.Queue))
	}
	assertWarmth(t, second.Queue[0], other, mine)
	seen := 0
	for _, item := range first.Queue {
		switch item.DealID {
		case b.dealA, b.dealB:
			seen++
			assertWarmth(t, item, mine, other)
		case dealD:
			t.Fatal("the first seller's queue holds the second seller's deal")
		}
	}
	if seen != 2 {
		t.Fatalf("the shared contact warmed %d of the first seller's deals, want 2", seen)
	}
}

// assertWarmth checks an item carries want's warmth and evidence and none of foreign's.
func assertWarmth(t *testing.T, item BriefQueueItem, want, foreign contacts.RelationshipStrength) {
	t.Helper()
	if got := float64(want.Strength) / 100; item.Features.Warmth != got {
		t.Errorf("deal %s warmth = %v, want %v", item.DealID, item.Features.Warmth, got)
	}
	held := map[ids.UUID]bool{}
	for _, id := range item.EvidenceIDs {
		held[id] = true
	}
	for _, id := range want.ContributingIDs {
		if !held[id.UUID] {
			t.Errorf("deal %s lacks its own contact's evidence %s", item.DealID, id)
		}
	}
	for _, id := range foreign.ContributingIDs {
		if held[id.UUID] {
			t.Errorf("deal %s carries evidence %s of another contact", item.DealID, id)
		}
	}
}
