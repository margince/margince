// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H1

package gates

// A channel post links to one History entry by a query parameter. The server
// writes it (mailcopy) and the record page reads it (historyentry.ts). If the
// two spellings differ, every link opens the page at its top.

import (
	"regexp"
	"testing"

	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

const frontendHistoryEntry = "../frontend/src/lib/historyentry.ts"

func TestTheHistoryEntryParametersAreSpelledAlikeOnBothSides(t *testing.T) {
	t.Parallel()
	source := readFiscalSource(t, frontendHistoryEntry)
	for name, server := range map[string]string{"ENTRY_PARAM": mailcopy.HistoryEntryParam, "CHANGE_PARAM": mailcopy.HistoryChangeParam} {
		found := regexp.MustCompile(`export const ` + name + ` = "([^"]+)"`).FindStringSubmatch(source)
		if found == nil {
			t.Fatalf("no %s in %s: this gate can no longer see its subject", name, frontendHistoryEntry)
		}
		if found[1] != server {
			t.Errorf("%s in %s is %q, the server writes %q", name, frontendHistoryEntry, found[1], server)
		}
	}
}
