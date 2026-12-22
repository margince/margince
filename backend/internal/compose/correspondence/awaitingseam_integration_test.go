// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package correspondence

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func awaited(rows []attention.AwaitedReply, id ids.UUID) *attention.AwaitedReply {
	for i := range rows {
		if rows[i].ActivityID == id {
			return &rows[i]
		}
	}
	return nil
}

func TestOnlyTheSentMessageProducesFollowUpWork(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	now := time.Now()
	sent, met := integration.SeedFollowUps(t, e, now)
	seam := FollowUps{Activities: activities.NewStore(e.DB())}

	replies, cut, err := seam.AwaitingReplies(e.Admin(), now)
	if err != nil || cut {
		t.Fatalf("reading follow-ups: cut=%v err=%v", cut, err)
	}
	reply := awaited(replies, sent)
	if reply == nil {
		t.Fatalf("the unanswered message did not reach the lane; %d row(s) came back", len(replies))
	}
	if reply.EmailSummary == nil {
		t.Error("the follow-up carried no email summary, so the composer has nothing to draft from")
	}

	if awaited(replies, met) != nil {
		t.Fatal("the meeting generated an email reminder")
	}
}
