// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dealsapi holds the deals tag's contract models.
package dealsapi

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// DealStatusCard is the stored deal card: every field of DealStatusReading
// except home_row. It is written by hand because no operation references it, so
// the generator prunes it. crm.yaml spells its fields out inside
// DealStatusReading, which keeps the status response a superset for the contract
// diff. TestDealStatusCardMatchesReading keeps the two field lists identical.
// The card holds no Money field: HomeDealRow, which does, stays on the reading.
type DealStatusCard struct {
	Blocker      *DealStatusCardSection         `json:"blocker,omitempty"`
	Buyer        *DealStatusCardSection         `json:"buyer,omitempty"`
	DealId       openapi_types.UUID             `json:"deal_id"` //nolint:staticcheck // mirrors the generated DealStatusReading, whose field is spelled DealId
	Evidence     *DealAdviceEvidence            `json:"evidence,omitempty"`
	GeneratedAt  time.Time                      `json:"generated_at"`
	GeneratedBy  commonapi.WrittenBy            `json:"generated_by"`
	MailCoverage *commonapi.MailCaptureCoverage `json:"mail_coverage,omitempty"`
	Next         *DealStatusCardMove            `json:"next,omitempty"`
	OurReply     *commonapi.RequestReply        `json:"our_reply,omitempty"`
	ReplyTo      *openapi_types.UUID            `json:"reply_to,omitempty"`

	RequestBasis *commonapi.WorkEvidenceBasis `json:"request_basis,omitempty"`
	Story        DealStatusCardSection        `json:"story"`
	Verdict      *DealStatusCardVerdict       `json:"verdict,omitempty"`
}
