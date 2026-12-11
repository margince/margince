// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAnUnnamedFileIsNamedByItsKindAndSendMinute(t *testing.T) {
	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 12, 11, 1, 45, 30, 0, time.UTC)
	cases := []struct {
		name, ref, sniffed string
		ordinal            int
		zone               *time.Location
		want               string
	}{
		{"a photo in the installation's zone", "", "image/jpeg", 1, hcm, "Photo 2026-12-11 08-45.jpg"},
		{"a voice note", "", "audio/aac", 1, hcm, "Voice message 2026-12-11 08-45.aac"},
		{"an ogg voice note", "", "application/ogg", 1, time.UTC, "Voice message 2026-12-11 01-45.ogg"},
		{"a clip", "", "video/mp4", 1, time.UTC, "Video 2026-12-11 01-45.mp4"},
		{"a second photo of one message", "", "image/png", 2, time.UTC, "Photo 2026-12-11 01-45 (2).png"},
		{"a type with no kind", "", "application/octet-stream", 1, time.UTC, "File 2026-12-11 01-45"},
		{"a name of dots only", "..", "image/gif", 1, time.UTC, "Photo 2026-12-11 01-45.gif"},
		{"the sender's own name", "bao-gia.pdf", "application/pdf", 1, hcm, "bao-gia.pdf"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref := MediaRef{Ordinal: tc.ordinal, Name: tc.ref}
			if got := partName(ref, tc.sniffed, sent, tc.zone); got != tc.want {
				t.Errorf("partName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAFileWithNoSendTimeKeepsItsPositionName(t *testing.T) {
	if got := partName(MediaRef{Ordinal: 3}, "image/jpeg", time.Time{}, time.UTC); got != "attachment-3" {
		t.Errorf("partName = %q, want attachment-3", got)
	}
}

func TestAttachNamesAnUnnamedPhotoBySendTime(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	msg := connector.ChatMessage{OccurredAt: time.Date(2026, 12, 11, 1, 45, 0, 0, time.UTC)}
	photo := body(jpeg, nil)
	photo.Name = ""
	if err := attach(context.Background(), ids.NewV7(), []MediaRef{photo}, false, time.UTC, &msg); err != nil {
		t.Fatal(err)
	}
	if got := msg.Parts[0].Filename; got != "Photo 2026-12-11 01-45.jpg" {
		t.Errorf("filename = %q, want the photo named by its send minute", got)
	}
}
