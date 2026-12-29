// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// storedFile is what the fake object store holds for one attachment id.
type storedFile struct {
	contentType string
	raw         []byte
	err         error
}

// fakeAttachments is the object-store boundary: it serves bytes by id and
// counts what was fetched.
type fakeAttachments struct {
	files   map[ids.UUID]storedFile
	fetched []ids.UUID
}

func (f *fakeAttachments) OpenAttachment(_ context.Context, id ids.UUID) (commonapi.Attachment, io.ReadCloser, error) {
	f.fetched = append(f.fetched, id)
	file, ok := f.files[id]
	if !ok {
		return commonapi.Attachment{}, nil, apperrors.ErrNotFound
	}
	if file.err != nil {
		return commonapi.Attachment{}, nil, file.err
	}
	return commonapi.Attachment{ContentType: &file.contentType}, io.NopCloser(bytes.NewReader(file.raw)), nil
}

func salarySheet(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../platform/doctext/testdata/salaries.xlsx")
	if err != nil {
		t.Fatalf("reading the salary workbook fixture: %v", err)
	}
	return raw
}

func readerOver(files map[ids.UUID]storedFile) (*threadDocuments, *fakeAttachments) {
	fake := &fakeAttachments{files: files}
	return &threadDocuments{
		files: fake, pdf: processPDFReader, slots: make(chan struct{}, 1), fileBudget: confidentialityDocumentTimeout,
	}, fake
}

func TestAThreadsSalarySheetReachesThePromptInsideTheFence(t *testing.T) {
	sheet := ids.NewV7()
	reader, _ := readerOver(map[ids.UUID]storedFile{
		// Stored as the sniffer stores every xlsx.
		sheet: {contentType: "application/zip", raw: salarySheet(t)},
	})
	row := capture.PendingThread{
		ID: ids.NewV7(), Subject: "Invoice", Body: "please find attached the invoice",
		Documents: []capture.ThreadDocument{{AttachmentID: sheet, Filename: "Cost+.xlsx", ByteSize: int64(len(salarySheet(t)))}},
	}

	read, err := reader.read(context.Background(), row, newDocumentPass())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got := read.Documents[0]; got.Unreadable || !strings.Contains(got.Excerpt, "Minh Tran | Senior developer | 2450") {
		t.Fatalf("document = %+v, want the salary rows", got)
	}
	prompt := confidentialityRequest(read).Messages[0].Content
	excerptAt := strings.Index(prompt, "Minh Tran")
	if excerptAt < 0 || excerptAt > strings.Index(prompt, "Return JSON:") {
		t.Errorf("the excerpt is not inside the fenced thread:\n%s", prompt)
	}
}

func TestADocumentTheVerdictCannotReadIsMarkedNotDropped(t *testing.T) {
	legacy, oversized, grown := ids.NewV7(), ids.NewV7(), ids.NewV7()
	reader, fake := readerOver(map[ids.UUID]storedFile{
		legacy: {contentType: "application/octet-stream", raw: []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}},
		grown:  {contentType: "text/plain", raw: bytes.Repeat([]byte("a"), confidentialityDocumentBytes+1)},
	})
	row := capture.PendingThread{Documents: []capture.ThreadDocument{
		{AttachmentID: legacy, Filename: "old.xls", ByteSize: 8},
		{AttachmentID: oversized, Filename: "huge.pdf", ByteSize: confidentialityDocumentBytes + 1},
		{AttachmentID: grown, Filename: "grew.csv", ByteSize: 10},
	}}

	read, err := reader.read(context.Background(), row, newDocumentPass())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(read.Documents) != 3 {
		t.Fatalf("documents = %+v, want all three kept with a mark", read.Documents)
	}
	for _, doc := range read.Documents {
		if !doc.Unreadable || doc.Excerpt != "" {
			t.Errorf("%s = %+v, want marked unreadable with no excerpt", doc.Filename, doc)
		}
	}
	for _, id := range fake.fetched {
		if id == oversized {
			t.Error("a file over the size cap was fetched; its stated size alone marks it")
		}
	}
}

