// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// Carrying the evidence a message was staged on to the phase that sends it.
//
// The transmit phase re-asks the whole question, which is the design: a thread
// can be archived and a deal can close while a delivery waits in the queue, so
// the answer must be taken again against the record as it is now. But re-asking
// needs the same INPUTS. stagedRequestFor rebuilt the question from the claimed
// category and the thread key alone, so a message supported by a named invoice
// or contract arrived at transmit with a zero id, found no document, and fell
// through to whatever the legacy purpose key said.
//
// While the transactional class allowed unconditionally that fall-through hid
// the loss: the invoice went out on the purpose key rather than on the invoice,
// and the two answers agreed by accident. They no longer do.
//
// WHAT IS CARRIED IS THE POINTER, NEVER THE VERDICT. An id is a question to ask
// again — is this invoice still live, is this contact still employed there — and
// every one of those checks runs at transmit exactly as it ran at staging. The
// resolution itself is deliberately not carried, for the reason stagedClaims
// gives: it would let a message ride an answer the record no longer supports.

import (
	"encoding/json"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
)

// stagedEvidence is the wire shape of communication_decision.evidence.
//
// Written with explicit json tags and omitempty so a row carries only the ids
// that were actually named: an absent key and a zero uuid mean the same thing
// to the reader, and the sparse form is what makes the column readable to a
// human looking at a decision row.
type stagedEvidence struct {
	PolicyRevision string                     `json:"policy_revision,omitempty"`
	FooterDigest   string                     `json:"footer_digest,omitempty"`
	FooterFindings []commsauthz.FooterFinding `json:"footer_findings,omitempty"`
	ActivityID     *ids.UUID                  `json:"activity_id,omitempty"`
	DealID         *ids.UUID                  `json:"deal_id,omitempty"`
	InvoiceID      *ids.UUID                  `json:"invoice_id,omitempty"`
	ContractID     *ids.UUID                  `json:"contract_id,omitempty"`
	ConsentEventID *ids.UUID                  `json:"consent_event_id,omitempty"`
	BasisID        *ids.UUID                  `json:"basis_id,omitempty"`
	LeadID         *ids.UUID                  `json:"lead_id,omitempty"`
	AuthoredOffer  bool                       `json:"authored_offer,omitempty"`
	QuotedAnchorID *ids.UUID                  `json:"quoted_anchor_id,omitempty"`
	// StatedCountry is the country the sender stated for this row's recipient,
	// "" for one they cleared and absent for none. The row's own address names
	// the recipient; the column never holds one, so erasure has nothing here.
	StatedCountry *string `json:"stated_country,omitempty"`
	// SenderCountry is the sending entity's data-protection country the row
	// was judged under, so transmit judges under the same one.
	SenderCountry string `json:"sender_country,omitempty"`
	// AdvertisingFooter says whether the staged body carried the advertising
	// duties. Absent when the caller stated neither, or staged before this key.
	AdvertisingFooter *bool `json:"advertising_footer,omitempty"`
}

// stagedFooterClaim is what the caller stated about the body's advertising
// duties, nil when it stated nothing: only a stated footer is recorded as one.
func stagedFooterClaim(req commsauthz.Request) *bool {
	switch {
	case req.OmitsAdvertisingDuties:
		carried := false
		return &carried
	case req.CarriesAdvertisingDuties:
		carried := true
		return &carried
	}
	return nil
}

// evidenceJSON renders the evidence a caller named for storage on the decision
// row. No evidence and a nil footer render as {}, the column's own default.
func evidenceJSON(e commsauthz.Evidence, sender jurisdiction.Code, footer *bool) ([]byte, error) {
	out, err := json.Marshal(stagedEvidence{
		PolicyRevision:    e.PolicyRevision,
		FooterFindings:    e.FooterFindings,
		FooterDigest:      e.FooterDigest,
		ActivityID:        nonZeroID(e.ActivityID),
		DealID:            nonZeroID(e.DealID),
		InvoiceID:         nonZeroID(e.InvoiceID),
		ContractID:        nonZeroID(e.ContractID),
		ConsentEventID:    nonZeroID(e.ConsentEventID),
		BasisID:           nonZeroID(e.BasisID),
		LeadID:            nonZeroID(e.LeadID),
		AuthoredOffer:     e.AuthoredOffer,
		QuotedAnchorID:    nonZeroID(e.QuotedAnchorID),
		StatedCountry:     statedCountryJSON(e.RecipientCountries),
		SenderCountry:     string(sender),
		AdvertisingFooter: footer,
	})
	if err != nil {
		return nil, fmt.Errorf("consent: render the staged evidence: %w", err)
	}
	return out, nil
}

// evidenceFrom reads back what evidenceJSON wrote for the recipient at address.
//
// A row whose evidence cannot be parsed yields NO evidence rather than an
// error. Every id it holds is re-validated at transmit anyway, so the worst an
// unreadable column can do is send the message down the same path it took
// before this file existed — a review naming what could not be evidenced.
// Failing the dispatch instead would turn one malformed row into a stuck
// delivery.
// stagedSenderFrom is the sender's country a staged row was judged under, or
// empty for a row staged before it was recorded.
func stagedSenderFrom(raw []byte) jurisdiction.Code {
	var in stagedEvidence
	if len(raw) == 0 || json.Unmarshal(raw, &in) != nil {
		return ""
	}
	return jurisdiction.Code(in.SenderCountry)
}

// stagedFooterFrom is whether the staged body carried the advertising footer,
// and whether the row recorded that at all.
func stagedFooterFrom(raw []byte) (carried, recorded bool) {
	var in stagedEvidence
	if len(raw) == 0 || json.Unmarshal(raw, &in) != nil || in.AdvertisingFooter == nil {
		return false, false
	}
	return *in.AdvertisingFooter, true
}

func evidenceFrom(raw []byte, address string) commsauthz.Evidence {
	if len(raw) == 0 {
		return commsauthz.Evidence{}
	}
	var in stagedEvidence
	if err := json.Unmarshal(raw, &in); err != nil {
		return commsauthz.Evidence{}
	}
	return commsauthz.Evidence{
		PolicyRevision:     in.PolicyRevision,
		FooterFindings:     in.FooterFindings,
		FooterDigest:       in.FooterDigest,
		ActivityID:         derefID(in.ActivityID),
		DealID:             derefID(in.DealID),
		InvoiceID:          derefID(in.InvoiceID),
		ContractID:         derefID(in.ContractID),
		ConsentEventID:     derefID(in.ConsentEventID),
		BasisID:            derefID(in.BasisID),
		LeadID:             derefID(in.LeadID),
		AuthoredOffer:      in.AuthoredOffer,
		QuotedAnchorID:     derefID(in.QuotedAnchorID),
		RecipientCountries: statedCountryFrom(in.StatedCountry, address),
	}
}

// statedCountryJSON keeps the one entry a decision holds. Its address is the
// decision's own recipient, so only the country is written.
func statedCountryJSON(stated []commsauthz.CountryOverride) *string {
	if len(stated) == 0 {
		return nil
	}
	return &stated[0].Country
}

func statedCountryFrom(stated *string, address string) []commsauthz.CountryOverride {
	if stated == nil {
		return nil
	}
	return []commsauthz.CountryOverride{{Address: address, Country: *stated}}
}

func nonZeroID(id ids.UUID) *ids.UUID {
	if id.IsZero() {
		return nil
	}
	return &id
}

func derefID(id *ids.UUID) ids.UUID {
	if id == nil {
		return ids.UUID{}
	}
	return *id
}
