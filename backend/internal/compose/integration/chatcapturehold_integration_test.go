// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A chat screenshot is held from its upload until a chat is filed from it. No
// list shows it, and nobody but its uploader reaches it. The retention job
// deletes one left behind.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/jobtest"
	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type heldChat struct {
	e       *Env
	blob    blobstore.Store
	store   *activities.Store
	contact ids.UUID
}

func setupHeldChat(t *testing.T) heldChat {
	t.Helper()
	e := Setup(t)
	blob := blobstore.NewMemory()
	return heldChat{
		e: e, blob: blob, store: activities.NewStore(e.DB()).WithBlobstore(blob),
		contact: e.SeedContact(t, "Lena Hoffmann", &e.AdminUser),
	}
}

func screenshotPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, 4, 8))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// upload posts a PNG to the contact through the real handler, as the capture
// panel does, and answers the stored file's id.
func (h heldChat) upload(ctx context.Context, t *testing.T, hold string) ids.UUID {
	t.Helper()
	return h.uploadOn(ctx, t, "contact", h.contact, hold)
}

func (h heldChat) uploadOn(ctx context.Context, t *testing.T, kind string, parent ids.UUID, hold string) ids.UUID {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range map[string]string{
		"entity_type": kind, "entity_id": parent.String(), "hold_for_chat_capture": hold,
	} {
		if err := form.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="chat.png"`},
		"Content-Type":        {"image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(screenshotPNG(t)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/attachments", &body).WithContext(ctx)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	activities.NewHandlers(h.e.DB()).WithUploadLimit(uploadCeiling).WithBlobstore(h.blob).UploadAttachment(rec, req)
	var att commonapi.Attachment
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &att) != nil {
		t.Fatalf("upload answered %d: %s", rec.Code, rec.Body)
	}
	return ids.UUID(att.Id)
}

func (h heldChat) listed(ctx context.Context, t *testing.T, attachment ids.UUID) bool {
	t.Helper()
	files, _, err := h.store.ListAttachments(ctx, "contact", h.contact, nil, nil)
	if err != nil {
		t.Fatalf("listing the contact's documents: %v", err)
	}
	return slices.ContainsFunc(files, func(f commonapi.Attachment) bool { return ids.UUID(f.Id) == attachment })
}

func (h heldChat) rows(t *testing.T, attachment ids.UUID) int {
	t.Helper()
	return h.e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1`, attachment)
}

func TestAHeldChatScreenshotReachesNobodyButItsUploader(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	uploader := h.e.Admin()
	colleague := h.e.As(h.e.Rep1, nil, AdminPerms)
	held := h.upload(uploader, t, "true")
	reading, _, err := h.store.StartExtractionReadFor(uploader, held,
		activities.ExtractionQuestionChatCapture, "human:"+h.e.AdminUser.String(), nil)
	if err != nil {
		t.Fatalf("the uploader could not start reading their held screenshot: %v", err)
	}

	for who, ctx := range map[string]context.Context{"uploader": uploader, "colleague": colleague} {
		if h.listed(ctx, t, held) {
			t.Errorf("the held screenshot is on the contact's Documents list for the %s", who)
		}
	}
	if _, rc, err := h.store.OpenAttachmentToRead(uploader, held); err != nil {
		t.Fatalf("the uploader's reading cannot open their own held screenshot: %v", err)
	} else if err := rc.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := h.store.GetAttachmentMeta(colleague, held); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague read the held screenshot's metadata: %v", err)
	}
	if _, rc, err := h.store.OpenAttachmentToRead(colleague, held); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague downloaded the held screenshot: %v", err)
		if rc != nil {
			if err := rc.Close(); err != nil {
				t.Error(err)
			}
		}
	}
	if _, err := h.store.GetExtractionRead(colleague, held, reading.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague read the held screenshot's reading: %v", err)
	}
	if err := h.store.ArchiveAttachment(colleague, held); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague discarded the held screenshot: %v", err)
	}
	body := "Lena: see you Thursday"
	if _, err := compose.NewChatCaptureFile(h.e.Pool, nil).File(colleague, held, attachmentsapi.FileChatCaptureRequest{
		ExtractionId: openapi_types.UUID(reading.ID), ChannelProvider: "whatsapp", Body: &body,
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague filed the held screenshot: %v", err)
	}
}

func TestAnUploadWithoutTheHoldIsADocumentOnTheContact(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	document := h.upload(h.e.Admin(), t, "false")
	if !h.listed(h.e.Admin(), t, document) {
		t.Fatal("an ordinary upload is missing from the contact's Documents list")
	}
}

