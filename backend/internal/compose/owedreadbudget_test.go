// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"log/slog"
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
)

// Both owed-pass engines run their store under the pass's own statement
// budget, not the general ceiling.
func TestOwedPassEnginesReadUnderTheirOwnStatementBudget(t *testing.T) {
	t.Parallel()
	budgets := map[string]*activities.Store{
		"classifier": NewOwedClassifier(nil, nil, nil, slog.Default()).store,
		"settler":    NewRequestSettler(nil, nil, nil, slog.Default()).store,
	}
	for name, store := range budgets {
		if got := store.StatementBudget(); got != activities.OwedReadBudget {
			t.Errorf("%s reads under %s, want %s", name, got, activities.OwedReadBudget)
		}
	}
}
