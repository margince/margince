// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The authenticated booking's consent passthrough (features/07 §5c): a
// CaptureConsent block on POST /v1/bookings records the subject's grant
// with its proof BEFORE the slot commits, on the same seam the anonymous
// page rides. Without the block the booking stays a plain meeting; an
// unrecordable consent (unknown purpose, missing policy version, no
// linked contact) refuses BEFORE any write, leaving the slot free.

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/messagingrules"
)

// bookingAt shapes one /v1/bookings body for a slot,
// linked to the contact; extra fields merge over the base.
func bookingAt(start time.Time, contactID string, extra AnyMap) AnyMap {
	body := AnyMap{
		"start":   start,
		"end":     start.Add(30 * time.Minute),
		"subject": "Consented discovery call",
		"links":   []AnyMap{{"entity_type": "contact", "entity_id": contactID}},
	}
	maps.Copy(body, extra)
	return body
}

func TestBookingConsentPassthrough(t *testing.T) {
	t.Parallel()
	e := apptest.SetupBookingApp(t)
	purposeID := seededTransactionalPurposeID(t, e)

	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{
		"source": "manual", "full_name": "Carla Consenting",
		"emails": []AnyMap{{"email": "carla@corp.example", "email_type": "work", "is_primary": true}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact → %d", status)
	}

	tuesday := apptest.NextBookableMorning(t)
	consent := AnyMap{
		"purpose_id":     purposeID,
		"policy_version": "pp-2026-01",
		"wording":        "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy",
	}

	assertConsentRefusalsLeaveNothingBehind(t, e, contact.ID, tuesday, purposeID)
	assertConsentlessBookingStaysPlain(t, e, contact.ID, tuesday)
	assertConsentedBookingLandsGrantWithProof(t, e, contact.ID, tuesday, purposeID, consent)
}

// assertConsentRefusalsLeaveNothingBehind drives every unrecordable
// consent shape and proves each refused before a single write: no
// meeting, no consent state, and the slot still free.
func assertConsentRefusalsLeaveNothingBehind(t *testing.T, e *apptest.AppEnv, contactID string, tuesday time.Time, purposeID string) {
	t.Helper()
	slot := tuesday // 10:00 — reused by every refusal, then proven free

	// An unknown purpose cannot be recorded.
	unknownPurpose := bookingAt(slot, contactID, AnyMap{
		"consent": AnyMap{
			"purpose_id": ids.NewV7().String(), "policy_version": "pp-2026-01",
			"wording": "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy",
		},
	})
	if status := e.Call(t, "POST", "/v1/bookings", unknownPurpose, nil, nil); status != 422 {
		t.Fatalf("booking with an unknown consent purpose → %d, want 422", status)
	}

	// The wording version shown to the subject is the proof's anchor.
	noPolicy := bookingAt(slot, contactID, AnyMap{
		"consent": AnyMap{"purpose_id": purposeID},
	})
	if status := e.Call(t, "POST", "/v1/bookings", noPolicy, nil, nil); status != 422 {
		t.Fatalf("booking consent without policy_version → %d, want 422", status)
	}

	// And the wording itself. Refused HERE rather than at the consent writer,
	// because this door creates the contact before it records the grant: a
	// refusal further in would leave that row behind, and this door is
	// anonymous.
	noWording := bookingAt(slot, contactID, AnyMap{
		"consent": AnyMap{"purpose_id": purposeID, "policy_version": "pp-2026-01"},
	})
	if status := e.Call(t, "POST", "/v1/bookings", noWording, nil, nil); status != 422 {
		t.Fatalf("booking consent without wording → %d, want 422", status)
	}

	// Consent is contact-keyed: no linked contact, nothing to attach to.
	subjectless := bookingAt(slot, contactID, AnyMap{
		"links": []AnyMap{},
		"consent": AnyMap{
			"purpose_id": purposeID, "policy_version": "pp-2026-01",
			"wording": "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy",
		},
	})
	if status := e.Call(t, "POST", "/v1/bookings", subjectless, nil, nil); status != 422 {
		t.Fatalf("booking consent without a linked contact → %d, want 422", status)
	}

	var meetings, consents int
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM activity WHERE kind = 'meeting'),
		       (SELECT count(*) FROM contact_consent)`).Scan(&meetings, &consents); err != nil {
		t.Fatal(err)
	}
	if meetings != 0 || consents != 0 {
		t.Fatalf("refused consents left %d meetings and %d consent rows, want none", meetings, consents)
	}

	// The refused slot was never taken: booking it now succeeds.
	if status := e.Call(t, "POST", "/v1/bookings", bookingAt(slot, contactID, nil), nil, nil); status != http.StatusCreated {
		t.Fatalf("re-booking the slot a refused consent named → %d, want 201 (the refusal must not consume it)", status)
	}
}

// assertConsentlessBookingStaysPlain books without a consent block and
// proves the meeting lands with zero consent side effects.
func assertConsentlessBookingStaysPlain(t *testing.T, e *apptest.AppEnv, contactID string, tuesday time.Time) {
	t.Helper()
	var booked struct {
		Kind string `json:"kind"`
	}
	if status := e.Call(t, "POST", "/v1/bookings", bookingAt(tuesday.Add(time.Hour), contactID, nil), nil, &booked); status != http.StatusCreated || booked.Kind != "meeting" {
		t.Fatalf("consentless booking → %d %+v, want a plain 201 meeting", status, booked)
	}
	var consents int
	if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM contact_consent`).Scan(&consents); err != nil {
		t.Fatal(err)
	}
	if consents != 0 {
		t.Fatalf("a consentless booking minted %d consent rows, want 0", consents)
	}
}

