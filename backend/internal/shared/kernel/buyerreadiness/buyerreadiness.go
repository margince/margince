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
)

// Kinds is the closed set, in the order the prompt lists it.
var Kinds = []string{BudgetConfirmed, LegalCleared, SigningCopyAsked, InvoiceAddressAsked, StartDateAsked}

// Valid reports whether kind is one of Kinds. A deal-room download is not one.
func Valid(kind string) bool { return slices.Contains(Kinds, kind) }
