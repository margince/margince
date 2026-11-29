// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"errors"
	"testing"
)

// Only a fault makes the database refuse, so the refusal is injected here. What
// a stored state reads back as is proven against Postgres in
// installationstate_integration_test.go.
func TestAFailedStateWriteIsReported(t *testing.T) {
	refused := errors.New("the connection is gone")
	tx := &fakeTx{execErr: refused}
	ctx := context.Background()
	const key = InstallationStateKey("a_pass_under_test")
	if err := StoreInstallationStateTx(ctx, tx, key, struct{}{}); !errors.Is(err, refused) {
		t.Errorf("a failed store answered %v, want the cause", err)
	}
	if _, err := LockInstallationStateTx(ctx, tx, key, struct{}{}); !errors.Is(err, refused) {
		t.Errorf("a failed lock answered %v, want the cause", err)
	}
}

// The company key survives a reset whether or not the stored-key row exists,
// and each kept row comes back as it was stored.
func TestAResetKeepsTheCompanyKeyWhateverElseIsMissing(t *testing.T) {
	company := []byte(`{"id":"00000000-0000-7000-8000-000000000002","created_at":"2025-06-01T00:00:00Z"}`)
	archived := []byte(`{"rows":[{"id":"00000000-0000-7000-8000-000000000001"}]}`)
	tx := &stateTx{rows: map[string][]byte{
		string(StateCompany):            company,
		string(StateArchivedWorkspaces): archived,
		"a_pass_under_test":             []byte(`{}`),
	}}
	kept, err := KeptInstallationFactsTx(context.Background(), tx)
	if err != nil {
		t.Fatalf("reading the kept facts: %v", err)
	}
	tx.rows = map[string][]byte{}
	if err := kept.RestoreTx(context.Background(), tx); err != nil {
		t.Fatalf("restoring: %v", err)
	}
	if got := string(tx.rows[string(StateCompany)]); got != string(company) {
		t.Errorf("the company key came back as %q, want %q", got, company)
	}
	if got := string(tx.rows[string(StateArchivedWorkspaces)]); got != string(archived) {
		t.Errorf("the archived list came back as %q, want %q", got, archived)
	}
	if _, stored := tx.rows[string(StateStoredKeyWorkspace)]; stored {
		t.Error("a stored-key row appeared that was never there")
	}
	if _, stored := tx.rows["a_pass_under_test"]; stored {
		t.Error("a pass's own bookkeeping came back, but a reset starts those over")
	}
}
