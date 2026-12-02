// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

// The confirm-your-details flow, end to end: mint a link, open it, answer, and
// find the answer recorded with the evidence that makes it defensible.
//
// The properties under test are the ones the design rests on. The link is
// single-use, so a replay refuses. The grant completes without a confirmation
// mail, and the proof row says what stood in for one. Corrections are proposals
// and never writes. And the whole submit is one transaction, so a refusal leaves
// nothing behind.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// getConfirmPage drives the public GET the way a browser does and hands back
// the decoded body, so a test can assert what actually went on the wire rather
// than what a store method returned.
func getConfirmPage(t *testing.T, e *channelConsentEnv, token string) map[string]any {
	t.Helper()
	h := NewHandlers(database.BindTo(e.store.db.Pool(), ids.From[ids.WorkspaceKind](e.ws)))
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:public_confirm",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/public/confirm/"+token, nil).WithContext(ctx)
	h.GetConfirmDetails(rec, req, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the confirm page: status %d, body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding the confirm page: %v (body %s)", err, rec.Body.String())
	}
	return body
}

// seedMarketingPurpose plants the double-opt-in marketing lane the confirm page
// asks about, since the shared environment seeds its own purposes by other keys.
func seedMarketingPurpose(t *testing.T, e *channelConsentEnv) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO consent_purpose (key, label, requires_double_opt_in)
		 VALUES ($1, 'Marketing email', true)
		 ON CONFLICT (key) DO NOTHING`, PurposeMarketingEmail); err != nil {
		t.Fatalf("seed the marketing purpose: %v", err)
	}
}

// seedSubjectAddress gives the subject the live address a confirm link is
// delivered to. The mint derives it rather than taking it, so a contact with no
// address has no link.
func seedSubjectAddress(t *testing.T, e *channelConsentEnv) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
		 VALUES ($1, $2, true, 'test', 'human:x')
		 ON CONFLICT DO NOTHING`,
		e.contact, "subject-"+e.contact.String()+"@example.test"); err != nil {
		t.Fatalf("seed the subject's address: %v", err)
	}
}

// issueLink mints a confirm link for the environment's contact, the way the send
// path will.
func issueLink(t *testing.T, e *channelConsentEnv) IssuedConfirm {
	t.Helper()
	seedSubjectAddress(t, e)
	issued, err := e.store.IssueConfirmToken(e.ctx, e.contact, "")
	if err != nil {
		t.Fatalf("mint a confirm link: %v", err)
	}
	return issued
}

// marketingStateOf reads the subject's answer as the gate would.
func marketingStateOf(t *testing.T, e *channelConsentEnv) string {
	t.Helper()
	var state string
	err := e.owner.QueryRow(context.Background(), `
		SELECT pc.state
		  FROM contact_consent pc
		  JOIN consent_purpose cp ON cp.id = pc.purpose_id
		 WHERE pc.contact_id = $1 AND cp.key = $2`,
		e.contact, PurposeMarketingEmail).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatalf("read the marketing state: %v", err)
	}
	return state
}

