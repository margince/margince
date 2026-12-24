// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

// The send path for the confirm-details link: it mints, it queues to the
// SUBJECT's own address rather than one a caller named, it never hands the
// token back, and an installation that cannot deliver still records that the
// link exists.
//
// These cases used to assert against a mailer this module called directly. The
// obligations did not change when the lane did — the same address, the same
// canonical origin, the same withheld token — so they are asserted here against
// the stager the message is now handed to. What IS new is where the plaintext
// goes: the staged message carries a placeholder, and the link itself goes to
// the vault, so a test that found the link on the message would be finding a
// defect.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// recordingStager keeps what it was asked to stage, so a test can assert the
// address, the wording and the material rather than only that no error came
// back. It stands where compose's controllerMailQueue stands in production.
type recordingStager struct {
	calls int
	seen  ConfirmationSend
	fail  error
	// stage writes a real comms_outbound row and answers its id. Nil means
	// answer a bare uuid, which is right for the tests that only count calls
	// and never let the id reach a foreign key.
	//
	// It exists because privacy_notice_case.delivery_id REFERENCES the ledger:
	// a stager inventing an id is a fixture claiming a message that does not
	// exist, and the database refuses it — correctly, since "show me the mail
	// you say discharged this duty" is the whole reason the column is there.
	stage func() ids.UUID
}

func (r *recordingStager) QueueConfirmationTx(_ context.Context, _ pgx.Tx, in ConfirmationSend) (ids.UUID, error) {
	r.calls++
	if r.fail != nil {
		return ids.UUID{}, r.fail
	}
	r.seen = in
	if r.stage != nil {
		return r.stage(), nil
	}
	return ids.NewV7(), nil
}

// PresentConfirmationTx answers the rendered words unbranded; compose's own
// suite covers the branding.
func (r *recordingStager) PresentConfirmationTx(_ context.Context, _ pgx.Tx, in ConfirmationSend) (PresentedMail, error) {
	return PresentedMail{Subject: in.Rendered.Subject, Text: in.Rendered.Body}, nil
}

// recordingVault keeps the sealed link, which is the only place the plaintext
// legitimately exists between minting and dispatch.
type recordingVault struct {
	sealed string
	calls  int
	fail   error
}

func (v *recordingVault) Put(_ context.Context, secret string) (string, error) {
	v.calls++
	if v.fail != nil {
		return "", v.fail
	}
	v.sealed = secret
	link, _, _ := strings.Cut(secret, "?")
	return "vault-ref-" + link[len(link)-6:], nil
}

// sealedConfirmToken is the token inside a sealed confirm link, without the
// language the link carries after it.
func sealedConfirmToken(sealed string) (string, bool) {
	_, fragment, found := strings.Cut(sealed, "#/confirm/")
	token, _, _ := strings.Cut(fragment, "?")
	return token, found
}

func confirmRequest(t *testing.T, e *channelConsentEnv, h Handlers) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/contacts/x/consent/confirm-request", nil).
		WithContext(e.ctx)
	h.RequestDetailsConfirmation(rec, req, commonapi.Id(e.contact.UUID), complianceapi.RequestDetailsConfirmationParams{})
	return rec
}

// withLane is the ordinary wiring: a stager, a vault and a canonical origin.
func withLane(e *channelConsentEnv, stager ConfirmationSender, vault ConfirmLinkVault) Handlers {
	return Handlers{store: e.store}.
		WithConfirmationLane(stager, vault, "https://crm.example.test/")
}

func TestAConfirmRequestQueuesTheSubjectTheirOwnLink(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager, vault := &recordingStager{}, &recordingVault{}

	rec := confirmRequest(t, e, withLane(e, stager, vault))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	var got struct {
		DeliveredTo string `json:"delivered_to"`
		Queued      bool   `json:"queued"`
		Token       string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode the issue response: %v", err)
	}

	want := "subject-" + e.contact.String() + "@example.test"
	if got.DeliveredTo != want {
		t.Fatalf("delivered_to = %q, want the subject's own address %q", got.DeliveredTo, want)
	}
	if !got.Queued {
		t.Fatal("queued = false with a working lane wired")
	}
	// The token is the capability the whole mailbox-as-evidence claim rests on.
	// A caller who could read it here could open the subject's record without
	// ever holding their mailbox.
	if got.Token != "" {
		t.Fatal("the response carried the plaintext token, which only the mailbox may hold")
	}

	if stager.seen.Recipient != want {
		t.Fatalf("queued to %q, want the subject's own address %q", stager.seen.Recipient, want)
	}
	// The link has to be built on the CANONICAL origin, not on a request Host:
	// it opens one contact's record to whoever holds it.
	if !strings.Contains(vault.sealed, "https://crm.example.test/#/confirm/") {
		t.Fatalf("the sealed link is not on the canonical origin: %q", vault.sealed)
	}
	// The trailing slash on the configured base must not survive into the link.
	if strings.Contains(vault.sealed, "test//#/") {
		t.Fatalf("the link doubled the base's trailing slash: %q", vault.sealed)
	}
	if stager.seen.Rendered.Subject == "" {
		t.Fatal("the message carried no subject line")
	}
}

