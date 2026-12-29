// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import "testing"

// sharesAnAcquirersName reports a call that has an acquirer's name and takes no
// connection. Its argument count tells the two apart: BatchResults.Tx takes
// none, and storekit.Workspace takes the borrowed transaction after ctx.
func sharesAnAcquirersName(called string, args int) bool {
	switch called {
	case "Tx":
		return args == 0
	case "Workspace":
		return args > 1
	default:
		return false
	}
}

// The company is named on the borrowed transaction. The handle's own lookup
// asks the pool once its proof has lapsed, even when no other line does.
func TestTheGateSeesACompanyLookupInsideTheCallersTransaction(t *testing.T) {
	t.Parallel()
	const pooled = fixtureImports + `
func (s *Store) HandOffTx(ctx context.Context, tx pgx.Tx) error {
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return err
	}
	return enqueue(ctx, tx, company)
}
`
	assertGateReads(t, pooled, "HandOffTx", "Workspace")

	const borrowed = fixtureImports + `
func (s *Store) HandOffTx(ctx context.Context, tx pgx.Tx) error {
	company, err := storekit.Workspace(ctx, tx)
	if err != nil {
		return err
	}
	return enqueue(ctx, tx, company)
}
`
	assertGateReads(t, borrowed, "HandOffTx")
}
