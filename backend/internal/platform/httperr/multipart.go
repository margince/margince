// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
)

// ParseUpload parses a form of at most limit bytes, with those past spill in temporary files.
// Defer remove: net/http removes the files only for a request no middleware copied.
func ParseUpload(w http.ResponseWriter, r *http.Request, limit, spill int64) (remove func(), err error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	return ParseUploadUnderRouteCeiling(r, spill)
}

// ParseUploadUnderRouteCeiling is ParseUpload for a route whose bound is the
// ceiling the chassis put on its body.
func ParseUploadUnderRouteCeiling(r *http.Request, spill int64) (remove func(), err error) {
	ctx := r.Context()
	remove = func() {
		if r.MultipartForm == nil {
			return
		}
		if err := r.MultipartForm.RemoveAll(); err != nil {
			slog.WarnContext(ctx, "removing the upload's temporary files", "err", err)
		}
	}
	//nolint:gosec // G120 sees neither bound: ParseUpload's MaxBytesReader or the chassis's route ceiling.
	if err := r.ParseMultipartForm(spill); err != nil {
		// A query that will not parse is reported after the form was read.
		remove()
		return nil, err
	}
	return remove, nil
}

// WriteMultipartRefusal answers a failed multipart parse, telling the two
// failures apart.
//
// A body that is not multipart and a body that is too large are different
// problems with different next moves, and one message for both misdirects
// whichever caller it did not describe: a client sending well-formed multipart
// is told its framing might be wrong, and a client sending a small malformed
// body is told about a size limit it never approached. So the oversize case
// answers 413 and NAMES the limit — the one actionable fact — and everything
// else answers 422 about framing only.
//
// `limit` is the ceiling the caller applied, in bytes; pass the same value the
// MaxBytesReader was given, or the sentence describes a limit nothing enforced.
func WriteMultipartRefusal(w http.ResponseWriter, r *http.Request, err error, limit int64) {
	Write(w, r, MultipartRefusal(err, limit))
}

// MultipartRefusal is WriteMultipartRefusal for a caller that returns its
// refusal rather than writing it.
func MultipartRefusal(err error, limit int64) *DetailedError {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return BodyTooLargeRefusal(fmt.Sprintf("The upload exceeds the %s limit.", Megabytes(limit)))
	}
	return Validation("file", "invalid_multipart",
		"The request must be sent as multipart/form-data.")
}

// formFilenameEscapes undoes the escapes a browser writes into a form's file
// name: the HTML standard sends a quote, CR and LF as %22, %0D and %0A.
var formFilenameEscapes = strings.NewReplacer("%22", `"`, "%0D", "\r", "%0A", "\n")

// MultipartFilename is the name of an uploaded file as its sender typed it.
// Go reads the part's filename as sent, escapes included.
func MultipartFilename(header *multipart.FileHeader) string {
	return formFilenameEscapes.Replace(header.Filename)
}

// Megabytes renders a byte ceiling the way the contact it just refused will
// measure their own file: in decimal MB.
//
// Two rules, and the second is the one that matters. A whole number prints
// whole — every configured ceiling is a whole number of decimal MB, so this is
// the case that actually ships. Anything else keeps one decimal ROUNDED DOWN,
// never to nearest, because a stated limit must never exceed the enforced one:
// rounding 999,999 up to "1.0 MB" invites a 1,000,000-byte file that is then
// refused by the sentence that welcomed it. Understating by less than 0.1 MB
// costs the reader nothing; overstating by a byte costs them a whole upload.
//
// The version this replaces divided and truncated to whole MB, which read a
// 8,388,608-byte ceiling as "8 MB" — refusing an 8.2 MB file the sentence said
// would fit — and any ceiling below a megabyte as "0 MB".
func Megabytes(limit int64) string {
	if limit%bytesPerMB == 0 {
		return fmt.Sprintf("%d MB", limit/bytesPerMB)
	}
	tenths := limit * 10 / bytesPerMB
	return fmt.Sprintf("%d.%d MB", tenths/10, tenths%10)
}

// WholeMegabytes is the ceiling in whole decimal MB, rounded down for the
// reason Megabytes rounds down.
func WholeMegabytes(limit int64) int64 {
	return limit / bytesPerMB
}

// bytesPerMB is the decimal megabyte every upload ceiling is denominated in
// (OPS-CFG-12).
const bytesPerMB = 1_000_000
