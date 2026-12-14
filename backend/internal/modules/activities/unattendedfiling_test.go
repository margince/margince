// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAnAgentKeepsEveryLinkButTheProjectAndAPersonKeepsAll(t *testing.T) {
	deal := ActivityLinkInput{EntityType: linkEntityDeal, EntityID: ids.NewV7()}
	project := ActivityLinkInput{EntityType: linkEntityProject, EntityID: ids.NewV7()}
	links := []ActivityLinkInput{deal, project}

	agent := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalAgent, ID: "agent:reader"})
	kept, held := WithoutUnattendedProjectFilings(agent, links)
	if len(kept) != 1 || kept[0] != deal || len(held) != 1 || held[0] != project {
		t.Errorf("an agent kept %v and held %v, want the deal kept and the project held", kept, held)
	}

	human := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:rep"})
	kept, held = WithoutUnattendedProjectFilings(human, links)
	if len(kept) != 2 || len(held) != 0 {
		t.Errorf("a person kept %v and held %v, want both links kept", kept, held)
	}
}
