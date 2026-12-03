// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package roombrief

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAnEmailActionStandsOnlyOnARecommendationToALiveBuyer(t *testing.T) {
	revokedID := ids.NewV7().String()
	cases := []struct {
		name, nature, action, cites string
		want                        string
		dropped                     bool
	}{
		{name: "a recommendation to a buyer", nature: "recommendation", action: "email", cites: `"participant","entity_id":"` + ievaID, want: "email"},
		{name: "a fact", nature: "fact", action: "email", cites: `"participant","entity_id":"` + ievaID},
		{name: "an assessment", nature: "assessment", action: "email", cites: `"participant","entity_id":"` + ievaID},
		{name: "a recommendation citing no buyer", nature: "recommendation", action: "email", cites: `"thread","entity_id":"` + capID},
		{name: "a verb the tab does not offer", nature: "recommendation", action: "call", cites: `"participant","entity_id":"` + ievaID},
		{name: "a recommendation citing one buyer twice", nature: "recommendation", action: "email", cites: `"participant","entity_id":"` + ievaID + `"},{"entity_type":"participant","entity_id":"` + ievaID, want: "email"},
		{name: "a recommendation citing two buyers", nature: "recommendation", action: "email", cites: `"participant","entity_id":"` + ievaID + `"},{"entity_type":"participant","entity_id":"` + lenaID},
		{name: "a revoked buyer", nature: "recommendation", action: "email", cites: `"participant","entity_id":"` + revokedID, dropped: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply := `{"sentences":[{"text":"Send Ieva a reminder.","nature":"` + tc.nature +
				`","action":"` + tc.action + `","evidence":[{"entity_type":` + tc.cites + `"}]}]}`
			got, err := parseLines(cited(room(), reply), room())
			if err != nil {
				t.Fatalf("ParseBrief: %v", err)
			}
			if tc.dropped {
				if len(got) != 0 {
					t.Fatalf("kept %+v, want the sentence dropped", got)
				}
				return
			}
			if len(got) != 1 || got[0].Action != tc.want {
				t.Fatalf("kept %+v, want one sentence with action %q", got, tc.want)
			}
		})
	}
}

func TestTheFloorRemindsTheFirstBuyerWhoHasNotSignedIn(t *testing.T) {
	in := room()
	in.Threads = nil
	got := floorLines(Deterministic(in, "en"))
	last := got[len(got)-1]
	if last.Text != "Send Ieva Kairė a short reminder to sign in." || last.Nature != natureRecommendation ||
		last.Action != actionEmail {
		t.Fatalf("the floor ends %+v, want an email recommendation to the buyer who has not come", last)
	}
	if len(last.Evidence) != 1 || last.Evidence[0] != (Evidence{EntityType: citeParticipant, EntityID: ievaID}) {
		t.Errorf("the reminder cites %+v, want that buyer alone", last.Evidence)
	}
	if full := floorLines(Deterministic(room(), "en")); full[len(full)-1].Action != "" {
		t.Errorf("a full floor still offers a move: %+v", full[len(full)-1])
	}
}
