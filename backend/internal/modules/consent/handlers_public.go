// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// The no-login preference-center transport (B-E11.32). The public
// middleware has already resolved the token to (workspace, contact) and
// bound the workspace GUC plus the system principal; each handler
// re-resolves the token for the contact id (the same infra read) and then
// drives the consent engine. An unknown or revoked token reads as absent
// (404) — the surface is never a consent-state oracle, and a GET/prefetch
// on the unsubscribe path never withdraws (only POST is routed to it).

import (
	"context"
	"errors"
	"net/http"

	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// GetPreferenceCenter implements (GET /public/preferences/{token}): the
// recipient's per-purpose consent state, recognized without any login.
func (h Handlers) GetPreferenceCenter(w http.ResponseWriter, r *http.Request, token string) {
	ref, err := h.store.ResolvePreferenceToken(r.Context(), token)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	view, err := h.store.PublicPreferenceView(r.Context(), ref)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	writePreferenceCenter(w, view, nil)
}

// OneClickUnsubscribe implements (POST /public/preferences/{token}/unsubscribe):
// the RFC 8058 one-click endpoint. No login, no confirmation page, a fixed
// body. When a purpose is named only that purpose is withdrawn (the one
// the message was sent under); otherwise every withdrawable purpose is.
// Idempotent — re-asserting a withdrawal writes no second proof row.
func (h Handlers) OneClickUnsubscribe(w http.ResponseWriter, r *http.Request, token string, params publicapi.OneClickUnsubscribeParams) {
	if err := requireOneClickBody(r); err != nil {
		httperr.Write(w, r, err)
		return
	}
	press, err := h.oneClickSubject(r.Context(), token, params)
	if errors.Is(err, errNoConsentSubject) {
		// A lead or a bare address: no per-purpose state exists to withdraw,
		// so the press records a stop instead. See StopForCredentialTx.
		h.stopForCredential(w, r, token)
		return
	}
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	withdrawn, err := h.unsubscribe(r.Context(), press)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	if withdrawn == nil {
		withdrawn = []string{}
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{"unsubscribed": answeredKeys(withdrawn, press.viaCredential)})
}

// answeredKeys decides how much of the outcome the press is told back.
//
// A PREFERENCE TOKEN gets the real list, which it has always had: it is the
// credential the preference centre runs on, its holder can read the whole
// consent state on the next GET anyway, and the screen uses the names.
//
// A WITHDRAWAL CREDENTIAL gets the COUNT and not the names. It is a long-lived
// bearer token deliberately not allowed to read a consent state, and the
// purpose keys are that state: an all-marketing press would otherwise
// enumerate every marketing purpose the workspace runs, to anyone holding a
// link out of a forwarded mail.
//
// WHAT IT DOES KEEP is whether anything moved, and an earlier version of this
// threw that away too. Returning an empty list for a successful first press
// made the page say "these emails were already switched off, nothing changed"
// to somebody who had just switched them off — the response is what the screen
// reads to tell a real withdrawal from a replay. Hiding the names is the
// privacy property; hiding the outcome was a bug wearing its clothes.
//
// The placeholder is opaque and constant, so a count is all a prober learns:
// that this press moved something, which they already know because they made
// it happen.
func answeredKeys(withdrawn []string, viaCredential bool) []string {
	if !viaCredential {
		return withdrawn
	}
	anonymous := make([]string, len(withdrawn))
	for i := range anonymous {
		anonymous[i] = withdrawalStoppedPlaceholder
	}
	return anonymous
}

// withdrawalStoppedPlaceholder stands in for a purpose name the presser may
// not learn. The screen counts the list rather than rendering it, so a
// constant is enough and a real key would defeat the point.
const withdrawalStoppedPlaceholder = "stopped"

// oneClickPress is what a resolved press may stop.
type oneClickPress struct {
	contactID ids.ContactID
	// credentialPurpose is the purpose a named credential was minted for. When
	// set it binds: the press stops that purpose by id and nothing else.
	credentialPurpose ids.UUID
	// requested is the key the query string names, empty when it names none.
	requested     string
	viaCredential bool
}

// unsubscribe stops what this press may stop.
//
// A named credential stops its own purpose, looked up by id. A key would be
// re-derived, and a stored key that no longer matches would widen the press.
//
// Any other press naming a key stops that purpose when the key passes the
// store's test, and all marketing otherwise. See PublicStopNamedOrAll.
//
// Unnamed means "all of it", and the store decides WHICH inside the
// transaction that withdraws them. A selection made in an earlier transaction
// would miss a purpose granted in between.
func (h Handlers) unsubscribe(ctx context.Context, press oneClickPress) ([]string, error) {
	switch {
	case !press.credentialPurpose.IsZero():
		return h.store.PublicWithdrawPurposeID(ctx, press.contactID, press.credentialPurpose)
	case press.requested != "":
		return h.store.PublicStopNamedOrAll(ctx, press.contactID, press.requested, press.viaCredential)
	}
	// BOTH CREDENTIAL FAMILIES STOP THE SAME THING, which is what an
	// unsubscribe means: the marketing classes and nothing else.
	//
	// A subject who wants everything stopped has a different route, and it is a
	// different legal act: an Art. 21 objection recorded as a subject_request
	// suppression, not a withdrawal of a consent that was never the basis for
	// those messages.
	return h.store.PublicStopAllMarketing(ctx, press.contactID)
}

// oneClickSubject resolves the press to the contact it acts for, accepting a
// preference token OR a withdrawal credential.
//
// Both families, so the link in an old message keeps working after the
// preference token that rode with it has rotated.
//
// The credential's scope overrides a purpose the query string names. A named
// credential stops only its own purpose. A request naming another is refused.
func (h Handlers) oneClickSubject(
	ctx context.Context, token string, params publicapi.OneClickUnsubscribeParams,
) (oneClickPress, error) {
	press := oneClickPress{}
	if params.Purpose != nil {
		press.requested = normalizedPurposeKey(*params.Purpose)
	}
	if ref, err := h.store.ResolvePreferenceToken(ctx, token); err == nil {
		press.contactID = ref.ContactID
		return press, nil
	}
	press.viaCredential = true
	ref, err := h.store.ResolveWithdrawalToken(ctx, token)
	if err != nil {
		return press, err
	}
	if ref.ContactID.IsZero() {
		// A lead-only or address-only credential. Withdrawing a per-purpose
		// consent state needs a contact to hold it, and there is none — so the
		// caller records a stop rather than refusing.
		return press, errNoConsentSubject
	}
	press.contactID = ref.ContactID
	if ref.Scope == WithdrawalScopeNamedPurpose {
		named, err := h.store.purposeKeyByID(ctx, ref.PurposeID)
		if err != nil {
			return press, err
		}
		if press.requested != "" && press.requested != normalizedPurposeKey(named) {
			return press, &ValidationError{
				Field: fieldKeyPurpose,
				Reason: "this unsubscribe link stops one named subscription, and the request names " +
					"a different one",
			}
		}
		press.credentialPurpose = ref.PurposeID
	}
	return press, nil
}

// errNoConsentSubject says the credential names nobody who can hold a
// per-purpose consent state. It is a routing answer inside this package, never
// a status: the press succeeds, by a different write.
var errNoConsentSubject = errors.New("consent: this link names no contact")

// stopForCredential records the press for a subject with no consent state.
//
// It answers the SAME body a contact's press answers, so the mailbox provider
// posting this cannot tell the two subjects apart and does not learn which it
// got. ONE placeholder when this press moved something, because one press
// stops one thing — a broad suppression for an all-marketing link, one
// subscription for a named-purpose one — and EMPTY when it moved nothing,
// which is the replay answer a contact's press already gives.
//
// It used to answer an empty list unconditionally, which said the press had
// stopped nothing. For the all-marketing press that was a false statement
// about a row the store had just written; for a lead's named-purpose press it
// was a true statement about a stop the store declined to record, reported as
// success. Both are fixed, and both subjects now answer the one question the
// screen asks the body: did this press change anything.
func (h Handlers) stopForCredential(w http.ResponseWriter, r *http.Request, token string) {
	// The TOKEN, not the ref the caller already resolved: the store re-resolves
	// inside the transaction that writes, so an erasure committing in between
	// is decisive rather than raced. See StopForCredential.
	stopped, err := h.store.StopForCredential(r.Context(), token)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK,
		map[string]any{"unsubscribed": answeredKeys(stoppedKeys(stopped), true)})
}

