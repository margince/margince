// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func decayItem(facts *briefapi.AttentionRelationshipFacts) briefapi.AttentionItem {
	contactID := ids.NewV7()
	name := "Dana Weiss"
	days := 63
	return briefapi.AttentionItem{
		Id:           contactID.String(),
		Source:       "relationship_decay",
		Title:        &name,
		QuietDays:    &days,
		Relationship: facts,
		Subject:      subjectOf("contact", contactID),
		Actions:      []briefapi.AttentionItemActions{},
	}
}

func TestRelationshipHistoryDoesNotCreateAnObligation(t *testing.T) {
	for _, c := range []struct {
		name  string
		facts *briefapi.AttentionRelationshipFacts
		want  int
	}{
		{
			name:  "a strong relationship going quiet",
			facts: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("strong"))},
			want:  levelRoutine,
		},
		{
			name:  "a moderate one, the edge of the rule",
			facts: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("moderate"))},
			want:  levelRoutine,
		},
		{
			name:  "a weak one with nothing resting on it",
			facts: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("weak")), HasOpenDeal: new(false)},
			want:  levelRoutine,
		},
		{
			name:  "a weak contact linked to an open deal",
			facts: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("weak")), HasOpenDeal: new(true)},
			want:  levelRoutine,
		},
		{
			name:  "a relationship §4 scored at nothing",
			facts: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("none"))},
			want:  levelRoutine,
		},
		{
			name:  "a lane that measured nothing",
			facts: nil,
			want:  levelRoutine,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			row := classifyDecay(decayItem(c.facts), rankInstant)
			if row.item.Level != c.want {
				t.Fatalf("level = %d, want %d", row.item.Level, c.want)
			}
		})
	}
}

func TestAnOpenDealDoesNotProveAReconnectionDependency(t *testing.T) {
	row := classifyDecay(decayItem(&briefapi.AttentionRelationshipFacts{HasOpenDeal: new(true)}), rankInstant)
	if hasReason(row.item, "expected_revenue") || row.item.Level != levelRoutine {
		t.Fatalf("open-deal link manufactured work: %+v", row.item)
	}
}

func TestALapsedRelationshipWithNoDealClaimsNoRevenue(t *testing.T) {
	row := classifyDecay(decayItem(&briefapi.AttentionRelationshipFacts{
		Strength: new(briefapi.AttentionRelationshipFactsStrength("strong")), HasOpenDeal: new(false),
	}), rankInstant)

	if hasReason(row.item, "expected_revenue") {
		t.Fatalf("a contact with no open deal claims revenue: %v", row.item.Because)
	}
}

func TestAStrongLapsedRelationshipNeverClaimsTheAccountHasNoChampion(t *testing.T) {
	row := classifyDecay(decayItem(&briefapi.AttentionRelationshipFacts{
		Strength: new(briefapi.AttentionRelationshipFactsStrength("strong")),
	}), rankInstant)

	if hasReason(row.item, "no_champion") {
		t.Fatalf("a decayed champion is reported as the account having none: %v", row.item.Because)
	}
}

func TestABandThisContractDoesNotDeclareReachesNoReader(t *testing.T) {
	if got := relationshipBand("legendary"); got != nil {
		t.Fatalf("an undeclared band reached the wire as %q", *got)
	}
	for _, bucket := range []string{"none", "weak", "moderate", "strong"} {
		if got := relationshipBand(bucket); got == nil || string(*got) != bucket {
			t.Fatalf("the §4 bucket %q did not reach the wire", bucket)
		}
	}
}

func TestALapsedRelationshipOffersADraftReconnect(t *testing.T) {
	row := classifyDecay(briefapi.AttentionItem{
		Source:       briefapi.AttentionItemSourceRelationshipDecay,
		Relationship: &briefapi.AttentionRelationshipFacts{Strength: new(briefapi.AttentionRelationshipFactsStrength("strong"))},
	}, rankInstant)

	if row.item.Move == nil {
		t.Fatal("the row offers no move, so the lane still only lets a reader dismiss it")
	}
	if row.item.Move.Action != commonapi.WorklistMoveActionDraftEmail {
		t.Errorf("the move is %q, want draft_email", row.item.Move.Action)
	}
	if row.item.Move.ActivityId != nil {
		t.Error("the reconnect names an activity, so the queue draws it as a reply " +
			"to a message that does not exist")
	}
}
