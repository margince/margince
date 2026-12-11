// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/pkg/extension"
)

const (
	photoWord   = "Photo"
	voiceWord   = "Voice message"
	videoWord   = "Video"
	stickerWord = "Sticker"
	fileWord    = "File"
)

// kindWords is how a file the sender gave no name reads, by the network's own
// word for it. The networks call a voice note "audio".
var kindWords = map[string]string{
	"image": photoWord, "gif": photoWord,
	"audio": voiceWord, "voice": voiceWord,
	"video":   videoWord,
	"sticker": stickerWord,
}

// sniffedKinds names the types extension.SniffContentType reads from the bytes,
// for a network that gives no kind, and the extension each saves with.
var sniffedKinds = map[string]struct{ word, extension string }{
	"image/jpeg":      {photoWord, ".jpg"},
	"image/png":       {photoWord, ".png"},
	"image/gif":       {photoWord, ".gif"},
	"image/webp":      {photoWord, ".webp"},
	"audio/aac":       {voiceWord, ".aac"},
	"audio/mpeg":      {voiceWord, ".mp3"},
	"application/ogg": {voiceWord, ".ogg"},
	"audio/wave":      {voiceWord, ".wav"},
	"video/mp4":       {videoWord, ".mp4"},
	"video/webm":      {videoWord, ".webm"},
	"application/pdf": {fileWord, ".pdf"},
}

// declaredExtensions covers chat formats the sniffer cannot read, or reads as a
// video though the network sent a voice note. Only the name trusts the claim.
var declaredExtensions = map[string]string{
	"audio/mp4": ".m4a", "audio/x-m4a": ".m4a", "audio/amr": ".amr",
	"audio/ogg": ".ogg", "audio/opus": ".opus",
	"video/3gpp": ".3gp", "video/quicktime": ".mov",
	"image/heic": ".heic", "image/heif": ".heif",
}

// partName is the sender's name for the file, made safe. A photo or voice note
// comes with no name, so it is named by its kind and its send time in the
// installation's zone. A later file of the message adds its place:
// "Photo 2026-12-11 08-45-12 (2).jpg".
func partName(ref MediaRef, sniffed string, sent time.Time, zone *time.Location, place int) string {
	// Only a name SafeFilename discards falls back to the ordinal, so a usable
	// name, even "attachment-1", reads the same at any ordinal.
	named := extension.SafeFilename(ref.Name, ref.Ordinal)
	if named == extension.SafeFilename(ref.Name, ref.Ordinal+1) || sent.IsZero() {
		return named
	}
	name := []string{unnamedWord(ref.Kind, sniffed), sent.In(zone).Format("2006-01-02 15-04-05")}
	if place > 1 {
		name = append(name, "("+strconv.Itoa(place)+")")
	}
	return strings.Join(name, " ") + unnamedExtension(ref.DeclaredType, sniffed)
}

func unnamedWord(kind, sniffed string) string {
	if word, ok := kindWords[kind]; ok {
		return word
	}
	if known, ok := sniffedKinds[sniffed]; ok {
		return known.word
	}
	return fileWord
}

// unnamedExtension trusts the bytes first. The claim wins only where the bytes
// show no known type, or sniff as mp4, since an m4a voice note sniffs as a video.
func unnamedExtension(declared, sniffed string) string {
	claimed, _, err := mime.ParseMediaType(declared)
	if err != nil {
		claimed = ""
	}
	if ext, ok := declaredExtensions[claimed]; ok && (sniffed == "video/mp4" || sniffedKinds[sniffed].extension == "") {
		return ext
	}
	return sniffedKinds[sniffed].extension
}
