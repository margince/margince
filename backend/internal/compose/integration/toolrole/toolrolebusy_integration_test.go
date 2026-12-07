// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package toolrole

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/customfields"
)

func TestTheSweepSendsAgainACallThatMetAnotherRolesWork(t *testing.T) {
	t.Parallel()
	if !answeredWriteContention(apptest.MCPResult{IsError: true, Text: agents.RunRefusal(customfields.ErrTableBusy)}) {
		t.Fatalf("the sweep would not send again the busy answer an agent reads: %s", agents.RunRefusal(customfields.ErrTableBusy))
	}
	if answeredWriteContention(apptest.MCPResult{IsError: true, Text: agents.RunRefusal(customfields.ErrFieldRetired)}) {
		t.Fatal("the sweep would send again a refusal that is not about concurrent work")
	}
}