// TestTheStagedMessageCarriesAPlaceholderAndNotTheLink is the property the
// vault exists for, and it is new: the message body is copied onto the delivery
// row, the timeline, the audit entry and the outbox event, so a link on it would
// be a live credential in all four.
func TestTheStagedMessageCarriesAPlaceholderAndNotTheLink(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager, vault := &recordingStager{}, &recordingVault{}

	if rec := confirmRequest(t, e, withLane(e, stager, vault)); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	if strings.Contains(stager.seen.Rendered.Body, "#/confirm/") {
		t.Fatalf("the staged body carries the plaintext link, which then lands on the delivery "+
			"row, the timeline and the audit entry:\n%s", stager.seen.Rendered.Body)
	}
	if !strings.Contains(stager.seen.Rendered.Body, linkPlaceholder) {
		t.Fatalf("the staged body carries no placeholder, so dispatch has nowhere to put the "+
			"link:\n%s", stager.seen.Rendered.Body)
	}
	if stager.seen.LinkRef == "" {
		t.Fatal("the staged message names no vault reference, so the link can never be recovered")
	}
}

func TestAContactWithNoAddressIsRefusedRatherThanSilentlyNotMailed(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	stager := &recordingStager{}

	// No seedSubjectAddress: this contact has no live mailbox.
	rec := confirmRequest(t, e, withLane(e, stager, &recordingVault{}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body: %s)", rec.Code, rec.Body.String())
	}
	if stager.calls != 0 {
		t.Fatal("a message was staged for a contact with no address")
	}
}

// An installation that cannot deliver mints nothing.
//
// The plaintext never leaves the server, so a link that cannot be sent is one
// nobody can pass on by hand. Minting it recorded a disclosure the contact had
// no way to read.
func TestAnInstallationThatCannotDeliverMintsNoLink(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	// A store built without the lane, which is the ordinary state of an
	// installation with no outbound relay. The env's own store carries one,
	// because every other case here needs a link that can be mailed.
	h := Handlers{store: e.storeNoLane}

	rec := confirmRequest(t, e, h)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "cannot send its own mail") {
		t.Errorf("the refusal does not name the missing relay: %s", rec.Body.String())
	}
	var minted int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM confirm_token WHERE contact_id = $1`, e.contact).Scan(&minted); err != nil {
		t.Fatalf("count tokens: %v", err)
	}
	if minted != 0 {
		t.Errorf("%d token(s) minted by an installation that cannot send one", minted)
	}
}

// TestAStagingFailureFailsTheRequestRatherThanMintingASilentToken is the one
// answer that CHANGED with the lane, deliberately.
//
// The old direct call swallowed a relay error: the token was already committed
// by then, so failing would have left it minted and unusable. Staging happens
// INSIDE that transaction, so a failure rolls the token back too — and a caller
// who retries gets a fresh link rather than a second one superseding a first
// that was never sent.
func TestAStagingFailureFailsTheRequestRatherThanMintingASilentToken(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager := &recordingStager{fail: errors.New("the queue refused the message")}

	rec := confirmRequest(t, e, withLane(e, stager, &recordingVault{}))
	if rec.Code == http.StatusCreated {
		t.Fatalf("status = 201 after staging failed: the token would exist with no message "+
			"carrying it (body: %s)", rec.Body.String())
	}

	// And nothing was left behind. The token and the message share a
	// transaction precisely so this cannot half-happen.
	var tokens int
	if err := e.store.db.Tx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM confirm_token WHERE contact_id = $1`, e.contact).Scan(&tokens)
	}); err != nil {
		t.Fatal(err)
	}
	if tokens != 0 {
		t.Errorf("%d confirm token(s) survived a failed staging; the link and the mail that "+
			"carries it must commit together or not at all", tokens)
	}
}

func TestAMintedLinkOpensTheSubjectsOwnRecord(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	stager, vault := &recordingStager{}, &recordingVault{}

	if rec := confirmRequest(t, e, withLane(e, stager, vault)); rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	// The token that was SEALED must be the one the public page resolves. A
	// lane that seals one token and stores another is a link nobody can use,
	// and nothing upstream of the recipient would notice.
	token, found := sealedConfirmToken(vault.sealed)
	if !found {
		t.Fatalf("no confirm link was sealed: %q", vault.sealed)
	}

	ref, err := e.store.ResolveConfirmToken(context.Background(), token, FetchByAHuman)
	if err != nil {
		t.Fatalf("resolve the token that was actually sealed: %v", err)
	}
	if ref.ContactID != e.contact {
		t.Fatalf("the sealed link opens contact %s, want the subject %s", ref.ContactID, e.contact)
	}
}