// The card a contact is shown. Every column it names has to exist, which a store
// test that reads a contact with no employer never proves: the employer subquery
// only runs when there is an employment row to find, so the shape of the read
// went unexercised until it 500'd against a real record.
func TestTheCardShowsTheSubjectTheirOwnRecord(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	companyID := ids.New[ids.CompanyKind]()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO company (id, display_name, source, captured_by)
		 VALUES ($1, 'Acme GmbH', 'manual', 'human:x')`, companyID); err != nil {
		t.Fatalf("seed the employer: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		 VALUES ('employment', $1, $2, 'manual', 'human:x')`, e.contact, companyID); err != nil {
		t.Fatalf("seed the employment: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO field_provenance (object_type, object_id, field_name, source, captured_by)
		 VALUES ('contact', $1, 'full_name', 'imprint page', 'connector:siteread')`,
		e.contact); err != nil {
		t.Fatalf("seed the provenance: %v", err)
	}

	card, err := e.store.confirmCardFor(e.ctx, e.contact)
	if err != nil {
		t.Fatalf("read the card: %v", err)
	}
	if card.FullName == "" {
		t.Error("the card shows no name")
	}
	if card.Company != "Acme GmbH" {
		t.Errorf("company = %q, want the live employer", card.Company)
	}
	if len(card.Provenance) == 0 {
		t.Error("no provenance — the Art. 14 answer is the strongest thing this page has")
	}
}

// A contact clicks yes on the page. The grant lands, and it lands CONFIRMED —
// no second mail, because the link they arrived through already proved the
// mailbox.
func TestAnAnswerFromTheConfirmPageCompletesTheGrant(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		MarketingChoice:  string(StateGranted),
		MarketingWording: "News from time to time, roughly once a month.",
	}); err != nil {
		t.Fatalf("submit the answer: %v", err)
	}

	if got := marketingStateOf(t, e); got != string(StateGranted) {
		t.Fatalf("marketing = %q, want granted", got)
	}
	var confirmed bool
	var trigger, wording string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT ce.double_opt_in_confirmed_at IS NOT NULL,
		       coalesce(ce.issuance_trigger, ''), ce.policy_text
		  FROM consent_event ce
		  JOIN consent_purpose cp ON cp.id = ce.purpose_id
		 WHERE ce.contact_id = $1 AND cp.key = $2
		 ORDER BY ce.captured_at DESC, ce.id DESC LIMIT 1`,
		e.contact, PurposeMarketingEmail).Scan(&confirmed, &trigger, &wording); err != nil {
		t.Fatalf("read the proof row: %v", err)
	}
	if !confirmed {
		t.Error("the grant is unconfirmed — the click IS the confirmation, so the row must carry one")
	}
	if trigger != string(MailboxProvenByConfirmLink) {
		t.Errorf("issuance_trigger = %q, want %q — the proof row must name what stood in for the round trip",
			trigger, MailboxProvenByConfirmLink)
	}
	if wording == "" {
		t.Error("the proof row carries no wording — Art. 7(1) asks what the subject agreed TO")
	}
}

// The proof row keeps the device and address that answered the mailed link,
// the evidence that a human, not a mail scanner, answered it.
func TestAConfirmedGrantRecordsWhereTheAnswerCameFrom(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	h := NewHandlers(database.BindTo(e.store.db.Pool(), ids.From[ids.WorkspaceKind](e.ws)))
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: "system:public_confirm"})
	body := `{"marketing_choice":"granted","marketing_wording":"News from time to time, roughly once a month."}`
	req := httptest.NewRequest(http.MethodPost, "/v1/public/confirm/"+link.Token, strings.NewReader(body)).WithContext(ctx)
	req.RemoteAddr = "198.51.100.23:40112"
	req.Header.Set("User-Agent", "Mozilla/5.0 (phone)")
	rec := httptest.NewRecorder()
	h.SubmitConfirmDetails(rec, req, link.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("submit the answer: status %d, body %s", rec.Code, rec.Body.String())
	}

	var ip, agent string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT coalesce(ce.confirm_ip, ''), coalesce(ce.confirm_user_agent, '')
		  FROM consent_event ce
		  JOIN consent_purpose cp ON cp.id = ce.purpose_id
		 WHERE ce.contact_id = $1 AND cp.key = $2 AND ce.issuance_trigger IS NOT NULL`,
		e.contact, PurposeMarketingEmail).Scan(&ip, &agent); err != nil {
		t.Fatalf("read the proof row: %v", err)
	}
	if ip != "198.51.100.23" || agent != "Mozilla/5.0 (phone)" {
		t.Errorf("proof row confirmed from %q with %q, want the answering client's address and device", ip, agent)
	}
}

// The property the whole design rests on: the link is spent, so a replay of the
// same submit refuses. Without this the grant is replayable and proves nothing.
func TestAConfirmLinkAnswersOnce(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	first := ConfirmSubmission{
		MarketingChoice:  string(StateGranted),
		MarketingWording: "News from time to time.",
	}
	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, first); err != nil {
		t.Fatalf("first submit: %v", err)
	}
	_, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		MarketingChoice:  string(StateWithdrawn),
		MarketingWording: "News from time to time.",
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("second submit: %v, want not-found — a spent link must not answer twice", err)
	}
	if got := marketingStateOf(t, e); got != string(StateGranted) {
		t.Errorf("marketing = %q, want granted — the refused replay changed the answer", got)
	}
}

// Opening the page reads as absent once the link is spent, so somebody who
// forwards the mail cannot read the record afterwards.
func TestASpentLinkOpensNothing(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	if _, err := e.store.ResolveConfirmToken(e.ctx, link.Token, FetchByAHuman); err != nil {
		t.Fatalf("resolve a live link: %v", err)
	}
	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := e.store.ResolveConfirmToken(e.ctx, link.Token, FetchByAHuman); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("resolve a spent link: %v, want not-found", err)
	}
}

// A correction is a PROPOSAL. The contact record must be untouched, because the
// subject holds a bearer token and no principal — a leaked link that could
// rewrite the CRM is the thing this design exists to prevent.
func TestACorrectionIsStagedAndNeverWritten(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	var before string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT coalesce(full_name, '') FROM contact WHERE id = $1`, e.contact).Scan(&before); err != nil {
		t.Fatalf("read the name before: %v", err)
	}

	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		Corrections: map[string]string{ConfirmFieldFullName: "Corrected Name"},
	}); err != nil {
		t.Fatalf("submit a correction: %v", err)
	}

	var after string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT coalesce(full_name, '') FROM contact WHERE id = $1`, e.contact).Scan(&after); err != nil {
		t.Fatalf("read the name after: %v", err)
	}
	if after != before {
		t.Errorf("the contact record changed from %q to %q — a bearer-token caller must not write the CRM",
			before, after)
	}

	var kind, field, value string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT kind, coalesce(field, ''), coalesce(proposed_value, '')
		  FROM contact_confirm_submission WHERE contact_id = $1`,
		e.contact).Scan(&kind, &field, &value); err != nil {
		t.Fatalf("read the staged proposal: %v", err)
	}
	if kind != submissionCorrection || field != ConfirmFieldFullName || value != "Corrected Name" {
		t.Errorf("staged %s/%s/%q, want a correction of %s", kind, field, value, ConfirmFieldFullName)
	}
}

