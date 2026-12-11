// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/pkg/extension"
)

// unnamedKind is how a file the sender gave no name reads: the word for its
// kind and the extension its sniffed type saves with.
type unnamedKind struct{ word, extension string }

// unnamedKinds covers the types extension.SniffContentType gives a chat's
// photos, voice notes and clips. Any other type reads as a plain file.
var unnamedKinds = map[string]unnamedKind{
	"image/jpeg":      {"Photo", ".jpg"},
	"image/png":       {"Photo", ".png"},
	"image/gif":       {"Photo", ".gif"},
	"image/webp":      {"Photo", ".webp"},
	"audio/aac":       {"Voice message", ".aac"},
	"audio/mpeg":      {"Voice message", ".mp3"},
	"application/ogg": {"Voice message", ".ogg"},
	"audio/wave":      {"Voice message", ".wav"},
	"video/mp4":       {"Video", ".mp4"},
	"video/webm":      {"Video", ".webm"},
	"application/pdf": {"File", ".pdf"},
}

// partName is the sender's name for the file, made safe. A photo or voice note
// comes with no name. It is named by its kind and its send minute in the
// installation's zone: "Photo 2026-12-11 08-45.jpg".
func partName(ref MediaRef, sniffed string, sent time.Time, zone *time.Location) string {
	fallback := extension.SafeFilename("", ref.Ordinal)
	if named := extension.SafeFilename(ref.Name, ref.Ordinal); named != fallback || sent.IsZero() {
		return named
	}
	kind, known := unnamedKinds[sniffed]
	if !known {
		kind = unnamedKind{word: "File"}
	}
	name := []string{kind.word, sent.In(zone).Format("2006-01-02 15-04")}
	// Two photos of one message share its minute, so the later ones say which.
	if ref.Ordinal > 1 {
		name = append(name, "("+strconv.Itoa(ref.Ordinal)+")")
	}
	return strings.Join(name, " ") + kind.extension
}
