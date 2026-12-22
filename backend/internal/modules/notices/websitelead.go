// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The two announcements of one website post: to the owner of its record, and
// to the team that may claim a record nobody owns.
const (
	websiteLeadKey      = KindWebsiteLead + ":"
	websiteLeadClaimKey = KindWebsiteLead + "_claim:"
)

// WebsiteLeadNoticeKey names the owner's announcement of an accepted post.
func WebsiteLeadNoticeKey(post ids.UUID) string { return websiteLeadKey + post.String() }

// WebsiteLeadClaimNoticeKey names the team's announcement of an accepted post.
func WebsiteLeadClaimNoticeKey(post ids.UUID) string { return websiteLeadClaimKey + post.String() }

// postOfWebsiteLeadKey reads back the post, and whether a team was told of it.
func postOfWebsiteLeadKey(kind, noticeKey string) (post ids.UUID, claim, ok bool) {
	if kind != KindWebsiteLead {
		return ids.Nil, false, false
	}
	text, claim := strings.CutPrefix(noticeKey, websiteLeadClaimKey)
	if !claim {
		var owned bool
		if text, owned = strings.CutPrefix(noticeKey, websiteLeadKey); !owned {
			return ids.Nil, false, false
		}
	}
	post, err := ids.Parse(text)
	return post, claim, err == nil
}

// MoveWebsiteLeadClaims points the team's announcements of a merged record at
// the one that took it over, which nobody may own yet.
func (s *Store) MoveWebsiteLeadClaims(ctx context.Context, tx pgx.Tx, from, to Target) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET target_type = $4, target_id = $5
		 WHERE kind = $1 AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL AND starts_with(dedupe_key, $6)`,
		KindWebsiteLead, from.Type, from.ID, to.Type, to.ID, websiteLeadClaimKey)
	if err != nil {
		return 0, fmt.Errorf("notices: moving a website lead's offer with its merge: %w", err)
	}
	return tag.RowsAffected(), nil
}

// RetractWebsiteLeadClaims takes back the team's announcements of one record
// once keep owns it. A nil keep takes back every copy, for a record nobody can
// claim any more. Idempotent as Retract is.
func (s *Store) RetractWebsiteLeadClaims(ctx context.Context, tx pgx.Tx, target Target, keep *ids.UUID) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE kind = $1 AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL
		   AND starts_with(dedupe_key, $4) AND recipient_user_id IS DISTINCT FROM $5`,
		KindWebsiteLead, target.Type, target.ID, websiteLeadClaimKey, keep)
	if err != nil {
		return 0, fmt.Errorf("notices: taking back a claimed website lead: %w", err)
	}
	return tag.RowsAffected(), nil
}
