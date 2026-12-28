// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What a caller says about WHY they are writing, decoded off the wire.
//
// The four fields travel together because they answer one question between
// them — the category claimed, the topic a marketing send is for, the sentence
// a human typed about an ambiguous first message, and the records offered in
// support. Splitting them across a parameter list would put four more
// positional arguments on a decoder that already carries nine.
//
// None of it authorizes anything. A claim is a claim: the engine reads the
// evidence, resolves the category the evidence actually supports, and records
// both, so a caller naming `invoice_or_payment` over a message with no invoice
// behind it produces a visible disagreement rather than a send.

import (
	"fmt"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
)

// contextField is the wire path a refusal about a claimed category points at,
// and operatorReasonField its twin for the sentence beside it.
const (
	contextField            = "communication_context"
	operatorReasonField     = "operator_reason"
	recipientCountriesField = "recipient_countries"
)

// maxOperatorReasonRunes mirrors the contract's maxLength. Named rather than
// inlined because the refusal message states it too, and two spellings of one
// bound drift.
const maxOperatorReasonRunes = 500

// sendContext is the decoded claim.
type sendContext struct {
	category  commsauthz.Category
	marketing string
	reason    string
	evidence  commsauthz.Evidence
}

// applyTo puts the claim on the send input.
func (c sendContext) applyTo(in SendEmailInput) SendEmailInput {
	in.Context = c.category
	in.MarketingPurpose = c.marketing
	in.OperatorReason = c.reason
	in.Evidence = c.evidence
	return in
}

// sendContextFrom decodes and validates what the caller claimed.
//
// An unknown category is refused rather than dropped: a caller who misspells
// one and is silently given the engine's own resolution has been told their
// claim was accepted when it was never read.
func sendContextFrom(category *string, marketing, reason *string, evidence *commonapi.CommunicationEvidence) (sendContext, error) {
	out := sendContext{
		marketing: deref(marketing),
		reason:    deref(reason),
		evidence:  evidenceFrom(evidence),
	}
	// The contract bounds the reason at 500 and nothing in this stack validates
	// a request against the schema, so the bound is enforced here or nowhere. A
	// sentence about one send is short; anything longer is a paste accident or
	// an attempt to use the decision trail as storage.
	if len([]rune(out.reason)) > maxOperatorReasonRunes {
		return sendContext{}, &CommunicationContextError{
			field:  operatorReasonField,
			Reason: "an operator reason is at most 500 characters",
		}
	}
	if category == nil || *category == "" {
		return out, nil
	}
	claimed := commsauthz.Category(*category)
	if !claimed.Valid() {
		return sendContext{}, &CommunicationContextError{
			Reason: "that is not a communication category",
		}
	}
	// The five categories that exist to serve the recipient are the ones a
	// hard suppression does not stop, and they are reserved for the
	// installation's own controller mail, which rides a registered template. A
	// caller able to claim one could dress marketing as a security warning and
	// reach somebody who has objected — so the claim is refused here, at the
	// door, rather than left for the engine to disbelieve.
	if claimed.ServesTheSubject() {
		return sendContext{}, &CommunicationContextError{
			Reason: "that category is reserved for the installation's own notices and cannot be claimed by a send",
		}
	}
	out.category = claimed
	return out, nil
}

// evidenceFrom flattens the optional block. An absent id stays zero, which is
// what the engine reads as "the caller named none".
func evidenceFrom(in *commonapi.CommunicationEvidence) commsauthz.Evidence {
	if in == nil {
		return commsauthz.Evidence{}
	}
	return commsauthz.Evidence{
		ActivityID:     derefID(in.ActivityId),
		DealID:         derefID(in.DealId),
		InvoiceID:      derefID(in.InvoiceId),
		ContractID:     derefID(in.ContractId),
		ConsentEventID: derefID(in.ConsentEventId),
		BasisID:        derefID(in.BasisId),
	}
}

// maxStatedCountries is the contract's maxItems for recipient_countries.
const maxStatedCountries = 300

