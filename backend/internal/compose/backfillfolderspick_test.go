// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func folderPickHandlers() backfillHandlers {
	return backfillHandlers{registry: capture.NewRegistry(nil, nil, grantedAuthority{seat: principal.SeatFull}, nil)}
}

// A pick is checked against the mailbox's offered list, which a role that
// cannot capture never reaches; the nil-pool registry would fail any read.
func TestAPickedFolderIsRefusedBeforeTheProviderForARoleThatCannotCapture(t *testing.T) {
	h := folderPickHandlers()
	var preview crmcontracts.PreviewConnectorBackfillParams
	var start crmcontracts.StartConnectorBackfillParams
	for op, invoke := range map[string]func(http.ResponseWriter, *http.Request){
		"preview": func(w http.ResponseWriter, r *http.Request) { h.PreviewConnectorBackfill(w, r, "gmail", preview) },
		"start":   func(w http.ResponseWriter, r *http.Request) { h.StartConnectorBackfill(w, r, "gmail", start) },
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/connectors/gmail/backfill",
			bytes.NewBufferString(`{"window":"3m","folder_ids":["f-1"]}`)).WithContext(humanCtx())
		req.Header.Set("Content-Type", "application/json")

		invoke(rec, req)

		if rec.Code != http.StatusForbidden || refusalCode(t, rec) != capture.CodeRoleCannotCapture {
			t.Errorf("%s = %d %s, want 403 role_cannot_capture", op, rec.Code, rec.Body.String())
		}
	}
}

func TestListingBackfillFoldersNeedsASignedInCapturingHuman(t *testing.T) {
	h := folderPickHandlers()
	var params crmcontracts.ListConnectorBackfillFoldersParams

	anonymous := httptest.NewRecorder()
	h.ListConnectorBackfillFolders(anonymous, httptest.NewRequest(http.MethodGet, "/v1/connectors/gmail/backfill/folders", nil), "gmail", params)
	if anonymous.Code != http.StatusUnauthorized {
		t.Errorf("without an actor = %d %s, want 401", anonymous.Code, anonymous.Body.String())
	}

	refused := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/connectors/gmail/backfill/folders", nil).WithContext(humanCtx())
	h.ListConnectorBackfillFolders(refused, req, "gmail", params)
	if refused.Code != http.StatusForbidden || refusalCode(t, refused) != capture.CodeRoleCannotCapture {
		t.Errorf("role that cannot capture = %d %s, want 403 role_cannot_capture", refused.Code, refused.Body.String())
	}
}

func TestListingBackfillFoldersIsNotImplementedWithoutTheRegistry(t *testing.T) {
	rec := httptest.NewRecorder()
	backfillHandlers{}.ListConnectorBackfillFolders(rec, httptest.NewRequest(http.MethodGet, "/x", nil), "gmail", crmcontracts.ListConnectorBackfillFoldersParams{})
	if rec.Code != http.StatusNotImplemented {
		t.Errorf("unwired = %d, want 501", rec.Code)
	}
}
