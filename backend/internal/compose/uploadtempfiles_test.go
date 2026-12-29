// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/historyfile"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/knowledge"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// uploadHandlers serves one route of every upload parse, wired as far as the
// parse and no further.
func uploadHandlers() map[string]http.HandlerFunc {
	const limit = 25_000_000
	blob := blobstore.NewMemory()
	history := historyfile.Handler{
		Blob: blob, Log: slog.New(slog.DiscardHandler),
		Wired:  func(http.ResponseWriter, *http.Request, string) bool { return true },
		Caller: func(http.ResponseWriter, *http.Request) (ids.UserID, bool) { return ids.UserID{}, true },
		SharedProvider: func(context.Context, ids.UUID) (string, error) {
			return historyfile.Mailbox, nil
		},
		SharedSeat: func(context.Context, ids.UUID, ids.UserID) (capture.FileSeat, error) {
			return capture.FileSeat{}, nil
		},
	}
	cards := contacts.Handlers{}.WithUploadLimit(limit).
		WithCardPhotoReader(func(context.Context, []byte) ([]contacts.VCardEntry, error) { return nil, nil })
	corpus := knowledge.Handlers{}.WithUploadLimit(limit).
		WithIngestQueue(func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	return map[string]http.HandlerFunc{
		"/v1/attachments":             activities.Handlers{}.WithUploadLimit(limit).UploadAttachment,
		"/v1/imports/sources":         importHandlers{blobs: blob, uploadLimit: limit}.UploadImportSource,
		"/v1/me/avatar":               avatarHandlers{pictures: &avatarPictures{blob: blob}}.UploadMyAvatar,
		"/v1/me/linkedin-connections": cards.ImportLinkedInConnections,
		"/v1/contacts/card-photos":    cards.ImportCardPhoto,
		"/v1/contacts/vcard-import": func(w http.ResponseWriter, r *http.Request) {
			cards.ImportVCards(w, r, contactsapi.ImportVCardsParams{})
		},
		"/v1/knowledge/corpora/{id}/documents": func(w http.ResponseWriter, r *http.Request) {
			corpus.UploadCorpusDocument(w, r, commonapi.Id{})
		},
		"/v1/shared-mailboxes/{id}/backfill/file": func(w http.ResponseWriter, r *http.Request) {
			history.UploadSharedMailboxHistoryFile(w, r, commonapi.Id{})
		},
	}
}

func mayUpload(next http.Handler) http.Handler {
	member := ids.NewV7()
	grant := principal.ObjectGrant{Create: true, Update: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(principal.WithActor(r.Context(), principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:" + member.String(), UserID: member,
			Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{
				"contact": grant, "knowledge_document": grant, importRunGrant: grant,
			}},
		})))
	})
}

// net/http removes the temporary files of the request it made. The chassis hands
// a handler a copy of that request, so each upload has to remove its own.
func TestAnUploadsTemporaryFilesAreRemovedWhenTheRequestEnds(t *testing.T) {
	for route, handler := range uploadHandlers() {
		t.Run(route, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			server := httptest.NewServer(httpserver.Correlate(mayUpload(handler)))
			// The part has a name no route reads, so each one parses the whole
			// form and then refuses it without a database.
			body, contentType := multipartWith(t, "unread", "large.bin", make([]byte, 2<<20))
			answer, err := server.Client().Post(server.URL, contentType, body)
			if err != nil {
				t.Fatal(err)
			}
			detail, err := io.ReadAll(answer.Body)
			if err != nil {
				t.Fatal(err)
			}
			if err := answer.Body.Close(); err != nil {
				t.Fatal(err)
			}
			// Close waits for the handler to return.
			server.Close()
			if answer.StatusCode != http.StatusUnprocessableEntity || strings.Contains(string(detail), "invalid_multipart") {
				t.Fatalf("answered %d %s, want the refusal of a parsed form without its file", answer.StatusCode, detail)
			}
			left, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Errorf("%d temporary file(s) stay after the request, want none", len(left))
			}
		})
	}
}

func TestEveryUploadParseHasATemporaryFilesCase(t *testing.T) {
	sites, markers := parseSitesAndMarkers(t)
	covered := uploadHandlers()
	for file := range sites {
		for _, marker := range markers[file] {
			if !slices.ContainsFunc(strings.Split(marker, ", "), func(route string) bool { return covered[route] != nil }) {
				t.Errorf("%s parses an upload for %s, and uploadHandlers serves none of these routes", file, marker)
			}
		}
	}
}
