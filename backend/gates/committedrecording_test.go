// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H1

//go:build !integration

package gates

// A recording of the app is attached to its pull request, never committed.
//
// Committed, a recording stays in every clone, goes stale with the next screen
// change, and reads as documentation. The docs describe a screen in words.
//
// A file is judged by its first bytes, so a renamed one is still caught. A
// format missing from mediaSignatures is not.

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// mediaKind names what a file's signature says it is.
type mediaKind struct {
	name      string
	recording bool
	match     func(head []byte) bool
}

// mediaSignatures are the formats a screen capture tool writes. A recording is
// refused anywhere in the tree; a still image only under docs/, because the
// product ships icons and logos.
var mediaSignatures = []mediaKind{
	{"GIF", true, func(h []byte) bool {
		return bytes.HasPrefix(h, []byte("GIF87a")) || bytes.HasPrefix(h, []byte("GIF89a"))
	}},
	{"MP4 or MOV", true, func(h []byte) bool { return len(h) >= 8 && string(h[4:8]) == "ftyp" }},
	{"WebM or MKV", true, func(h []byte) bool { return bytes.HasPrefix(h, []byte{0x1A, 0x45, 0xDF, 0xA3}) }},
	{"PNG", false, func(h []byte) bool { return bytes.HasPrefix(h, []byte("\x89PNG\r\n\x1a\n")) }},
	{"JPEG", false, func(h []byte) bool { return bytes.HasPrefix(h, []byte{0xFF, 0xD8, 0xFF}) }},
	{"WebP", false, func(h []byte) bool {
		return len(h) >= 12 && string(h[0:4]) == "RIFF" && string(h[8:12]) == "WEBP"
	}},
}

// mediaKindOf returns the format head starts with, or false.
func mediaKindOf(head []byte) (mediaKind, bool) {
	for _, kind := range mediaSignatures {
		if kind.match(head) {
			return kind, true
		}
	}
	return mediaKind{}, false
}

func TestNoRecordingOrDocsScreenImageIsCommitted(t *testing.T) {
	t.Parallel()
	read := 0
	for _, f := range trackedFiles(t) {
		if f.symlink {
			continue
		}
		head, err := gatekit.ReadFile(filepath.Join(repoRoot, f.path))
		if err != nil {
			t.Fatalf("reading %s: %v", f.path, err)
		}
		read++
		kind, ok := mediaKindOf(head)
		if !ok {
			continue
		}
		if kind.recording {
			t.Errorf("%s is a %s recording. Attach it to the pull request it proves, and remove it from the tree.", f.path, kind.name)
		} else if strings.HasPrefix(f.path, "docs/") {
			t.Errorf("%s is a %s image under docs/. Describe the screen in words, and attach a screenshot to the pull request instead.", f.path, kind.name)
		}
	}
	if read < 1000 {
		t.Fatalf("read the first bytes of %d tracked files, want the whole tree (over 1000): the census came up short", read)
	}
}

func TestEachMediaSignatureIsRecognised(t *testing.T) {
	t.Parallel()
	cases := map[string][]byte{
		"GIF":         []byte("GIF89a\x01\x00\x01\x00"),
		"MP4 or MOV":  []byte("\x00\x00\x00\x20ftypisom"),
		"WebM or MKV": {0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42},
		"PNG":         []byte("\x89PNG\r\n\x1a\n\x00\x00"),
		"JPEG":        {0xFF, 0xD8, 0xFF, 0xE0},
		"WebP":        []byte("RIFF\x24\x00\x00\x00WEBP"),
	}
	for _, kind := range mediaSignatures {
		head, ok := cases[kind.name]
		if !ok {
			t.Errorf("signature %s has no sample here, so nothing proves it matches", kind.name)
			continue
		}
		if got, found := mediaKindOf(head); !found || got.name != kind.name {
			t.Errorf("a %s header read as %q (found %v)", kind.name, got.name, found)
		}
	}
	if _, found := mediaKindOf([]byte("package gates\n")); found {
		t.Error("Go source read as media")
	}
}
