// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The other reads and writes that reach a held chat screenshot. They are the
// export, a merge, an outbound message, an agent, the subject's access export
// and erasure, filing, and the expiry pass.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (h heldChat) startReading(t *testing.T, attachment ids.UUID) activities.ExtractionRead {
	t.Helper()
	reading, _, err := h.store.StartExtractionReadFor(h.e.Admin(), attachment,
		activities.ExtractionQuestionChatCapture, "human:"+h.e.AdminUser.String(), nil)
	if err != nil {
		t.Fatalf("starting a chat reading: %v", err)
	}
	return reading
}

// fileUnread files the held screenshot with an empty text. The reading before
// it could not read the image, as when no model is set up.
func (h heldChat) fileUnread(t *testing.T, attachment ids.UUID) {
	t.Helper()
	ctx := h.e.Admin()
	reading := h.startReading(t, attachment)
	begun, err := h.store.BeginExtractionRead(ctx, reading.ID, time.Minute)
	if err != nil || begun.StartedAt == nil {
		t.Fatalf("claiming the reading: %v", err)
	}
	if err := h.store.FinishExtractionRead(ctx, reading.ID, activities.ExtractionReadOutcome{
		ClaimedAt: *begun.StartedAt, Status: activities.ExtractionReadFailed, Detail: "no model is set up",
	}); err != nil {
		t.Fatalf("closing the reading: %v", err)
	}
	if _, err := compose.NewChatCaptureFile(h.e.Pool, nil).File(ctx, attachment, attachmentsapi.FileChatCaptureRequest{
		ExtractionId: openapi_types.UUID(reading.ID), ChannelProvider: "whatsapp",
	}); err != nil {
		t.Fatalf("filing the held screenshot: %v", err)
	}
}

func TestAnAgentOnAPassportCannotReachItsUsersHeldScreenshot(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	held := h.upload(h.e.Admin(), t, "true")
	reading := h.startReading(t, held)
	agent := h.e.AgentFor(t, h.e.AdminUser, nil, AdminPerms)

	if _, rc, err := h.store.OpenAttachmentToRead(agent, held); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("an agent opened its user's held screenshot: %v", err)
		if rc != nil {
			if err := rc.Close(); err != nil {
				t.Error(err)
			}
		}
	}
	if _, err := h.store.GetExtractionRead(agent, held, reading.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("an agent reached its user's held screenshot's reading: %v", err)
	}
	if err := h.store.ArchiveAttachment(agent, held); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("an agent discarded its user's held screenshot: %v", err)
	}
	if h.rows(t, held) != 1 {
		t.Fatal("the held screenshot is gone after an agent's refused discard")
	}
}

func TestAHeldScreenshotCannotBeSentOrHeldWithoutTheRightToLogAMessage(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	held := h.upload(h.e.Admin(), t, "true")
	if _, err := h.store.PreviewSendAttachments(h.e.Admin(), []ids.UUID{held}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a held screenshot was offered as a file to send: %v", err)
	}
	contactOnly := h.e.As(h.e.AdminUser, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"contact": {Read: true, Update: true}},
		RowScope: principal.RowScopeAll,
	})
	_, err := h.store.UploadAttachment(contactOnly, activities.AttachmentInput{
		EntityType: "contact", EntityID: h.contact, Filename: "chat.png", ContentType: "image/png",
		Content: bytes.NewReader(screenshotPNG(t)), HoldForChatCapture: true,
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a seat that may not log a message held a screenshot: %v", err)
	}
}

func TestAMergePreviewListsNoHeldScreenshot(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	held := h.upload(h.e.Admin(), t, "true")
	document := h.upload(h.e.Admin(), t, "false")
	target := h.e.SeedContact(t, "Lena Hoffmann (2)", &h.e.AdminUser)
	var carried []ids.UUID
	if err := h.e.DB().Tx(h.e.Admin(), func(tx pgx.Tx) error {
		files, err := h.store.PreviewFileCarryTx(h.e.Admin(), tx, "contact", h.contact, target)
		for _, f := range files {
			carried = append(carried, f.ID)
		}
		return err
	}); err != nil {
		t.Fatalf("previewing the merge: %v", err)
	}
	if slices.Contains(carried, held) || !slices.Contains(carried, document) {
		t.Fatalf("the merge preview listed %v; want the document and not the held screenshot", carried)
	}
}

