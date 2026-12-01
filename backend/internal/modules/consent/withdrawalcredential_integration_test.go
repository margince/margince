// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

// A withdrawal link outlives the mail that carried it.
//
// The defect these cover: preference_token is one credential doing two jobs —
// it opens the preference centre, which reads and grants, and it is also what
// the RFC 8058 one-click POST carries. It slides 30 days and is revoked on
// every rotation, so pressing unsubscribe on a two-year-old newsletter answers
// "this link is no longer valid" and the only remaining way to stop the mail is
// to ask a human. That is the friction one-click unsubscribe exists to remove.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mintWithdrawal mints a credential the way a send path will, returning the
// token that goes in the mail.
func mintWithdrawal(t *testing.T, e *channelConsentEnv, in WithdrawalMintInput) string {
	t.Helper()
	var token string
	err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		var err error
		token, err = e.store.EnsureWithdrawalCredentialTx(e.ctx, tx, in)
		return err
	})
	if err != nil {
		t.Fatalf("minting the withdrawal credential: %v", err)
	}
	return token
}

// pressCtx is the edge a mailed link is actually pressed on: the system
// principal compose binds to the public preferences routes, not a seat.
//
// The press is unauthenticated — possession of the link is the authority — and
// a seat's context would answer a question production never asks: a fixture
// holding grants no presser has can pass a press that a real one could not, and
// the direction that hides is the one this file exists to catch.
func pressCtx(e *channelConsentEnv) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:public_preferences",
	})
}

// TestAWithdrawalLinkSurvivesTheReadTokensRotation is the whole slice in one
// test: the preference token rotates and dies, and the withdrawal link written
// into the same mail still withdraws.
func TestAWithdrawalLinkSurvivesTheReadTokensRotation(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedMarketingPurpose(t, e)
	seedSubjectAddress(t, e)
	address := "subject-" + e.contact.String() + "@example.test"

	token := mintWithdrawal(t, e, WithdrawalMintInput{
		Address:   address,
		ContactID: e.contact,
		Scope:     WithdrawalScopeAllMarketing,
	})
	if token == "" {
		t.Fatal("the first mint returned no token, so no link could be written into the mail")
	}

	// Every preference token this contact holds rotates and is revoked, which is
	// what happens on the next send today.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE preference_token SET revoked_at = now(), revoked_reason = 'rotated'
		  WHERE contact_id = $1`, e.contact); err != nil {
		t.Fatalf("rotating the preference tokens: %v", err)
	}

	ref, err := e.store.ResolveWithdrawalToken(e.ctx, token)
	if err != nil {
		t.Fatalf("the withdrawal link stopped working when the READ token rotated: %v", err)
	}
	if ref.Address != address {
		t.Errorf("the link speaks for %q, want the address the mail went to (%q)", ref.Address, address)
	}
	if ref.Scope != WithdrawalScopeAllMarketing {
		t.Errorf("scope is %q, want %q", ref.Scope, WithdrawalScopeAllMarketing)
	}
}

// EVERY MESSAGE A RECIPIENT HOLDS CARRIES A LINK THAT WORKS.
//
// This took three attempts and the first two were both wrong. A unique index
// over the live rows, reusing the existing credential, cannot work: the table
// holds a hash, so there is no token to reuse, and the mint returned nothing —
// which the send path reads as "no unsubscribe surface" and ships no header.
// Superseding the old credential and minting fresh fixed that and broke
// something worse: it killed the link in the message the recipient already
// had, which is the older mail they are most likely to press.
//
// So every send mints its own and the old ones keep working.
func TestAnOlderMessagesLinkKeepsWorkingAfterANewerSend(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	address := "subject-" + e.contact.String() + "@example.test"
	in := WithdrawalMintInput{Address: address, ContactID: e.contact, Scope: WithdrawalScopeAllMarketing}

	first := mintWithdrawal(t, e, in)
	second := mintWithdrawal(t, e, in)

	if first == "" || second == "" {
		t.Fatal("a send got no token, so its message carries no List-Unsubscribe header")
	}
	if first == second {
		t.Fatal("two sends carried the same token, which the hash makes impossible to do " +
			"honestly — the mint can only have read it back from somewhere")
	}
	// THE OLD ONE IS THE POINT. A contact pressing unsubscribe in last month's
	// newsletter is the case this whole table exists for.
	if _, err := e.store.ResolveWithdrawalToken(e.ctx, first); err != nil {
		t.Errorf("the earlier message's link stopped working when a newer send went out: %v — "+
			"that is the expiring-link defect this table replaced", err)
	}
	if _, err := e.store.ResolveWithdrawalToken(e.ctx, second); err != nil {
		t.Errorf("the newest link does not work: %v", err)
	}
}

// A LEAD GETS A WORKING OPT-OUT. preference_token.contact_id is NOT NULL, so a
// lead-only recipient gets no unsubscribe surface at all today: the send simply
// carries no header.
func TestALeadOnlyRecipientGetsAWorkingOptOut(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	var leadID ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`INSERT INTO lead (full_name, email, source, captured_by)
		 VALUES ('Lead Recipient', $1, 'test', 'human:x') RETURNING id`,
		"lead-optout@example.test").Scan(&leadID); err != nil {
		t.Fatalf("seeding the lead: %v", err)
	}

	token := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: "lead-optout@example.test",
		LeadID:  ids.From[ids.LeadKind](leadID),
		Scope:   WithdrawalScopeAllMarketing,
	})
	if token == "" {
		t.Fatal("a lead recipient got no withdrawal link, so their mail carries no working opt-out")
	}
	ref, err := e.store.ResolveWithdrawalToken(e.ctx, token)
	if err != nil {
		t.Fatalf("the lead's opt-out link does not resolve: %v", err)
	}
	if ref.LeadID.UUID != leadID {
		t.Errorf("the link speaks for lead %s, want %s", ref.LeadID, leadID)
	}
	if !ref.ContactID.IsZero() {
		t.Error("the link names a contact, but no contact holds this address")
	}
	var used bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT last_used_at IS NOT NULL FROM withdrawal_credential WHERE id = $1`, ref.CredentialID).Scan(&used); err != nil {
		t.Fatalf("read the link's last use: %v", err)
	}
	if !used {
		t.Error("the link resolved, but its row records no use for the subject's access export")
	}
}

