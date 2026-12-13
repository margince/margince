// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package crmcontracts

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// DealStatusCard is the stored deal card: every field of DealStatusReading
// except home_row. It is written by hand because crm.yaml spells the card's
// fields out inside the DealStatusReading schema, so the contract diff sees the
// GET /deals/{id}/status response as a strict superset of what it was, and no
// operation references DealStatusCard, so the generator prunes it.
// TestDealStatusCardMatchesReading keeps the two field lists identical.
// The card holds no Money field: HomeDealRow, which does, stays on the reading.
type DealStatusCard struct {
	Blocker      *DealStatusCardSection `json:"blocker,omitempty"`
	Buyer        *DealStatusCardSection `json:"buyer,omitempty"`
	DealId       openapi_types.UUID     `json:"deal_id"` //nolint:staticcheck // mirrors the generated DealStatusReading, whose field is spelled DealId
	Evidence     *DealAdviceEvidence    `json:"evidence,omitempty"`
	GeneratedAt  time.Time              `json:"generated_at"`
	GeneratedBy  WrittenBy              `json:"generated_by"`
	MailCoverage *MailCaptureCoverage   `json:"mail_coverage,omitempty"`
	Next         *DealStatusCardMove    `json:"next,omitempty"`
	OurReply     *RequestReply          `json:"our_reply,omitempty"`
	ReplyTo      *openapi_types.UUID    `json:"reply_to,omitempty"`

	RequestBasis *WorkEvidenceBasis     `json:"request_basis,omitempty"`
	Story        DealStatusCardSection  `json:"story"`
	Verdict      *DealStatusCardVerdict `json:"verdict,omitempty"`
}
