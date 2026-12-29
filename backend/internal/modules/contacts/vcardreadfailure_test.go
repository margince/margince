// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A read that fails names the server's own file. The answer keeps to the
// upload, and the log keeps the cause.
func TestAnUploadedVCardThatCannotBeReadIsAnsweredWithoutTheCause(t *testing.T) {
	var logged bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(restore) })

	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	body := "--x\r\nContent-Disposition: form-data; name=\"file\"; filename=\"cards.vcf\"\r\n\r\n" +
		strings.Repeat("x", 11<<20) + "\r\n--x--\r\n"
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type:        principal.PrincipalHuman,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{entityContact: {Create: true, Update: true}}},
	})
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/contacts/vcard-import", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	if err := req.ParseMultipartForm(1); err != nil {
		t.Fatal(err)
	}
	// A directory in the place of the temporary file opens, and then fails to read.
	stored, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil || len(stored) != 1 {
		t.Fatalf("temporary files %v, err %v, want one", stored, err)
	}
	if err := os.Remove(stored[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(stored[0], 0o700); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	Handlers{}.ImportVCards(rec, req, contactsapi.ImportVCardsParams{})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "The file could not be read; send it again.") {
		t.Errorf("answered %d %s, want the fixed sentence", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), dir) {
		t.Errorf("the answer names the server's file: %s", rec.Body)
	}
	if !strings.Contains(logged.String(), stored[0]) {
		t.Errorf("the log lost the cause: %s", logged.String())
	}
}