// AN OLD LINK STILL WITHDRAWS. Every link already in a mailbox carries a
// preference token, so refusing them would ship the fix with every existing
// withdrawal link still broken.
func TestAnExpiredPreferenceTokenStillWithdraws(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	var legacy string
	if err := e.owner.QueryRow(context.Background(),
		`INSERT INTO preference_token (contact_id, token, created_at, expires_at, revoked_at, revoked_reason)
		 VALUES ($1, 'pref_legacy_expired', now() - interval '500 days',
		         now() - interval '400 days', now() - interval '300 days', 'rotated')
		 RETURNING token`, e.contact).Scan(&legacy); err != nil {
		t.Fatalf("seeding the legacy token: %v", err)
	}

	ref, err := e.store.ResolveWithdrawalToken(e.ctx, legacy)
	if err != nil {
		t.Fatalf("an expired, rotated preference token no longer withdraws: %v — "+
			"every link already in a mailbox carries one of these", err)
	}
	if !ref.Legacy {
		t.Error("the ref does not say it came from a legacy token, so a caller cannot tell it apart")
	}
	// It carries WITHDRAWAL authority and nothing more.
	if ref.Scope != WithdrawalScopeAllMarketing {
		t.Errorf("a legacy link resolved to scope %q, want all_marketing — a preference token names "+
			"no subscription, so no narrower reading is honest", ref.Scope)
	}
}

// THE THREE REASONS THAT ARE NOT ROTATIONS. Honouring any of them would let a
// link act for a subject who is gone, or for a holder who is not the recipient.
func TestATokenRevokedForErasureOrCompromiseNeverWithdrawsAgain(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	for _, reason := range []string{"erasure", "compromise", "merged_predecessor"} {
		t.Run(reason, func(t *testing.T) {
			token := "pref_dead_" + reason
			if _, err := e.owner.Exec(context.Background(),
				`INSERT INTO preference_token (contact_id, token, expires_at, revoked_at, revoked_reason)
				 VALUES ($1, $2, now() + interval '30 days', now(), $3)`,
				e.contact, token, reason); err != nil {
				t.Fatalf("seeding the revoked token: %v", err)
			}
			// Unexpired on purpose: the refusal must come from the REASON, not
			// from the clock, or the test proves only that expiry works.
			if _, err := e.store.ResolveWithdrawalToken(e.ctx, token); err == nil {
				t.Fatalf("a token revoked for %s still withdraws", reason)
			}
		})
	}
}

// Unknown, revoked and expired answer alike, so the surface is not an oracle
// for which of the three a probe found.
func TestAnUnknownWithdrawalTokenIsIndistinguishableFromARevokedOne(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	address := "subject-" + e.contact.String() + "@example.test"
	live := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: address, ContactID: e.contact, Scope: WithdrawalScopeAllMarketing,
	})
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		return e.store.RevokeSubjectCredentialsTx(e.ctx, tx, e.contact, WithdrawalRevokedErasure)
	}); err != nil {
		t.Fatalf("revoking: %v", err)
	}

	_, revokedErr := e.store.ResolveWithdrawalToken(e.ctx, live)
	_, unknownErr := e.store.ResolveWithdrawalToken(e.ctx, "wd_nothing_here_at_all")
	if revokedErr == nil {
		t.Fatal("a revoked credential still resolves")
	}
	if unknownErr == nil {
		t.Fatal("an unknown credential resolves")
	}
	if revokedErr.Error() != unknownErr.Error() {
		t.Errorf("revoked answers %q and unknown answers %q — the difference tells a prober "+
			"that the address had a subscription", revokedErr, unknownErr)
	}
	if !errors.Is(revokedErr, apperrors.ErrNotFound) {
		t.Errorf("a revoked credential answers %v, want ErrNotFound", revokedErr)
	}
}