// Asking to be removed files a request rather than erasing. Art. 17 allows a
// month, and a link that could destroy a record is a weapon if it leaks.
func TestARemovalRequestIsFiledAndTheRecordSurvives(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		RequestErasure: true,
	}); err != nil {
		t.Fatalf("submit a removal request: %v", err)
	}

	var alive bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT archived_at IS NULL FROM contact WHERE id = $1`, e.contact).Scan(&alive); err != nil {
		t.Fatalf("read the contact: %v", err)
	}
	if !alive {
		t.Error("the contact was archived by a bearer-token caller — removal is a REQUEST a human resolves")
	}
	var open int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM contact_confirm_submission
		 WHERE contact_id = $1 AND kind = $2 AND resolved_at IS NULL`,
		e.contact, submissionErasure).Scan(&open); err != nil {
		t.Fatalf("count the open requests: %v", err)
	}
	if open != 1 {
		t.Errorf("%d open removal request(s), want 1", open)
	}
}

// Answering nothing records nothing. A page view is not consent, and a contact
// who corrects their address without answering has not opted in.
func TestOpeningThePageAndCorrectingGrantsNothing(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		Corrections: map[string]string{ConfirmFieldTitle: "CFO"},
	}); err != nil {
		t.Fatalf("submit without an answer: %v", err)
	}
	if got := marketingStateOf(t, e); got != "" {
		t.Errorf("marketing = %q, want no record at all — a page view grants nothing", got)
	}
}

