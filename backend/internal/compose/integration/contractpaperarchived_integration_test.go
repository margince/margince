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

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/contracts"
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
	e := archivingApp(t)
	company := madeCompany(t, e)
	contract := made(t, e, "/v1/contracts", AnyMap{"company_id": company.ID, "title": "Master agreement", "value_basis": "total"})
	return paperOnTheWire{e: e, company: company.ID, contract: contract.ID, doc: uploadedOn(t, e, company.ID)}
}

func uploadedOn(t *testing.T, e *apptest.AppEnv, company string) string {
	t.Helper()
	status, raw := apptest.UploadAs(t, e, nil, "company", company, []byte("%PDF-1.4 signed "+ids.NewV7().String()))
	if status != http.StatusCreated {
		t.Fatalf("uploading the document → %d: %s", status, raw)
	}
	return apptest.AttachmentIDOf(t, raw)
}

func (p paperOnTheWire) filing(doc string) (string, string, AnyMap) {
	return http.MethodPut, "/v1/attachments/" + doc + "/contract", AnyMap{"contract_id": p.contract}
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

func TestPaperOnAnArchivedContractAnswersArchived(t *testing.T) {
	t.Parallel()
	p := paperThroughTheAPI(t)
	method, path, body := p.filing(p.doc)
	mustCall(t, p.e, method, path, body, http.StatusOK, nil)
	second := uploadedOn(t, p.e, p.company)
	archived(t, p.e, "/v1/contracts/"+p.contract)

	method, path, body = p.filing(second)
	assertArchivedAnswer(t, p.e, "filing on the archived contract", method, path, body, nil)
	assertArchivedAnswer(t, p.e, "detaching from the archived contract",
		http.MethodDelete, "/v1/attachments/"+p.doc+"/contract", nil, nil)
	assertArchivedAnswer(t, p.e, "a link naming the archived contract", http.MethodPost, "/v1/attachments/links", AnyMap{
		"entity_type": "company", "entity_id": p.company, "url": "https://example.com/signed", "contract_id": p.contract,
	}, nil)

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
	method, path, body := p.filing(p.doc)
	mustCall(t, p.e, method, path, body, http.StatusOK, nil)
	archived(t, p.e, "/v1/attachments/"+p.doc)

	assertArchivedAnswer(t, p.e, "filing the archived document", method, path, body, nil)
	assertArchivedAnswer(t, p.e, "detaching the archived document", http.MethodDelete, path, nil, nil)
	assertArchivedAnswer(t, p.e, "relabelling the archived document",
		http.MethodPatch, "/v1/attachments/"+p.doc+"/metadata", AnyMap{"title": "Signed copy"}, nil)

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