// THE SEND PATH mints the credential the mail's List-Unsubscribe header
// carries, and it reaches a lead — which the preference token cannot.
func TestTheSendPathMintsAWorkingLinkForALeadOnlyAddress(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO lead (full_name, email, source, captured_by)
		 VALUES ('Header Lead', $1, 'test', 'human:x')`,
		"header-lead@example.test"); err != nil {
		t.Fatalf("seeding the lead: %v", err)
	}

	token, purpose, ok, err := e.store.WithdrawalTokenForEmail(e.ctx, "header-lead@example.test", "")
	if err != nil {
		t.Fatalf("minting for the send path: %v", err)
	}
	if purpose != "" {
		t.Errorf("a purpose-free send's link names %q, want no purpose", purpose)
	}
	if !ok || token == "" {
		t.Fatal("a lead-only recipient got no unsubscribe token, so their marketing mail " +
			"goes out with no List-Unsubscribe header at all")
	}
	ref, err := e.store.ResolveWithdrawalToken(e.ctx, token)
	if err != nil {
		t.Fatalf("the header's link does not resolve: %v", err)
	}
	if ref.LeadID.IsZero() {
		t.Error("the credential names no lead, so nothing connects the press to the record")
	}
	if stopped, err := e.store.StopForCredential(pressCtx(e), token); err != nil || !stopped {
		t.Errorf("the purpose-free link's press stopped=%v err=%v, want a recorded stop", stopped, err)
	}
}

// A lead stored under the punycode spelling of a domain is the same mailbox as
// the Unicode spelling a send names. So the link speaks for that lead.
func TestTheSendPathBindsALeadStoredInTheOtherDomainSpelling(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	var leadID ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`INSERT INTO lead (full_name, email, source, captured_by)
		 VALUES ('Punycode Lead', $1, 'test', 'human:x') RETURNING id`,
		"anna@xn--mller-kva.example").Scan(&leadID); err != nil {
		t.Fatalf("seeding the lead: %v", err)
	}
	token, _, ok, err := e.store.WithdrawalTokenForEmail(e.ctx, "anna@müller.example", "")
	if err != nil || !ok {
		t.Fatalf("minting for the Unicode spelling: ok=%v err=%v", ok, err)
	}
	ref, err := e.store.ResolveWithdrawalToken(e.ctx, token)
	if err != nil {
		t.Fatalf("the link does not resolve: %v", err)
	}
	if ref.LeadID.UUID != leadID {
		t.Errorf("the link speaks for lead %s, want the lead holding the punycode spelling %s", ref.LeadID, leadID)
	}
}

// A CONTACT WINS OVER A LEAD holding the same address, because a promoted lead's
// mail is the contact's. Both records can legitimately carry one address —
// uq_contact_email_dedupe bounds contact_email alone — so this is reachable in a
// way two live CONTACTS are not.
func TestAContactWinsOverALeadHoldingTheSameAddress(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	shared := "both-records@example.test"
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
		 VALUES ($1, $2, true, 'test', 'human:x')`, e.contact, shared); err != nil {
		t.Fatalf("seeding the contact's address: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO lead (full_name, email, source, captured_by)
		 VALUES ('Same Address Lead', $1, 'test', 'human:x')`, shared); err != nil {
		t.Fatalf("seeding the lead: %v", err)
	}

	token, _, ok, err := e.store.WithdrawalTokenForEmail(e.ctx, shared, "")
	if err != nil {
		t.Fatalf("minting: %v", err)
	}
	if !ok {
		t.Fatal("no link was minted for an address two records hold")
	}
	ref, err := e.store.ResolveWithdrawalToken(e.ctx, token)
	if err != nil {
		t.Fatalf("resolving: %v", err)
	}
	if ref.ContactID != e.contact {
		t.Errorf("the credential names %v, want the contact %v — a promoted lead's mail is "+
			"the contact's, so the contact is who the opt-out acts for", ref.ContactID, e.contact)
	}
	if !ref.LeadID.IsZero() {
		t.Error("the credential names a lead as well as a contact, so two records claim one link")
	}
}

// A LEAD'S PRESS ACTUALLY STOPS THE MAIL. Resolving the link is not the same
// as acting on it: the first spelling resolved a lead's credential and then
// answered 404, because withdrawing a per-purpose consent state needs a contact
// and a lead holds none. That handed a lead a link that worked right up to the
// moment it mattered.
func TestALeadsPressRecordsAStopRatherThanRefusing(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	var leadID ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`INSERT INTO lead (full_name, email, source, captured_by)
		 VALUES ('Pressing Lead', $1, 'test', 'human:x') RETURNING id`,
		"pressing-lead@example.test").Scan(&leadID); err != nil {
		t.Fatalf("seeding the lead: %v", err)
	}
	token := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: "pressing-lead@example.test",
		LeadID:  ids.From[ids.LeadKind](leadID),
		Scope:   WithdrawalScopeAllMarketing,
	})
	stopped, err := e.store.StopForCredential(e.ctx, token)
	if err != nil {
		t.Fatalf("the lead's press did not record a stop: %v", err)
	}
	if !stopped {
		t.Error("the press answered that it moved nothing, which is what the public " +
			"handler turns into \"you were already unsubscribed\" — said to somebody " +
			"who just unsubscribed")
	}

	var stops int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM communication_suppression
		  WHERE lead_id = $1 AND revoked_at IS NULL`, leadID).Scan(&stops); err != nil {
		t.Fatalf("counting the lead's stops: %v", err)
	}
	if stops != 1 {
		t.Fatalf("the lead holds %d live stop(s) after pressing unsubscribe, want 1 — "+
			"their link resolved and then did nothing", stops)
	}

	// A REPLAY CHANGES NOTHING. Mailbox providers retry, and two live rows of
	// one kind would mean the second lift re-enables mail the first refused.
	replayed, err := e.store.StopForCredential(e.ctx, token)
	if err != nil {
		t.Fatalf("the replayed press errored: %v", err)
	}
	if replayed {
		t.Error("the replayed press claimed to have moved something; a retry by the " +
			"mailbox provider changes nothing and the answer has to say so")
	}
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM communication_suppression
		  WHERE lead_id = $1 AND revoked_at IS NULL`, leadID).Scan(&stops); err != nil {
		t.Fatalf("recounting: %v", err)
	}
	if stops != 1 {
		t.Errorf("a replayed press left %d live stops, want 1", stops)
	}
}

// THE ROTATION THE ADAPTER DEPENDS ON must survive the new constraint. The
// legacy adapter honours a token revoked as 'rotated' and refuses one revoked
// for erasure, so the constraint requires every revocation to name a reason —
// and the production rotation writer set only revoked_at. Every marketing send
// that rotated a token would have aborted.
//
// This drives the REAL writer rather than writing the reason by hand, which is
// what let the first version of these tests pass over the defect.
func TestTheProductionRotationNamesItsReason(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	address := "subject-" + e.contact.String() + "@example.test"

	first, found, err := e.store.PreferenceTokenForEmail(e.ctx, address)
	if err != nil || !found {
		t.Fatalf("minting the first preference token: %v (found=%v)", err, found)
	}
	// Age it past the ceiling so the next mint must rotate rather than reuse.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE preference_token SET created_at = now() - interval '400 days',
		        expires_at = now() - interval '1 day'
		  WHERE contact_id = $1`, e.contact); err != nil {
		t.Fatalf("ageing the token: %v", err)
	}

	second, found, err := e.store.PreferenceTokenForEmail(e.ctx, address)
	if err != nil {
		t.Fatalf("the rotation aborted: %v — every marketing send rotating a token "+
			"would fail this way", err)
	}
	if !found || second == first {
		t.Fatalf("no rotation happened (found=%v, same token=%v)", found, second == first)
	}

	var reason *string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT revoked_reason FROM preference_token
		  WHERE contact_id = $1 AND revoked_at IS NOT NULL`, e.contact).Scan(&reason); err != nil {
		t.Fatalf("reading the rotated row: %v", err)
	}
	if reason == nil || *reason != "rotated" {
		t.Errorf("the rotated token says reason %v, want \"rotated\" — the withdrawal adapter "+
			"honours that reason and refuses erasure, so an unnamed one is unclassifiable", reason)
	}
	// AND THE OLD LINK STILL WITHDRAWS, which is the property the reason exists
	// to make decidable.
	if _, err := e.store.ResolveWithdrawalToken(e.ctx, first); err != nil {
		t.Errorf("the rotated-away link no longer withdraws: %v", err)
	}
}

// AN UNSUBSCRIBE STOPS MARKETING AND LEAVES CORRESPONDENCE ALONE.
//
// It used to stop every purpose in the catalog except the locked transactional
// one, so a press also ended business correspondence: the contact who
// unsubscribed from a newsletter stopped receiving replies to their own
// enquiries. Nobody opted in to correspondence, so there was nothing there to
// unsubscribe from — the sweep withdrew a consent that was never the basis for
// those messages.
//
// Both credential families answer here now, which is why the test calls the
// writer both routes share rather than a credential-only one.
func TestAnUnsubscribeLeavesBusinessCorrespondenceRunning(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	for _, p := range []struct{ key, class string }{
		{"newsletter_blast", "marketing"},
		{"cold_calling", "phone_outreach"},
		{"business_correspondence", "business_correspondence"},
	} {
		if _, err := e.owner.Exec(context.Background(),
			`INSERT INTO consent_purpose (key, label, class) VALUES ($1, $1, $2)
			 ON CONFLICT (key) DO UPDATE SET class = EXCLUDED.class`, p.key, p.class); err != nil {
			t.Fatalf("seeding purpose %s: %v", p.key, err)
		}
	}

	stopped, err := e.store.PublicStopAllMarketing(e.ctx, e.contact)
	if err != nil {
		t.Fatalf("the press failed: %v", err)
	}

	for _, want := range []string{"newsletter_blast", "cold_calling"} {
		if !slices.Contains(stopped, want) {
			t.Errorf("the press left %q running, and an unsubscribe has to stop it", want)
		}
	}
	if slices.Contains(stopped, "business_correspondence") {
		t.Error("the press stopped business correspondence — the contact who unsubscribed " +
			"from a newsletter would stop receiving replies to their own enquiries")
	}
	if slices.Contains(stopped, PurposeTransactional) {
		t.Error("the press stopped transactional mail, which is locked and not a subscription")
	}
}

// A CREDENTIAL PRESS HIDES THE PURPOSE NAMES AND KEEPS THE OUTCOME.
//
// The response used to name the purposes it changed. Those names are consent
// state, handed to a bearer token specifically not allowed to read one: an
// all-marketing press would enumerate every marketing purpose the workspace
// runs, to anyone holding a link out of a forwarded mail.
//
// The first fix returned an empty list instead, which threw away one thing too
// many: the screen reads that list to tell a real withdrawal from a replay, so
// a successful first press told the recipient "these were already switched
// off, nothing changed".
func TestACredentialPressHidesNamesButNotWhetherItWorked(t *testing.T) {
	t.Parallel()
	stopped := answeredKeys([]string{"newsletter_blast", "cold_calling"}, true)
	replayed := answeredKeys([]string{}, true)

	if len(stopped) != 2 {
		t.Errorf("a press that stopped 2 purposes answered %d — the page reads this to say "+
			"whether anything changed", len(stopped))
	}
	if len(replayed) != 0 {
		t.Errorf("a replayed press answered %v, want nothing moved", replayed)
	}
	for _, key := range stopped {
		if key == "newsletter_blast" || key == "cold_calling" {
			t.Errorf("the response names %q, which tells the presser what this workspace "+
				"markets and whether the recipient was subscribed", key)
		}
	}
	// The preference token keeps the real names: its holder can read the whole
	// state on the next GET anyway, and its screen renders them.
	if got := answeredKeys([]string{"newsletter_blast"}, false); len(got) != 1 || got[0] != "newsletter_blast" {
		t.Errorf("a preference-token press answered %v, want the purposes it changed", got)
	}
}

// AN ALL-MARKETING LINK CANNOT BE POINTED AT BUSINESS CORRESPONDENCE.
//
// The class filter only ran when the request named no purpose. A mailbox
// provider — or anyone holding the link — could name one in the query string
// and the named-purpose branch took it as given, which is right for a
// preference token and wrong for a credential whose scope says marketing.
func TestAnAllMarketingLinkRefusesToStopCorrespondenceByName(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	seedSubjectAddress(t, e)
	for _, p := range []struct{ key, class string }{
		{"newsletter_blast", "marketing"},
		{"business_correspondence", "business_correspondence"},
	} {
		if _, err := e.owner.Exec(context.Background(),
			`INSERT INTO consent_purpose (key, label, class) VALUES ($1, $1, $2)
			 ON CONFLICT (key) DO UPDATE SET class = EXCLUDED.class`, p.key, p.class); err != nil {
			t.Fatalf("seeding purpose %s: %v", p.key, err)
		}
	}

	// Through the handler, not the store method it routes to, so the routing
	// is what the test holds.
	//
	// The credential's scope is marketing, so naming correspondence stops
	// marketing. Refusing would answer a product-built header with an error.
	named := "business_correspondence"
	press := oneClickPress{contactID: e.contact, requested: named, viaCredential: true}
	stopped, err := Handlers{store: e.store}.unsubscribe(e.ctx, press)
	if err != nil {
		t.Fatalf("the press errored: %v", err)
	}
	if slices.Contains(stopped, named) {
		t.Errorf("an all-marketing link stopped %v — the recipient asked to leave a mailing "+
			"list and would stop receiving replies to their own enquiries", stopped)
	}
	if !slices.Contains(stopped, "newsletter_blast") {
		t.Errorf("the press stopped %v, want the marketing its credential covers", stopped)
	}

	// A preference token is unchanged: it stops the live purpose it names, as
	// its links always did.
	press.viaCredential = false
	stopped, err = Handlers{store: e.store}.unsubscribe(e.ctx, press)
	if err != nil {
		t.Fatalf("the legacy press errored: %v", err)
	}
	if !slices.Equal(stopped, []string{named}) {
		t.Errorf("a preference-token press stopped %v, want the purpose it named — this "+
			"slice must not change what an existing link does", stopped)
	}
}

// THE OBJECT GRANT EACH DOOR ASKS FOR, which is the half no row probe answers.
//
// The two doors ask for different grants, and that difference IS the split: a
// caller NAMING a subject makes a write claim over that record, while a send
// resolving one from the address it is already mailing makes none — the mail is
// going there either way, and refusing the mint would strip the recipient's
// opt-out rather than protect them.
//
// Both directions on both doors, because a refusal alone would also pass
// against a mint that refuses everybody.
func TestTheMintDoorsAskForTheGrantTheirQuestionNeeds(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)

	as := func(grant principal.ObjectGrant) context.Context {
		return principal.WithActor(e.ctx, principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
			Permissions: principal.Permissions{
				// RowScopeAll deliberately: this case is about the OBJECT grant,
				// and a narrowed scope would refuse one probe later and prove
				// nothing about which grant the door asked for.
				Objects: map[string]principal.ObjectGrant{entityContact: grant}, RowScope: principal.RowScopeAll,
			},
		})
	}
	mint := func(ctx context.Context, door func(context.Context, pgx.Tx, WithdrawalMintInput) (string, error)) error {
		return e.store.db.Tx(ctx, func(tx pgx.Tx) error {
			_, err := door(ctx, tx, WithdrawalMintInput{
				Address: "grant@example.test", Scope: WithdrawalScopeAllMarketing, ContactID: e.contact,
			})
			return err
		})
	}

	readOnly := as(principal.ObjectGrant{Read: true})
	if err := mint(readOnly, e.store.EnsureWithdrawalCredentialTx); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a contact:read caller named a subject and minted their opt-out (err = %v); "+
			"naming somebody is a claim of authority over that record", err)
	}
	if err := mint(readOnly, e.store.ensureWithdrawalCredentialForSendTx); err != nil {
		t.Errorf("the send door refused a contact:read caller (%v) — every sender without "+
			"contact:update would ship marketing mail with no working unsubscribe link", err)
	}

	none := as(principal.ObjectGrant{})
	if err := mint(none, e.store.ensureWithdrawalCredentialForSendTx); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a caller with no contact grant at all minted through the send door (err = %v)", err)
	}

	// AND BOTH DOORS REACH THE SHARED VALIDATOR. It is unit-tested on its own,
	// which says nothing about whether either door still calls it — and a door
	// that stopped would insert a credential with nowhere to send it.
	writable := as(principal.ObjectGrant{Read: true, Update: true})
	for _, door := range []struct {
		name string
		mint func(context.Context, pgx.Tx, WithdrawalMintInput) (string, error)
	}{
		{"the door a caller names a subject at", e.store.EnsureWithdrawalCredentialTx},
		{"the send door", e.store.ensureWithdrawalCredentialForSendTx},
	} {
		err := e.store.db.Tx(writable, func(tx pgx.Tx) error {
			_, mintErr := door.mint(writable, tx, WithdrawalMintInput{
				Address: "   ", Scope: WithdrawalScopeAllMarketing, ContactID: e.contact,
			})
			return mintErr
		})
		var refusal *ValidationError
		if !errors.As(err, &refusal) || refusal.Field != "address" {
			t.Errorf("%s accepted an address of blanks (err = %v), want the shared refusal",
				door.name, err)
		}
	}
}

// The mint refuses a subject whose record is no longer live.
//
// The race: a statement in a read-committed transaction takes a fresh snapshot,
// so an erasure committing between the send path's address lookup and this
// insert would leave the mint writing a NEW capability — carrying the plaintext
// address — for the subject whose credentials that erasure had just deleted. The
// contact row survives an anonymize-in-place, so the foreign key does not catch
// it and the fresh token resolves happily.
//
// TWO LINES HOLD IT, and this case is deliberately indifferent to which:
// EnsureWritableLive's live half and LockSubjectLive's `archived_at IS NULL`
// both refuse, so removing either alone leaves the property standing. That is
// the right shape for a property this serious, and it is worth knowing rather
// than discovering — a case pinned to one of them would report the belt gone
// while the braces held.
func TestTheMintRefusesASubjectWhoseRecordIsGone(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)

	// It works first, so the refusal below is about the erasure and not about
	// the fixture never having been mintable.
	before := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: "gone@example.test", Scope: WithdrawalScopeAllMarketing, ContactID: e.contact,
	})
	if before == "" {
		t.Fatal("the fixture minted no token before the erasure, so the refusal below would prove nothing")
	}

	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact SET archived_at = now() WHERE id = $1`, e.contact); err != nil {
		t.Fatalf("retiring the subject: %v", err)
	}

	err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		_, mintErr := e.store.EnsureWithdrawalCredentialTx(e.ctx, tx, WithdrawalMintInput{
			// A DIFFERENT scope, so the idempotent reuse of the live row above
			// cannot answer this — the mint has to reach the insert to refuse.
			Address: "gone@example.test", Scope: WithdrawalScopeNamedPurpose,
			PurposeID: e.newsletter.UUID, ContactID: e.contact,
		})
		return mintErr
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("minting for an erased subject answered %v, want ErrNotFound — a capability carrying "+
			"the plaintext address was written for the subject whose credentials were just deleted", err)
	}
}

