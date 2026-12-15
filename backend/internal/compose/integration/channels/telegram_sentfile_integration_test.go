// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A file sent on a chat reply. The composer files the upload on the contact
// before the send, and the send makes it the message's own file. History draws
// it on the reply. Documents lists it once, from the rep who sent it.

import (
	"bytes"
	"context"
	"maps"
	"mime/multipart"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// sentFileEnv is a connected bot whose api and worker share one object store,
// so the file the rep uploads is the file the worker transmits.
type sentFileEnv struct {
	*telegramEnv
	activityID, contactID string
	sub                   <-chan *river.Event
}

func setupSentFile(t *testing.T, inbound telegramUpdate) sentFileEnv {
	t.Helper()
	blob := blobstore.NewMemory()
	c := setupTelegramWith(t, func(*jobs.Runner, telegram.API) []compose.Option {
		return []compose.Option{compose.WithBlobstore(blob)}
	})
	c.connectBot(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry(), SendBlob: blob})
	startTelegramWorker(t, runner)
	c.arrive(t, sub, inbound)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	activityID, contactID := c.capturedMessage(t, inbound)
	c.grantConsent(t, contactID, "transactional")
	return sentFileEnv{telegramEnv: c, activityID: activityID, contactID: contactID, sub: sub}
}

// composeUpload files a text file on the contact as the composer does: stored
// for the send, or the identical file the record already lists.
func (e sentFileEnv) composeUpload(t *testing.T, content string) (int, string) {
	t.Helper()
	return e.upload(t, content, map[string]string{"reuse_identical": "true", "for_send": "true"})
}

// documentsUpload adds a text file to the contact's Documents.
func (e sentFileEnv) documentsUpload(t *testing.T, content string) string {
	t.Helper()
	_, id := e.upload(t, content, nil)
	return id
}