// assertConsentedBookingLandsGrantWithProof books with the consent block
// and proves both facts of the seam: the meeting on the timeline AND the
// contact_consent grant carrying the passthrough proof verbatim.
func assertConsentedBookingLandsGrantWithProof(t *testing.T, e *apptest.AppEnv, contactID string, tuesday time.Time, purposeID string, consent AnyMap) {
	t.Helper()
	if status := e.Call(t, "POST", "/v1/bookings",
		bookingAt(tuesday.Add(2*time.Hour), contactID, AnyMap{"consent": consent}), nil, nil); status != http.StatusCreated {
		t.Fatalf("consented booking → %d", status)
	}

	var state string
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT state FROM contact_consent WHERE contact_id = $1 AND purpose_id = $2`,
		contactID, purposeID).Scan(&state); err != nil {
		t.Fatalf("reading the consent state the booking recorded: %v", err)
	}
	if state != "granted" {
		t.Fatalf("consent state = %q, want granted", state)
	}
	var policyVersion, policyText string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT policy_version, policy_text FROM consent_event
		WHERE contact_id = $1 AND purpose_id = $2`,
		contactID, purposeID).Scan(&policyVersion, &policyText); err != nil {
		t.Fatalf("reading the proof event: %v", err)
	}
	if policyVersion != "pp-2026-01" || policyText != "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy" {
		t.Fatalf("proof event lost the passthrough: version=%q text=%q", policyVersion, policyText)
	}
}

