// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// followUpAsk is one overnight follow-up task and the mail it names, with the
// deal the task is filed on.
type followUpAsk struct {
	row int
	followUpThread
}

// followUpThread is a mail's thread as one deal holds it. A mail filed on two
// deals has a thread per deal, because each keeps only the mails filed on it.
type followUpThread struct {
	mail, deal ids.UUID
}

// WithFollowUpMail sets follow_up_mail_id on the overnight follow-up tasks of a page.
// It names the newest mail of the evidence's thread that the reader may read.
// That mail must still be unanswered: the History badge's waiting_for_them move.
// Every other case leaves it absent, and the client drafts on the deal.
func WithFollowUpMail(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity, asOf time.Time) error {
	asks := followUpAsks(page)
	if len(asks) == 0 {
		return nil
	}
	threads, err := followUpThreads(ctx, tx, asks)
	if err != nil {
		return err
	}
	var candidates []ids.UUID
	for _, thread := range threads {
		candidates = append(candidates, thread...)
	}
	moves, err := MailMovesFor(ctx, tx, candidates, asOf)
	if err != nil {
		return err
	}
	for _, ask := range asks {
		for _, candidate := range threads[ask.followUpThread] {
			move, readable := moves[candidate]
			if !readable {
				continue
			}
			if move == crmcontracts.EmailSummaryMoveWaitingForThem {
				id := openapi_types.UUID(candidate)
				page[ask.row].FollowUpMailId = &id
			}
			break
		}
	}
	return nil
}

// followUpAsks names the mail of each readable overnight follow-up task.
// An older task keeps its mail in source_id. That mail counts only when
// source_id names the task's own deal.
func followUpAsks(page []crmcontracts.Activity) []followUpAsk {
	var asks []followUpAsk
	for i := range page {
		task := page[i]
		available := task.ContentState != nil && *task.ContentState == crmcontracts.ActivityContentStateAvailable
		if task.Kind != crmcontracts.ActivityKindTask || !available ||
			task.SourceSystem == nil || *task.SourceSystem != provenance.OvernightReconcileSource {
			continue
		}
		deal, found := dealLinkOf(task)
		if !found {
			continue
		}
		mail, named := followUpMailOf(task, deal)
		if named {
			asks = append(asks, followUpAsk{row: i, mail: mail, deal: deal})
		}
	}
	return asks
}

func dealLinkOf(task crmcontracts.Activity) (ids.UUID, bool) {
	for _, link := range valueOr(task.Links) {
		if link.EntityType == crmcontracts.ActivityLinkEntityTypeDeal {
			return ids.UUID(link.EntityId), true
		}
	}
	return ids.UUID{}, false
}

func followUpMailOf(task crmcontracts.Activity, deal ids.UUID) (ids.UUID, bool) {
	if task.SourceActivityId != nil {
		return ids.UUID(*task.SourceActivityId), true
	}
	if task.SourceId == nil {
		return ids.UUID{}, false
	}
	sourceDeal, mail, ok := provenance.ParseFollowUpSourceID(*task.SourceId)
	return mail, ok && sourceDeal == deal
}

// followUpThreads reads, for each asked mail, the live mails of its thread
// that are filed on the task's deal, newest first. The mail itself must be
// live and filed there, or it has no thread to answer. The reader's gate is
// applied by MailMovesFor over the ids this returns.
func followUpThreads(ctx context.Context, tx pgx.Tx, asks []followUpAsk) (map[followUpThread][]ids.UUID, error) {
	mails := make([]ids.UUID, len(asks))
	deals := make([]ids.UUID, len(asks))
	for i, ask := range asks {
		mails[i], deals[i] = ask.mail, ask.deal
	}
	rows, err := tx.Query(ctx, `SELECT want.mail, want.deal, t.id
  FROM unnest($1::uuid[], $2::uuid[]) AS want(mail, deal)
  JOIN activity m ON m.id = want.mail AND m.kind = 'email' AND m.archived_at IS NULL AND m.restricted_at IS NULL AND m.hidden_at IS NULL
  JOIN activity t ON t.kind = 'email' AND t.archived_at IS NULL AND t.restricted_at IS NULL AND t.hidden_at IS NULL
   AND (t.id = m.id OR (coalesce(m.thread_key, '') <> '' AND t.thread_key = m.thread_key
        AND t.channel_provider IS NOT DISTINCT FROM m.channel_provider))
 WHERE EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = m.id AND l.deal_id = want.deal)
   AND EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = t.id AND l.deal_id = want.deal)
 ORDER BY want.mail, want.deal, t.occurred_at DESC, t.id DESC`, mails, deals)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the thread of a follow-up's mail: %w", err)
	}
	defer rows.Close()
	out := map[followUpThread][]ids.UUID{}
	for rows.Next() {
		var thread followUpThread
		var candidate ids.UUID
		if err := rows.Scan(&thread.mail, &thread.deal, &candidate); err != nil {
			return nil, fmt.Errorf("activities: reading the thread of a follow-up's mail: %w", err)
		}
		out[thread] = append(out[thread], candidate)
	}
	return out, rows.Err()
}
