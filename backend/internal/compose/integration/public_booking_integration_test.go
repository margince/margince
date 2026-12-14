// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The anonymous booking surface (feedback/14 — B-EP09.14): no session,
// no workspace header — the slug is the resolver. Consent is mandatory
// and validated before any write; the booker is idempotent on email;
// the response discloses nothing beyond the slot; the exclusion
// constraint answers slot_taken; the surface is throttled.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/shared/kernel/capabilitypath"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// publicCall hits the API with NO cookie jar and NO workspace header —
// the anonymous booker's actual shape.
//
//craft:ignore naked-any generic JSON test helper: body and out are each call's own shape
func publicCall(t *testing.T, e *apptest.AppEnv, method, path string, body any, headers map[string]string, out any) int {
	t.Helper()
	status, _ := publicCallWithHeaders(t, e, method, path, body, headers, out)
	return status
}

// publicCallWithHeaders is the one place that knows how an anonymous request is
// shaped. publicCall drops the response headers because almost every caller only
// asks about the status; publictokencache_integration_test.go asks about the
// headers, and that question went unasked for as long as there was no way to
// pose it. One builder, so a change to how these requests are made — a timeout,
// a redirect policy, a header — cannot reach one caller and miss the other.
//
//craft:ignore naked-any generic JSON test helper: body and out are each call's own shape
func publicCallWithHeaders(t *testing.T, e *apptest.AppEnv, method, path string, body any, headers map[string]string, out any) (int, http.Header) {
	t.Helper()
	return publicCallVia(t, e.TS.Client(), e, method, path, body, headers, out)
}

// publicCallVia is publicCallWithHeaders on the caller's own client. A test
// uses it to stand for a second browser with its own cookie jar.
//
//craft:ignore naked-any generic JSON test helper: body and out are each call's own shape
func publicCallVia(t *testing.T, client *http.Client, e *apptest.AppEnv, method, path string, body any, headers map[string]string, out any) (int, http.Header) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.TS.URL+path, reqBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req) //nolint:bodyclose // closed by apptest.CloseBody below; bodyclose only recognises a Close in the same package
	if err != nil {
		t.Fatalf("%s %s: %v", method, capabilitypath.Redact(path), err)
	}
	defer apptest.CloseBody(t, resp)
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: decoding %q: %v", method, capabilitypath.Redact(path), raw, err)
		}
	}
	return resp.StatusCode, resp.Header
}

// bookingSlug reads the bootstrap-seeded page slug through the owner
// connection (booking_page is the non-RLS resolver).
func bookingSlug(t *testing.T, e *apptest.AppEnv) string {
	t.Helper()
	var slug string
	if err := e.Owner.QueryRow(context.Background(), `SELECT slug FROM booking_page`).Scan(&slug); err != nil {
		t.Fatalf("reading the seeded booking page: %v", err)
	}
	return slug
}

// nextMonday anchors the scenario inside a future business day.
func nextMonday() time.Time {
	day := time.Now().UTC().AddDate(0, 0, 1)
	for day.Weekday() != time.Monday {
		day = day.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, time.UTC)
}

