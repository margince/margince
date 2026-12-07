// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
)

// The cards on a set of deals keep the deals' messages as a semi-join, the
// form TestASeatsPageReadsItsOwnMailNotTheTeamsHorizon holds to reading by id.
func TestTheCardsOnDealsKeepTheirMessagesAsASemiJoin(t *testing.T) {
	const judged = "ARRAY(SELECT on_deal.activity_id FROM activity_link on_deal)"
	values := make([]any, 30)
	for i := range values {
		values[i] = 1
	}
	statement := waitingCardsStatement(waitingSlots{values: values, identities: "'{}'::jsonb"}, judged)
	if !strings.Contains(statement, messageAmongSQL(judged)) || strings.Contains(statement, "= ANY ("+judged) {
		t.Fatalf("the cards statement does not keep the judged messages as a semi-join:\n%.400s", statement)
	}
}