func TestAFileWithheldSinceTheClaimIsMarkedNotDropped(t *testing.T) {
	file := ids.NewV7()
	reader, _ := readerOver(map[ids.UUID]storedFile{file: {err: activities.ErrBytesWithheld}})
	read, err := reader.read(context.Background(),
		capture.PendingThread{Documents: []capture.ThreadDocument{{AttachmentID: file, Filename: "Cost+.xlsx"}}},
		newDocumentPass())
	if err != nil || len(read.Documents) != 1 || !read.Documents[0].Unreadable {
		t.Errorf("read = %+v, %v; want the withheld file kept and marked unreadable", read.Documents, err)
	}
}

func TestAFileTheStoreNoLongerServesIsMarkedNotDropped(t *testing.T) {
	reader, _ := readerOver(map[ids.UUID]storedFile{})
	read, err := reader.read(context.Background(),
		capture.PendingThread{Documents: []capture.ThreadDocument{{AttachmentID: ids.NewV7(), Filename: "gone.pdf"}}},
		newDocumentPass())
	if err != nil || len(read.Documents) != 1 || !read.Documents[0].Unreadable {
		t.Errorf("read = %+v, %v; want the missing file kept and marked unreadable", read.Documents, err)
	}
}

func TestAnObjectStoreOutageDefersTheThreadRatherThanJudgingWithoutTheFile(t *testing.T) {
	file := ids.NewV7()
	reader, _ := readerOver(map[ids.UUID]storedFile{file: {err: errors.New("dial tcp: connection refused")}})
	_, err := reader.read(context.Background(),
		capture.PendingThread{Documents: []capture.ThreadDocument{{AttachmentID: file, Filename: "Cost+.xlsx"}}},
		newDocumentPass())
	if !confidentialityDeferred(err) {
		t.Errorf("read = %v, want a deferral: judged without the file, the thread could open", err)
	}
}

func TestAPassThatSpentItsReadBudgetDefersTheRest(t *testing.T) {
	file := ids.NewV7()
	reader, fake := readerOver(map[ids.UUID]storedFile{file: {contentType: "text/csv", raw: []byte("a,b")}})
	_, err := reader.read(context.Background(),
		capture.PendingThread{Documents: []capture.ThreadDocument{{AttachmentID: file, ByteSize: 3}}},
		&documentPass{bytesLeft: 2})
	if !confidentialityDeferred(err) || len(fake.fetched) != 0 {
		t.Errorf("read = %v after %d fetches, want a deferral before fetching", err, len(fake.fetched))
	}
}

