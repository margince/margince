// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
)

func TestASetupRefusalReachesTheClientWithItsCodeAndNotMetasText(t *testing.T) {
	cases := []struct {
		cause  error
		status int
		code   string
	}{
		{errors.Join(whatsapp.ErrAuth, &whatsapp.GraphError{Code: 190, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_token_rejected"},
		{errors.Join(whatsapp.ErrPermission, &whatsapp.GraphError{Code: 200, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_permission_missing"},
		{errors.Join(whatsapp.ErrRejected, &whatsapp.GraphError{Code: 100, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_account_not_readable"},
		{errors.Join(whatsapp.ErrRejected, &whatsapp.GraphError{Code: 131000, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_setup_refused"},
		{fmt.Errorf("transport: %w", whatsapp.ErrUnreachable), http.StatusBadGateway, "whatsapp_unreachable"},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/v1/channel-connections/whatsapp", nil), setupFailure(tc.cause))
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, `"code":"`+tc.code+`"`) {
				t.Errorf("answered %d %s, want %d with code %s", rec.Code, body, tc.status, tc.code)
			}
			if strings.Contains(body, "secret meta text") {
				t.Errorf("the answer carries Meta's own message: %s", body)
			}
		})
	}
}