// seededTransactionalPurposeID reads the bootstrap-seeded consent
// catalog as the admin session and resolves the transactional purpose
// the booker will consent to.
func seededTransactionalPurposeID(t *testing.T, e *apptest.AppEnv) string {
	t.Helper()
	var purposes struct {
		Data []struct {
			ID  string `json:"id"`
			Key string `json:"key"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/consent-purposes", nil, nil, &purposes); status != http.StatusOK {
		t.Fatalf("purposes → %d", status)
	}
	var purposeID string
	for _, p := range purposes.Data {
		if p.Key == "transactional" {
			purposeID = p.ID
		}
	}
	if purposeID == "" {
		t.Fatal("no seeded transactional purpose")
	}
	return purposeID
}

// assertAnonymousAvailability checks the no-session availability read:
// 200 with free/busy slots only, and an unknown slug reads as absent.
func assertAnonymousAvailability(t *testing.T, e *apptest.AppEnv, base, window string) {
	t.Helper()
	// Anonymous availability: 200, free/busy slots only.
	var avail struct {
		Slots []struct {
			Start time.Time `json:"start"`
			End   time.Time `json:"end"`
		} `json:"slots"`
	}
	if status := publicCall(t, e, "GET", base+"/availability"+window, nil, nil, &avail); status != http.StatusOK {
		t.Fatalf("anonymous availability → %d", status)
	}
	if len(avail.Slots) == 0 {
		t.Fatal("no free slots on an empty Monday")
	}

	// Unknown slug reads as absent.
	if status := publicCall(t, e, "GET", "/v1/public/booking/no-such-slug/availability"+window, nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("unknown slug → %d, want 404", status)
	}
}

// assertBookingRequiresValidConsent checks consent is validated before
// any write: no consent and a bogus purpose are both 422s that leave
// zero contact rows behind.
func assertBookingRequiresValidConsent(t *testing.T, e *apptest.AppEnv, base, purposeID string, monday time.Time) {
	t.Helper()
	// A booking without consent is refused before any write.
	noConsent := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"booker": AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
	}
	if status := publicCall(t, e, "POST", base, noConsent, nil, nil); status != 422 {
		t.Fatalf("booking without consent → %d, want 422", status)
	}
	// A bogus purpose is refused before any write too.
	badPurpose := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"booker": AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": AnyMap{
			"purpose_id": "018f0000-0000-7000-8000-000000000000", "policy_version": "pp-2026-01",
			"wording": "You agree we may contact you about this meeting.",
		},
	}
	if status := publicCall(t, e, "POST", base, badPurpose, nil, nil); status != 422 {
		t.Fatalf("booking with unknown purpose → %d, want 422", status)
	}
	// A grant that cannot say what was shown is refused the same way, and for
	// the same reason it is checked at this door: the contact is created before
	// the consent is recorded, so a refusal further in would leave the row
	// behind. This endpoint is anonymous, which makes that a way to grow the
	// contact table one rejected request at a time.
	// A REAL purpose, so the missing wording is the only thing wrong with this
	// request. With the bogus id above it would be refused by the purpose check
	// and pass whether or not the wording rule exists at all.
	noWording := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": AnyMap{"purpose_id": purposeID, "policy_version": "pp-2026-01"},
	}
	if status := publicCall(t, e, "POST", base, noWording, nil, nil); status != 422 {
		t.Fatalf("booking consent without wording → %d, want 422", status)
	}
	var contacts int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM contact`).Scan(&contacts); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 {
		t.Fatalf("refused bookings left %d contact rows, want 0", contacts)
	}
}

// bookHappyPathSlot books the first slot (201 with the slot and NOTHING
// else disclosed) plus a second slot under a case-folded email,
// asserting the booker lands as ONE contact. Returns the first booking
// body so the taken slot can be re-posted.
func bookHappyPathSlot(t *testing.T, e *apptest.AppEnv, base string, monday time.Time, consent AnyMap) AnyMap {
	t.Helper()
	// The happy path: 201 with the slot and NOTHING else.
	booking := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"subject": "Intro call",
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": consent,
	}
	var confirmation map[string]any
	if status := publicCall(t, e, "POST", base, booking, nil, &confirmation); status != http.StatusCreated {
		t.Fatalf("booking → %d %v", status, confirmation)
	}
	// NAMED, not counted. The rule is that this anonymous answer discloses
	// nothing ABOUT THE RECORD — no contact id, no existing contact, no history
	// — and a field count enforced that only by accident: it also refused
	// facts about the caller's own request, which disclose nothing at all. The
	// booking and marketing outcomes are two such facts, and the booker needs
	// the second, because a ticked box whose question could not be asked leaves
	// them waiting for a mail that is not coming.
	allowed := map[string]bool{"start": true, "end": true, "booking": true, "marketing": true, "invitation": true}
	for key := range confirmation {
		if !allowed[key] {
			t.Fatalf("confirmation discloses %q, which is not the slot or the outcome of this "+
				"request: %v", key, confirmation)
		}
	}
	if confirmation["start"] == nil || confirmation["end"] == nil {
		t.Fatalf("confirmation does not name the slot it booked: %v", confirmation)
	}

	// The booker exists once; a second booking re-uses the contact.
	second := AnyMap{
		"start": monday.Add(3 * time.Hour), "end": monday.Add(3*time.Hour + 30*time.Minute),
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "ANNA@visitor.example"},
		"consent": consent,
	}
	if status := publicCall(t, e, "POST", base, second, nil, nil); status != http.StatusCreated {
		t.Fatalf("second booking → %d", status)
	}
	var contacts int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM contact`).Scan(&contacts); err != nil {
		t.Fatal(err)
	}
	if contacts != 1 {
		t.Fatalf("idempotent-on-email booker landed as %d contacts, want 1", contacts)
	}
	return booking
}

// assertBookingProofAndProvenance checks the consent proof carries the
// passthrough verbatim under the system principal, and the meeting's
// provenance is the public surface — never "manual".
func assertBookingProofAndProvenance(t *testing.T, e *apptest.AppEnv) {
	t.Helper()
	// The consent proof carries the passthrough verbatim, attributed to
	// the system principal; the audit stream owns the whole capture.
	var policyVersion, policyText, source, actorType string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT policy_version, policy_text, source,
		       (SELECT actor_type FROM audit_log WHERE action = 'consent_grant' LIMIT 1)
		FROM consent_event LIMIT 1`).Scan(&policyVersion, &policyText, &source, &actorType); err != nil {
		t.Fatal(err)
	}
	if policyVersion != "pp-2026-01" || policyText != "You agree we may contact you about this meeting." ||
		source != "public_booking" || actorType != "system" {
		t.Fatalf("consent proof lost the passthrough: version=%q text=%q source=%q actor=%q",
			policyVersion, policyText, source, actorType)
	}

	// The meeting's provenance is the public surface, never "manual".
	var activitySource string
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT source || '/' || coalesce(source_system, '') FROM activity WHERE kind = 'meeting' LIMIT 1`).Scan(&activitySource); err != nil {
		t.Fatal(err)
	}
	if activitySource != "webform/public_booking" {
		t.Fatalf("public booking captured as source=%q — a stranger's submission must not read as hand-entered", activitySource)
	}

	// The host is on the meeting as a user, which a Gemini notes mail's match requires.
	var hostRows int
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT count(*) FROM activity_participant p JOIN activity a ON a.id = p.activity_id
		 WHERE a.kind = 'meeting' AND p.role = 'organizer' AND p.user_id IS NOT NULL`).Scan(&hostRows); err != nil {
		t.Fatal(err)
	}
	if hostRows == 0 {
		t.Fatal("a public booking names no host as an organizer participant with a user id")
	}
}

