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
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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
func (f paperFixture) upload(t *testing.T, e *Env, category string, contractID *ids.UUID) crmcontracts.Attachment {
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
	cases := []struct {
		name   string
		build  func(t *testing.T, e *Env) paperFixture
		expect deals.WinEvidenceGap
	}{
		{"no contract", func(t *testing.T, e *Env) paperFixture {
			f := paperDeal(t, e, agreementState{})
			e.WsExec(t, `UPDATE contract SET archived_at = now() WHERE id = $1`, f.contract)
			return f
		}, deals.GapNoContract},
		{"draft", func(t *testing.T, e *Env) paperFixture { return paperDeal(t, e, agreementState{signed: true}) }, deals.GapContractDraft},
		{"active without a signing date", func(t *testing.T, e *Env) paperFixture { return paperDeal(t, e, agreementState{active: true}) }, deals.GapContractUnsigned},
		{"signed without paper", func(t *testing.T, e *Env) paperFixture {
			return paperDeal(t, e, agreementState{signed: true, active: true})
		}, deals.GapNoPaper},
		{"paper filed as an offer", func(t *testing.T, e *Env) paperFixture {
			f := paperDeal(t, e, agreementState{signed: true, active: true})
			f.upload(t, e, "offer", &f.contract)
			return f
		}, deals.GapPaperNotContract},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := Setup(t)
			f := c.build(t, e)
			if got := gapOf(t, f.advance(e)); got != c.expect {
				t.Errorf("the refusal names %q, want %q", got, c.expect)
			}
			signed, read, err := e.Deals.DealWinEvidence(e.Admin(), ids.From[ids.DealKind](f.deal))
			if err != nil || signed || read != c.expect {
				t.Errorf("the evidence read says signed=%v missing=%q err=%v, want the refusal's %q", signed, read, err, c.expect)
			}
		})
	}
}

func TestPaperUploadedWithAContractSatisfiesTheWinCheck(t *testing.T) {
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
