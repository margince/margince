// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package memberhandoff

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// An archived prospect is frozen: a reassignment of its handoff is refused as
// archived, and the handoff's read offers none.
func TestAHandoffOfAnArchivedProspectIsRefusedAsArchived(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	ctx := e.Admin()
	contact := e.SeedContact(t, "Archived prospect", &e.Rep1)
	handoff, err := e.Contacts.SubmitHandoff(ctx, contacts.NewSDRHandoff{ContactID: &contact, AssignedTo: &e.Rep1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Contacts.ArchiveContact(ctx, ids.From[ids.ContactKind](contact), nil); err != nil {
		t.Fatal(err)
	}
	server := NewHandlers(e.DB(), identity.RbacObjects{})

	read := httptest.NewRecorder()
	server.GetHandoffAssignee(read, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), commonapi.Id(handoff))
	var current leadsapi.HandoffAssignee
	if err := json.Unmarshal(read.Body.Bytes(), &current); err != nil || read.Code != http.StatusOK {
		t.Fatalf("read the handoff: %d %s", read.Code, read.Body.String())
	}
	if current.CanReassign {
		t.Error("the handoff of an archived prospect offers a reassignment")
	}

	response := httptest.NewRecorder()
	body := fmt.Sprintf(`{"assigned_to":%q,"version":%d}`, e.Rep2.String(), current.Version)
	server.ReassignHandoff(response, httptest.NewRequestWithContext(ctx, http.MethodPatch, "/", strings.NewReader(body)), commonapi.Id(handoff))
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"record_archived"`) {
		t.Fatalf("reassigning the handoff of an archived prospect → %d %s, want 409 record_archived", response.Code, response.Body.String())
	}
	if got := e.WsScalar(t, `SELECT assigned_to::text FROM sdr_handoff WHERE id=$1`, handoff); got != e.Rep1.String() {
		t.Error("the handoff of an archived prospect moved")
	}
}
