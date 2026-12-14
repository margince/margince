// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package buyerreadiness names the ways a buyer shows readiness to buy
// without asking for anything. The signal extractor writes them, and the deal
// standing counts them, so both read this one list.
package buyerreadiness

import "slices"

// SignalKind is the signal row kind that stores one piece of readiness.
const SignalKind = "buying_intent"

// FieldKey is the key under which a signal's evidence names the readiness kind.
const FieldKey = "readiness_kind"

// The readiness kinds. Each is something the buyer said, not something they did.
const (
	BudgetConfirmed     = "budget_confirmed"
	LegalCleared        = "legal_cleared"
	SigningCopyAsked    = "signing_copy_asked"
	InvoiceAddressAsked = "invoice_address_asked"
	StartDateAsked      = "start_date_asked"
	ContractTermsAsked  = "contract_terms_asked"
	ProcurementAsked    = "procurement_asked"
)

// Kinds is the closed set, in the order the prompt lists it.
var Kinds = []string{BudgetConfirmed, LegalCleared, SigningCopyAsked, InvoiceAddressAsked, StartDateAsked, ContractTermsAsked, ProcurementAsked}

// SoftSignalWeight is what one softer signal adds to a deal's place among deals
// of the same state. It is small and only breaks ties. It sets no date and
// never makes a deal Act now. It never outranks an explicit request, because
// the state decides the order before any weight does.
const SoftSignalWeight = 0.1

// Soft reports whether kind is a question the buyer asks on the way to buying,
// and not a statement that the way is clear.
func Soft(kind string) bool {
	switch kind {
	case InvoiceAddressAsked, StartDateAsked, ContractTermsAsked, ProcurementAsked:
		return true
	}
	return false
}

// Valid reports whether kind is one of Kinds. A deal-room download is not one.
func Valid(kind string) bool { return slices.Contains(Kinds, kind) }