func TestACancelledPassDefersTheThread(t *testing.T) {
	file := ids.NewV7()
	reader, _ := readerOver(map[ids.UUID]storedFile{file: {contentType: "text/csv", raw: []byte("a,b")}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := reader.read(ctx, capture.PendingThread{Documents: []capture.ThreadDocument{{AttachmentID: file}}}, newDocumentPass())
	if !confidentialityDeferred(err) {
		t.Errorf("read = %v, want a deferral for a cancelled pass", err)
	}
}

func TestAFileTheVerdictDidNotReadIsJudgedByItsName(t *testing.T) {
	readable := capture.ThreadDocument{Filename: "Invoice.pdf", Excerpt: "Hosting March 450.00"}
	for name, row := range map[string]capture.PendingThread{
		"a scanned invoice":                {Documents: []capture.ThreadDocument{{Filename: "INV 3556.pdf", Unreadable: true}}},
		"a photographed CV":                {Attachments: []string{"CV_Anna.jpg"}},
		"an unread twin of a read invoice": {Attachments: []string{"Invoice.pdf", "Invoice.pdf"}, Documents: []capture.ThreadDocument{readable}},
	} {
		if !isPersonnelWithoutAModel(row) {
			t.Errorf("%s: left to the model", name)
		}
	}
	if isPersonnelWithoutAModel(capture.PendingThread{Attachments: []string{"Invoice.pdf"}, Documents: []capture.ThreadDocument{readable}}) {
		t.Error("an invoice the verdict read and found ordinary was held by its name")
	}
}

func TestUnreadIdentityAndMedicalFilesDoNotChooseThePrivacyKind(t *testing.T) {
	for _, name := range []string{"passport.pdf", "Befund.jpg", "test_result.pdf"} {
		row := capture.PendingThread{Attachments: []string{name}}
		if isPersonnelWithoutAModel(row) {
			t.Errorf("%s forced the personnel kind", name)
		}
		if !hasUnreadNamedFile(row, capture.NamedAsPrivate) {
			t.Errorf("%s could be opened unread", name)
		}
	}
}

func TestAnImageCannotBecomeAReadableMarkupExcerpt(t *testing.T) {
	for _, c := range []struct{ filename, mediaType string }{
		{"diagram.svg", "image/svg+xml"},
		{"diagram.SVG", "application/octet-stream"},
		{"document.bin", "IMAGE/SVG+XML; charset=UTF-8"},
	} {
		t.Run(c.filename+c.mediaType, func(t *testing.T) {
			doc := capture.ThreadDocument{Filename: c.filename}
			raw := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><text>Demo picture</text></svg>`)
			if err := (&threadDocuments{}).excerpt(context.Background(), &doc, raw, c.mediaType, false); err != nil {
				t.Fatal(err)
			}
			if !doc.Unreadable || doc.Excerpt != "" {
				t.Fatalf("image treated as text: unreadable=%v excerpt=%q", doc.Unreadable, doc.Excerpt)
			}
		})
	}
}

func TestAnImageNeedsNoObjectFetchWithoutAnImageReader(t *testing.T) {
	files := &fakeAttachments{}
	reader := &threadDocuments{files: files, slots: make(chan struct{}, 1)}
	doc := capture.ThreadDocument{AttachmentID: ids.NewV7(), Filename: "diagram.svg", ContentType: "image/svg+xml", ByteSize: 100}
	if err := reader.readOne(context.Background(), &doc, newDocumentPass(), false); err != nil {
		t.Fatal(err)
	}
	if !doc.Unreadable || len(files.fetched) != 0 {
		t.Fatalf("image read: unreadable=%v fetched=%d", doc.Unreadable, len(files.fetched))
	}
}

// compilingPDFEngine is a pdftext.Reader whose first compile outlasts any parse
// budget: a Read before Start waits out the caller's deadline.
type compilingPDFEngine struct{ started bool }

func (e *compilingPDFEngine) Start() error {
	e.started = true
	return nil
}

func (e *compilingPDFEngine) ReadWhole(ctx context.Context, raw []byte, limit int) (string, error) {
	return e.Read(ctx, raw, limit)
}

func (e *compilingPDFEngine) Read(ctx context.Context, _ []byte, _ int) (string, error) {
	if !e.started {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "Anna Berger\nWork Experience\nEducation", nil
}

func TestACompilingPDFEngineDoesNotSpendTheFilesParseBudget(t *testing.T) {
	reader := &threadDocuments{pdf: &compilingPDFEngine{}, fileBudget: time.Millisecond}
	doc := capture.ThreadDocument{Filename: "anna-berger.pdf"}
	if err := reader.excerpt(context.Background(), &doc, []byte("%PDF-1.4"), documentPDFMIME, false); err != nil {
		t.Fatal(err)
	}
	if doc.Unreadable || !doc.Personnel {
		t.Fatalf("a CV behind a cold engine: unreadable=%v personnel=%v, want read as personnel", doc.Unreadable, doc.Personnel)
	}
}

func TestMailReviewFindsStaffCostsPastThePreview(t *testing.T) {
	const costs = "Bùi Văn An | Senior Frontend | 4990 | 4990 | 4651\nNguyễn Thị Hoa | Senior Frontend | 5990 | 5990 | 5806\nTrần Minh Đức | QC | 4590 | 4590 | 6053"
	body := strings.Repeat("a", confidentialityDocumentChars+1) + "\n" + costs
	if !isPersonnelWithoutAModel(capture.PendingThread{Body: body}) {
		t.Fatal("ignored staff costs after body preview")
	}
	for name, text := range map[string]string{"invoice.txt": body, "invite.ics": "BEGIN:VCALENDAR\nCOMMENT:" + strings.ReplaceAll(costs, "\n", "\nCOMMENT:") + "\nEND:VCALENDAR"} {
		doc := capture.ThreadDocument{Filename: name}
		reader := threadDocuments{fileBudget: time.Second}
		if err := reader.excerpt(context.Background(), &doc, []byte(text), "text/plain", true); err != nil {
			t.Fatal(err)
		}
		if !doc.Personnel {
			t.Errorf("missed staff costs in %s", name)
		}
	}
}
