// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"fmt"
	"strings"
	"time"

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

// aboutTheLead is the kinds of line that follow who has a lead.
var aboutTheLead = []string{KindWebsiteLead, KindLeadSLA}

// MoveWebsiteLeadLines points the announcements and reminders of a merged
// record at the one that took it over.
func (s *Store) MoveWebsiteLeadLines(ctx context.Context, tx pgx.Tx, from, to Target) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET target_type = $4, target_id = $5
		 WHERE kind = ANY($1) AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL`,
		aboutTheLead, from.Type, from.ID, to.Type, to.ID)
	if err != nil {
		return 0, fmt.Errorf("notices: moving a website lead's lines with its merge: %w", err)
	}
	return tag.RowsAffected(), nil
}

// WebsiteLeadLine is one colleague's standing announcement about a record.
type WebsiteLeadLine struct {
	ID        ids.UUID  `db:"id"`
	Recipient ids.UUID  `db:"recipient_user_id"`
	Key       string    `db:"dedupe_key"`
	Told      time.Time `db:"created_at"`
	// Named is how the line names the lead to its reader, if it does.
	Named string `db:"named"`
}

// Post is the accepted post the line is about. False means its key names none.
func (l WebsiteLeadLine) Post() (ids.UUID, bool) {
	post, _, ok := postOfWebsiteLeadKey(KindWebsiteLead, l.Key)
	return post, ok
}

// WebsiteLeadLines lists the standing announcements about one record.
func (s *Store) WebsiteLeadLines(ctx context.Context, tx pgx.Tx, target Target) ([]WebsiteLeadLine, error) {
	return s.standingLines(ctx, tx, KindWebsiteLead, target)
}

// LeadReminders lists the standing reminders that one lead waits for a reply.
func (s *Store) LeadReminders(ctx context.Context, tx pgx.Tx, target Target) ([]WebsiteLeadLine, error) {
	return s.standingLines(ctx, tx, KindLeadSLA, target)
}

// ReadLeadReminders counts the reminders of an answered lead as read, since they
// ask nothing of anybody any more.
func (s *Store) ReadLeadReminders(ctx context.Context, tx pgx.Tx, target Target) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET read_at = now()
		 WHERE kind = $1 AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL AND read_at IS NULL`,
		KindLeadSLA, target.Type, target.ID)
	if err != nil {
		return 0, fmt.Errorf("notices: reading the reminders of an answered lead: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (s *Store) standingLines(ctx context.Context, tx pgx.Tx, kind string, target Target) ([]WebsiteLeadLine, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, recipient_user_id, dedupe_key, created_at, COALESCE(system_text #>> '{subject,args,-1,text}', '') AS named FROM notice
		 WHERE kind = $1 AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL AND dedupe_key IS NOT NULL
		 ORDER BY created_at, id`, kind, target.Type, target.ID)
	if err != nil {
		return nil, fmt.Errorf("notices: listing who was told of a lead: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[WebsiteLeadLine])
}

// RetractWebsiteLeadOffer takes back one colleague's copy of a team's offer,
// for the line that tells them the record is theirs.
func (s *Store) RetractWebsiteLeadOffer(ctx context.Context, tx pgx.Tx, recipient ids.UserID, post ids.UUID) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE recipient_user_id = $1 AND dedupe_key = $2 AND retracted_at IS NULL`,
		recipient, WebsiteLeadClaimNoticeKey(post)); err != nil {
		return fmt.Errorf("notices: taking back an offer its reader was given: %w", err)
	}
	return nil
}

// RetractWebsiteLeadLines takes back every announcement and reminder about a
// record that is closed. A post says the record has lost its owner instead: its
// offer stays with the colleagues named in still, and the reminders are not
// touched. Idempotent as Retract is.
func (s *Store) RetractWebsiteLeadLines(ctx context.Context, tx pgx.Tx, target Target, post ids.UUID, still []ids.UUID) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	kinds := aboutTheLead
	if !post.IsZero() {
		kinds = []string{KindWebsiteLead}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE kind = ANY($1) AND target_type = $2 AND target_id = $3 AND retracted_at IS NULL
		   AND (dedupe_key = $4 AND recipient_user_id = ANY($5)) IS NOT TRUE`,
		kinds, target.Type, target.ID, WebsiteLeadClaimNoticeKey(post), still)
	if err != nil {
		return 0, fmt.Errorf("notices: taking back a website lead's lines: %w", err)
	}
	return tag.RowsAffected(), nil
}
