// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// voiceBytes are two raw AAC frames, the shape of a Zalo voice message.
var voiceBytes = []byte{
	0xFF, 0xF1, 0x50, 0x80, 0x01, 0x3F, 0xFC, 0x21, 0x00,
	0xFF, 0xF1, 0x50, 0x80, 0x01, 0x3F, 0xFC, 0x21, 0x00,
}

func TestAChatMessageReadsWithTheFilesItCarried(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	f := startMediaFake(t)
	imgURL := f.add("img.png", fakeFile{body: pngBytes})
	voiceURL := f.add("voice", fakeFile{body: voiceBytes})
	_, sub := mediaWorker(t, c, f)
	oa := c.connectOA(t, "9301")
	c.shareConnection(t, "zalo-oa", oa.id)

	c.deliverZalo(t, oa, zaloMedia(oa.oaID, "zf-img", "user_send_image", "", zaloAttachment("image", imgURL, "", 0, "")))
	awaitZalo(t, sub())
	c.deliverZalo(t, oa, zaloMedia(oa.oaID, "zf-voice", "user_send_audio", "", zaloAttachment("audio", voiceURL, "", 0, "")))
	awaitZalo(t, sub())

	store := activities.NewStore(c.DB())
	for messageID, want := range map[string]string{"zf-img": "image/png", "zf-voice": "audio/aac"} {
		read, err := store.GetActivity(c.eraserCtx(t), c.messageActivity(t, "zalo_oa", messageID), storekit.LiveOnly)
		if err != nil {
			t.Fatalf("reading %s: %v", messageID, err)
		}
		if read.MessageFiles == nil || len(*read.MessageFiles) != 1 {
			t.Fatalf("%s reads with files %v, want the one it carried", messageID, read.MessageFiles)
		}
		if got := (*read.MessageFiles)[0]; got.ContentType == nil || *got.ContentType != want || got.ByteSize == nil || *got.ByteSize == 0 {
			t.Errorf("%s carries %+v, want one %s file with its size", messageID, got, want)
		}
	}
}

// messageActivity is the activity a captured message filed as, found through its file.
func (c *telegramEnv) messageActivity(t *testing.T, system, messageID string) ids.ActivityID {
	t.Helper()
	var id ids.UUID
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT entity_id FROM attachment WHERE external_source_id LIKE $1`,
			system+":%:"+messageID).Scan(&id)
	}); err != nil {
		t.Fatalf("finding the message %s: %v", messageID, err)
	}
	return ids.From[ids.ActivityKind](id)
}

// A held message is not read at all. A file kept by name only says so, so the
// thread draws no picture for bytes the server will not serve.
func TestAHeldMessageIsNotReadAndANameOnlyFileSaysSo(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	f := startMediaFake(t)
	imgURL := f.add("img.png", fakeFile{body: pngBytes})
	voiceURL := f.add("voice", fakeFile{body: voiceBytes})
	_, sub := mediaWorker(t, c, f)
	oa := c.connectOA(t, "9302")
	c.shareConnection(t, "zalo-oa", oa.id)

	c.deliverZalo(t, oa, zaloMedia(oa.oaID, "zh-img", "user_send_image", "", zaloAttachment("image", imgURL, "", 0, "")))
	awaitZalo(t, sub())
	c.deliverZalo(t, oa, zaloMedia(oa.oaID, "zh-voice", "user_send_audio", "", zaloAttachment("audio", voiceURL, "", 0, "")))
	awaitZalo(t, sub())
	held, nameOnly := c.messageActivity(t, "zalo_oa", "zh-img"), c.messageActivity(t, "zalo_oa", "zh-voice")
	owner := integration.OwnerConn(t)
	if _, err := owner.Exec(context.Background(), `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Privacy desk', 'erasure request')`, held.UUID); err != nil {
		t.Fatalf("recording why the photo's message is held: %v", err)
	}
	if _, err := owner.Exec(context.Background(), `UPDATE activity SET restricted_at = now(), archived_at = now(), restricted_reason = 'erasure request',
		restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now()
		WHERE id = $1`, held.UUID); err != nil {
		t.Fatalf("holding the photo's message: %v", err)
	}
	store := activities.NewStore(c.DB())
	var voice activities.StoredMessageFile
	if err := owner.QueryRow(context.Background(), `SELECT id, storage_key FROM attachment WHERE entity_id = $1`,
		nameOnly.UUID).Scan(&voice.ID, &voice.Key); err != nil {
		t.Fatalf("finding the stored voice note: %v", err)
	}
	if err := database.WithTx(c.eraserCtx(t), c.DB().Pool(), func(tx pgx.Tx) error {
		return store.WithholdStoredFilesTx(c.eraserCtx(t), tx, []activities.StoredMessageFile{voice})
	}); err != nil {
		t.Fatalf("keeping the voice note by name only: %v", err)
	}

	if _, err := store.GetActivity(c.eraserCtx(t), held, storekit.IncludeArchived); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("reading the held message gave %v, want not found so none of its files is listed", err)
	}
	read, err := store.GetActivity(c.eraserCtx(t), nameOnly, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the name-only file's message: %v", err)
	}
	if read.MessageFiles == nil || len(*read.MessageFiles) != 1 {
		t.Fatalf("the message reads with files %v, want its one file", read.MessageFiles)
	}
	if got := (*read.MessageFiles)[0].BytesWithheld; got == nil || !*got {
		t.Errorf("the name-only file reads bytes_withheld %v, want true", got)
	}
	if got := (*read.MessageFiles)[0].WithheldReason; got == nil || *got != commonapi.EmailAttachmentSummaryWithheldReasonPrivate {
		t.Errorf("the name-only file reads withheld_reason %v, want private", got)
	}
}
