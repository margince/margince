// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The transport for the account document library (DOC-WIRE-1/2).
//
// The claim that cannot be checked below the handler is how a sparse PATCH
// reads an absent field against an explicit null. openapi generates one
// nullable pointer for both, so the store alone cannot tell "leave the title
// alone" from "this document has no title" — only the raw body can, and only
// the handler sees it. A regression here silently wipes fields the caller
// never mentioned.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// patchMetadata drives the metadata handler the way the router does, and hands
// back the recorder so the caller judges the status itself.
func patchMetadata(t *testing.T, e *Env, h activities.Handlers, id ids.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	return patchMetadataAs(e.As(e.Rep1, []ids.UUID{e.Team1}, docWritePerms), t, h, id, body)
}

func patchMetadataAs(ctx context.Context, t *testing.T, h activities.Handlers, id ids.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/attachments/x/metadata",
		strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	h.UpdateAttachmentMetadata(rec, req, commonapi.Id(id))
	return rec
}

// decodeAttachment reads the handler's body as the wire attachment.
func decodeAttachment(t *testing.T, rec *httptest.ResponseRecorder) commonapi.Attachment {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("metadata status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var out commonapi.Attachment
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode attachment: %v", err)
	}
	return out
}

func TestAttachmentMetadataTellsAnAbsentFieldFromAnExplicitNull(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	doc := seedDocument(t, e, "company", company, "msa.pdf", "contract", false)

	// Give it a title to have something an absent field could wrongly erase.
	out := decodeAttachment(t, patchMetadata(t, e, h, doc, `{"title":"Master Services Agreement"}`))
	if out.Title == nil || *out.Title != "Master Services Agreement" {
		t.Fatalf("title after set = %v, want the title just written", out.Title)
	}

	// A patch that does not mention the title must leave it standing.
	out = decodeAttachment(t, patchMetadata(t, e, h, doc, `{"pinned":true}`))
	if out.Title == nil || *out.Title != "Master Services Agreement" {
		t.Fatalf("title after an unrelated patch = %v, want it untouched", out.Title)
	}
	if out.Pinned == nil || !*out.Pinned {
		t.Fatal("pinned did not take effect")
	}

	// An explicit null is an edit — the caller is clearing the title.
	out = decodeAttachment(t, patchMetadata(t, e, h, doc, `{"title":null}`))
	if out.Title != nil {
		t.Fatalf("title after an explicit null = %v, want it cleared", *out.Title)
	}
}

func TestAttachmentMetadataClearsSupersedesOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	first := seedDocument(t, e, "company", company, "v1.pdf", "contract", false)
	second := seedDocument(t, e, "company", company, "v2.pdf", "contract", false)

	out := decodeAttachment(t, patchMetadata(t, e, h, second,
		`{"supersedes_id":"`+first.String()+`"}`))
	if out.SupersedesId == nil || ids.UUID(*out.SupersedesId) != first {
		t.Fatalf("supersedes_id = %v, want v1", out.SupersedesId)
	}

	// Another field moving must not drop the supersedes link.
	out = decodeAttachment(t, patchMetadata(t, e, h, second, `{"doc_state":"final"}`))
	if out.SupersedesId == nil {
		t.Fatal("supersedes_id was dropped by a patch that never mentioned it")
	}

	// Null says the document replaces nothing after all.
	out = decodeAttachment(t, patchMetadata(t, e, h, second, `{"supersedes_id":null}`))
	if out.SupersedesId != nil {
		t.Fatalf("supersedes_id after an explicit null = %v, want it cleared", out.SupersedesId)
	}
}

func TestCompanyDocumentsHandlerMapsItsFilters(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	seedDocument(t, e, "company", company, "nda.pdf", "legal", false)
	seedDocument(t, e, "company", company, "msa.pdf", "contract", true)

	list := func(t *testing.T, params attachmentsapi.ListCompanyDocumentsParams) attachmentsapi.AttachmentListResponse {
		t.Helper()
		ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AccountRepPerms)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/companies/x/documents", nil).WithContext(ctx)
		h.ListCompanyDocuments(rec, req, commonapi.Id(company), params)
		if rec.Code != http.StatusOK {
			t.Fatalf("documents status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
		}
		var out attachmentsapi.AttachmentListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode documents: %v", err)
		}
		return out
	}

	// No filter means no filter: both documents.
	if all := list(t, attachmentsapi.ListCompanyDocumentsParams{}); len(all.Data) != 2 {
		t.Fatalf("unfiltered list returned %d documents, want 2", len(all.Data))
	}

	// The category param reaches the query rather than being dropped.
	legal := attachmentsapi.ListCompanyDocumentsParamsCategory("legal")
	only := list(t, attachmentsapi.ListCompanyDocumentsParams{Category: &legal})
	if len(only.Data) != 1 || only.Data[0].Filename != "nda.pdf" {
		t.Fatalf("category=legal returned %d documents, want only nda.pdf", len(only.Data))
	}

	// pinned_only likewise.
	pinned := true
	got := list(t, attachmentsapi.ListCompanyDocumentsParams{PinnedOnly: &pinned})
	if len(got.Data) != 1 || got.Data[0].Filename != "msa.pdf" {
		t.Fatalf("pinned_only returned %d documents, want only msa.pdf", len(got.Data))
	}
}

