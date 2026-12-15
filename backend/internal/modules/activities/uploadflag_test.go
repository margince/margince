// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// flaggedUpload posts a screenshot to a contact with one form flag set to value.
func flaggedUpload(t *testing.T, flag, value string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, text := range map[string]string{"entity_type": "contact", "entity_id": ids.NewV7().String(), flag: value} {
		if err := form.WriteField(name, text); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreateFormFile("file", "chat.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("png")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/attachments", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req = req.WithContext(principal.WithActor(req.Context(), principal.Principal{
		Type: principal.PrincipalHuman,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{
			"contact": {Read: true, Update: true},
		}},
	}))
	rec := httptest.NewRecorder()
	Handlers{}.WithUploadLimit(25<<20).UploadAttachment(rec, req)
	return rec
}

// A flag spelled other than true or false is refused. Read as off, a held
// screenshot would be stored as a document every record reader sees.
func TestAnUploadFlagSpelledOtherThanTrueOrFalseIsRefused(t *testing.T) {
	for _, flag := range []string{"hold_for_chat_capture", "reuse_identical", "for_send"} {
		for _, value := range []string{"1", "True", "yes"} {
			rec := flaggedUpload(t, flag, value)
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), flag) {
				t.Errorf("%s=%q answered %d %s, want 422 naming the field", flag, value, rec.Code, rec.Body.String())
			}
		}
	}
}
