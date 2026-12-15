// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A filing that waits for another writer records nothing, so it needs no
// transaction: a nil one proves the account's health is left alone.
func TestAFilingThatWaitsForAnotherWriterRecordsNoResult(t *testing.T) {
	for _, waiting := range []error{
		ErrBusinessReplyInFlight,
		fmt.Errorf("filing the copy: %w", ErrBusinessReplyCopyRaced),
	} {
		if err := RecordChatResultTx(t.Context(), nil, ids.NewV7(), waiting); err != nil {
			t.Errorf("recording %v = %v, want nothing recorded", waiting, err)
		}
	}
}
