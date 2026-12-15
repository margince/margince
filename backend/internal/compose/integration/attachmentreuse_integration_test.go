// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A sender who asks for it gets the identical file a record already holds,
// instead of a second copy of the same bytes. Without the ask every upload is
// stored, as before.

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// uploadTo posts one file to the record through the real handler, asking for
// an identical file instead of a copy when reuse is set.
func uploadTo(ctx context.Context, t *testing.T, h activities.Handlers, record documentHolder, filename string, data []byte, reuse bool) (int, crmcontracts.Attachment) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	fields := map[string]string{"entity_type": record.kind, "entity_id": record.id.String()}
	if reuse {
		fields["reuse_identical"] = "true"
	}
	for name, value := range fields {
		if err := form.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/attachments", &body).WithContext(ctx)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	h.UploadAttachment(rec, req)
	var att crmcontracts.Attachment
	if rec.Code < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
			t.Fatalf("decode upload response: %v", err)
		}
	}
	return rec.Code, att
}

func TestAnIdenticalUploadAttachesTheFileTheRecordHolds(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling).WithBlobstore(blobstore.NewMemory())
	ctx := e.Admin()
	contact := documentHolder{objContact, e.SeedContact(t, "Reuse Attach", &e.Rep1)}
	offer := []byte("%PDF-1.4 the offer")

	status, first := uploadTo(ctx, t, h, contact, "offer.pdf", offer, true)
	if status != http.StatusCreated {
		t.Fatalf("first upload: status %d, want 201", status)
	}
	status, again := uploadTo(ctx, t, h, contact, "offer copy.pdf", offer, true)
	if status != http.StatusOK || again.Id != first.Id {
		t.Errorf("identical upload: status %d, id %s; want 200 and the stored %s", status, again.Id, first.Id)
	}
	status, other := uploadTo(ctx, t, h, contact, "terms.pdf", []byte("%PDF-1.4 the terms"), true)
	if status != http.StatusCreated || other.Id == first.Id {
		t.Errorf("different bytes: status %d, id %s; want a new file", status, other.Id)
	}
	if status, _ := uploadTo(ctx, t, h, contact, "offer.pdf", offer, false); status != http.StatusCreated {
		t.Errorf("an upload that did not ask: status %d, want 201 and a copy", status)
	}

	if got := e.WsCount(t, `SELECT count(*) FROM attachment
		WHERE entity_id = $1 AND archived_at IS NULL`, contact.id); got != 3 {
		t.Errorf("%d files on the contact, want 3: one offer, the terms, and the copy asked for", got)
	}
}

// documentHolder is a record an upload is filed on.
type documentHolder struct {
	kind string
	id   ids.UUID
}

// A record's Documents lists its messages' files. An upload of a file a
// customer sent answers with that file instead of storing a second copy.
func TestAnUploadOfAFileACustomerSentAttachesTheFileTheDocumentsList(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	blob := blobstore.NewMemory()
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling).WithBlobstore(blob)
	pipeline, open, _ := DealFixture(t, e)
	for _, record := range []documentHolder{
		{objContact, e.SeedContact(t, "Reuse Chat", &e.Rep1)},
		{objDeal, e.SeedDeal(t, "Reuse Chat deal", pipeline, open, &e.Rep1)},
		{objCompany, e.SeedCompany(t, "Reuse Chat company", &e.Rep1)},
	} {
		photo := []byte("\xff\xd8\xff\xe0 the product photo on the " + record.kind)
		sent := e.CaptureMailFile(t, blob, e.logChatOn(t, record), "photo.jpg", "image/jpeg", photo)

		status, again := uploadTo(e.Admin(), t, h, record, "photo.jpg", photo, true)
		if status != http.StatusOK || ids.UUID(again.Id) != sent {
			t.Errorf("%s: upload of the sent photo: status %d, id %s; want 200 and the chat's %s", record.kind, status, again.Id, sent)
		}
		if got := e.WsCount(t, `SELECT count(*) FROM attachment WHERE checksum = $1 AND archived_at IS NULL`,
			again.Checksum); got != 1 {
			t.Errorf("%s: %d files hold the photo's bytes, want the one the customer sent", record.kind, got)
		}
	}
}

// A file hidden from a deal is not in its Documents, so an upload of the same
// bytes there is stored and listed.
func TestAnUploadToADealStoresAFileHiddenFromIt(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	blob := blobstore.NewMemory()
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling).WithBlobstore(blob)
	pipeline, open, _ := DealFixture(t, e)
	deal := documentHolder{objDeal, e.SeedDeal(t, "Hidden photo deal", pipeline, open, &e.Rep1)}
	photo := []byte("\xff\xd8\xff\xe0 the hidden photo")
	sent := e.CaptureMailFile(t, blob, e.logChatOn(t, deal), "photo.jpg", "image/jpeg", photo)
	if err := e.Activities.HideDealDocument(e.Admin(), deal.id, sent); err != nil {
		t.Fatalf("hiding the chat's photo from the deal: %v", err)
	}

	status, stored := uploadTo(e.Admin(), t, h, deal, "photo.jpg", photo, true)
	if status != http.StatusCreated || ids.UUID(stored.Id) == sent {
		t.Errorf("upload of a hidden photo: status %d, id %s; want 201 and a file the deal lists", status, stored.Id)
	}
}

// logChatOn writes one inbound Zalo message filed on the record, through the
// activity writer.
func (e *Env) logChatOn(t *testing.T, record documentHolder) ids.UUID {
	t.Helper()
	inbound, body := "inbound", "here is the photo"
	chat, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: activities.KindMessage, ChannelProvider: "zalo_oa", Direction: &inbound, Body: &body,
		Source: "manual", Links: []activities.ActivityLinkInput{{EntityType: record.kind, EntityID: record.id}},
	})
	if err != nil {
		t.Fatalf("logging a chat on the %s: %v", record.kind, err)
	}
	return ids.UUID(chat.Id)
}