func (e sentFileEnv) upload(t *testing.T, content string, flags map[string]string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	fields := map[string]string{"entity_type": "contact", "entity_id": e.contactID}
	maps.Copy(fields, flags)
	for field, value := range fields {
		if err := form.WriteField(field, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="file"; filename="price-list.txt"`},
		"Content-Type":        {"text/plain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	status, raw := apptest.PostUpload(t, e.AppEnv, "/v1/attachments", nil, &buf, form.FormDataContentType())
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("the upload → %d: %s", status, raw)
	}
	return status, apptest.AttachmentIDOf(t, []byte(raw))
}

// sentReply is the 202 answer of a reply: the activity as committed.
type sentReply struct {
	ID           string `json:"id"`
	MessageFiles []struct {
		ID string `json:"id"`
	} `json:"message_files"`
}

// reply sends the rep's answer carrying one file and waits for the worker to
// transmit it.
func (e sentFileEnv) reply(t *testing.T, fileID string) sentReply {
	t.Helper()
	var sent sentReply
	if status := e.Call(t, http.MethodPost, "/v1/activities/"+e.activityID+"/send-message", integration.AnyMap{
		"body": "Here is the list.", "consent_purpose": "transactional", "attachment_ids": []string{fileID},
	}, nil, &sent); status != http.StatusAccepted {
		t.Fatalf("the reply → %d, want 202", status)
	}
	awaitJobKind(t, e.sub, compose.SendEmailArgs{}.Kind())
	// The bot keeps polling while the reply goes out, so a getUpdates may follow it.
	if calls := e.api.callOrder(); !slices.Contains(calls, "sendFiles") {
		t.Fatalf("Telegram calls = %v, want the reply sent as an upload carrying the file", calls)
	}
	return sent
}

type listedDocument struct {
	ID         string `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Category   string `json:"category"`
	Origin     *struct {
		ActivityID string `json:"activity_id"`
		Sender     *struct {
			UserID *string `json:"user_id"`
		} `json:"sender"`
	} `json:"origin"`
}

func (e sentFileEnv) contactDocuments(t *testing.T) []listedDocument {
	t.Helper()
	var page struct {
		Data []listedDocument `json:"data"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/attachments?entity_type=contact&entity_id="+e.contactID, nil, nil, &page); status != http.StatusOK {
		t.Fatalf("the contact's documents → %d", status)
	}
	return page.Data
}

func TestAFileSentOnAChatReplyIsTheReplysAttachmentFromTheRep(t *testing.T) {
	t.Parallel()
	e := setupSentFile(t, telegramUpdate{
		updateID: 7301, messageID: 31, senderID: 773301,
		username: "buyer", firstName: "Ines", text: "Can you send me the prices?",
	})
	_, fileID := e.composeUpload(t, "Blue: 40\nRed: 45\n")
	sent := e.reply(t, fileID)
	replyID := sent.ID
	if len(sent.MessageFiles) != 1 || sent.MessageFiles[0].ID != fileID {
		t.Fatalf("the send answered files %+v, want the one file it filed (%s)", sent.MessageFiles, fileID)
	}

	var reply struct {
		MessageFiles []struct {
			ID string `json:"id"`
		} `json:"message_files"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/activities/"+replyID, nil, nil, &reply); status != http.StatusOK {
		t.Fatalf("reading the reply → %d", status)
	}
	if len(reply.MessageFiles) != 1 || reply.MessageFiles[0].ID != fileID {
		t.Fatalf("the reply carries files %+v, want the one file it sent (%s)", reply.MessageFiles, fileID)
	}

	docs := e.contactDocuments(t)
	if len(docs) != 1 {
		t.Fatalf("the contact's documents list %d rows, want the sent file once: %+v", len(docs), docs)
	}
	doc := docs[0]
	if doc.ID != fileID || doc.EntityType != "activity" || doc.EntityID != replyID || doc.Category != "message_attachment" {
		t.Fatalf("the listed file = %+v, want the upload as a message attachment of reply %s", doc, replyID)
	}
	if doc.Origin == nil || doc.Origin.ActivityID != replyID || doc.Origin.Sender == nil ||
		doc.Origin.Sender.UserID == nil || *doc.Origin.Sender.UserID != e.admin {
		t.Fatalf("the listed file's origin = %+v, want the reply sent by the rep %s", doc.Origin, e.admin)
	}
}

func TestAFileTheContactAlreadyHeldStaysWhereItIsWhenSent(t *testing.T) {
	t.Parallel()
	e := setupSentFile(t, telegramUpdate{
		updateID: 7401, messageID: 41, senderID: 774401,
		username: "buyer", firstName: "Oda", text: "Is the offer still valid?",
	})
	_, offerID := e.composeUpload(t, "Offer: 2 units at 40\n")
	if status := e.Call(t, http.MethodPatch, "/v1/attachments/"+offerID+"/metadata",
		integration.AnyMap{"category": "offer"}, nil, nil); status != http.StatusOK {
		t.Fatalf("filing the upload as an offer → %d", status)
	}
	status, reusedID := e.composeUpload(t, "Offer: 2 units at 40\n")
	if status != http.StatusOK || reusedID != offerID {
		t.Fatalf("the second upload → %d with %s, want 200 with the offer the contact holds (%s)", status, reusedID, offerID)
	}
	e.reply(t, offerID)

	var rows int
	var entityType, category string
	if err := apptest.InWorkspace(e.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) OVER (), entity_type, category FROM attachment
			 WHERE checksum = (SELECT checksum FROM attachment WHERE id = $1)`, offerID).Scan(&rows, &entityType, &category)
	}); err != nil {
		t.Fatalf("reading the offer's rows: %v", err)
	}
	if rows != 1 || entityType != "contact" || category != "offer" {
		t.Fatalf("the offer has %d rows, filed on %s as %s; want one row, still the contact's offer", rows, entityType, category)
	}
}

// A file the rep added to Documents on purpose stays there when a reply carries it.
func TestAFileAddedToDocumentsStaysOnTheContactWhenAReplyCarriesIt(t *testing.T) {
	t.Parallel()
	e := setupSentFile(t, telegramUpdate{
		updateID: 7501, messageID: 51, senderID: 775501,
		username: "buyer", firstName: "Pia", text: "Do you have the brochure?",
	})
	brochureID := e.documentsUpload(t, "Brochure: spring range\n")
	e.reply(t, brochureID)

	docs := e.contactDocuments(t)
	if len(docs) != 1 || docs[0].ID != brochureID || docs[0].EntityType != "contact" || docs[0].EntityID != e.contactID ||
		docs[0].Category != "other" {
		t.Fatalf("the contact's documents = %+v, want the brochure still filed on the contact", docs)
	}
}
