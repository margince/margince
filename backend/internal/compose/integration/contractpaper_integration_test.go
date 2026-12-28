// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Paper filed on a contract, and what the win check says is still missing.
//
// Contracts come from the contract writer and files from the upload, so the
// rows are the ones production writes. A file reaches a contract by an upload
// with its id or by SetAttachmentContract. Both must leave it in a category the
// win check accepts.

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

type paperFixture struct {
	company  ids.UUID
	deal     ids.UUID
	contract ids.UUID
	won      ids.StageID
	files    *activities.Store
}

// agreementState is how far the seeded agreement has got.
type agreementState struct{ signed, active bool }

// paperDeal seeds a company with a deal and one agreement on it, with a signing
// date when state.signed and out of draft when state.active.
func paperDeal(t *testing.T, e *Env, state agreementState) paperFixture {
	t.Helper()
	company := e.SeedCompany(t, "Acme", nil)
	pipeline, open, won := DealFixture(t, e)
	deal := e.SeedDeal(t, "Warehouse rollout", pipeline, open, &e.Rep1)
	anchorOnCompany(t, e, deal, company)
	in := contracts.CreateContractInput{
		CompanyID:  companyIDOf(company),
		DealID:     dealIDPtr(deal),
		Title:      "Master agreement",
		ValueBasis: contracts.BasisTotal,
		Source:     "manual",
	}
	if state.signed {
		day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
		in.SignedOn = &day
	}
	contract := seedContract(t, e, in).UUID
	if state.active {
		if _, err := e.Contracts.ChangeStatus(e.Admin(), ids.From[ids.ContractKind](contract), contracts.StatusActive, nil); err != nil {
			t.Fatalf("activating the agreement: %v", err)
		}
	}
	files, _ := attachmentStore(e)
	return paperFixture{company: company, deal: deal, contract: contract, won: won, files: files}
}

// upload files a PDF on the company through the real upload, naming a contract
// when contractID is given.
func (f paperFixture) upload(t *testing.T, e *Env, category string, contractID *ids.UUID) commonapi.Attachment {
	t.Helper()
	att, err := f.files.UploadAttachment(e.Admin(), activities.AttachmentInput{
		EntityType: "company", EntityID: f.company, Filename: "signed.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 signed " + category)),
		Category: category, ContractID: contractID,
	})
	if err != nil {
		t.Fatalf("uploading the paper: %v", err)
	}
	return att
}

func (f paperFixture) advance(e *Env) error {
	_, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](f.deal), deals.AdvanceDealInput{ToStageID: f.won})
	return err
}

func gapOf(t *testing.T, err error) deals.WinEvidenceGap {
	t.Helper()
	var missing *deals.WinEvidenceMissingError
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want the win-evidence refusal", err)
	}
	return missing.Missing
}

func TestTheWinRefusalNamesTheFirstThingTheAgreementLacks(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		build  func(t *testing.T, e *Env) paperFixture
		expect deals.WinEvidenceGap
		says   string
	}{
		{"no contract", func(t *testing.T, e *Env) paperFixture {
			f := paperDeal(t, e, agreementState{})
			e.WsExec(t, `UPDATE contract SET archived_at = now() WHERE id = $1`, f.contract)
			return f
		}, deals.GapNoContract, "The deal has no contract."},
		{"draft", func(t *testing.T, e *Env) paperFixture { return paperDeal(t, e, agreementState{signed: true}) }, deals.GapContractDraft, "still a draft"},
		{"active without a signing date", func(t *testing.T, e *Env) paperFixture { return paperDeal(t, e, agreementState{active: true}) }, deals.GapContractUnsigned, "no signing date"},
		{"signed without paper", func(t *testing.T, e *Env) paperFixture {
			return paperDeal(t, e, agreementState{signed: true, active: true})
		}, deals.GapNoPaper, "no file attached"},
		{"paper filed as an offer", func(t *testing.T, e *Env) paperFixture {
			f := paperDeal(t, e, agreementState{signed: true, active: true})
			f.upload(t, e, "offer", &f.contract)
			return f
		}, deals.GapPaperNotContract, "not filed as contract or legal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := Setup(t)
			f := c.build(t, e)
			err := f.advance(e)
			if got := gapOf(t, err); got != c.expect {
				t.Errorf("the refusal names %q, want %q", got, c.expect)
			}
			if told := agents.RunRefusal(err); !strings.Contains(told, c.says) {
				t.Errorf("an agent is told %q, want it to say %q", told, c.says)
			}
			signed, read, err := e.Deals.DealWinEvidence(e.Admin(), ids.From[ids.DealKind](f.deal))
			if err != nil || signed || read != c.expect {
				t.Errorf("the evidence read says signed=%v missing=%q err=%v, want the refusal's %q", signed, read, err, c.expect)
			}
		})
	}
}

