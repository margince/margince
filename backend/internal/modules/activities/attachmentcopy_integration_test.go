// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// asDealWriter is a rep who may read and change every deal and its files.
func (e *sendEnv) asDealWriter() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *sendEnv) ownedDeal(t *testing.T, name string) ids.UUID {
	t.Helper()
	deal := e.seedDeal(t, name)
	e.exec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, deal, e.rep)
	return deal
}

func (e *sendEnv) fileStore(blob blobstore.Store) *Store {
	return NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WithBlobstore(blob)
}

// A copied file is a new row on the target with its own bytes under its own
// key, written with its audit row. The source keeps its row and bytes.
func TestACopiedFileHasItsOwnBytesOnTheOtherDeal(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.asDealWriter()
	blob := blobstore.NewMemory()
	store := e.fileStore(blob)
	from, to := e.ownedDeal(t, "Acme rollout"), e.ownedDeal(t, "Globex rollout")
	source, err := store.UploadAttachment(ctx, AttachmentInput{
		EntityType: "deal", EntityID: from, Filename: "terms.pdf", ContentType: "application/pdf",
		Content: bytes.NewReader([]byte("%PDF-1.4 terms")),
	})
	if err != nil {
		t.Fatalf("upload the source: %v", err)
	}

	copied, err := store.CopyFile(ctx, ids.UUID(source.Id))
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	var id ids.UUID
	if err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		id, err = FileCopyTx(ctx, tx, copied, "deal", to)
		return err
	}); err != nil {
		t.Fatalf("file the copy: %v", err)
	}

	var sourceKey, copyKey, owner string
	var audits int
	if err := e.owner.QueryRow(context.Background(), `SELECT
		(SELECT storage_key FROM attachment WHERE id = $1), c.storage_key, c.entity_id::text,
		(SELECT count(*) FROM audit_log WHERE entity_type = 'attachment' AND entity_id = $2 AND action = 'create')
		FROM attachment c WHERE c.id = $2`, source.Id, id).Scan(&sourceKey, &copyKey, &owner, &audits); err != nil {
		t.Fatalf("read the two files: %v", err)
	}
	if owner != to.String() || copyKey == sourceKey || audits != 1 {
		t.Fatalf("copy on %s under %s (source %s) with %d audit rows; want its own key on the target, audited once",
			owner, copyKey, sourceKey, audits)
	}
	if err := blob.Delete(context.Background(), copyKey); err != nil {
		t.Fatal(err)
	}
	if body := readObject(t, blob, sourceKey); body != "%PDF-1.4 terms" {
		t.Errorf("the source's bytes after the copy's were removed = %q", body)
	}
}