func TestAColleaguesExportCarriesNoHeldScreenshot(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	f := e.seedExportFixture(t)
	e.SeedID(t, `INSERT INTO attachment (id, entity_type, entity_id, filename, storage_key, source, captured_by, archived_at)
		VALUES ($1, 'contact', $2, 'held-chat.png', 'blob/held', $3, $4, now())`,
		f.rep1Contact, storekit.HeldChatSource, "human:"+e.Rep1.String())
	exported := func(ctx context.Context) bool {
		var buf bytes.Buffer
		if _, err := compose.NewExportWriter(e.Pool).WriteBundle(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return slices.Contains(CSVColumn(t, BundleEntries(t, buf.Bytes())["attachment.csv"], "filename"), "held-chat.png")
	}
	if exported(e.exportAdmin()) {
		t.Error("an admin's export carries a colleague's held screenshot")
	}
	if !exported(e.exportRep(e.Rep1, e.Team1)) {
		t.Error("the uploader's own export leaves out their held screenshot")
	}
}

// The files on the subject's lead twins are the subject's too: the access
// export lists them, and the erasure deletes them and queues their bytes. A
// lead never promoted that carries the contact's address is a twin as well.
func TestALeadTwinsFilesAreExportedAndErasedWithTheContact(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	const address = "lena.hoffmann@example.test"
	if _, err := h.e.Contacts.UpdateContact(h.e.Admin(), ids.From[ids.ContactKind](h.contact), contacts.UpdateContactInput{
		Emails: []contacts.ContactEmailInput{{Email: address, EmailType: "work", IsPrimary: true}},
	}); err != nil {
		t.Fatalf("giving the contact an address: %v", err)
	}
	lead, sameAddress := ids.NewV7(), ids.NewV7()
	h.e.WsExec(t, `INSERT INTO lead (id, owner_id, full_name, source, captured_by, promoted_contact_id)
		VALUES ($1, $2, 'Lena Hoffmann', 'manual', 'human:test', $3)`, lead, h.e.AdminUser, h.contact)
	h.e.WsExec(t, `INSERT INTO lead (id, owner_id, full_name, email, source, captured_by)
		VALUES ($1, $2, 'L. Hoffmann', $3, 'manual', 'human:test')`, sameAddress, h.e.AdminUser, address)
	files := []ids.UUID{
		h.uploadOn(h.e.Admin(), t, "lead", lead, "false"),
		h.uploadOn(h.e.Admin(), t, "lead", lead, "true"),
		h.uploadOn(h.e.Admin(), t, "lead", sameAddress, "true"),
	}

	pkg, err := privacy.AssembleSAR(h.e.Admin(), h.e.DB(), ids.From[ids.ContactKind](h.contact))
	if err != nil {
		t.Fatalf("AssembleSAR: %v", err)
	}
	var listed []string
	for _, row := range pkg.Attachments {
		listed = append(listed, fmt.Sprint(row["id"]))
	}
	for _, file := range files {
		if !slices.Contains(listed, file.String()) {
			t.Errorf("the access export leaves out the lead twin's file %s: %v", file, listed)
		}
	}

	if err := compose.ComposedEraser(h.e.Pool, h.blob).EraseContact(h.e.Admin(), h.contact, "subject request"); err != nil {
		t.Fatalf("EraseContact: %v", err)
	}
	for _, file := range files {
		if h.rows(t, file) != 0 {
			t.Errorf("the lead twin's file %s survived the erasure", file)
		}
		key := blobstore.WorkspaceKey(ids.From[ids.WorkspaceKind](h.e.WS), "attachment", file.String())
		if n := h.e.WsCount(t, `SELECT count(*) FROM stored_object_intent WHERE storage_key = $1`, key); n != 1 {
			t.Errorf("the lead twin's file %s left its bytes unqueued", file)
		}
	}
}

// Filing announces the file as created, since no subscriber saw it held. The
// expiry pass reads its own clock, takes at most its batch, and leaves a filed
// screenshot alone however old.
func TestFilingAnnouncesTheFileAndTheExpiryPassSparesIt(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	filed := h.upload(h.e.Admin(), t, "true")
	h.fileUnread(t, filed)
	if n := h.e.WsCount(t, `SELECT count(*) FROM audit_log a
		  JOIN event_outbox o ON (o.envelope->'trace'->>'audit_log_id')::uuid = a.id
		 WHERE a.entity_type = 'attachment' AND a.entity_id = $1 AND a.action = 'update'
		   AND o.envelope->>'type' = 'attachment.created'`, filed); n != 1 {
		t.Fatal("filing a held screenshot did not announce it as created")
	}
	stale := []ids.UUID{h.upload(h.e.Admin(), t, "true"), h.upload(h.e.Admin(), t, "true")}

	// The database stamps created_at, so the pass's clock starts from the database's.
	var dbNow time.Time
	if err := h.e.DB().Tx(h.e.Admin(), func(tx pgx.Tx) error { return tx.QueryRow(context.Background(), `SELECT now()`).Scan(&dbNow) }); err != nil {
		t.Fatalf("reading the database clock: %v", err)
	}
	tomorrow := h.store.WithClock(func() time.Time { return dbNow.Add(activities.HeldChatScreenshotRetention + time.Hour) })
	system := principal.SystemActing(h.e.Admin(), "system:test")
	for pass, want := range []int{1, 1, 0} {
		purged, err := tomorrow.PurgeUnfiledChatScreenshots(system, 1)
		if err != nil || purged != want {
			t.Fatalf("pass %d purged %d (%v), want %d", pass, purged, err, want)
		}
	}
	if h.rows(t, stale[0])+h.rows(t, stale[1]) != 0 || h.rows(t, filed) != 1 {
		t.Fatal("the expiry pass did not take both held screenshots and spare the filed one")
	}
}
