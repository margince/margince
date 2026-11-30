// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package toolrole

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestASeedKnowsTheBusyTableAnswerTheServerWrites(t *testing.T) {
	answer := httptest.NewRecorder()
	httperr.Write(answer, httptest.NewRequest(http.MethodPost, "/v1/custom-fields", nil), customfields.ErrTableBusy)
	if !tableBusy(answer.Code, answer.Body.Bytes()) {
		t.Fatalf("the seed would not send again the server's busy answer %d %s", answer.Code, answer.Body)
	}
	other := httptest.NewRecorder()
	httperr.Write(other, httptest.NewRequest(http.MethodPost, "/v1/custom-fields", nil), apperrors.ErrConflict)
	if tableBusy(other.Code, other.Body.Bytes()) {
		t.Fatalf("the seed would send again a conflict that is not about a busy table: %s", other.Body)
	}
}

func TestTheSweepKnowsTheBusyTableAnswerAnAgentIsGiven(t *testing.T) {
	if !answeredTableBusy(apptest.MCPResult{IsError: true, Text: agents.RunRefusal(customfields.ErrTableBusy)}) {
		t.Fatalf("the sweep would not send again the busy answer an agent reads: %s", agents.RunRefusal(customfields.ErrTableBusy))
	}
	if answeredTableBusy(apptest.MCPResult{IsError: true, Text: agents.RunRefusal(customfields.ErrFieldRetired)}) {
		t.Fatal("the sweep would send again a refusal that is not about a busy table")
	}
}