// stoppedKeys is the one-or-nothing outcome list a credential press withdrew,
// in the shape answeredKeys anonymizes — so the placeholder is minted in one
// place for both subjects rather than spelled again here.
func stoppedKeys(stopped bool) []string {
	if !stopped {
		return []string{}
	}
	return []string{withdrawalStoppedPlaceholder}
}

// maxPreferenceChoices bounds a single granular save. The consent purpose
// catalog is a small closed set; anything beyond a generous ceiling is
// abuse, not a real preference update.
const maxPreferenceChoices = 64

// UpdatePreferences implements (PUT /public/preferences/{token}): the
// granular save, committed as ONE transaction. Each choice carries the
// exact wording shown, stored verbatim as proof. A grant the engine
// refuses is reported back by name rather than taking the save with it —
// see preferencesave.go for why that is not "all or nothing".
func (h Handlers) UpdatePreferences(w http.ResponseWriter, r *http.Request, token string) {
	choices, ok := decodePreferenceChoices(w, r)
	if !ok {
		return
	}
	ref, err := h.store.ResolvePreferenceToken(r.Context(), token)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	refused, err := h.store.PublicSaveChoices(r.Context(), ref.ContactID, choices)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	view, err := h.store.PublicPreferenceView(r.Context(), ref)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	writePreferenceCenter(w, view, refused)
}

