// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
	"github.com/margince/margince/backend/pkg/extension/accounting"
)

// A member who may read invoices but no settings still gets them, billed in the
// installation's currency.
func TestAnAccountingSourceIsToldTheBaseCurrencyForAnyFinanceReader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.WsExec(t, `INSERT INTO setting (key, value) VALUES ('installation.base_currency', '"VND"'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	reader := e.As(e.Rep1, nil, principal.Permissions{
		RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"finance": {Read: true}},
	})
	told := map[string]string{}
	provider := unitFinanceProvider{unit: "books", version: "1", deps: extensionRuntimeBinding{pool: e.Pool}, source: extension.FinanceSource{
		Provider: "books",
		InvoicesFor: func(_ context.Context, _ extension.Runtime, conn accounting.Connection, _ string) (accounting.Ledger, error) {
			told["ledger"] = conn.BaseCurrency
			return accounting.Ledger{}, nil
		},
		InvoiceDocument: func(_ context.Context, _ extension.Runtime, conn accounting.Connection, _ string) (accounting.Document, error) {
			told["document"] = conn.BaseCurrency
			return accounting.Document{}, nil
		},
	}}
	if _, err := provider.InvoicesFor(reader, "customer"); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.InvoiceDocument(reader, "invoice"); err != nil {
		t.Fatal(err)
	}
	for _, read := range []string{"ledger", "document"} {
		if told[read] != "VND" {
			t.Errorf("the %s read was told %q, want VND", read, told[read])
		}
	}
}