// A READ share is not authority to mint. This is the half of the mint's probe
// nothing held, and the one that has no second line behind it.
//
// `contact` is shareable, so a manual read grant widens who can SEE a contact
// without widening who may act on them — and this path WRITES a bearer
// credential that can stop that contact's mail for two years. LockSubjectLive
// below the probe asks only `archived_at IS NULL`, so it does not catch this;
// ensureWriteAuthority inside EnsureWritableLive is the only thing that does,
// and it is a no-op for an unbounded principal, which is why every existing
// case in this package walked past it.
//
// Both directions, because the refusal alone would also pass against a
// principal that simply cannot do anything: the same caller with a WRITE grant
// mints successfully.
func TestAReadShareOnAContactIsNotAuthorityToMintTheirOptOut(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	colleague := ids.NewV7()

	// Bounded to their OWN rows, which is what makes the share the only thing
	// that can admit them: e.contact is owned by somebody else.
	shared := principal.WithActor(e.ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + colleague.String(), UserID: colleague,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				// The OBJECT grant is deliberately generous: this case is about
				// the ROW, and a narrow object grant would refuse one gate
				// earlier and prove nothing about the other.
				"contact": {Read: true, Update: true},
			},
			RowScope: principal.RowScopeOwn,
		},
	})

	grant := func(t *testing.T, access string) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(), `
			INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
			VALUES ('contact', $1, 'user', $2, $3, $4)
			ON CONFLICT (record_type, record_id, subject_type, subject_id)
			DO UPDATE SET access = EXCLUDED.access`,
			e.contact, colleague, access, e.user); err != nil {
			t.Fatalf("granting %s on the contact: %v", access, err)
		}
	}

	grant(t, "read")
	err := e.store.db.Tx(shared, func(tx pgx.Tx) error {
		_, mintErr := e.store.EnsureWithdrawalCredentialTx(shared, tx, WithdrawalMintInput{
			Address: "shared@example.test", Scope: WithdrawalScopeAllMarketing, ContactID: e.contact,
		})
		return mintErr
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a read-share holder minted an opt-out credential (err = %v) — a share that lets "+
			"somebody SEE a contact now lets them mint a bearer token over that contact's mail", err)
	}

	// The positive control: the same caller, one access level up.
	grant(t, "write")
	if err := e.store.db.Tx(shared, func(tx pgx.Tx) error {
		_, mintErr := e.store.EnsureWithdrawalCredentialTx(shared, tx, WithdrawalMintInput{
			Address: "shared@example.test", Scope: WithdrawalScopeAllMarketing, ContactID: e.contact,
		})
		return mintErr
	}); err != nil {
		t.Fatalf("a write-share holder was refused (%v) — the refusal above is about the caller, "+
			"not about the access level, and holds nothing", err)
	}
}

