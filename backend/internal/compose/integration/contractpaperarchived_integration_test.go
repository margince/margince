// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Paper and an archived agreement or document. A caller who may change the
// record learns it is archived (409 record_archived); one who cannot see it
// still gets 404.

import (
	"errors"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// paperOnTheWire is a company with one agreement and one document, made
// through the API.
type paperOnTheWire struct {
	e        *apptest.AppEnv
	company  string
	contract string
	doc      string
}

func paperThroughTheAPI(t *testing.T) paperOnTheWire {
	t.Helper()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blobstore.NewMemory()))
	e.BootstrapWorkspace(t)
	company := made(t, e, "/v1/companies", AnyMap{"display_name": "Paper GmbH", "source": "manual"})
	contract := made(t, e, "/v1/contracts", AnyMap{"company_id": company.ID, "title": "Master agreement", "value_basis": "total"})
	status, raw := apptest.UploadAs(t, e, nil, "company", company.ID, []byte("%PDF-1.4 signed"))
	if status != http.StatusCreated {
		t.Fatalf("uploading the document → %d: %s", status, raw)
	}
	return paperOnTheWire{e: e, company: company.ID, contract: contract.ID, doc: apptest.AttachmentIDOf(t, raw)}
}

func (p paperOnTheWire) file(t *testing.T, doc string) (int, string) {
	t.Helper()
	return p.answer(t, http.MethodPut, "/v1/attachments/"+doc+"/contract", AnyMap{"contract_id": p.contract})
}

func (p paperOnTheWire) detach(t *testing.T, doc string) (int, string) {
	t.Helper()
	return p.answer(t, http.MethodDelete, "/v1/attachments/"+doc+"/contract", nil)
}

func (p paperOnTheWire) archive(t *testing.T, path string) {
	t.Helper()
	if status := p.e.Call(t, http.MethodDelete, path, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE %s → %d, want 204", path, status)
	}
}

func (p paperOnTheWire) answer(t *testing.T, method, path string, body AnyMap) (int, string) {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	status := p.e.Call(t, method, path, body, nil, &problem)
	return status, problem.Code
}

func (p paperOnTheWire) filedOn(t *testing.T, doc string) string {
	t.Helper()
	var on string
	if err := p.e.Pool.QueryRow(t.Context(),
		`SELECT coalesce(contract_id::text, '') FROM attachment WHERE id = $1`, doc).Scan(&on); err != nil {
		t.Fatalf("reading the document's contract: %v", err)
	}
	return on
}

func wantArchived(t *testing.T, what string, status int, code string) {
	t.Helper()
	if status != http.StatusConflict || code != "record_archived" {
		t.Errorf("%s → %d %q, want 409 record_archived", what, status, code)
	}
}

func TestPaperOnAnArchivedContractAnswersArchived(t *testing.T) {
	t.Parallel()
	p := paperThroughTheAPI(t)
	if status, code := p.file(t, p.doc); status != http.StatusOK {
		t.Fatalf("filing on the live contract → %d %q, want 200", status, code)
	}
	status, raw := apptest.UploadAs(t, p.e, nil, "company", p.company, []byte("%PDF-1.4 second"))
	if status != http.StatusCreated {
		t.Fatalf("uploading the second document → %d: %s", status, raw)
	}
	second := apptest.AttachmentIDOf(t, raw)
	p.archive(t, "/v1/contracts/"+p.contract)

	status, code := p.file(t, second)
	wantArchived(t, "filing on the archived contract", status, code)
	status, code = p.detach(t, p.doc)
	wantArchived(t, "detaching from the archived contract", status, code)
	status, code = p.answer(t, http.MethodPost, "/v1/attachments/links", AnyMap{
		"entity_type": "company", "entity_id": p.company, "url": "https://example.com/signed", "contract_id": p.contract,
	})
	wantArchived(t, "a link naming the archived contract", status, code)

	if on := p.filedOn(t, p.doc); on != p.contract {
		t.Errorf("the refused detach left the document on %q, want %s", on, p.contract)
	}
	if on := p.filedOn(t, second); on != "" {
		t.Errorf("the refused filing put the document on %q", on)
	}
}

func TestAnArchivedDocumentAnswersArchived(t *testing.T) {
	t.Parallel()
	p := paperThroughTheAPI(t)
	if status, code := p.file(t, p.doc); status != http.StatusOK {
		t.Fatalf("filing the live document → %d %q, want 200", status, code)
	}
	p.archive(t, "/v1/attachments/"+p.doc)

	status, code := p.file(t, p.doc)
	wantArchived(t, "filing the archived document", status, code)
	status, code = p.detach(t, p.doc)
	wantArchived(t, "detaching the archived document", status, code)
	status, code = p.answer(t, http.MethodPatch, "/v1/attachments/"+p.doc+"/metadata", AnyMap{"title": "Signed copy"})
	wantArchived(t, "relabelling the archived document", status, code)

	if on := p.filedOn(t, p.doc); on != p.contract {
		t.Errorf("the refused detach left the document on %q, want %s", on, p.contract)
	}
}

func TestAnArchivedContractTheCallerCannotSeeIsNotFound(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	hidden := e.SeedCompany(t, "Hidden Ltd", nil)
	contract := seedContract(t, e, contracts.CreateContractInput{
		CompanyID: companyIDOf(hidden), Title: "Hidden agreement", ValueBasis: contracts.BasisTotal, Source: "manual",
	})
	if err := e.Contracts.ArchiveContract(e.Admin(), contract); err != nil {
		t.Fatalf("archiving the hidden agreement: %v", err)
	}
	e.MakeCapturePrivate(t, "company", hidden, e.Rep3)
	outsider := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	if _, err := f.files.SetAttachmentContract(outsider, ids.UUID(doc.Id), &contract.UUID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestAnArchivedDocumentTheCallerCannotSeeIsNotFound(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := ids.UUID(f.upload(t, e, "", &f.contract).Id)
	if err := f.files.ArchiveAttachment(e.Admin(), doc); err != nil {
		t.Fatalf("archiving the document: %v", err)
	}
	e.MakeCapturePrivate(t, "company", f.company, e.Rep3)
	outsider := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	if _, err := f.files.SetAttachmentContract(outsider, doc, nil); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}