// decodePreferenceChoices admits the body: shape, size, states and keys,
// with a purpose named twice settled toward its withdrawal before
// anything is written.
func decodePreferenceChoices(w http.ResponseWriter, r *http.Request) ([]PreferenceChoiceInput, bool) {
	var req struct {
		Choices []struct {
			PurposeKey string  `json:"purpose_key"`
			State      string  `json:"state"`
			Wording    *string `json:"wording"`
		} `json:"choices"`
	}
	if !httperr.Decode(w, r, &req) {
		return nil, false
	}
	if len(req.Choices) == 0 {
		httperr.Write(w, r, httperr.Validation("choices", "required", "at least one per-purpose choice is required"))
		return nil, false
	}
	// A legitimate save carries at most one choice per tracked purpose;
	// the catalog is a small closed set. Cap the array so a valid token
	// cannot amplify a single 1 MiB body into tens of thousands of
	// per-choice writes.
	if len(req.Choices) > maxPreferenceChoices {
		httperr.Write(w, r, httperr.Validation("choices", "too_many", "more choices than there are tracked purposes"))
		return nil, false
	}
	out := make([]PreferenceChoiceInput, 0, len(req.Choices))
	for _, c := range req.Choices {
		state, err := ParseRecordableState(c.State)
		if err != nil {
			httperr.Write(w, r, httperr.Validation(fieldState, codeInvalid, "must be granted or withdrawn"))
			return nil, false
		}
		// Normalized HERE, as the engine will read it, so a duplicate
		// check cannot miss "Newsletter " and "newsletter" as a pair.
		out = append(out, PreferenceChoiceInput{
			PurposeKey: normalizedPurposeKey(c.PurposeKey),
			State:      state,
			Wording:    c.Wording,
		})
	}
	return settleTowardWithdrawal(out), true
}

// writePreferenceCenter is the one spelling of this response, so the read
// and the save cannot answer in different shapes.
//
// Held by: TestThePreferenceCentreAnswersInOneShape (backend/gates/preferencecentrewriters_test.go)
func writePreferenceCenter(w http.ResponseWriter, view PreferenceView, refused []ChoiceOutcome) {
	body := map[string]any{
		"purposes":       wirePurposeChoices(view.Purposes),
		"masked_email":   view.MaskedEmail,
		"workspace_name": view.WorkspaceName,
	}
	out := make([]map[string]any, 0, len(refused))
	for _, f := range refused {
		out = append(out, map[string]any{fieldPurposeKey: f.PurposeKey, "reason": f.Reason})
	}
	body["refused"] = out
	httperr.WriteJSON(w, http.StatusOK, body)
}

