// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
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