// AN ADDRESS NO RECORD HOLDS CAN STILL BE STOPPED, and the row is its own
// record.
//
// A link may be minted against an address with no lead and no contact behind it
// — a recipient the send path knew only as a header. There is nothing to audit
// the stop against, so the suppression row carries the whole of it: the address,
// the kind, and the source that says an unauthenticated press wrote it. The
// press still reports that it moved something, because it did.
func TestAPressOnAnAddressNoRecordHoldsStillStops(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	token := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: "nobody-at-all@example.test",
		Scope:   WithdrawalScopeAllMarketing,
	})

	stopped, err := e.store.StopForCredential(pressCtx(e), token)
	if err != nil {
		t.Fatalf("the press errored: %v", err)
	}
	if !stopped {
		t.Error("the press answered that it moved nothing, though it wrote the only record of " +
			"this stop there will ever be")
	}

	var source string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT source FROM communication_suppression
		 WHERE lower(address) = $1 AND contact_id IS NULL AND lead_id IS NULL
		   AND revoked_at IS NULL`, "nobody-at-all@example.test").Scan(&source); err != nil {
		t.Fatalf("reading the stop this press recorded: %v", err)
	}
	if source != "public_link" {
		t.Errorf("the stop reads source = %q, want public_link — with no record to audit it "+
			"against, the row naming its own origin is all a later reader gets", source)
	}
}

// A CREDENTIAL NAMING NEITHER A SUBJECT NOR AN ADDRESS IS NOT FOUND.
//
// It cannot arise from the mint, which requires one or the other. It is held
// here because StopForCredentialTx is exported and takes a ref a caller
// assembles: the refusal is what stops a malformed one writing a suppression
// bound to nobody, which no later read could find and no lift could revoke.
func TestAWithdrawalRefNamingNobodyIsRefused(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)

	var stopped bool
	err := e.store.db.Tx(pressCtx(e), func(tx pgx.Tx) error {
		var err error
		stopped, err = e.store.StopForCredentialTx(pressCtx(e), tx, WithdrawalRef{
			Scope: WithdrawalScopeAllMarketing,
		})
		return err
	})

	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a ref naming neither a lead nor an address answered %v, want not-found", err)
	}
	if stopped {
		t.Error("the refused press reported that it moved something")
	}
}

// THE ONE-CLICK PRESS REACHES THE STOP, and answers what the page can read.
//
// A withdrawal link minted for a bare address has no per-purpose state behind
// it, so OneClickUnsubscribe routes to the stop rather than to the withdrawal.
//
// ONE ENTRY, not an empty list. A stop is one row rather than a set of
// purposes, so there are no NAMES to carry — but an empty list is this
// endpoint's own word for "nothing moved", which is how a contact's replayed
// press reads. Answering it for a press that had just written the row said the
// recipient was already unsubscribed when they had only now become so. The
// body carries the anonymous placeholder instead, and the replay below is what
// pins the two apart: same door, same token, one answer each way.
func TestTheOneClickPressOnACredentialRecordsTheStop(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	address := "one-click-" + e.ws.String() + "@example.test"
	token := mintWithdrawal(t, e, WithdrawalMintInput{
		Address: address,
		Scope:   WithdrawalScopeAllMarketing,
	})

	answered := pressUnsubscribe(t, e, token, nil, "List-Unsubscribe=One-Click")

	if len(answered) != 1 {
		t.Errorf("the press answered %v, want one entry — it wrote the stop, and an empty "+
			"list is this endpoint's word for nothing moved", answered)
	}
	for _, key := range answered {
		if key != withdrawalStoppedPlaceholder {
			t.Errorf("the press answered %q, which tells its holder something about the "+
				"recipient's state that a withdrawal credential may not read", key)
		}
	}
	var live int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM communication_suppression
		 WHERE lower(address) = $1 AND revoked_at IS NULL`, address).Scan(&live); err != nil {
		t.Fatalf("reading the stop the press recorded: %v", err)
	}
	if live != 1 {
		t.Errorf("the press left %d live stop(s) for %s, want 1 — it answered 200 either way", live, address)
	}

	// The mailbox provider's retry. It moved nothing, and the body says so.
	replayed := pressUnsubscribe(t, e, token, nil, "List-Unsubscribe=One-Click")
	if len(replayed) != 0 {
		t.Errorf("the replay answered %v, want [] — the stop was already standing", replayed)
	}
}

