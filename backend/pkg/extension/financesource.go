// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

// The finance-source surface: a unit supplying read access to one accounting
// system, which the core mirrors into its finance tables. The core owns the
// connection, the customer mapping, the sync and every derived figure. The
// unit owns only how to reach its vendor, credentials included.

import (
	"context"
	"errors"
	"fmt"

	"github.com/margince/margince/backend/pkg/extension/accounting"
)

// ErrVendorUnreachable is a vendor that gave no usable answer for now. That is
// a transport failure, a timeout, a 5xx or a rate limit that outlived the
// unit's own retries. Wrap it: `fmt.Errorf("%w: ...", extension.ErrVendorUnreachable)`.
// The core then reads the failure as the vendor's outage, which the next pass
// retries. Unwrapped, it is a fault the core cannot classify. A finance
// source's reads are where the core reads it.
var ErrVendorUnreachable = errors.New("extension: the vendor gave no usable answer")

// FinanceSource is one accounting system a unit can read.
//
// Check, Customers and InvoicesFor are required, and every function only
// reads. Each gets a fresh Runtime for the call. A credential the unit keeps in
// Secrets is read where it is spent, and a refreshed token is stored back the
// same way.
type FinanceSource struct {
	// Provider is the source's key, stored on the workspace's connection and
	// on every row the mirror writes. It follows Channel.Provider's grammar
	// (`^[a-z][a-z0-9_]*$`, 32 runes) and is unique across the composed set.
	Provider string

	// DisplayName is the source's name as a reader knows it ("Demo accounting"),
	// shown wherever the core names the source. Empty names no source.
	DisplayName string

	// Check answers whether the source can be read now, without reading the
	// ledger. Nil means yes. The core calls it when an administrator connects
	// the source, so wrong credentials show at once rather than six hours later.
	Check FinanceCheck

	// Customers lists the source's whole customer directory.
	Customers FinanceCustomers

	// InvoicesFor answers one customer's invoices and payments.
	InvoicesFor FinanceInvoices

	// InvoiceDocument returns one invoice's own document, named by the
	// ExternalID the unit gave it in a Ledger. Optional: a source without
	// documents leaves it nil, and the finance card offers none.
	InvoiceDocument FinanceInvoiceDocument
}

// FinanceCheck answers whether the source can be read now.
type FinanceCheck func(ctx context.Context, rt Runtime, conn accounting.Connection) error

// FinanceCustomers lists the source's customer directory.
type FinanceCustomers func(ctx context.Context, rt Runtime, conn accounting.Connection) ([]accounting.Customer, error)

// FinanceInvoices answers one customer's ledger.
type FinanceInvoices func(ctx context.Context, rt Runtime, conn accounting.Connection, externalCustomerID string) (accounting.Ledger, error)

// FinanceInvoiceDocument returns one invoice's document. The core serves only a
// PDF of at most 20 MiB. A unit reads the vendor's answer through that limit.
type FinanceInvoiceDocument func(ctx context.Context, rt Runtime, conn accounting.Connection, externalInvoiceID string) (accounting.Document, error)

// Validate enforces the provider grammar and that Check, Customers and
// InvoicesFor are present.
// A provider claimed by two units is a rule about the composed set, which the
// boot resolves.
func (s FinanceSource) Validate() error {
	if !providerGrammar.MatchString(s.Provider) || len([]rune(s.Provider)) > maxProviderLength {
		return fmt.Errorf("%w: finance source provider %q must start with a letter, hold only lower-case letters, digits and underscores, and be at most %d characters",
			ErrInvalid, s.Provider, maxProviderLength)
	}
	if s.Check == nil || s.Customers == nil || s.InvoicesFor == nil {
		return fmt.Errorf("%w: finance source %q must declare Check, Customers and InvoicesFor — the core calls each of them",
			ErrInvalid, s.Provider)
	}
	return nil
}
