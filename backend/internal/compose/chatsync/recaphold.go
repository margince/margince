// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// holdNote holds the filed note when a recap hook asked to, and says whether
// the note is held. A note already held stays held whatever a later recap asks.
func holdNote(engine context.Context, tx pgx.Tx, acts *activities.Store, note commonapi.Activity, heldBy string) (bool, error) {
	if note.AudienceReason != nil && *note.AudienceReason == auth.RecapHeldReason {
		return true, nil
	}
	if heldBy == "" {
		return false, nil
	}
	return true, acts.HoldChatSummaryTx(engine, tx, ids.ActivityID{UUID: ids.UUID(note.Id)}, heldBy)
}

// withheldNote is the answer for a held note: who asked for the filing may
// learn it was filed, never what it says.
func withheldNote(note commonapi.Activity) commonapi.Activity {
	note.Subject, note.Body, note.Raw = nil, nil, nil
	return note
}
