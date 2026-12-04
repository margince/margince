// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEveryZaloRefusalTellsTheAdminNothingWasSaved(t *testing.T) {
	for code, status := range map[string]int{
		ZaloOAMismatch:   http.StatusUnprocessableEntity,
		ZaloGrantRefused: http.StatusUnprocessableEntity,
		ZaloRefused:      http.StatusUnprocessableEntity,
		ZaloUnreachable:  http.StatusBadGateway,
		ZaloTokenSpent:   http.StatusBadGateway,
	} {
		t.Run(code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), &ZaloSetupError{Code: code, cause: errors.New("zalo said no")})
			var problem struct{ Code, Detail string }
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if rec.Code != status || problem.Code != code || !strings.Contains(problem.Detail, "Nothing was saved") {
				t.Errorf("answered %d %+v, want %d with code %s and a detail that says nothing was saved", rec.Code, problem, status, code)
			}
			if strings.Contains(problem.Detail, "zalo said no") {
				t.Error("Zalo's own error reached the client")
			}
		})
	}
}

func TestAnErrorOfAnotherKindIsNotAZaloRefusal(t *testing.T) {
	if writeZaloSetupErr(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), errors.New("other")) {
		t.Error("a plain error was answered as a Zalo refusal")
	}
}
