// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// handSentScheduledSend fires a scheduled message, then has the capture seam
// find the copy its author sent from their own mailbox a minute later.
func handSentScheduledSend(t *testing.T) (p *preflightEnv, id ids.UUID, store *comms.Store) {
	t.Helper()
	p = setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	now := clocktest.Now(t)
	id = p.scheduleFor(t, now.Add(2*time.Hour))
	p.makeDue(t, id)
	p.fire(t, id)
	ctx := p.privacyAdmin(t)
	delivery, _ := p.deliveryFor(t, p.releasedActivity(t, id))
	sentCopy := handsent.Copy{
		Seat: uuidOf(t, p.user), Activity: ids.From[ids.ActivityKind](uuidOf(t, p.activityID)), Provider: "gmail",
	}
	var created time.Time
	if err := p.Owner.QueryRow(ctx, `
		UPDATE comms_outbound
		   SET connection_id = (SELECT id FROM capture_connection WHERE provider = 'gmail' AND user_id = $2)
		 WHERE id = $1
		RETURNING connection_id, subject, created_at, ARRAY(SELECT jsonb_array_elements_text(recipients))`,
		delivery, p.user).Scan(&sentCopy.Connection, &sentCopy.Subject, &created, &sentCopy.To); err != nil {
		t.Fatalf("reading the waiting delivery: %v", err)
	}
	sentCopy.SentAt = created.Add(time.Minute)
	store = comms.NewStore(p.DB(), func() time.Time { return now }, activities.NewStore(p.DB()))
	if err := p.DB().Tx(ctx, func(tx pgx.Tx) error { return store.AdoptHandSentTx(ctx, tx, sentCopy) }); err != nil {
		t.Fatalf("matching the hand-sent copy: %v", err)
	}
	return p, id, store
}

func (p *preflightEnv) eraseTheRecipient(t *testing.T) {
	t.Helper()
	eraser := privacy.NewEraser(compose.InstallationDB(p.Pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities)
	if err := eraser.EraseContact(p.privacyAdmin(t), uuidOf(t, p.contactID), "art-17"); err != nil {
		t.Fatalf("erasing the recipient: %v", err)
	}
}

func listsMessage(rows []listedSend, id ids.UUID) bool {
	for _, row := range rows {
		if row.ID == id.String() {
			return true
		}
	}
	return false
}

func TestAMessageItsAuthorSentByHandReadsSoAndIsFinished(t *testing.T) {
	t.Parallel()
	p, id, _ := handSentScheduledSend(t)
	if row := p.readScheduled(t, id); row.DeliveryStatus != "sent_by_hand" || row.CanSendAgain {
		t.Errorf("the hand-sent message reads %+v, want sent_by_hand with no Send again", row)
	}
	if listsMessage(p.listScheduled(t, "?open=true"), id) {
		t.Error("the open list still holds the hand-sent message")
	}
	if !listsMessage(p.scheduledHistory(t, "").Data, id) {
		t.Error("the history leaves out the hand-sent message")
	}

	// The scrub clears the reason, and the copy's id also stays on a send that
	// was resumed. Nothing left on the row proves the hand-sent copy.
	p.eraseTheRecipient(t)
	if row := p.readScheduled(t, id); row.DeliveryStatus != "privacy_stopped" {
		t.Errorf("after the erasure the message reads %+v, want privacy_stopped", row)
	}
}

func TestAPrivacyStopAfterSendItAnywayReadsAsThePrivacyStop(t *testing.T) {
	t.Parallel()
	p, id, store := handSentScheduledSend(t)
	ctx := p.privacyAdmin(t)
	activity := ids.From[ids.ActivityKind](p.releasedActivity(t, id))
	if err := p.DB().Tx(ctx, func(tx pgx.Tx) error {
		_, err := store.ResumeHandSentTx(ctx, tx, activity)
		return err
	}); err != nil {
		t.Fatalf("sending it anyway: %v", err)
	}
	if row := p.readScheduled(t, id); row.DeliveryStatus != "in_progress" {
		t.Fatalf("the resumed message reads %+v, want in progress", row)
	}
	p.eraseTheRecipient(t)
	var copyKept bool
	if err := p.Owner.QueryRow(context.Background(),
		`SELECT sent_by_hand_activity_id IS NOT NULL FROM comms_outbound WHERE activity_id = $1`, activity).Scan(&copyKept); err != nil || !copyKept {
		t.Fatalf("the delivery kept the hand-sent copy: %v, %v; without it this proves nothing", copyKept, err)
	}
	if row := p.readScheduled(t, id); row.DeliveryStatus != "privacy_stopped" {
		t.Errorf("the privacy stop reads %+v, want privacy_stopped", row)
	}
}
