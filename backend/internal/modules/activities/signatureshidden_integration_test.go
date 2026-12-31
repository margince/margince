// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"bytes"
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// envelopeRig is one open deal with a draft of its own, a mail that carried a
// draft to it, and the completed envelope for both.
type envelopeRig struct {
	*sendEnv
	store     *Store
	deal      ids.UUID
	mailDraft ids.ActivityID
	envelope  ids.ActivityID
}

const (
	draftThread    = "draft-thread"
	envelopeThread = "envelope-thread"
)

func newEnvelopeRig(t *testing.T) envelopeRig {
	t.Helper()
	e := setupSend(t)
	r := envelopeRig{sendEnv: e, store: e.fileStore(blobstore.NewMemory()), deal: e.ownedDeal(t, "Acme rollout")}
	if _, err := r.store.UploadAttachment(e.asDealWriter(), AttachmentInput{
		EntityType: "deal", EntityID: r.deal, Filename: "Acme NDA draft.pdf", ContentType: "application/pdf",
		Content: bytes.NewReader([]byte("%PDF-1.4 terms")),
	}); err != nil {
		t.Fatalf("upload the deal's draft: %v", err)
	}
	r.mailDraft = e.seedAnchor(t, "draft-mail", draftThread)
	e.exec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, r.mailDraft, r.deal)
	r.attach(t, r.mailDraft, "Acme NDA draft v2.pdf", "%PDF-1.4 newer terms")
	r.envelope = e.seedAnchor(t, "envelope-mail", envelopeThread)
	e.exec(t, `UPDATE activity SET counterparty_email = 'sender@docusign.net', subject = 'Completed: Acme NDA',
		inbound_sender_authenticated = true WHERE id = $1`, r.envelope)
	r.attach(t, r.envelope, "Acme_NDA.pdf", "%PDF-1.4 signed terms")
	return r
}

func (r envelopeRig) system() context.Context {
	return principal.SystemActing(r.asDealWriter(), "system:envelope")
}

func (r envelopeRig) attach(t *testing.T, mail ids.ActivityID, name, body string) {
	t.Helper()
	ctx := r.system()
	staged, err := r.store.StageCapturedFiles(ctx, []CapturedFile{{PartID: "1", Filename: name, ContentType: "application/pdf", Body: []byte(body)}})
	if err != nil {
		t.Fatalf("stage %s: %v", name, err)
	}
	source := CapturedFileSource{System: "gmail", MessageID: mail.String(), CapturedBy: "connector:gmail", Category: "email_attachment"}
	if err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return r.store.RecordCapturedFiles(ctx, tx, mail, source, staged)
	}); err != nil {
		t.Fatalf("record %s: %v", name, err)
	}
}

// operator may hide and restore any thread.
func (r envelopeRig) operator() context.Context {
	grant := principal.ObjectGrant{Read: true, Update: true}
	return principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + r.rep.String(), UserID: r.rep, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			Objects:  map[string]principal.ObjectGrant{"activity": grant, "data_task": grant},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (r envelopeRig) hide(t *testing.T, thread string) {
	t.Helper()
	if out, err := r.store.HideMailThread(r.operator(), thread, "not relevant"); err != nil || len(out.Changed) != 1 {
		t.Fatalf("hide %s: %+v, %v", thread, out, err)
	}
}

func (r envelopeRig) wantSigned(t *testing.T, want int) {
	t.Helper()
	if err := r.store.FileCompletedEnvelope(r.system(), r.envelope.UUID); err != nil {
		t.Fatalf("file the envelope: %v", err)
	}
	files, err := r.store.SignedDealFiles(r.asDealWriter(), r.deal)
	if err != nil || len(files) != want {
		t.Fatalf("signed files on the deal = %v, want %d, err %v", files, want, err)
	}
}

func (r envelopeRig) mailDraftState(t *testing.T) string {
	t.Helper()
	var state string
	if err := r.owner.QueryRow(context.Background(), `SELECT doc_state FROM attachment WHERE entity_id = $1`, r.mailDraft).Scan(&state); err != nil {
		t.Fatalf("read the mailed draft: %v", err)
	}
	return state
}

func TestAHiddenDraftMailDoesNotKeepTheSignedFileOffTheDeal(t *testing.T) {
	t.Parallel()
	r := newEnvelopeRig(t)
	r.hide(t, draftThread)

	r.wantSigned(t, 1)

	if state := r.mailDraftState(t); state != "current" {
		t.Errorf("the hidden mail's draft is %q, want it untouched", state)
	}
}

func TestAHiddenEnvelopeIsSkippedUntilItIsRestored(t *testing.T) {
	t.Parallel()
	r := newEnvelopeRig(t)
	r.hide(t, envelopeThread)
	r.wantSigned(t, 0)

	if _, err := r.store.RestoreMailThread(r.operator(), envelopeThread); err != nil {
		t.Fatalf("restore: %v", err)
	}
	r.wantSigned(t, 1)

	if state := r.mailDraftState(t); state != "superseded" {
		t.Errorf("the visible mail's draft is %q, want it superseded", state)
	}
}