func TestOnlyASignedInUsersImageOnAChatRecordIsHeld(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	company := h.e.SeedCompany(t, "Hoffmann GmbH", &h.e.AdminUser)
	for label, refused := range map[string]struct {
		ctx                   context.Context
		kind, filename, media string
		parent                ids.UUID
		body                  []byte
		code                  string
	}{
		"an agent":    {ctx: h.e.AgentFor(t, h.e.AdminUser, nil, AdminPerms), kind: "contact", parent: h.contact, filename: "chat.png", media: "image/png", body: screenshotPNG(t), code: "not_signed_in"},
		"a company":   {ctx: h.e.Admin(), kind: "company", parent: company, filename: "chat.png", media: "image/png", body: screenshotPNG(t), code: "unsupported_entity_type"},
		"a text file": {ctx: h.e.Admin(), kind: "contact", parent: h.contact, filename: "chat.txt", media: "text/plain", body: []byte("Lena: see you Thursday"), code: "not_an_image"},
	} {
		_, err := h.store.UploadAttachment(refused.ctx, activities.AttachmentInput{
			EntityType: refused.kind, EntityID: refused.parent, Filename: refused.filename,
			ContentType: refused.media, Content: bytes.NewReader(refused.body), HoldForChatCapture: true,
		})
		var chatErr *activities.ChatCaptureError
		if !errors.As(err, &chatErr) || chatErr.Code != refused.code {
			t.Errorf("holding %s: %v, want %s", label, err, refused.code)
		}
	}
}

func TestDiscardDeletesAHeldScreenshotAndQueuesItsBytes(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	held := h.upload(h.e.Admin(), t, "true")
	if err := h.store.ArchiveAttachment(h.e.Admin(), held); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if h.rows(t, held) != 0 {
		t.Fatal("a discarded held screenshot was archived instead of deleted")
	}
	key := blobstore.WorkspaceKey(ids.From[ids.WorkspaceKind](h.e.WS), "attachment", held.String())
	if n := h.e.WsCount(t, `SELECT count(*) FROM stored_object_intent WHERE storage_key = $1`, key); n != 1 {
		t.Fatal("the discarded screenshot's bytes were not handed to the stored-object reap")
	}
}

// The real job runner deletes a screenshot held past its day, with the write
// shape's audit row and event. A younger one, another user's, and a document
// on the same contact stay.
func TestAnUnfiledChatScreenshotExpiresThroughTheRetentionJob(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	ApplyRiverSchema(t)
	stale := h.upload(h.e.Admin(), t, "true")
	fresh := h.upload(h.e.As(h.e.Rep1, nil, AdminPerms), t, "true")
	document := h.upload(h.e.Admin(), t, "false")
	h.e.WsExec(t, `UPDATE attachment SET created_at = now() - interval '25 hours' WHERE id = ANY($1)`,
		[]ids.UUID{stale, document})

	runner, completed, failed := jobtest.StartTestJobRunner(t, h.e.Pool, compose.JobRunnerConfig{})
	if err := runner.Enqueue(context.Background(), compose.MailDraftRetentionArgs{}, nil); err != nil {
		t.Fatalf("enqueueing the retention pass: %v", err)
	}
	waitCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if !jobtest.AwaitKindOutcome(waitCtx, t, completed, failed, compose.MailDraftRetentionArgs{}.Kind()) {
		t.Fatal("the retention pass failed")
	}

	if h.rows(t, stale) != 0 {
		t.Fatal("a screenshot held past its day survived the retention job")
	}
	if h.rows(t, fresh) != 1 || h.rows(t, document) != 1 {
		t.Fatal("the retention job deleted a younger held screenshot or a document")
	}
	if n := h.e.WsCount(t, `SELECT count(*) FROM audit_log a
		  JOIN event_outbox o ON (o.envelope->'trace'->>'audit_log_id')::uuid = a.id
		 WHERE a.entity_type = 'attachment' AND a.entity_id = $1 AND a.action = 'delete'
		   AND a.actor_type = 'system' AND o.envelope->>'type' = 'attachment.archived'`, stale); n != 1 {
		t.Fatal("the expiry left no system audit row with its attachment.archived event")
	}
	key := blobstore.WorkspaceKey(ids.From[ids.WorkspaceKind](h.e.WS), "attachment", stale.String())
	if n := h.e.WsCount(t, `SELECT count(*) FROM stored_object_intent WHERE storage_key = $1`, key); n != 1 {
		t.Fatal("the expired screenshot's bytes were not handed to the stored-object reap")
	}
}