// assertWithdrawalStandsAgainstBooking covers the consent-hijack guard:
// a withdrawal on record STANDS — an anonymous booking naming the same
// email may proceed but cannot flip the state back to granted.
func assertWithdrawalStandsAgainstBooking(t *testing.T, e *apptest.AppEnv, base string, monday time.Time, purposeID string, consent AnyMap) {
	t.Helper()
	var annaID string
	if err := e.Owner.QueryRow(context.Background(), `SELECT id FROM contact`).Scan(&annaID); err != nil {
		t.Fatal(err)
	}
	if status := e.Call(t, "POST", "/v1/contacts/"+annaID+"/consent", AnyMap{
		"purpose_id": purposeID, "new_state": "withdrawn",
	}, nil, nil); status != http.StatusOK {
		t.Fatalf("withdraw → %d", status)
	}
	fourth := AnyMap{
		"start": monday.Add(7 * time.Hour), "end": monday.Add(7*time.Hour + 30*time.Minute),
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": consent,
	}
	if status := publicCall(t, e, "POST", base, fourth, nil, nil); status != http.StatusCreated {
		t.Fatalf("booking after withdrawal → %d (the booking may proceed; the consent flip may not)", status)
	}
	var stateAfter string
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT state FROM contact_consent WHERE contact_id = $1 AND purpose_id = $2`,
		annaID, purposeID).Scan(&stateAfter); err != nil {
		t.Fatal(err)
	}
	if stateAfter != "withdrawn" {
		t.Fatalf("anonymous booking flipped a withdrawal to %q — consent hijack", stateAfter)
	}
}

func assertPublicBookingRecovery(t *testing.T, e *apptest.AppEnv, base string, monday time.Time, consent AnyMap) {
	t.Helper()
	headers := map[string]string{"Idempotency-Key": "fa87b092-7bc7-497a-907f-8623f797cfac"}
	body := AnyMap{
		"start": monday.Add(5 * time.Hour), "end": monday.Add(330 * time.Minute),
		"booker": AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"}, "consent": consent,
	}
	var first, retry struct {
		Invitation struct {
			ID    string `json:"id"`
			Token string `json:"management_token"`
		} `json:"invitation"`
	}
	if status := publicCall(t, e, "POST", base, body, headers, &first); status != http.StatusCreated {
		t.Fatalf("keyed booking: %d", status)
	}
	if status := publicCall(t, e, "POST", base, body, headers, &retry); status != http.StatusCreated {
		t.Fatalf("booking recovery: %d", status)
	}
	if first.Invitation.ID == "" || first.Invitation.Token == "" || first != retry {
		t.Fatal("retry must recover the same invitation and management capability")
	}
	body["subject"] = "Different request"
	if status := publicCall(t, e, "POST", base, body, headers, nil); status != http.StatusConflict {
		t.Fatalf("changed request reuses capability: %d", status)
	}
	var meetings int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM activity WHERE kind = 'meeting'`).Scan(&meetings); err != nil {
		t.Fatal(err)
	}
	if meetings != 4 {
		t.Fatalf("%d meetings, want 4 without a duplicate", meetings)
	}
}

