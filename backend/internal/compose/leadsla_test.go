// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestAnSLANoticeNamesTheWaitingLeadWhenTheBreachCarriesTheName(t *testing.T) {
	name, empty := "Tran Minh Duc", ""
	cases := []struct {
		lead *string
		want string
	}{
		{&name, "Tran Minh Duc wartet auf eine erste Antwort"},
		{&empty, "Ein Lead wartet auf eine erste Antwort"},
		{nil, "Ein Lead wartet auf eine erste Antwort"},
	}
	for _, tc := range cases {
		text, subject, err := leadSLANoticeHead(eventsapi.PublicEventLeadSlaBreached{LeadName: tc.lead}, "Ein Lead wartet auf eine erste Antwort", textlang.German)
		if err != nil || subject != tc.want {
			t.Errorf("subject %q (%v), want %q", subject, err, tc.want)
			continue
		}
		if rendered, err := text.Subject.Render(textlang.German); err != nil || rendered != subject {
			t.Errorf("the descriptor renders %q (%v), not the stored %q", rendered, err, subject)
		}
	}
}
