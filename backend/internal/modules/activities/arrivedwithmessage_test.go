// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// arrivedWithMessageReaders answer "the files this message carried". They are the
// paperclip count, a mail's file list and a chat message's files.
//
// Pinned by name because the question cannot be read off the shape.
//
// Nine statements in the tree read `attachment` for an activity. Seven must
// keep a link row: erasure reaches it, a subject access answer lists it, an
// export carries it.
//
// A census of that shape would fail on correct code. The quickest way to green
// it would be to exclude link rows from erasure.
var arrivedWithMessageReaders = map[string]bool{
	"attachmentcounts.go":  true,
	"emailpresentation.go": true,
	"messagefiles.go":      true,
}

// These readers apply the fragment. Dropping it from one puts a link row in a
// paperclip count, a mail's file list or a chat thread.
func TestTheFilesAMessageCarriedAreAskedByTheirReaders(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	applying := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatal(err)
		}
		// The declaration is not an application of it.
		if !strings.Contains(string(src), "arrivedWithMessage(\"") {
			continue
		}
		applying[name] = true
		if !arrivedWithMessageReaders[name] {
			t.Errorf("%s applies arrivedWithMessage and is not one of the readers that answer "+
				"what a message carried. If it is a third, add it here with what it answers", name)
		}
	}
	for name := range arrivedWithMessageReaders {
		if !applying[name] {
			t.Errorf("%s no longer applies arrivedWithMessage, or is gone: a link row would read as "+
				"a file the message carried", name)
		}
	}
}
