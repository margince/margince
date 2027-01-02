// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"testing"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestOnlyASmallMailImageIsASignatureLogo(t *testing.T) {
	const small, ceiling = int64(10 << 10), int64(storekit.InlineMailImageCeiling)
	for _, c := range []struct {
		name, filename, contentType string
		size                        int64
		mail, holds                 bool
	}{
		{"logo", "logo.png", "image/png", small, true, false},
		{"one byte under", "logo.jpg", "image/jpeg", ceiling - 1, true, false},
		{"at the ceiling", "logo.png", "image/png", ceiling, true, true},
		{"unknown size", "logo.png", "image/png", 0, true, true},
		{"chat image", "logo.png", "image/png", small, false, true},
		{"named as an invoice", "invoice-0001.png", "image/png", small, true, true},
		{"named as a CV", "cv.png", "image/png", small, true, true},
		{"markup", "logo.svg", "image/svg+xml", small, true, true},
		{"bytes are no image", "scan.png", "application/zip", small, true, true},
		{"sheet under an image type", "plan.xlsx", "image/png", small, true, true},
		{"document", "offer.pdf", "application/zip", small, true, true},
	} {
		file := ThreadDocument{Filename: c.filename, ContentType: c.contentType, ByteSize: c.size, InMail: c.mail}
		if got := hasThreadDocument([]ThreadDocument{file}); got != c.holds {
			t.Errorf("%s: holds the thread = %v, want %v", c.name, got, c.holds)
		}
		if !c.mail {
			continue
		}
		rec := connector.NormalizedRecord{Parts: []connector.Part{
			{Filename: c.filename, ContentType: c.contentType, Body: make([]byte, c.size)},
		}}
		if got := recordCarriesDocument(rec); got != c.holds {
			t.Errorf("%s: the arriving message carries a document = %v, want %v", c.name, got, c.holds)
		}
	}
}

// A file dropped for its size or number leaves no part behind. Mail that lost
// one is not mail with no document.
func TestAMailThatLostAFileCountsAsCarryingADocument(t *testing.T) {
	rec := connector.NormalizedRecord{PartDrops: []connector.PartDrop{{Reason: "part_too_large", Count: 1}}}
	if !recordCarriesDocument(rec) {
		t.Error("a mail whose attachment was dropped reads as a mail with none")
	}
}

func TestLogosTakeNoneOfTheDocumentPlaces(t *testing.T) {
	var files []ThreadDocument
	for range MaxThreadDocuments + 1 {
		files = append(files, ThreadDocument{Filename: "logo.png", ContentType: "image/png", ByteSize: 100, InMail: true})
	}
	files = append(files, ThreadDocument{Filename: "offer.pdf", ContentType: "application/pdf", ByteSize: 100, InMail: true})
	kept, omitted := threadDocuments(files, false)
	if len(kept) != 1 || kept[0].Filename != "offer.pdf" || omitted != 0 {
		t.Fatalf("kept %v omitted %d, want the offer alone", kept, omitted)
	}
	if got := countSignatureLogos(files); got != MaxThreadDocuments+1 {
		t.Fatalf("counted %d logos, want %d", got, MaxThreadDocuments+1)
	}
}