func TestPaperUploadedWithAContractSatisfiesTheWinCheck(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})

	att := f.upload(t, e, "", &f.contract)
	if att.Category == nil || *att.Category != "contract" {
		t.Fatalf("category = %v, want contract for paper uploaded with a contract", att.Category)
	}
	if err := f.advance(e); err != nil {
		t.Fatalf("a signed contract with its uploaded paper was refused: %v", err)
	}
}

func TestFilingAnExistingDocumentOnAContractMakesItContractPaper(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	docID := ids.UUID(doc.Id)
	if gapOf(t, f.advance(e)) != deals.GapNoPaper {
		t.Fatal("the deal should lack paper before the document is filed")
	}

	filed, err := f.files.SetAttachmentContract(e.Admin(), docID, &f.contract)
	if err != nil {
		t.Fatalf("filing the document: %v", err)
	}
	if filed.ContractId == nil || ids.UUID(*filed.ContractId) != f.contract || filed.Category == nil || *filed.Category != "contract" {
		t.Fatalf("filed = contract %v category %v, want this contract and category contract", filed.ContractId, filed.Category)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE action = 'update' AND entity_type = 'attachment' AND entity_id = $1`, docID); n != 1 {
		t.Errorf("update audit rows = %d, want 1", n)
	}
	if err := f.advance(e); err != nil {
		t.Fatalf("the deal was refused although its contract holds the filed paper: %v", err)
	}

	detached, err := f.files.SetAttachmentContract(e.Admin(), docID, nil)
	if err != nil || detached.ContractId != nil {
		t.Fatalf("detaching: contract %v err %v, want none", detached.ContractId, err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND archived_at IS NULL`, docID); got != 1 {
		t.Errorf("the detached document is not listed on the company any more")
	}
}

