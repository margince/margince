// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type outboundAudience struct {
	key          string
	readers      []principal.Principal
	conversation messaging.Conversation
	bot          string
}

func (w *Flusher) outboundAudience(ctx context.Context, chat chatlinks.Chat, link chatlinks.Link) (outboundAudience, error) {
	reader, ok := chat.(chatwire.RootReader)
	if !ok {
		return outboundAudience{}, messaging.ErrUnsupported
	}
	bot, err := chat.Me(ctx)
	if err != nil {
		return outboundAudience{}, err
	}
	audience, err := reader.Audience(ctx, link.ChannelSlug)
	if err != nil {
		return outboundAudience{}, err
	}
	key, err := messaging.AudienceKey(audience)
	if err != nil || audience.External || !audience.AudienceKnown {
		return outboundAudience{}, chatlinks.ErrAudienceNeedsReview
	}
	out := outboundAudience{key: key, conversation: audience, bot: bot.ID}
	err = database.WithTx(ctx, w.Pool, func(tx pgx.Tx) error {
		readers, err := outboundReaders(ctx, tx, w.Rbac, link, audience, bot.ID)
		out.readers = readers
		return err
	})
	return out, err
}

func (w *Flusher) outboundSource(ctx context.Context, link chatlinks.Link, id ids.UUID, audience outboundAudience) (sharedText, error) {
	var out sharedText
	err := database.WithTx(ctx, w.Pool, func(tx pgx.Tx) error {
		if err := auth.RequireReadForReaders(ctx, "activity", audience.readers...); err != nil {
			return err
		}
		for group := range auth.ReaderGroups(audience.readers) {
			args := []any{id}
			arg := func(value any) int { args = append(args, value); return len(args) }
			scope, err := auth.ScopeClauseForReaders(ctx, "activity", "a", arg, group...)
			if err != nil {
				return err
			}
			where := "a.id=$1"
			if scope != "" {
				where += " AND (" + scope + ")"
			}
			out, err = sharedRow(ctx, tx, where, "a.id", args...)
			if err != nil || !out.ok {
				return err
			}
		}
		filed, err := filedOnLink(ctx, tx, link, id)
		out.filed = filed
		return err
	})
	return out, err
}

// unfiledSource reports an activity item whose activity is no longer filed on
// the link's record. Every flush path consumes it without a post and marks it
// unfiled, so a later event of the activity reopens it (chatlinks.RecordEvent).
func unfiledSource(item chatlinks.Item, source sharedText) bool {
	return item.ActivityID != nil && !source.filed
}

// filedOnLink reports whether the activity is still filed on the record the
// link shows. The event that queued an item names the record at that moment,
// and a later move to another record must not post it here.
func filedOnLink(ctx context.Context, tx pgx.Tx, link chatlinks.Link, activity ids.UUID) (bool, error) {
	ref := linkRecord(link)
	where := map[string]string{
		chatlinks.RecordDeal:    "l.deal_id = $2",
		chatlinks.RecordCompany: "l.company_id = $2",
		chatlinks.RecordProject: "(l.project_id = $2 OR l.deal_id IN (SELECT id FROM deal WHERE project_id = $2))",
	}[ref.Type]
	if where == "" {
		return false, nil
	}
	var filed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = $1 AND `+where+`)`, activity, ref.ID).Scan(&filed)
	return filed, err
}

func outboundReaders(ctx context.Context, tx pgx.Tx, rbac identity.RbacObjects, link chatlinks.Link, audience messaging.Conversation, botID string) ([]principal.Principal, error) {
	ref := linkRecord(link)
	viewers, err := Viewers(rbac)(ctx, tx, ref.Type, ref.ID, nil)
	if err != nil {
		return nil, err
	}
	byEmail := map[string]ids.UUID{}
	for _, viewer := range viewers {
		byEmail[correspondence.Fold(viewer.Email)] = viewer.ID
	}
	members := []ids.UUID{}
	seen := map[ids.UUID]bool{}
	for _, member := range audience.Members {
		if member.ID == botID {
			continue
		}
		id, found := byEmail[correspondence.Fold(member.Email)]
		if !found || !member.Active || member.External || member.Bot || seen[id] {
			return nil, chatlinks.ErrAudienceNeedsReview
		}
		seen[id] = true
		members = append(members, id)
	}
	if len(members) == 0 {
		return nil, chatlinks.ErrAudienceNeedsReview
	}
	principals, err := identity.MemberPrincipalsTx(ctx, tx, rbac, members)
	if err != nil {
		return nil, err
	}
	readers := make([]principal.Principal, 0, len(members))
	for _, id := range members {
		member, live := principals[id]
		if !live {
			return nil, chatlinks.ErrAudienceNeedsReview
		}
		readers = append(readers, member)
	}
	return readers, nil
}
