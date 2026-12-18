// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// askTheHolder opens the question about the mail's conversation for the
// colleague of the deal world, the way the standing recompute does.
func askTheHolder(t *testing.T, e *testworkspace.TwoTeams, w dealWorld, mail, deal ids.UUID) {
	t.Helper()
	actor, _ := principal.Actor(w.ctx)
	system := principal.SystemActing(w.ctx, "system:deal-standing")
	err := database.WithTx(system, e.Pool, func(tx pgx.Tx) error {
		conversation, _, err := activities.HolderConversationTx(system, tx, mail, actor.UserID)
		if err != nil {
			return err
		}
		_, err = activities.NewStore(e.DB()).OpenHolderReviewTx(system, tx, activities.HeldConversation{
			Deal: deal, Conversation: conversation, Holder: actor.UserID, Epoch: mail, Newest: mail,
		})
		return err
	})
	if err != nil {
		t.Fatalf("asking the holder: %v", err)
	}
}

// A decline that answers for the whole conversation also keeps a later reply
// of it off the deal. A mail of another conversation is still filed there.
func TestADeclinedConversationKeepsItsLaterReplyOffTheDeal(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	deal := w.deal(t, "Acme rollout")
	env.sync(t, authenticated(mailFrom("alice@acme.example", "conv1@acme.example", "", "status"), "acme.example"))
	wantDeals(t, e, "conv1@acme.example", deal)

	body := `{"deal_id":"` + deal.String() + `","conversation":true}`
	askTheHolder(t, e, w, activityOf(t, e, "conv1@acme.example"), deal)
	if status, _ := decline(w.ctx, t, e, activityOf(t, e, "conv1@acme.example"), body); status != http.StatusOK {
		t.Fatalf("declining the conversation answered %d", status)
	}
	env.sync(t, authenticated(mailFrom("alice@acme.example", "conv2@acme.example", "conv1@acme.example", "Re: status"), "acme.example"))
	wantDeals(t, e, "conv2@acme.example")

	env.sync(t, authenticated(mailFrom("alice@acme.example", "conv3@acme.example", "", "another topic"), "acme.example"))
	wantDeals(t, e, "conv3@acme.example", deal)
}

// A message declined on its own first still records the conversation decline,
// so a later reply stays off the deal.
func TestAConversationDeclineAfterASingleDeclineStillKeepsItsLaterReplyOffTheDeal(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	deal := w.deal(t, "Acme rollout")
	env.sync(t, authenticated(mailFrom("alice@acme.example", "conv4@acme.example", "", "status"), "acme.example"))
	first := activityOf(t, e, "conv4@acme.example")
	if status, _ := decline(w.ctx, t, e, first, dealBody(deal)); status != http.StatusOK {
		t.Fatalf("declining the one message answered %d", status)
	}

	askTheHolder(t, e, w, first, deal)
	body := `{"deal_id":"` + deal.String() + `","conversation":true}`
	if status, _ := decline(w.ctx, t, e, first, body); status != http.StatusOK {
		t.Fatalf("declining the conversation answered %d", status)
	}
	env.sync(t, authenticated(mailFrom("alice@acme.example", "conv5@acme.example", "conv4@acme.example", "Re: status"), "acme.example"))
	wantDeals(t, e, "conv5@acme.example")
}
