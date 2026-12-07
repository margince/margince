// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	takeoverSpec  = "The specification says the fixture must be blue."
	takeoverOrder = "The order says the fixture is due Thursday."
)

func TestAMailTakeOverKeepsItsFilesAndRepairsAnEarlierTakeOver(t *testing.T) {
	t.Parallel()
	for _, variant := range []struct {
		name              string
		earlier, uploaded bool
	}{
		{name: "first capture"},
		{name: "repair", earlier: true},
		{name: "an imported copy", uploaded: true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			e := integration.Setup(t)
			id, raw := importMailWithFiles(t, e)
			blob := &takeoverBlob{Store: blobstore.NewMemory()}
			if variant.uploaded {
				_, err := e.Activities.WithBlobstore(blob).UploadAttachment(seatCtx(t, e, e.Rep1), activities.AttachmentInput{
					EntityType: "activity", EntityID: id, Filename: "legacy-spec.txt", ContentType: "text/plain",
					Content: strings.NewReader(takeoverSpec),
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if variant.earlier {
				captureWithTakeOver(t, e, e.Rep1, raw)
				if n := countMailFiles(t, e, id, false); n != 0 {
					t.Fatalf("earlier take-over unexpectedly kept %d files", n)
				}
			}
			initialPuts := blob.puts
			captureImportedMailFiles(t, e, blob, raw)
			assertMailFileBodies(t, e, blob, id)
			if blob.puts != 2 || initialPuts > 1 {
				t.Fatalf("take-over staged %d objects, of which %d were imported, want 2 in all", blob.puts, initialPuts)
			}
			if !variant.uploaded {
				if _, err := e.Activities.WithBlobstore(blob).UploadAttachment(seatCtx(t, e, e.Rep1), activities.AttachmentInput{
					EntityType: "activity", EntityID: id, Filename: "legacy-spec.txt", ContentType: "text/plain",
					Content: strings.NewReader(takeoverSpec),
				}); err != nil {
					t.Fatal(err)
				}
				assertMailFileBodies(t, e, blob, id)
			}
			captureImportedMailFiles(t, e, blob, raw)
			assertMailFileBodies(t, e, blob, id)
			if blob.puts != 2 {
				t.Fatalf("replay or late upload staged another object: %d puts", blob.puts)
			}
		})
	}
}

func TestAMailTakeOverWithholdsTheFilesOfAPrivateThread(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id, raw := importMailWithFiles(t, e)
	parsed, err := mailmap.Parse(raw, ownerAddr)
	if err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, seen_addresses)
		VALUES ($1, $2, 'held_by_owner', 'personal', ARRAY['pat@counterparty.example'])`, parsed.ToRecord("gmail", raw).ThreadKey, e.Rep1)
	blob := &takeoverBlob{Store: blobstore.NewMemory()}
	for range 2 {
		captureImportedMailFiles(t, e, blob, raw)
		if n := countMailFiles(t, e, id, true); n != 2 {
			t.Fatalf("private take-over has %d withheld files, want 2", n)
		}
		if n := countMailFiles(t, e, id, false); n != 0 {
			t.Fatalf("private take-over kept %d bodies", n)
		}
	}
	if blob.puts != 0 {
		t.Fatalf("private take-over staged %d file objects", blob.puts)
	}
	if got := e.WsScalar(t, `SELECT captured_by FROM activity WHERE id = $1`, id); got != "connector:gmail:"+e.Rep1.String() {
		t.Fatalf("private message was not taken over: %q", got)
	}
	rec := parsed.ToRecord("gmail", raw)
	payload := e.WsScalar(t, `SELECT payload::text FROM raw_capture WHERE source_system = $1 AND source_id = $2`, rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID)
	original, err := capture.DecodeStoredOriginal([]byte(payload))
	if err != nil || len(original) == 0 || bytes.Contains(original, []byte(takeoverSpec)) || bytes.Contains(original, []byte(takeoverOrder)) {
		t.Fatalf("private original did not withhold file bodies: %v", err)
	}
}

type takeoverBlob struct {
	blobstore.Store
	puts int
}

func (b *takeoverBlob) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	b.puts++
	return b.Store.Put(ctx, key, r, size, contentType)
}

func importMailWithFiles(t *testing.T, e *integration.Env) (ids.UUID, []byte) {
	t.Helper()
	messageID := "takeover-files-" + ids.NewV7().String() + "@counterparty.example"
	owner := e.WsScalar(t, `SELECT email FROM app_user WHERE id = $1`, e.Rep1)
	request := importedFromAnotherCRM(messageID, "Deliverables", "Imported content")
	request.Participants.To = &[]string{owner}
	importThrough(t, e, e.Rep1, request)
	var id ids.UUID
	if err := e.Pool.QueryRow(context.Background(), `SELECT id FROM activity WHERE subject = 'Deliverables'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		"From: Pat <pat@counterparty.example>", "To: " + owner, "Subject: Deliverables", "Message-ID: <" + messageID + ">",
		"MIME-Version: 1.0", `Content-Type: multipart/mixed; boundary="sample"`, "", "--sample", "Content-Type: text/plain", "", "Here are the deliverables.",
	}
	for _, f := range []struct{ name, body string }{{"spec.txt", takeoverSpec}, {"order.txt", takeoverOrder}} {
		lines = append(lines, "--sample", "Content-Type: text/plain", fmt.Sprintf(`Content-Disposition: attachment; filename="%s"`, f.name), "", f.body)
	}
	return id, []byte(strings.Join(append(lines, "--sample--", ""), "\r\n"))
}

func captureImportedMailFiles(t *testing.T, e *integration.Env, blob blobstore.Store, raw []byte) {
	t.Helper()
	parsed, err := mailmap.Parse(raw, ownerAddr)
	if err != nil {
		t.Fatal(err)
	}
	sink := compose.NewCaptureSink(e.Pool, compose.CaptureConfig{Blob: blob})
	if _, err := sink.Upsert(connectorCtx(e, "gmail", e.Rep1), parsed.ToRecord("gmail", raw)); err != nil {
		t.Fatal(err)
	}
}

func countMailFiles(t *testing.T, e *integration.Env, id ids.UUID, withheld bool) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM attachment WHERE entity_type = 'activity' AND entity_id = $1 AND bytes_withheld = $2`, id, withheld)
}

func assertMailFileBodies(t *testing.T, e *integration.Env, blob blobstore.Store, id ids.UUID) {
	t.Helper()
	ctx := context.Background()
	by := e.WsScalar(t, `SELECT captured_by FROM activity WHERE id = $1`, id)
	if by != "connector:gmail:"+e.Rep1.String() {
		t.Fatalf("import was not taken over: %q", by)
	}
	rows, err := e.Pool.Query(ctx, `SELECT storage_key FROM attachment WHERE entity_type = 'activity' AND entity_id = $1 AND NOT bytes_withheld`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	bodies := map[string]int{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		file, _, err := blob.Get(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(file)
		if closeErr := file.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}
		bodies[string(bytes.TrimSpace(body))]++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[takeoverSpec] != 1 || bodies[takeoverOrder] != 1 {
		t.Fatalf("kept file bodies = %v", bodies)
	}
}
