// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The nil transaction shows that an oversized key never reaches the database.
func TestAKeyTooLongForItsIndexIsNotClaimed(t *testing.T) {
	key := MeetingIdentityKey(strings.Repeat("u", connector.MaxIndexedKeyBytes), "2026-09-23T10:00:00Z")

	held, err := ClaimIdentity(context.Background(), nil, ids.New[ids.ActivityKind](), IdentityKindMeeting, key, "connector:gcal")
	if err != nil || held {
		t.Fatalf("ClaimIdentity = %v, %v; want not claimed and no error", held, err)
	}
}
