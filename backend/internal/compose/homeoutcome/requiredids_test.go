// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// An omitted call_id is refused by name. The decoder leaves an absent required
// id at the zero UUID. That would reach the lookup and answer not found for a
// call the caller never named.

import (
	"context"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

func TestEveryRequiredUndoBodyIDIsNamedWhenAbsent(t *testing.T) {
	t.Parallel()
	_, err := Service{}.Undo(context.Background(), openapi_types.UUID{})
	if err == nil {
		t.Fatal("an omitted call_id was accepted")
	}
	if !strings.Contains(err.Error(), "call_id") {
		t.Fatalf("the refusal does not name call_id: %v", err)
	}
}