// A copy no transaction filed is removed with its bytes.
func TestAnUnfiledCopyIsDiscarded(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.asDealWriter()
	blob := blobstore.NewMemory()
	store := e.fileStore(blob)
	source, err := store.UploadAttachment(ctx, AttachmentInput{
		EntityType: "deal", EntityID: e.ownedDeal(t, "Acme rollout"), Filename: "terms.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 terms")),
	})
	if err != nil {
		t.Fatalf("upload the source: %v", err)
	}
	copied, err := store.CopyFile(ctx, ids.UUID(source.Id))
	if err != nil {
		t.Fatalf("copy: %v", err)
	}

	if err := store.DiscardFileCopy(ctx, copied); err != nil {
		t.Fatalf("discard: %v", err)
	}
	if _, _, err := blob.Get(context.Background(), copied.key); !errors.Is(err, blobstore.ErrNotFound) {
		t.Errorf("the discarded copy's bytes are still stored (%v)", err)
	}
	var declared bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM stored_object_intent WHERE storage_key = $1)`, copied.key).Scan(&declared); err != nil {
		t.Fatal(err)
	}
	if declared {
		t.Error("the discarded copy's key is still declared provisional")
	}
}

// A listed link has no bytes, so it cannot be copied as a file.
func TestALinkIsNotCopiedAsAFile(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.asDealWriter()
	store := e.fileStore(blobstore.NewMemory())
	link, err := store.AddAttachmentLink(ctx, LinkInput{
		EntityType: "deal", EntityID: e.ownedDeal(t, "Acme rollout"), URL: "https://docs.example/terms",
	})
	if err != nil {
		t.Fatalf("list the link: %v", err)
	}

	if _, err := store.CopyFile(ctx, ids.UUID(link.Id)); !errors.Is(err, ErrBytesWithheld) {
		t.Errorf("copying a link = %v, want ErrBytesWithheld", err)
	}
}

func readObject(t *testing.T, blob blobstore.Store, key string) string {
	t.Helper()
	body, _, err := blob.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	defer func() {
		if err := body.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCompletedEnvelopeRequiresAuthenticatedSenderAndOneMatchingDeal(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.asDealWriter()
	system := principal.SystemActing(ctx, "system:envelope")
	store := e.fileStore(blobstore.NewMemory())
	deal := e.ownedDeal(t, "Acme rollout")
	draft, err := store.UploadAttachment(ctx, AttachmentInput{EntityType: "deal", EntityID: deal, Filename: "Acme NDA draft.pdf", ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 terms"))})
	if err != nil {
		t.Fatal(err)
	}
	anchor := e.seedAnchor(t, "", "")
	staged, err := store.StageCapturedFiles(system, []CapturedFile{{PartID: "1", Filename: "Acme_NDA.pdf", ContentType: "application/pdf", Body: []byte("%PDF-1.4 signed terms")}})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(system, e.pool, func(tx pgx.Tx) error {
		return store.RecordCapturedFiles(system, tx, anchor, CapturedFileSource{System: "imap", MessageID: anchor.String(), CapturedBy: "connector:imap", Category: "email_attachment"}, staged)
	}); err != nil {
		t.Fatal(err)
	}
	check := func(authenticated bool, subject string, want int) {
		t.Helper()
		if _, err := e.owner.Exec(ctx, `UPDATE activity SET counterparty_email='sender@docusign.net',subject=@subject,inbound_sender_authenticated=@trusted WHERE id=@id`, pgx.StrictNamedArgs{"subject": subject, "trusted": authenticated, "id": anchor}); err != nil {
			t.Fatal(err)
		}
		if err := store.FileCompletedEnvelope(system, anchor.UUID); err != nil {
			t.Fatal(err)
		}
		files, err := store.SignedDealFiles(ctx, deal)
		if err != nil || len(files) != want {
			t.Fatalf("signed files %v, want %d, err %v", files, want, err)
		}
	}
	check(false, "Completed: Acme", 0)
	check(true, "Voided: Acme", 0)
	audience := func(value string) {
		t.Helper()
		if _, err := e.owner.Exec(ctx, "UPDATE activity SET audience=@audience WHERE id=@id", pgx.StrictNamedArgs{"id": anchor, "audience": value}); err != nil {
			t.Fatal(err)
		}
	}
	audience("participants")
	check(true, "Completed: Acme", 0)
	audience("workspace")
	addendum, err := store.UploadAttachment(ctx, AttachmentInput{
		EntityType: "deal", EntityID: deal, Filename: "Signed addendum.pdf",
		ContentType: "application/pdf", Content: bytes.NewReader([]byte("%PDF-1.4 addendum")),
	})
	if err != nil {
		t.Fatal(err)
	}
	check(true, "Abgeschlossen: Acme", 1)
	check(true, "Completed: Acme", 1)
	if err := store.tx(ctx, func(tx pgx.Tx) error {
		documents, err := DealDocumentsTx(ctx, tx, []ids.UUID{deal})
		if err != nil {
			return err
		}
		files := documents[deal]
		if len(files) != 3 || files[0].SignedOn == "" || files[0].Version.IsZero() || files[0].Version == ids.UUID(draft.Id) ||
			files[1].Version != ids.UUID(addendum.Id) || files[1].SignedOn != "" || files[2].State != "superseded" {
			t.Errorf("only the completed envelope should have a verified date: %+v", files)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.HideDealDocument(ctx, deal, ids.UUID(addendum.Id)); err != nil {
		t.Fatal(err)
	}
	if err := store.tx(ctx, func(tx pgx.Tx) error {
		documents, err := DealDocumentsTx(ctx, tx, []ids.UUID{deal})
		if err == nil && (len(documents[deal]) != 2 || documents[deal][1].Version != ids.UUID(draft.Id)) {
			t.Error("a hidden file reached Home")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := e.owner.QueryRow(ctx, `SELECT doc_state FROM attachment WHERE id=@id`, pgx.StrictNamedArgs{"id": draft.Id}).Scan(&state); err != nil || state != "superseded" {
		t.Fatalf("draft %s, err %v", state, err)
	}
}