// countryOverridesFrom decodes the countries a sender stated. A null country
// is one they cleared. A code that is not a country is refused: read as
// cleared, it would judge the recipient under the baseline unasked.
func countryOverridesFrom(list *[]commonapi.RecipientCountry) ([]commsauthz.CountryOverride, error) {
	if list == nil {
		return nil, nil
	}
	if len(*list) > maxStatedCountries {
		return nil, &CommunicationContextError{
			field: recipientCountriesField, Reason: fmt.Sprintf("at most %d recipient countries may be stated", maxStatedCountries),
		}
	}
	out := make([]commsauthz.CountryOverride, 0, len(*list))
	seen := make(map[string]bool, len(*list))
	for _, entry := range *list {
		stated := commsauthz.CountryOverride{Address: normalizeAddress(entry.Address)}
		// One statement per recipient, so every reader of the list takes the
		// same one.
		if seen[stated.Address] {
			return nil, &CommunicationContextError{
				field: recipientCountriesField, Reason: "a recipient has more than one country stated; state each one once",
			}
		}
		seen[stated.Address] = true
		if entry.Country != nil {
			stated.Country = strings.ToLower(strings.TrimSpace(*entry.Country))
			if jurisdiction.Code(stated.Country).Validate() != nil {
				return nil, &CommunicationContextError{
					field: recipientCountriesField, Reason: "a recipient country is a two-letter ISO 3166-1 code or null",
				}
			}
		}
		out = append(out, stated)
	}
	return out, nil
}

// countriesOnWire is countryOverridesFrom read backwards, absent when the
// sender stated none.
func countriesOnWire(stated []commsauthz.CountryOverride) *[]commonapi.RecipientCountry {
	if len(stated) == 0 {
		return nil
	}
	out := make([]commonapi.RecipientCountry, 0, len(stated))
	for _, o := range stated {
		entry := commonapi.RecipientCountry{Address: o.Address}
		if !o.Cleared() {
			entry.Country = &o.Country
		}
		out = append(out, entry)
	}
	return &out
}

func derefID(id *openapi_types.UUID) ids.UUID {
	if id == nil {
		return ids.UUID{}
	}
	return ids.UUID(*id)
}

// CommunicationContextError maps to 422: the caller named a category, and it is
// not one they may name. The claimed value is never echoed back — the wire's own
// field pointer says which input to change, and the message says why.
type CommunicationContextError struct {
	// field is the wire path the refusal points at, so a caller is told which
	// of the four inputs to change rather than being handed the block's name.
	field  string
	Reason string
}

func (e *CommunicationContextError) Error() string { return e.Reason }

// FieldFault names the offending field, on every surface.
func (e *CommunicationContextError) FieldFault() (field, code, message string) {
	named := e.field
	if named == "" {
		named = contextField
	}
	return named, faultInvalid, e.Reason
}

// replySendInput decodes a reply's whole body into the send input: the message
// itself, and the claim the caller made about why they are writing.
//
// Here rather than in the handler because the two are one decode. Splitting the
// claim from the message put both halves in a handler that had already outgrown
// the file cap, and neither half means anything without the other.
func replySendInput(req activitiesapi.SendEmailRequest) (SendEmailInput, error) {
	claimed, err := sendContextFrom((*string)(req.CommunicationContext),
		req.MarketingPurpose, req.OperatorReason, req.Evidence)
	if err != nil {
		return SendEmailInput{}, err
	}
	if claimed.evidence.RecipientCountries, err = countryOverridesFrom(req.RecipientCountries); err != nil {
		return SendEmailInput{}, err
	}
	in := claimed.applyTo(sendInputFrom(
		req.To, req.Cc, req.Bcc, req.Subject, req.Body, req.HtmlBody, req.AttachmentIds,
		legacyPurposeOf(req.ConsentPurpose), req.DraftRef,
	))
	in.FollowUpGuard = req.FollowUpGuard
	in.MailDraftID = optionalID(req.MailDraftId)
	in.Replaces = optionalID(req.ReplacesScheduledSendId)
	in.FromConnection = optionalID(req.FromConnectionId)
	return in, nil
}

// DecodeCompanyEmailRequest shares communication-context validation between
// the send handler and the approval preview of that request.
func DecodeCompanyEmailRequest(req activitiesapi.SendCompanyEmailRequest) (SendEmailInput, error) {
	claimed, err := sendContextFrom((*string)(req.CommunicationContext),
		req.MarketingPurpose, req.OperatorReason, req.Evidence)
	if err != nil {
		return SendEmailInput{}, err
	}
	if claimed.evidence.RecipientCountries, err = countryOverridesFrom(req.RecipientCountries); err != nil {
		return SendEmailInput{}, err
	}
	in := claimed.applyTo(sendInputFrom(
		req.To, req.Cc, req.Bcc, req.Subject, req.Body, req.HtmlBody, req.AttachmentIds,
		legacyPurposeOf(req.ConsentPurpose), req.DraftRef,
	))
	in.MailDraftID = optionalID(req.MailDraftId)
	in.Replaces = optionalID(req.ReplacesScheduledSendId)
	in.FromConnection = optionalID(req.FromConnectionId)
	return in, nil
}

