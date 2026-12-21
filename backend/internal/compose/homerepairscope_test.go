// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestPreviewRefusesAScopeItCannotHonour(t *testing.T) {
	t.Parallel()
	operator := principal.WithActor(context.Background(), principal.Principal{
		Type:        principal.PrincipalHuman,
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}, Objects: map[string]principal.ObjectGrant{"data_task": {Read: true}}},
	})
	oneID := `"` + ids.NewV7().String() + `"`
	tooMany := strings.TrimSuffix(strings.Repeat(oneID+",", maxPreviewActivityIDs+1), ",")
	for name, body := range map[string]string{
		"a narrowed scope on another source": `{"source":"task","limit":25,"activity_ids":[` + oneID + `]}`,
		"an empty id list":                   `{"source":"verdict","limit":25,"activity_ids":[]}`,
		"more ids than one page":             `{"source":"verdict","limit":25,"activity_ids":[` + tooMany + `]}`,
	} {
		response := httptest.NewRecorder()
		dataTaskHandlers{}.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", name, response.Code, response.Body.String())
		}
	}
}
