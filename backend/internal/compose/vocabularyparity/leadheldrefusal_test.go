// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package vocabularyparity

import (
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The contacts module writes a lead-held refusal's holders and the agents
// module reads them. Both sides are joined here, so a key renamed on one side
// fails this test instead of leaving the agent with no lead to promote.
func TestAnAgentToldOfALeadHeldAddressIsToldWhichLeadToPromote(t *testing.T) {
	t.Parallel()
	lead := ids.New[ids.LeadKind]()
	refusal := fmt.Errorf("create: %w", &contacts.LeadHoldsIdentityError{
		Field: "emails", LeadIDs: []ids.LeadID{lead}, Convertible: true,
	})

	told := agents.RunRefusal(refusal)
	if !strings.Contains(told, contacts.CodeLeadHoldsEmail) || !strings.Contains(told, "held by lead "+lead.String()) ||
		!strings.Contains(told, "promote_lead") {
		t.Errorf("the agent is told %q, want the code, the lead and the promotion", told)
	}
}