// SendContextInput is what a NON-HTTP transport says about why it is writing.
//
// The MCP tool surface cannot reach the generated request types, and must not
// grow a second validator — a door validating its own claims differently is
// how one surface ends up able to say what another cannot. So the wire shape
// is decoded here and the same refusals apply, whichever transport asked.
type SendContextInput struct {
	Context          string
	MarketingPurpose string
	OperatorReason   string
	Evidence         SendEvidenceInput
}

// SendEvidenceInput is a non-HTTP caller's evidence, as STRINGS.
//
// Unparsed on purpose: the HTTP door hands the shared validator typed uuids
// that its own decoder already refused a malformed one for, and a tool caller
// has had no such pass. Parsing here means one spelling of "that is not a
// record id" for both doors instead of a tool surface that accepts a
// nonsense id and a validator that later cannot find it.
type SendEvidenceInput struct {
	InvoiceID  string
	ContractID string
	DealID     string
}

// ApplyContext validates a non-HTTP caller's claim and puts it on the send
// input. The refusals are the ones sendContextFrom applies: an unknown
// category, a category reserved for the installation's own notices, and an
// operator reason longer than the contract allows.
func ApplyContext(in SendEmailInput, claim SendContextInput) (SendEmailInput, error) {
	decoded, err := decodeSendContext(claim)
	if err != nil {
		return SendEmailInput{}, err
	}
	return decoded.applyTo(in), nil
}

// ApplyChannelContext is the channel twin. The two inputs are different structs
// and share this one validation for the reason the mail and channel doors share
// everything else they can: a claim an agent may not make on one transport must
// not become makeable by choosing the other.
func ApplyChannelContext(in SendMessageInput, claim SendContextInput) (SendMessageInput, error) {
	decoded, err := decodeSendContext(claim)
	if err != nil {
		return SendMessageInput{}, err
	}
	in.Context = decoded.category
	in.MarketingPurpose = decoded.marketing
	in.OperatorReason = decoded.reason
	in.Evidence = decoded.evidence
	return in, nil
}

// decodeSendContext runs the shared refusals over an already-typed claim.
func decodeSendContext(claim SendContextInput) (sendContext, error) {
	var category *string
	if claim.Context != "" {
		category = &claim.Context
	}
	decoded, err := sendContextFrom(category, &claim.MarketingPurpose, &claim.OperatorReason, nil)
	if err != nil {
		return sendContext{}, err
	}
	// Parsed HERE, so a malformed id is refused at the door rather than
	// resolving to the zero uuid and failing later as "no such record". The
	// HTTP door's decoder has already done this for its own callers; this is
	// the same refusal for the ones that never passed through it.
	//
	// Nothing about the evidence is TRUSTED by parsing it. The engine still
	// reads each named record and asks whether it supports the category —
	// naming one widens nothing.
	evidence, err := decodeSendEvidence(claim.Evidence)
	if err != nil {
		return sendContext{}, err
	}
	decoded.evidence = evidence
	return decoded, nil
}

// decodeSendEvidence parses a non-HTTP caller's record ids.
func decodeSendEvidence(in SendEvidenceInput) (commsauthz.Evidence, error) {
	var out commsauthz.Evidence
	for _, field := range []struct {
		name string
		raw  string
		onto *ids.UUID
	}{
		{"invoice_id", in.InvoiceID, &out.InvoiceID},
		{"contract_id", in.ContractID, &out.ContractID},
		{"deal_id", in.DealID, &out.DealID},
	} {
		if field.raw == "" {
			continue
		}
		parsed, err := ids.Parse(field.raw)
		if err != nil {
			return commsauthz.Evidence{}, &CommunicationContextError{
				// The FIELD too, not only the sentence. FieldFault defaults to
				// communication_context, so a caller who mistyped an evidence id
				// would be pointed at a field they got right.
				field:  "evidence." + field.name,
				Reason: "evidence." + field.name + " is not a record id",
			}
		}
		*field.onto = parsed
	}
	return out, nil
}

// legacyPurposeOf reads the deprecated purpose key a caller may still send.
//
// Omitted becomes the empty key, which claims nothing: the engine resolves the
// category from the record, and consults a purpose row only where the record
// supports no category on its own. An empty key reaching that fallback resolves
// no row and authorizes nothing, which is the same default-deny an unknown key
// has always produced. Omitting the claim is not a way past the gate.
func legacyPurposeOf(key *string) string {
	if key == nil {
		return ""
	}
	return *key
}