func wirePurposeChoices(choices []PurposeChoice) []map[string]any {
	out := make([]map[string]any, 0, len(choices))
	for _, c := range choices {
		out = append(out, map[string]any{
			"key":                      c.Key,
			"label":                    c.Label,
			fieldState:                 c.State,
			"locked":                   c.Locked,
			"grant_needs_confirmation": c.GrantNeedsConfirmation,
			"choice":                   string(c.Choice),
			"can_opt_in":               c.CanOptIn,
		})
	}
	return out
}

// PublicStopContact implements (POST /public/preferences/{token}/stop): the
// route for a subject who wants MORE stopped than an unsubscribe stops.
//
// A DIFFERENT LEGAL ACT from the unsubscribe beside it, which is why it is a
// different route. One-click withdraws the marketing-class purposes, which is
// what a subscription link offers. This records an Art. 21 objection, which
// says the processing must stop whether or not consent was ever its basis —
// the only thing that reaches business correspondence.
func (h Handlers) PublicStopContact(w http.ResponseWriter, r *http.Request, token string) {
	var body publicapi.PublicStopContactJSONRequestBody
	if !httperr.Decode(w, r, &body) {
		return
	}
	action := PublicStopAction(body.Action)
	contactID, err := h.publicStopSubject(r.Context(), token, action)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	statement := ""
	if body.Statement != nil {
		statement = *body.Statement
	}
	result, err := h.store.PublicStop(
		r.Context(), contactID, action, statement)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{
		"recorded":          result.Recorded,
		"receipt_reference": result.ReceiptReference,
	})
}

// publicStopSubject resolves the press to the contact it acts for, accepting a
// preference token OR a withdrawal credential.
//
// BOTH FAMILIES, for the reason the one-click door gives: the whole point of
// the credential is that a link in an old message keeps working after the
// preference token that rode with it has rotated. A subject reaching for the
// stronger stop is the last one who should be told their link expired.
//
// A CREDENTIAL WITH NO CONTACT IS REFUSED here, and that is narrower than the
// one-click door deliberately. There the lead-only case records an
// address-scoped stop, which suits a marketing withdrawal. An Art. 21 objection
// is about one contact's processing and is read by contact, so recording one
// against an address that belongs to no contact would write a stop nothing
// evaluates — worse than saying no, because the subject would be told it
// worked.
func (h Handlers) publicStopSubject(ctx context.Context, token string, action PublicStopAction) (ids.ContactID, error) {
	live, err := h.store.ResolvePreferenceToken(ctx, token)
	if err == nil {
		return live.ContactID, nil
	}
	if !errors.Is(err, apperrors.ErrNotFound) {
		return ids.ContactID{}, err
	}
	ref, err := h.store.ResolveWithdrawalToken(ctx, token)
	if err != nil {
		return ids.ContactID{}, err
	}
	if ref.ContactID.IsZero() {
		return ids.ContactID{}, apperrors.ErrNotFound
	}
	// THE CREDENTIAL'S SCOPE BOUNDS WHAT THE PRESS MAY ASK FOR, the same way it
	// bounds which purpose the one-click door may stop.
	//
	// A named_purpose link was minted to stop ONE subscription. NEITHER action
	// here is that narrow — the smaller one objects to all direct marketing —
	// so the link authorizes neither, and it is refused rather than widened to
	// the nearest thing it nearly covers. Honouring stop_all_contact from it
	// would let a forwarded newsletter link end that contact's invoices and
	// their replies, at the subject's own authority, which no seat can lift.
	//
	// The preference centre is where a subject proves more: its token reads and
	// writes their whole record, so a press from there carries the authority
	// this one does not.
	if ref.Scope == WithdrawalScopeNamedPurpose {
		return ids.ContactID{}, &ValidationError{
			Field: "action",
			Reason: "this link stops one named subscription, and both of these stops are " +
				"broader than it carries — use the preferences page it links to",
		}
	}
	// An all-marketing link, or a preference link that has expired, is in every
	// copy of an old message. It may end marketing. Ending invoices and replies
	// too takes the live preference link, which reads the whole record.
	if action == StopAllContact {
		return ids.ContactID{}, &ValidationError{
			Field: "action",
			Reason: "this link stops marketing only. To stop all contact, open the preferences page " +
				"from the latest message, or reply to it",
		}
	}
	return ref.ContactID, nil
}
