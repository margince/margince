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

func TestAnUnnamedFileIsNamedByItsKindAndSendTime(t *testing.T) {
	hcm, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 12, 11, 1, 45, 30, 0, time.UTC)
	cases := []struct {
		name    string
		ref     MediaRef
		sniffed string
		place   int
		zone    *time.Location
		want    string
	}{
		{"a photo in the installation's zone", MediaRef{}, "image/jpeg", 1, hcm, "Photo 2026-12-11 08-45-30.jpg"},
		{"a voice note", MediaRef{Kind: "audio"}, "audio/aac", 1, hcm, "Voice message 2026-12-11 08-45-30.aac"},
		{"an ogg voice note", MediaRef{Kind: "audio"}, "application/ogg", 1, time.UTC, "Voice message 2026-12-11 01-45-30.ogg"},
		{"an m4a voice note, which sniffs as a video", MediaRef{Kind: "audio", DeclaredType: "audio/mp4"}, "video/mp4", 1, time.UTC, "Voice message 2026-12-11 01-45-30.m4a"},
		{"an amr voice note the sniffer cannot read", MediaRef{Kind: "audio", DeclaredType: "audio/amr"}, "application/octet-stream", 1, time.UTC, "Voice message 2026-12-11 01-45-30.amr"},
		{"a clip", MediaRef{Kind: "video", DeclaredType: "video/mp4"}, "video/mp4", 1, time.UTC, "Video 2026-12-11 01-45-30.mp4"},
		{"a sticker", MediaRef{Kind: "sticker"}, "image/webp", 1, time.UTC, "Sticker 2026-12-11 01-45-30.webp"},
		{"a claim the bytes contradict", MediaRef{DeclaredType: "audio/amr"}, "image/png", 1, time.UTC, "Photo 2026-12-11 01-45-30.png"},
		{"the second file of one message", MediaRef{Ordinal: 3}, "image/png", 2, time.UTC, "Photo 2026-12-11 01-45-30 (2).png"},
		{"a type with no kind", MediaRef{}, "application/octet-stream", 1, time.UTC, "File 2026-12-11 01-45-30"},
		{"a name of dots only", MediaRef{Name: ".."}, "image/gif", 1, time.UTC, "Photo 2026-12-11 01-45-30.gif"},
		{"the sender's own name", MediaRef{Name: "bao-gia.pdf"}, "application/pdf", 1, hcm, "bao-gia.pdf"},
		{"a sender's name that reads like the position name", MediaRef{Name: "attachment-1", Ordinal: 1}, "application/pdf", 1, hcm, "attachment-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.ref.Ordinal == 0 {
				tc.ref.Ordinal = 1
			}
			if got := partName(tc.ref, tc.sniffed, sent, tc.zone, tc.place); got != tc.want {
				t.Errorf("partName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAFileWithNoSendTimeKeepsItsPositionName(t *testing.T) {
	if got := partName(MediaRef{Ordinal: 3}, "image/jpeg", time.Time{}, time.UTC, 1); got != "attachment-3" {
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
	if got := msg.Parts[0].Filename; got != "Photo 2026-12-11 01-45-00.jpg" {
		t.Errorf("filename = %q, want the photo named by its send time", got)
	}
}

// A link before the photos does not number them: the place counts files only.
func TestAttachNumbersAMessagesPhotosByTheirPlaceAmongItsFiles(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	msg := connector.ChatMessage{OccurredAt: time.Date(2026, 12, 11, 1, 45, 0, 0, time.UTC)}
	first, second := body(jpeg, nil), body(jpeg, nil)
	first.Name, first.Ordinal = "", 2
	second.Name, second.Ordinal = "", 3
	if err := attach(context.Background(), ids.NewV7(), []MediaRef{first, second}, false, time.UTC, &msg); err != nil {
		t.Fatal(err)
	}
	got := []string{msg.Parts[0].Filename, msg.Parts[1].Filename}
	want := []string{"Photo 2026-12-11 01-45-00.jpg", "Photo 2026-12-11 01-45-00 (2).jpg"}
	if got[0] != want[0] || got[1] != want[1] {
		t.Errorf("filenames = %q, want %q", got, want)
	}
}
