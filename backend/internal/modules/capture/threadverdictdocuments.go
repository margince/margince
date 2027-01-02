// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"mime"
	"path"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/doctext"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// MaxThreadDocuments is how many of a first message's documents the claim
// hands the verdict. The rest are counted in DocumentsOmitted, so the
// classifier is told it did not see every file.
const MaxThreadDocuments = 3

// ThreadDocument is one stored document on the message a thread verdict reads.
//
// The claim fills the row facts. The reader of the bytes fills Excerpt,
// Truncated and Unreadable after the claim commits. They are never stored: a
// second copy of the text at rest would escape every purge of the file.
type ThreadDocument struct {
	AttachmentID ids.UUID `json:"id"`
	Filename     string   `json:"filename"`
	ContentType  string   `json:"content_type"`
	ByteSize     int64    `json:"byte_size"`
	// InMail marks a part of a mail, the only place an image is a signature logo.
	InMail     bool   `json:"in_mail"`
	Excerpt    string `json:"-"`
	Truncated  bool   `json:"-"`
	Unreadable bool   `json:"-"`
	// Personnel is the document rules' answer over more of the text than
	// Excerpt holds: a CV's headings often start past the excerpt.
	Personnel bool `json:"-"`
}

// CalendarFile includes the plain text type used by stored invitations.
func (d ThreadDocument) CalendarFile() bool {
	bare, _, _ := strings.Cut(d.ContentType, ";")
	bare = strings.TrimSpace(bare)
	return strings.EqualFold(path.Ext(d.Filename), ".ics") || strings.EqualFold(bare, "text/calendar") || strings.EqualFold(bare, "application/ics")
}

// IsThreadDocument says whether a file is a document a thread verdict must
// read before it may open the thread. The claim, the earlier messages a
// verdict stamps and an arriving reply all ask this one question.
//
// An office type or a zip is a document whatever its name says. The sender
// chooses the name, and the sniffer stores every xlsx as a zip. A text type
// counts only without an extension: a calendar invite sniffs as text/plain,
// and its .ics extension keeps it out.
func IsThreadDocument(filename, contentType string) bool {
	if NamedAsPrivate(filename) {
		return true
	}
	ext := strings.ToLower(path.Ext(filename))
	bare, _, _ := strings.Cut(contentType, ";")
	bare = strings.ToLower(strings.TrimSpace(bare))
	if slices.Contains(doctext.OfficeExtensions, ext) || slices.Contains(doctext.TextExtensions, ext) ||
		bare == "application/zip" || slices.Contains(doctext.OfficeTypes, bare) ||
		IsThreadImage(filename, contentType) {
		return true
	}
	return ext == "" && slices.Contains(doctext.TextTypes, bare)
}

// IsThreadImage keeps markup from vouching for what an image depicts.
func IsThreadImage(filename, contentType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "image/") ||
		strings.HasPrefix(mime.TypeByExtension(strings.ToLower(path.Ext(filename))), "image/")
}

// signatureLogo says whether the file is a small image a mail signature
// carries, which holds no thread. An unknown size or a private name is never one.
func (d ThreadDocument) signatureLogo() bool {
	bare, _, _ := strings.Cut(d.ContentType, ";")
	bare = strings.ToLower(strings.TrimSpace(bare))
	ext := strings.ToLower(path.Ext(d.Filename))
	return d.InMail && d.ByteSize > 0 && d.ByteSize < storekit.InlineMailImageCeiling &&
		strings.HasPrefix(bare, "image/") && bare != "image/svg+xml" && !NamedAsPrivate(d.Filename) &&
		!slices.Contains(doctext.OfficeExtensions, ext) && !slices.Contains(doctext.TextExtensions, ext)
}

func countSignatureLogos(files []ThreadDocument) int {
	n := 0
	for _, f := range files {
		if f.signatureLogo() {
			n++
		}
	}
	return n
}

// storedFilesSQL is a JSON list of the stored, live files on the message
// whose id is activity. It lists at most limit of them; the caller asks for
// one past its bound, so a longer list is known to be longer.
func storedFilesSQL(activity, limit string) string {
	return `coalesce((SELECT jsonb_agg(jsonb_build_object('id', f.id, 'filename', f.filename,
	                     'content_type', coalesce(f.content_type, ''),
	                     'byte_size', coalesce(f.byte_size, 0), 'in_mail', f.in_mail) ORDER BY f.filename, f.id)
	          FROM (SELECT at.id, at.filename, at.content_type, at.byte_size,
	                       ` + storekit.CapturedMailPartSQL("at") + ` AS in_mail FROM attachment at
	                 WHERE at.entity_type = 'activity' AND at.entity_id = ` + activity + `
	                   AND at.archived_at IS NULL AND at.storage_key <> '' AND NOT at.bytes_withheld
	                 ORDER BY at.filename, at.id LIMIT ` + limit + `) f), '[]')`
}

// maxStoredFiles bounds how many of one message's files a query lists.
const maxStoredFiles = 200

// threadDocuments keeps the documents among a message's files, the first
// MaxThreadDocuments of them, and counts the rest. A list cut at its bound
// counts one more, because a file past the bound is unknown.
func threadDocuments(files []ThreadDocument, includeCalendar bool) (kept []ThreadDocument, omitted int) {
	if len(files) > maxStoredFiles {
		files, omitted = files[:maxStoredFiles], 1
	}
	for _, f := range files {
		eligible := IsThreadDocument(f.Filename, f.ContentType) && !f.signatureLogo() || includeCalendar && f.CalendarFile()
		if !eligible {
			continue
		}
		if len(kept) == MaxThreadDocuments {
			omitted++
			continue
		}
		kept = append(kept, f)
	}
	return kept, omitted
}

// activityCarriesDocumentTx says whether a stored message carries a document.
func activityCarriesDocumentTx(ctx context.Context, tx pgx.Tx, activity ids.UUID) (bool, error) {
	var files []ThreadDocument
	if err := tx.QueryRow(ctx, `SELECT `+storedFilesSQL("$1", "$2"), activity, maxStoredFiles+1).Scan(&files); err != nil {
		return false, fmt.Errorf("capture: reading a message's documents: %w", err)
	}
	return hasThreadDocument(files), nil
}

// hasThreadDocument says whether any of files is a document.
func hasThreadDocument(files []ThreadDocument) bool {
	kept, omitted := threadDocuments(files, false)
	return len(kept) > 0 || omitted > 0
}