// The submit is ONE transaction. A refused consent write must take the staged
// corrections with it, or the page half-worked with nothing to tell the subject
// which half.
func TestARefusedAnswerLeavesNoStagedCorrections(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	// No marketing purpose seeded, so resolving it inside the transaction fails
	// AFTER the corrections have been staged — which is the ordering that makes
	// this a real test of the rollback rather than of validation.
	link := issueLink(t, e)

	_, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		Corrections:      map[string]string{ConfirmFieldFullName: "Corrected Name"},
		MarketingChoice:  string(StateGranted),
		MarketingWording: "News from time to time.",
	})
	if err == nil {
		t.Fatal("submitting against an absent marketing purpose succeeded")
	}

	var staged int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM contact_confirm_submission WHERE contact_id = $1`, e.contact).Scan(&staged); err != nil {
		t.Fatalf("count staged rows: %v", err)
	}
	if staged != 0 {
		t.Errorf("%d correction(s) survived a refused submit — the whole answer is one transaction", staged)
	}
	// And the link is unspent, so the contact can answer again rather than
	// having burned their one chance on a server-side fault.
	if _, err := e.store.ResolveConfirmToken(e.ctx, link.Token, FetchByAHuman); err != nil {
		t.Errorf("the link was spent by a refused submit: %v", err)
	}
}

// A field the page does not offer is refused before the link is spent, so a
// malformed client cannot cost somebody their one answer.
func TestAnUnofferedFieldIsRefusedWithoutSpendingTheLink(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	link := issueLink(t, e)

	_, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{
		Corrections: map[string]string{"owner_id": ids.NewV7().String()},
	})
	if _, ok := errors.AsType[*ValidationError](err); !ok {
		t.Fatalf("err = %v, want a validation error on the field", err)
	}
	if _, err := e.store.ResolveConfirmToken(e.ctx, link.Token, FetchByAHuman); err != nil {
		t.Errorf("a refused submit spent the link: %v", err)
	}
}

// A fresh issuance supersedes the last, so a contact who is emailed twice cannot
// answer through the older link.
func TestAFreshLinkRetiresTheOneBeforeIt(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	first := issueLink(t, e)
	second := issueLink(t, e)

	if _, err := e.store.ResolveConfirmToken(e.ctx, first.Token, FetchByAHuman); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("the superseded link still opens: %v", err)
	}
	if _, err := e.store.ResolveConfirmToken(e.ctx, second.Token, FetchByAHuman); err != nil {
		t.Errorf("the fresh link does not open: %v", err)
	}
}

// Two submits racing on one link. The spend takes a row lock, so the loser
// blocks and then finds the row consumed — but that is a claim about isolation
// levels, and a claim about isolation is worth a test rather than an argument.
// Exactly one may win, or the grant is replayable by opening two tabs.
func TestTwoSubmitsRacingOnOneLinkLeaveOneWinner(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)

	answer := ConfirmSubmission{
		MarketingChoice:  string(StateGranted),
		MarketingWording: "News from time to time.",
	}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := e.store.SubmitConfirmation(e.ctx, link.Token, answer)
			results <- err
		}()
	}
	var won int
	for range 2 {
		if err := <-results; err == nil {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("%d of 2 racing submits succeeded, want exactly 1", won)
	}

	var proofRows int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM consent_event ce
		  JOIN consent_purpose cp ON cp.id = ce.purpose_id
		 WHERE ce.contact_id = $1 AND cp.key = $2`,
		e.contact, PurposeMarketingEmail).Scan(&proofRows); err != nil {
		t.Fatalf("count proof rows: %v", err)
	}
	if proofRows != 1 {
		t.Errorf("%d proof rows, want 1 — one link is one answer", proofRows)
	}
}

// A rep archives a contact who is holding a live link. Their next click must
// read as absent like every other dead token, not as a server fault — and the
// link must not be spendable, because a submit that burns the link and then
// refuses costs the subject their one answer for a reason they cannot see.
//
// The archive path does not delete confirm_token (only erasure and the
// retention anonymizer do), so liveness is the resolver's to check.
func TestALinkHeldByAnArchivedSubjectReadsAsAbsent(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	link := issueLink(t, e)
	archiveConsentSubject(t, e.owner, "contact", e.contact.UUID)

	if _, err := e.store.ResolveConfirmToken(e.ctx, link.Token, FetchByAHuman); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("resolve: %v, want not-found — an archived subject's link reads as absent", err)
	}
	if _, err := e.store.SubmitConfirmation(e.ctx, link.Token, ConfirmSubmission{}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("submit: %v, want not-found", err)
	}
	var spent bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT consumed_at IS NOT NULL FROM confirm_token WHERE contact_id = $1`,
		e.contact).Scan(&spent); err != nil {
		t.Fatalf("read the token: %v", err)
	}
	if spent {
		t.Error("a refused submit spent the link, so the subject cannot answer if they are restored")
	}
}

// The mailbox the consent claim rests on is the subject's OWN, and the mint is
// where that is settled: it reads the address rather than taking one. A caller
// that could name the address could name somebody else's, hand out the
// plaintext, and produce a grant that looks defensible against a mailbox the
// subject never held.
func TestAConfirmLinkIsAddressedToTheSubjectsOwnMailbox(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)

	issued, err := e.store.IssueConfirmToken(e.ctx, e.contact, "")
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	want := "subject-" + e.contact.String() + "@example.test"
	if issued.DeliveredTo != want {
		t.Errorf("delivered_to = %q, want the subject's own address %q", issued.DeliveredTo, want)
	}
	var stored string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT delivered_to FROM confirm_token WHERE contact_id = $1`, e.contact).Scan(&stored); err != nil {
		t.Fatalf("read the token row: %v", err)
	}
	if stored != want {
		t.Errorf("the row records %q, want %q — the address IS the evidence", stored, want)
	}
}