// A CONTACT'S LINK IS NOT THIS DOOR.
//
// A contact holds contact_consent rows, so their press withdraws purposes;
// recording an address stop for them instead would put a row no seat may ever
// lift where a per-purpose withdrawal belonged. The refusal is what keeps a
// caller assembling a ref by hand from reaching through.
func TestAContactsCredentialIsRefusedByTheAddressStop(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)

	var stopped bool
	err := e.store.db.Tx(pressCtx(e), func(tx pgx.Tx) error {
		var err error
		stopped, err = e.store.StopForCredentialTx(pressCtx(e), tx, WithdrawalRef{
			ContactID: e.contact,
			Scope:     WithdrawalScopeAllMarketing,
		})
		return err
	})

	if err == nil {
		t.Fatal("a contact's ref recorded an address stop; their purposes are the thing to withdraw")
	}
	if !strings.Contains(err.Error(), "withdraws their purposes") {
		t.Errorf("refused with %v, which does not say what to do instead", err)
	}
	if stopped {
		t.Error("the refused press reported that it moved something")
	}
}

// A PRESS WITH NOBODY BEHIND IT WRITES NOTHING.
//
// communication_suppression.captured_by comes from the authenticated principal
// and never from the request, so a context carrying no actor has no answer to
// "who recorded this stop". The refusal is what stops the row being written
// with that column unanswered — a live suppression a later reader cannot
// attribute, and one no lift can be authorised against.
func TestAPressWithNoActorBoundRecordsNothing(t *testing.T) {
	t.Parallel()
	e := setupChannelConsent(t)
	address := "no-actor-" + e.ws.String() + "@example.test"
	unattributed := context.Background()

	var stopped bool
	err := e.store.db.Tx(unattributed, func(tx pgx.Tx) error {
		var err error
		stopped, err = e.store.StopForCredentialTx(unattributed, tx, WithdrawalRef{
			Address: address,
			Scope:   WithdrawalScopeAllMarketing,
		})
		return err
	})

	if err == nil {
		t.Fatal("a press with no principal recorded a stop; captured_by would name nobody")
	}
	if stopped {
		t.Error("the refused press reported that it moved something")
	}
	var live int
	if queryErr := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM communication_suppression WHERE lower(address) = $1`,
		address).Scan(&live); queryErr != nil {
		t.Fatalf("reading what the refused press left: %v", queryErr)
	}
	if live != 0 {
		t.Errorf("the refused press left %d row(s) behind", live)
	}
}
