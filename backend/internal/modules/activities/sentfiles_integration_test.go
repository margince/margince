// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"bytes"
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// uploader is the sending rep with the right to file a document on a contact,
// which the composer's upload needs before the send.
func (e *sendEnv) uploader() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"contact": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

// A mail send makes the composer's upload the sent mail's own file, as a chat
// reply does. The one row becomes an email attachment of the outbound mail.
func TestAFileUploadedForAMailIsTheSentMailsAttachment(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	contact := e.linkContact(t, anchor, "Ines Buyer")
	store := e.store(stubUnsubscribeLinker{}).WithBlobstore(blobstore.NewMemory())
	upload, err := store.UploadAttachment(e.uploader(), AttachmentInput{
		EntityType: linkEntityContact, EntityID: contact, Filename: "price-list.txt", ContentType: "text/plain",
		Content: bytes.NewReader([]byte("Blue: 40\n")),
	})
	if err != nil {
		t.Fatalf("the composer's upload: %v", err)
	}

	in := soloSendInput("transactional")
	in.AttachmentIDs = []ids.UUID{ids.UUID(upload.Id)}
	sent, err := store.SendEmail(e.as(principal.RowScopeAll), FromActivity(anchor), in, stubConsentGate{}, &recordingStager{})
	if err != nil {
		t.Fatalf("sending the mail: %v", err)
	}

	var entityType, category string
	var parent ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`SELECT entity_type, entity_id, category FROM attachment WHERE id = $1`, upload.Id).Scan(&entityType, &parent, &category); err != nil {
		t.Fatalf("reading the sent file: %v", err)
	}
	if entityType != linkEntityActivity || parent != ids.UUID(sent.Id) || category != categoryEmailAttachment {
		t.Fatalf("the sent file is a %s on %s %s, want an email attachment of the sent mail %s",
			category, entityType, parent, sent.Id)
	}
	if sent.EmailSummary == nil || sent.EmailSummary.AttachmentCount != 1 {
		t.Fatalf("the send answered summary %+v, want the one attachment it filed", sent.EmailSummary)
	}
}
