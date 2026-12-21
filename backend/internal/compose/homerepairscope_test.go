// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestPreviewRefusesANarrowedScopeOnAnotherSource(t *testing.T) {
	t.Parallel()
	operator := principal.WithActor(context.Background(), principal.Principal{
		Type:        principal.PrincipalHuman,
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}, Objects: map[string]principal.ObjectGrant{"data_task": {Read: true}}},
	})
	body := `{"source":"task","limit":25,"activity_ids":["` + ids.NewV7().String() + `"]}`
	response := httptest.NewRecorder()
	dataTaskHandlers{}.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", response.Code, response.Body.String())
	}
}