// A contact with no live address has no mailbox to prove, so there is nothing a
// link could evidence. Minting one anyway would produce a credential whose whole
// justification is an address nobody holds.
func TestAContactWithNoAddressGetsNoConfirmLink(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)

	_, err := e.store.IssueConfirmToken(e.ctx, e.contact, "")
	if _, ok := errors.AsType[*ValidationError](err); !ok {
		t.Fatalf("err = %v, want a validation error", err)
	}
	var minted int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM confirm_token WHERE contact_id = $1`, e.contact).Scan(&minted); err != nil {
		t.Fatalf("count tokens: %v", err)
	}
	if minted != 0 {
		t.Errorf("%d token(s) minted for a contact with no address", minted)
	}
}

// THE ENDPOINT ANSWERS TWO SHAPES, AND EACH ONE NOW SAYS WHICH IT IS.
//
// A consent link's 200 carries the subscription question; a record link's
// carries the record card. Both always did — what the published contract said
// was that every 200 here is a record card, so the generated client typed the
// subscription body as one and read provenance off three fields.
//
// Driven through the HANDLER rather than the store, because the defect was in
// what went on the wire: confirmCardFor and consentCardFor were each returning
// exactly what they should, and the handler wrote a module type straight to the
// response with no discriminator on it. A store-level test cannot see that.
func TestEachConfirmLinkAnswersInItsOwnShape(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)

	// The env's DOI purpose. A consent link only exists for a purpose that is
	// confirmed by double opt-in — there is nothing for a mailed link to ask
	consentLink, err := e.store.IssueConsentLink(e.ctx, e.contact, e.doiNews, "", "")
	if err != nil {
		t.Fatalf("mint a consent link: %v", err)
	}

	body := getConfirmPage(t, e, consentLink.Token)
	if got := body["kind"]; got != "subscription_confirmation" {
		t.Fatalf("a consent link answered kind %v, want subscription_confirmation", got)
	}
	if body["purpose_key"] == nil {
		t.Error("the subscription answer names no purpose, so the page cannot say what it is asking about")
	}
	// THE DISCLOSURE ASSERTION. The mail said "confirm this subscription", and
	// this body must not carry the record: name, employer, address, phone and
	// the provenance trail are wider than the link described and wider than its
	// own write side allows.
	for _, field := range []string{"full_name", "company", "email", "phone", "provenance"} {
		if _, present := body[field]; present {
			t.Errorf("the subscription answer carries %q — a consent link discloses the record", field)
		}
	}

	// And the record branch still answers its own shape, with the
	// discriminator on it. Without this the union could be satisfied by
	// tagging everything as a subscription.
	recordLink, err := e.store.IssueConfirmToken(e.ctx, e.contact, "")
	if err != nil {
		t.Fatalf("mint a record link: %v", err)
	}
	record := getConfirmPage(t, e, recordLink.Token)
	if got := record["kind"]; got != "record_confirmation" {
		t.Fatalf("a record link answered kind %v, want record_confirmation", got)
	}
	if _, present := record["provenance"]; !present {
		t.Error("the record answer carries no provenance — the Art. 14 disclosure is the point of the page")
	}
}
