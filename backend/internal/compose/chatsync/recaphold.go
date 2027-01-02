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
// the note is held, with the version the hold left it at. A note already held
// stays held. A later recap cannot change that.
func holdNote(engine context.Context, tx pgx.Tx, acts *activities.Store, note commonapi.Activity, heldBy string) (held bool, version int64, err error) {
	if note.AudienceReason != nil && *note.AudienceReason == auth.RecapHeldReason {
		return true, 0, nil
	}
	if heldBy == "" {
		return false, 0, nil
	}
	version, err = acts.HoldChatSummaryTx(engine, tx, ids.ActivityID{UUID: ids.UUID(note.Id)}, heldBy)
	return true, version, err
}

// withheldNote is the answer for a held note: who asked for the filing may
// learn it was filed, never what it says. It reads as any withheld row does:
// the safe markers stay and everything drawn from the content goes.
func withheldNote(note commonapi.Activity, version int64) commonapi.Activity {
	note.Subject, note.Body, note.Raw, note.SourceId, note.MeetingNotes = nil, nil, nil, nil, nil
	note.CanShareInternal, note.Language, note.ThreadKey, note.CaptureLabel = nil, nil, nil, nil
	note.AiAssisted, note.ChatEpisode, note.SystemDisplay, note.ColleagueIds = nil, nil, nil, nil
	note.AudienceReason = nil
	// Links were read as the system, so they may name records the caller cannot read.
	note.Links = nil
	withheld := commonapi.ActivityContentStateWithheld
	note.ContentState = &withheld
	if version > 0 {
		selected := commonapi.ActivityAudienceSelected
		note.Audience, note.Version = &selected, &version
	}
	return note
}
