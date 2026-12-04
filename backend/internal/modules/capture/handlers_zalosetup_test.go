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

func TestEveryZaloRefusalSaysWhatWasSaved(t *testing.T) {
	// A save that failed after Zalo spent the refresh token may still have
	// committed, so that refusal sends the admin to look instead of promising.
	for code, want := range map[string]struct {
		status int
		saved  string
	}{
		ZaloOAMismatch:   {http.StatusUnprocessableEntity, "Nothing was saved"},
		ZaloGrantRefused: {http.StatusUnprocessableEntity, "Nothing was saved"},
		ZaloRefused:      {http.StatusUnprocessableEntity, "Nothing was saved"},
		ZaloUnreachable:  {http.StatusBadGateway, "Nothing was saved"},
		ZaloTokenSpent:   {http.StatusBadGateway, "Reload the page to see what was saved"},
	} {
		t.Run(code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), &ZaloSetupError{Code: code, cause: errors.New("zalo said no")})
			var problem struct{ Code, Detail string }
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if rec.Code != want.status || problem.Code != code || !strings.Contains(problem.Detail, want.saved) {
				t.Errorf("answered %d %+v, want %d with code %s and a detail that says %q", rec.Code, problem, want.status, code, want.saved)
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