func TestFilingADocumentOfAnotherCompanyIsNotFound(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	other := e.SeedCompany(t, "Other Ltd", nil)
	foreign, err := f.files.UploadAttachment(e.Admin(), activities.AttachmentInput{
		EntityType: "company", EntityID: other, Filename: "theirs.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 theirs")),
	})
	if err != nil {
		t.Fatalf("uploading the other company's file: %v", err)
	}
	if _, err := f.files.SetAttachmentContract(e.Admin(), ids.UUID(foreign.Id), &f.contract); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestFilingADocumentNeedsWriteAuthorityOnItsRecord(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	readOnly := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			"company":  {Read: true},
			"deal":     {Read: true},
			"contract": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	})
	if _, err := f.files.SetAttachmentContract(readOnly, ids.UUID(doc.Id), &f.contract); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("err = %v, want permission denied", err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id IS NULL`, ids.UUID(doc.Id)); got != 1 {
		t.Errorf("a refused filing still changed the document")
	}
}

// paperEditor holds the grants to file paper: the company, deal and contract
// kinds, with update on the contract only when contractUpdate is set.
func paperEditor(contractUpdate bool) principal.Permissions {
	return principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			"company":  {Read: true, Update: true},
			"deal":     {Read: true, Update: true},
			"contract": {Read: true, Update: contractUpdate},
		},
		RowScope: principal.RowScopeAll,
	}
}

func TestFilingPaperNeedsUpdateOnTheContractItIsFiledOn(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	docID := ids.UUID(doc.Id)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(false))

	if _, err := f.files.SetAttachmentContract(reader, docID, &f.contract); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("filing without update on the contract: err = %v, want permission denied", err)
	}

	f.upload(t, e, "", &f.contract)
	paper := e.WsScalar(t, `SELECT id::text FROM attachment WHERE contract_id = $1`, f.contract)
	paperID, err := ids.Parse(paper)
	if err != nil {
		t.Fatalf("reading the paper id: %v", err)
	}
	if _, err := f.files.SetAttachmentContract(reader, paperID, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("detaching without update on the contract: err = %v, want permission denied", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id = $2`, paperID, f.contract); n != 1 {
		t.Errorf("a refused detach still moved the paper")
	}

	writer := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	if _, err := f.files.SetAttachmentContract(writer, paperID, nil); err != nil {
		t.Fatalf("detaching with update on the contract: %v", err)
	}
}

func TestFilingPaperOnAHiddenContractIsNotFound(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	hidden := e.SeedCompany(t, "Hidden Ltd", nil)
	contract := seedContract(t, e, contracts.CreateContractInput{
		CompanyID: companyIDOf(hidden), Title: "Hidden agreement", ValueBasis: contracts.BasisTotal, Source: "manual",
	}).UUID
	e.MakeCapturePrivate(t, "company", hidden, e.Rep3)
	outsider := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	if _, err := f.files.SetAttachmentContract(outsider, ids.UUID(doc.Id), &contract); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

// A contract on the caller's own deal is writable through the deal. Its
// company's Documents list is not theirs to read when the company is hidden.
func TestFilingPaperFromTheDocumentsOfAHiddenCompanyIsNotFound(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc, err := f.files.UploadAttachment(e.Admin(), activities.AttachmentInput{
		EntityType: "deal", EntityID: f.deal, Filename: "signed.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 on the deal")),
	})
	if err != nil {
		t.Fatalf("uploading the paper on the deal: %v", err)
	}
	e.MakeCapturePrivate(t, "company", f.company, e.Rep3)
	dealOwner := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	if _, err := f.files.SetAttachmentContract(dealOwner, ids.UUID(doc.Id), &f.contract); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id IS NULL`, ids.UUID(doc.Id)); got != 1 {
		t.Errorf("a refused filing still changed the document")
	}
}

func TestFilingPaperNeedsReadOnTheContractsCompany(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	grants := paperEditor(true)
	grants.Objects["company"] = principal.ObjectGrant{Update: true}
	editor := e.As(e.Rep1, []ids.UUID{e.Team1}, grants)
	if _, err := f.files.SetAttachmentContract(editor, ids.UUID(doc.Id), &f.contract); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("filing without read on the company: err = %v, want permission denied", err)
	}
}

func TestADocumentOnOneContractIsNotMovedToAnother(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	second := ids.UUID(seedContract(t, e, contracts.CreateContractInput{
		CompanyID: companyIDOf(f.company), Title: "Second agreement", ValueBasis: contracts.BasisTotal, Source: "manual",
	}).UUID)
	paper := f.upload(t, e, "", &f.contract)

	_, err := f.files.SetAttachmentContract(e.Admin(), ids.UUID(paper.Id), &second)
	var refusal *values.ParseError
	if !errors.As(err, &refusal) || refusal.Code != "document_on_another_contract" {
		t.Fatalf("err = %v, want document_on_another_contract", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id = $2`, ids.UUID(paper.Id), f.contract); n != 1 {
		t.Errorf("the refused move changed the paper's contract")
	}
}
