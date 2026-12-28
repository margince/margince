// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
)

func TestASaveFromAnOlderCopyOfARequestIsRefused(t *testing.T) {
	t.Parallel()
	e := setupDSR(t)
	request := e.mustCreate(t, dsrKindAccess, "revision@dsr.test")
	read := `"expected_updated_at":"` + request.UpdatedAt.Format(time.RFC3339Nano) + `"`

	first := e.patchDSR(t, request.ID, `{"resolution":"the first officer's answer",`+read+`}`)
	if first.Code != http.StatusOK {
		t.Fatalf("the first save → %d: %s", first.Code, first.Body)
	}
	second := e.patchDSR(t, request.ID, `{"resolution":"the second officer's answer",`+read+`}`)
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &problem); second.Code != http.StatusConflict || err != nil ||
		problem.Code != "version_skew" {
		t.Fatalf("a save from the same older copy → %d %s, want 409 version_skew", second.Code, second.Body)
	}
	if after := e.read(t, request.ID); after.Resolution == nil || *after.Resolution != "the first officer's answer" {
		t.Fatalf("the refused save left resolution %v, want the first officer's answer", after.Resolution)
	}

	var saved complianceapi.DataSubjectRequest
	if err := json.Unmarshal(first.Body.Bytes(), &saved); err != nil {
		t.Fatalf("reading the first save's answer: %v", err)
	}
	fresh := `"expected_updated_at":"` + saved.UpdatedAt.Format(time.RFC3339Nano) + `"`
	if w := e.patchDSR(t, request.ID, `{"resolution":"the second officer's answer",`+fresh+`}`); w.Code != http.StatusOK {
		t.Fatalf("a save from the copy the first save returned → %d: %s", w.Code, w.Body)
	}
}