func TestPublicBookingEndToEnd(t *testing.T) {
	t.Parallel()
	e := setupBookingApp(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	slug := bookingSlug(t, e)
	monday := nextMonday()
	purposeID := seededTransactionalPurposeID(t, e)

	base := "/v1/public/booking/" + slug
	window := fmt.Sprintf("?from=%s&to=%s", monday.Format(time.RFC3339), monday.Add(8*time.Hour).Format(time.RFC3339))

	assertAnonymousAvailability(t, e, base, window)
	assertBookingRequiresValidConsent(t, e, base, purposeID, monday)

	consent := AnyMap{"purpose_id": purposeID, "policy_version": "pp-2026-01", "wording": "You agree we may contact you about this meeting."}
	booking := bookHappyPathSlot(t, e, base, monday, consent)
	assertBookingProofAndProvenance(t, e)
	assertWithdrawalStandsAgainstBooking(t, e, base, monday, purposeID, consent)

	// The taken slot answers slot_taken.
	var problem struct {
		Code string `json:"code"`
	}
	if status := publicCall(t, e, "POST", base, booking, nil, &problem); status != http.StatusConflict || problem.Code != "slot_taken" {
		t.Fatalf("double-book → %d %q, want 409 slot_taken", status, problem.Code)
	}

	assertPublicBookingRecovery(t, e, base, monday, consent)
}

// The anonymous surface is throttled per slug: a flood of booking posts
// meets 429 long before it meets the calendar.
func TestPublicBookingRateLimited(t *testing.T) {
	t.Parallel()
	e := setupBookingApp(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	slug := bookingSlug(t, e)

	last := 0
	for range 21 {
		last = publicCall(t, e, "POST", "/v1/public/booking/"+slug, AnyMap{}, nil, nil)
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("21st burst booking → %d, want 429", last)
	}
}

// The anonymous page names no purpose, and the door answers with its own.
//
// This is the shape the published page actually posts, and the reason it is a
// scenario of its own rather than a variant above: every other case here reads
// the installation's real purpose id from `GET /v1/consent-purposes` first,
// which is an admin read. A page served to a stranger cannot make it, there is
// no anonymous read of the catalog, and purpose ids are per-installation uuids
// minted at seed time — so a page that names one is naming a value nobody gave
// it. Supplying the id on the booker's behalf is a test standing in for
// production, and it passed while no installation's booking page worked at all.
//
// What is asserted is not just the 201: the grant must land on the
// TRANSACTIONAL purpose. A door that resolved to whichever purpose came first
// would answer 201 too, having written a stranger a grant under a marketing
// lane they never saw.
func TestAnAnonymousBookingNamesNoPurposeAndStillGrantsTheLane(t *testing.T) {
	t.Parallel()
	e := setupBookingApp(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	base := "/v1/public/booking/" + bookingSlug(t, e)
	monday := nextMonday()

	booking := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"subject": "Intro call",
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": AnyMap{
			"policy_version": "pp-2026-01",
			"wording":        "You agree we may contact you about this meeting.",
		},
	}
	if status := publicCall(t, e, "POST", base, booking, nil, nil); status != http.StatusCreated {
		t.Fatalf("a booking naming no purpose → %d, want 201 — the published page cannot name one", status)
	}

	var key, state string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT p.key, c.state
		FROM contact_consent c JOIN consent_purpose p ON p.id = c.purpose_id`).Scan(&key, &state); err != nil {
		t.Fatalf("reading the grant the booking recorded: %v", err)
	}
	if key != "transactional" || state != "granted" {
		t.Fatalf("the booking granted %q=%q, want transactional=granted", key, state)
	}
}

// A booking from a sending system's address names no contact. The form gets
// the refusal on its own field, and nothing is written: no contact, no
// meeting, no consent grant.
func TestAPublicBookingFromASendingSystemsAddressIsRefusedOnTheBookerEmail(t *testing.T) {
	t.Parallel()
	e := setupBookingApp(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	base := "/v1/public/booking/" + bookingSlug(t, e)
	monday := nextMonday()
	before := bookingRows(t, e)

	booking := AnyMap{
		"start": monday.Add(1 * time.Hour), "end": monday.Add(90 * time.Minute),
		"booker":  AnyMap{"name": "Calendar", "email": "calendar-notification@visitor.example"},
		"consent": AnyMap{"policy_version": "pp-2026-01", "wording": "You agree we may contact you about this meeting."},
	}
	var problem struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
				Code  string `json:"code"`
			} `json:"errors"`
		} `json:"details"`
	}
	if status := publicCall(t, e, "POST", base, booking, nil, &problem); status != http.StatusUnprocessableEntity {
		t.Fatalf("booking → %d %+v, want 422", status, problem)
	}
	if faults := problem.Details.Errors; len(faults) != 1 || faults[0].Field != "booker.email" || faults[0].Code != "email_names_no_one" {
		t.Errorf("problem = %+v, want the fault on booker.email", problem)
	}
	if written := bookingRows(t, e); written != before {
		t.Errorf("contact, meeting and consent rows went from %d to %d on a refused booking", before, written)
	}
}

func bookingRows(t *testing.T, e *apptest.AppEnv) int {
	t.Helper()
	var written int
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM contact) + (SELECT count(*) FROM activity) + (SELECT count(*) FROM contact_consent)`).Scan(&written); err != nil {
		t.Fatal(err)
	}
	return written
}

