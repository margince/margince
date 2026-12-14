// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A member's approval of an assistant's reply on a project conversation also
// covers filing the reply there. The approval pins a digest of the conversation's
// projects as the member read them. The write files the reply under a project
// only while that digest holds.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// replyAnchorType is the record type an approval of a reply pins its digest on.
const replyAnchorType = "activity"

// ReplyProjectFilingDigestTx digests the projects the conversation behind
// anchor is filed under. It is never empty, so an approval pinned on a
// conversation with no project differs from one pinned after a project arrived.
func ReplyProjectFilingDigestTx(ctx context.Context, tx pgx.Tx, anchor ids.UUID) (string, error) {
	projects, err := replyProjectsTx(ctx, tx, anchor)
	if err != nil {
		return "", err
	}
	return digestOfProjects(projects), nil
}

func replyProjectsTx(ctx context.Context, tx pgx.Tx, anchor ids.UUID) ([]ids.UUID, error) {
	column := linkColumn(linkEntityProject)
	rows, err := tx.Query(ctx, sprintf(
		`SELECT %s FROM activity_link WHERE activity_id = $1 AND entity_type = $2 ORDER BY %[1]s`, column),
		anchor, linkEntityProject)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the projects a conversation is filed under: %w", err)
	}
	projects, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading the projects a conversation is filed under: %w", err)
	}
	return projects, nil
}

func digestOfProjects(projects []ids.UUID) string {
	parts := make([]string, 0, len(projects)+1)
	parts = append(parts, "reply-project-filing/v1")
	for _, project := range projects {
		parts = append(parts, project.String())
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// releasedReplyProjects are the project links a released approval covers for a
// reply to anchor. That is every project the conversation is filed under,
// provided the set is the one the member approved. A conversation moved to
// another project since then covers none, and the filing is refused.
func releasedReplyProjects(ctx context.Context, tx pgx.Tx, anchor *ids.UUID) (map[ActivityLinkInput]bool, error) {
	covered := map[ActivityLinkInput]bool{}
	if anchor == nil {
		return covered, nil
	}
	approved, released := auth.ReleasedRecordContext(ctx, replyAnchorType, *anchor)
	if !released {
		return covered, nil
	}
	projects, err := replyProjectsTx(ctx, tx, *anchor)
	if err != nil || digestOfProjects(projects) != approved {
		return covered, err
	}
	for _, project := range projects {
		covered[ActivityLinkInput{EntityType: linkEntityProject, EntityID: project}] = true
	}
	return covered, nil
}

// refuseUncoveredReplyProjects refuses an assistant's reply when the
// conversation it answers is filed under a project that no release covers. It
// runs under the anchor's row lock, so a relink either committed before it, and
// is seen here, or waits for the reply. A project the caller may not see is
// passed over, so the answer never hints at it. A caller without project read
// sees none: the reply tier read the links through that grant too.
func refuseUncoveredReplyProjects(ctx context.Context, tx pgx.Tx, anchor *ids.UUID) error {
	if anchor == nil || !actsUnattended(ctx) || !auth.ReadGranted(ctx, linkEntityProject) {
		return nil
	}
	projects, err := replyProjectsTx(ctx, tx, *anchor)
	if err != nil || len(projects) == 0 {
		return err
	}
	covered, err := releasedReplyProjects(ctx, tx, anchor)
	if err != nil {
		return err
	}
	for _, project := range projects {
		link := ActivityLinkInput{EntityType: linkEntityProject, EntityID: project}
		if covered[link] {
			continue
		}
		switch err := mayCarry(ctx, tx, link); {
		case errors.Is(err, apperrors.ErrNotFound), errors.Is(err, apperrors.ErrPermissionDenied):
			continue
		case err != nil && !isUnattendedProjectFiling(err):
			return err
		case err != nil:
			return &apperrors.VersionSkewError{Message: "This conversation was filed under a project after the reply " +
				"was prepared, so nothing was sent. Send the reply again: it then waits for a member's approval."}
		}
	}
	return nil
}

func isUnattendedProjectFiling(err error) bool {
	_, refused := errors.AsType[*UnattendedProjectFilingError](err)
	return refused
}
