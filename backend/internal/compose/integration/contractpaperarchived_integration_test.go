// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Paper and an archived agreement or document. A caller who may change the
// record learns it is archived (409 record_archived); one who cannot see it
// still gets 404.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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

// A caller every other gate refuses is refused as on a live agreement, so the
// answer does not say that the agreement is archived.
func TestAFilingWithoutReadOnTheCompanyIsDeniedOnAnArchivedContract(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := f.upload(t, e, "", nil)
	if err := e.Contracts.ArchiveContract(e.Admin(), ids.From[ids.ContractKind](f.contract)); err != nil {
		t.Fatalf("archiving the agreement: %v", err)
	}
	grants := paperEditor(true)
	grants.Objects["company"] = principal.ObjectGrant{Update: true}
	editor := e.As(e.Rep1, []ids.UUID{e.Team1}, grants)
	if _, err := f.files.SetAttachmentContract(editor, ids.UUID(doc.Id), &f.contract); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("err = %v, want permission denied", err)
	}
}

// raceBehindContract holds the agreement's row while change and then filing
// queue behind it, releases it, and returns both answers in that order.
func raceBehindContract(t *testing.T, e *Env, contract ids.UUID, change, filing func() error) (error, error) {
	t.Helper()
	ctx := context.Background()
	holder, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("opening the holding transaction: %v", err)
	}
	defer rollbackHolder(t, holder)
	var holderPID int32
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatalf("reading the holder's backend: %v", err)
	}
	if _, err := holder.Exec(ctx, `SELECT 1 FROM contract WHERE id = $1 FOR UPDATE`, contract); err != nil {
		t.Fatalf("holding the agreement: %v", err)
	}
	changed, filed := make(chan error, 1), make(chan error, 1)
	returned := make(chan struct{}, 2)
	go func() {
		changed <- change()
		returned <- struct{}{}
	}()
	testdb.AwaitQueuedBehind(t, OwnerConn(t), holderPID, 1, returned, "the change")
	go func() {
		filed <- filing()
		returned <- struct{}{}
	}()
	testdb.AwaitQueuedBehind(t, OwnerConn(t), holderPID, 2, returned, "the change and the filing")
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("releasing the agreement: %v", err)
	}
	return <-changed, <-filed
}

// A filing that queues behind an archive of its agreement reads that archive,
// so no paper lands on an agreement archived while the filing ran.
func TestAFilingQueuedBehindAnArchiveOfItsContractAnswersArchived(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := ids.UUID(f.upload(t, e, "", nil).Id)
	archived, filed := raceBehindContract(t, e, f.contract,
		func() error { return e.Contracts.ArchiveContract(e.Admin(), ids.From[ids.ContractKind](f.contract)) },
		func() error {
			_, err := f.files.SetAttachmentContract(e.Admin(), doc, &f.contract)
			return err
		})
	if archived != nil {
		t.Fatalf("archiving the agreement: %v", archived)
	}
	if !errors.Is(filed, apperrors.ErrArchived) {
		t.Errorf("the filing behind the archive: err = %v, want archived", filed)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id IS NULL`, doc); n != 1 {
		t.Errorf("the refused filing still put the document on the agreement")
	}
}

// A filing queued behind a move of its agreement is judged on the new deal.
// The rep may file before the move to another rep's deal, not after it.
func TestAFilingQueuedBehindAMoveOfItsContractIsJudgedOnTheNewDeal(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	pipeline, open, _ := DealFixture(t, e)
	own := e.SeedDeal(t, "Own rollout", pipeline, open, &e.Rep1)
	other := e.SeedDeal(t, "Other rollout", pipeline, open, &e.Rep3)
	anchorOnCompany(t, e, own, company)
	anchorOnCompany(t, e, other, company)
	contract := seedContract(t, e, contracts.CreateContractInput{
		CompanyID: companyIDOf(company), DealID: dealIDPtr(own), Title: "Agreement", ValueBasis: contracts.BasisTotal, Source: "manual",
	})
	files, _ := attachmentStore(e)
	doc, err := files.UploadAttachment(e.Admin(), activities.AttachmentInput{
		EntityType: "company", EntityID: company, Filename: "signed.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 moved")),
	})
	if err != nil {
		t.Fatalf("uploading the paper: %v", err)
	}
	grants := paperEditor(true)
	grants.RowScope = principal.RowScopeOwn
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, grants)
	if _, err := files.SetAttachmentContract(rep, ids.UUID(doc.Id), &contract.UUID); err != nil {
		t.Fatalf("filing on the agreement on the rep's own deal: %v", err)
	}
	if _, err := files.SetAttachmentContract(rep, ids.UUID(doc.Id), nil); err != nil {
		t.Fatalf("detaching it again: %v", err)
	}
	moved, filed := raceBehindContract(t, e, contract.UUID,
		func() error {
			to := commonapi.Id(other)
			_, err := e.Contracts.UpdateContract(e.Admin(), contract, contractsapi.UpdateContractRequest{DealId: &to}, nil, nil)
			return err
		},
		func() error {
			_, err := files.SetAttachmentContract(rep, ids.UUID(doc.Id), &contract.UUID)
			return err
		})
	if moved != nil {
		t.Fatalf("moving the agreement: %v", moved)
	}
	if !errors.Is(filed, apperrors.ErrPermissionDenied) {
		t.Errorf("the filing behind the move: err = %v, want permission denied on the new deal", filed)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id IS NULL`, ids.UUID(doc.Id)); n != 1 {
		t.Errorf("the refused filing still put the document on the agreement")
	}
}

// A filing queued behind a move of its document onto an activity is judged on
// the activity. The editor may change the company the document left, holds no
// grant on activities, and so does not find the moved document.
func TestAFilingQueuedBehindAMoveOfItsDocumentIsJudgedOnTheNewParent(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	f := paperDeal(t, e, agreementState{signed: true, active: true})
	doc := ids.UUID(f.upload(t, e, "", nil).Id)
	activity := logNote(t, e, "Chat reading", time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC),
		activities.ActivityLinkInput{EntityType: "company", EntityID: f.company})
	editor := e.As(e.Rep1, []ids.UUID{e.Team1}, paperEditor(true))
	ctx := context.Background()
	holder, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("opening the holding transaction: %v", err)
	}
	defer rollbackHolder(t, holder)
	var holderPID int32
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatalf("reading the holder's backend: %v", err)
	}
	// The row change refileAttachment makes when a chat filing takes the file.
	if _, err := holder.Exec(ctx, `UPDATE attachment SET entity_type = 'activity', entity_id = $2 WHERE id = $1`,
		doc, activity); err != nil {
		t.Fatalf("moving the document: %v", err)
	}
	filed, returned := make(chan error, 1), make(chan struct{}, 1)
	go func() {
		_, err := f.files.SetAttachmentContract(editor, doc, &f.contract)
		filed <- err
		returned <- struct{}{}
	}()
	testdb.AwaitQueuedBehind(t, OwnerConn(t), holderPID, 1, returned, "the filing")
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("committing the move: %v", err)
	}
	if err := <-filed; !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("the filing behind the move: err = %v, want not found on the activity", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM attachment WHERE id = $1 AND contract_id IS NULL`, doc); n != 1 {
		t.Errorf("the refused filing still put the document on the agreement")
	}
}