// THE SAME RULE ON THE OTHER DOOR. A rep's booking carries the same optional
// newsletter tick, through the same adapter, and a question that may not be
// asked must not cost this meeting either.
//
// The contact has withdrawn the purpose, so the mint refuses — rightly: nobody
// but the subject restarts a conversation the subject ended. What must not
// follow is a 422 that takes the booking with it. The authenticated response is
// the booked activity itself and carries no marketing field, so the facts to
// hold are the ones the database can state: the meeting landed, no confirmation
// token was minted, and the withdrawal is exactly where it was.
func TestARepsBookingSurvivesANewsletterTickForAWithdrawnContact(t *testing.T) {
	t.Parallel()
	e := apptest.SetupBookingApp(t)
	transactional := seededTransactionalPurposeID(t, e)
	marketing := seededMarketingPurposeID(t, e)

	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{
		"source":    "manual",
		"full_name": "Wilma Withdrawn",
		"emails":    []AnyMap{{"email": "wilma@corp.example", "email_type": "work", "is_primary": true}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact → %d", status)
	}
	if status := e.Call(t, "POST", "/v1/contacts/"+contact.ID+"/consent",
		AnyMap{"purpose_id": marketing, "new_state": "withdrawn"}, nil, nil); status != http.StatusOK {
		t.Fatalf("withdrawing the purpose → %d", status)
	}

	tuesday := apptest.NextBookableMorning(t)
	if status := e.Call(t, "POST", "/v1/bookings", bookingAt(tuesday.Add(3*time.Hour), contact.ID, AnyMap{
		"consent": AnyMap{
			"purpose_id": transactional, "policy_version": "pp-2026-01",
			"wording": "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy",
			"marketing": AnyMap{
				"purpose_id": marketing, "policy_version": "mk-2026-01",
				"wording": "Send me your newsletter.",
			},
		},
	}), nil, nil); status != http.StatusCreated {
		t.Fatalf("a rep's booking with a tick for a withdrawn contact → %d, want 201", status)
	}

	var meetings, tokens int
	var state string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM activity WHERE kind = 'meeting'),
		       (SELECT count(*) FROM confirm_token WHERE contact_id = $1 AND purpose_id = $2),
		       (SELECT state FROM contact_consent WHERE contact_id = $1 AND purpose_id = $2)`,
		contact.ID, marketing).Scan(&meetings, &tokens, &state); err != nil {
		t.Fatal(err)
	}
	if meetings != 1 {
		t.Errorf("%d meeting(s) booked, want 1 — the rep's booking died with a question that was "+
			"never going to be asked", meetings)
	}
	if tokens != 0 {
		t.Errorf("%d confirmation token(s) minted for a withdrawn contact, want 0", tokens)
	}
	if state != "withdrawn" {
		t.Errorf("the marketing purpose reads %q after the booking, want withdrawn", state)
	}
}

// requestFirstCountry is a code no pack claims, under the rule that a consent
// mail answers the contact's own request.
const requestFirstCountry = "xr"

var registerRequestFirstCountry sync.Once

// TestARepsBookingCannotAskForConsentNobodyRequested. A signed-in user's booking
// is that user asking, so under that rule its newsletter tick mints no link. As
// with every other refused question, the meeting is still booked.
func TestARepsBookingCannotAskForConsentNobodyRequested(t *testing.T) {
	t.Parallel()
	registerRequestFirstCountry.Do(func() {
		messagingrules.Register(messagingrules.Rules{
			Jurisdiction: requestFirstCountry, Version: 1, ConsentConfirmationNeedsRequest: true,
		})
	})
	e := apptest.SetupBookingApp(t)
	transactional := seededTransactionalPurposeID(t, e)
	marketing := seededMarketingPurposeID(t, e)
	var contact struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{
		"source": "manual", "full_name": "Nina Never Asked",
		"emails": []AnyMap{{"email": "nina@corp.example", "email_type": "work", "is_primary": true}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact → %d", status)
	}
	if _, err := e.Owner.Exec(context.Background(),
		`UPDATE contact SET address_country = upper($2) WHERE id = $1`, contact.ID, requestFirstCountry); err != nil {
		t.Fatalf("placing the contact: %v", err)
	}

	tuesday := apptest.NextBookableMorning(t)
	if status := e.Call(t, "POST", "/v1/bookings", bookingAt(tuesday.Add(3*time.Hour), contact.ID, AnyMap{
		"consent": AnyMap{
			"purpose_id": transactional, "policy_version": "pp-2026-01",
			"wording": "You agree we may contact you about this meeting.\nPrivacy information: https://example.test/privacy",
			"marketing": AnyMap{
				"purpose_id": marketing, "policy_version": "mk-2026-01",
				"wording": "Send me your newsletter.",
			},
		},
	}), nil, nil); status != http.StatusCreated {
		t.Fatalf("a rep's booking with a tick for a contact who never asked → %d, want 201", status)
	}
	var meetings, tokens, outbound int
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM activity WHERE kind = 'meeting'),
		       (SELECT count(*) FROM confirm_token WHERE contact_id = $1 AND purpose_id = $2),
		       (SELECT count(*) FROM comms_outbound WHERE sender_kind = 'controller')`,
		contact.ID, marketing).Scan(&meetings, &tokens, &outbound); err != nil {
		t.Fatal(err)
	}
	if meetings != 1 {
		t.Errorf("%d meeting(s) booked, want 1: a refused question must not cost the meeting", meetings)
	}
	if tokens != 0 || outbound != 0 {
		t.Errorf("%d token(s) and %d controller mail(s) for a contact who never asked, want none", tokens, outbound)
	}
}