// The provenance rule is enforced at the ENDPOINT, not only in the picker that
// stops a reader choosing it. A UI restriction is unreachable by an API client,
// and the claim "this arrived on Telegram" is exactly the kind a curl gets to
// make once the only guard is a dropdown.
//
// Asserted through the handler because the status code is the part that cannot
// be checked below it: the rule returns a value-parse refusal, and only the wire
// mapping turns that into a 422 a client can branch on rather than a 500.
func TestAnUploadedFileCannotClaimItArrivedOnAChannel(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	// seedDocument writes source 'upload' — a file a human handed over.
	doc := seedDocument(t, e, "company", company, "deck.png", "other", false)

	rec := patchMetadata(t, e, h, doc, `{"category":"message_attachment"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "category_not_assertable") {
		t.Errorf("body = %s, want the machine code the contract publishes", rec.Body.String())
	}

	// And the row did not move. A refusal that answered 422 while writing the
	// column anyway would be the worst of both, and the status alone cannot say.
	out := decodeAttachment(t, patchMetadata(t, e, h, doc, `{"title":"Deck"}`))
	if out.Category == nil || string(*out.Category) != "other" {
		t.Errorf("category = %v, want the refused patch to have written nothing", out.Category)
	}

	// What a human MAY say about their own upload still works, so the guard is a
	// gate and not a wall on the whole field.
	out = decodeAttachment(t, patchMetadata(t, e, h, doc, `{"category":"contract"}`))
	if out.Category == nil || string(*out.Category) != "contract" {
		t.Fatalf("category = %v, want contract", out.Category)
	}
}

// A file that came with a message keeps its title, state and pin: the handler
// takes its category and refuses any other field.
func TestAMessageFileTakesOnlyACategoryChange(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	subject, outbound := "Our proposal", "outbound"
	mail, _, err := e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &outbound, Source: "manual",
	})
	if err != nil {
		t.Fatalf("logging the mail: %v", err)
	}
	file := captureMailFile(t, e, ids.UUID(mail.Id), "Proposal.pdf", "application/pdf", []byte("%PDF-1.4 x"))

	out := decodeAttachment(t, patchMetadataAs(ctx, t, h, file, `{"category":"offer"}`))
	if out.Category == nil || *out.Category != commonapi.AttachmentCategoryOffer {
		t.Fatalf("category = %v, want offer", out.Category)
	}
	for _, body := range []string{
		`{"category":"other","title":"Changed"}`, `{"doc_state":"final"}`, `{"pinned":true}`, `{"title":null}`,
	} {
		if rec := patchMetadataAs(ctx, t, h, file, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("PATCH %s answered %d, want 422: %s", body, rec.Code, rec.Body.String())
		}
	}
	if got := decodeAttachment(t, patchMetadataAs(ctx, t, h, file, `{}`)); got.Category == nil || *got.Category != commonapi.AttachmentCategoryOffer {
		t.Fatalf("a refused patch moved the category to %v", got.Category)
	}
}

// A file a user uploads to a note came with no message, so its title, state
// and pin stay the user's to edit.
func TestAFileUploadedToANoteKeepsEveryMetadataEdit(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	h := activities.NewHandlers(e.DB()).WithUploadLimit(uploadCeiling).WithBlobstore(blobstore.NewMemory())
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	body := "Call notes"
	note, _, err := e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Body: &body, Source: "manual",
	})
	if err != nil {
		t.Fatalf("logging the note: %v", err)
	}
	file := uploadAttachmentAs(ctx, t, h, "activity", ids.UUID(note.Id), "Agenda.pdf", []byte("%PDF-1.4 agenda"))

	out := decodeAttachment(t, patchMetadataAs(ctx, t, h, ids.UUID(file.Id),
		`{"title":"Kick-off agenda","doc_state":"final","pinned":true}`))
	if out.Title == nil || *out.Title != "Kick-off agenda" {
		t.Errorf("title = %v, want the title just written", out.Title)
	}
	if out.DocState == nil || *out.DocState != commonapi.AttachmentDocStateFinal {
		t.Errorf("doc_state = %v, want final", out.DocState)
	}
	if out.Pinned == nil || !*out.Pinned {
		t.Error("pinned did not take effect")
	}
}
