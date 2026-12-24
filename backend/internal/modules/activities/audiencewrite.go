// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// validAudienceMembers checks the audience is one the contract names and reads
// the members a `selected` audience lists.
func validAudienceMembers(in SetAudienceInput) ([]AudienceMember, error) {
	if !commonapi.ActivityAudience(in.Audience).Valid() {
		return nil, &InvalidAudienceError{Audience: in.Audience}
	}
	return audienceMembersFor(in)
}

// audienceStays is true when the write would leave the audience as it is. A
// held row never counts as unchanged, so it still meets its 423.
func audienceStays(current map[string]any, audience, reason string, members []AudienceMember, held bool) bool {
	moved, _ := storekit.ChangedColumns(current, audienceImageOf(audience, reason, members))
	return len(moved) == 0 && !held
}

// replaceReadableMembers writes the member rows, then refuses an audience that
// leaves the message with no human reader.
func replaceReadableMembers(ctx context.Context, tx pgx.Tx, id ids.ActivityID, members []AudienceMember, audience string) error {
	if err := replaceAudienceMembers(ctx, tx, id, members); err != nil {
		return err
	}
	reachable, err := auth.ActivityHasAReaderTx(ctx, tx, id.UUID)
	if err != nil {
		return err
	}
	if !reachable {
		return &OrphanedAudienceError{Audience: audience}
	}
	return nil
}

// audienceRowState is what locking and authorizing an audience write learned
// about the row.
type audienceRowState struct {
	held         bool
	internalMail bool
}

// admitAudienceWrite refuses a write to a captured message's audience, then
// checks the version and that every member exists. A held row or internal mail skips the first.
func admitAudienceWrite(ctx context.Context, tx pgx.Tx, id ids.ActivityID, ifVersion *int64, members []AudienceMember, row audienceRowState) error {
	if !row.held && !row.internalMail {
		if err := refuseCapturedAudienceWrite(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := ensureVersion(ctx, tx, id, ifVersion, row.held); err != nil {
		return err
	}
	return ensureAudienceSubjectsExist(ctx, tx, members)
}