// A public booking proves only that the booker knows an address. It settles
// none of the requests that address sent.
func TestAnUnverifiedBookingUnderTheBuyersAddressSettlesNoRequest(t *testing.T) {
	t.Parallel()
	e := setupBookingApp(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	base := "/v1/public/booking/" + bookingSlug(t, e)
	monday := nextMonday()
	consent := AnyMap{"policy_version": "2026-01", "wording": "Contact me about this meeting."}
	book := func(offset time.Duration) {
		t.Helper()
		start := monday.Add(offset)
		body := AnyMap{
			"start": start, "end": start.Add(30 * time.Minute), "subject": "Intro",
			"booker": AnyMap{"name": "Buyer", "email": "buyer@visitor.example"}, "consent": consent,
		}
		if status := publicCall(t, e, "POST", base, body, nil, nil); status != http.StatusCreated {
			t.Fatalf("booking → %d", status)
		}
	}
	book(time.Hour)
	var contact ids.UUID
	if err := e.Owner.QueryRow(context.Background(), `SELECT id FROM contact LIMIT 1`).Scan(&contact); err != nil {
		t.Fatal(err)
	}
	request := SeedIDRow(t, e.Owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction, counterparty_email)
		VALUES ($1, 'email', 'Call me', now() - interval '1 hour', 'manual', 'human:x', 'inbound', 'buyer@visitor.example')`)
	LinkActivity(t, e.Owner, request, "contact", contact)
	book(3 * time.Hour)
	var settled int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM activity_request_settlement WHERE request_activity_id = $1`, request).Scan(&settled); err != nil {
		t.Fatal(err)
	}
	if settled != 0 {
		t.Fatalf("an unverified booking settled the request it did not prove: %d rows", settled)
	}
}
