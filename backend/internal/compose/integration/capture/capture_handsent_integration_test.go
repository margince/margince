// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestCapturedHandSentMailStopsOnlyOneMatchingWaitingDelivery(t *testing.T) {
	t.Parallel()
	for _, variant := range []string{"pending", "unattested_from", "parked", "overlapping_to_cc", "at_24_hours", "before_created", "different_to", "different_cc", "different_bcc", "matching_bcc", "prefixed_subject", "late", "other_connection", "handover", "ambiguous"} {
		t.Run(variant, func(t *testing.T) {
			t.Parallel()
			env := newCaptureEnv(t)
			e := env.e
			ctx := principal.WithActor(readerCtx(e.Rep1), principal.Principal{
				Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1, SeatType: principal.SeatFull,
				Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"activity": {Create: true, Read: true, Update: true}}, RowScope: principal.RowScopeAll},
			})
			stagedAt := time.Date(2026, 6, 4, 7, 59, 0, 0, time.UTC)
			if variant == "at_24_hours" {
				stagedAt = time.Date(2026, 6, 3, 8, 0, 0, 0, time.UTC)
			}
			if variant == "before_created" {
				stagedAt = time.Date(2026, 6, 4, 8, 1, 0, 0, time.UTC)
			}
			if variant == "late" {
				stagedAt = stagedAt.Add(-25 * time.Hour)
			}
			deliveries := comms.NewStore(e.DB(), func() time.Time { return stagedAt }, nil)
			var connection ids.UUID
			if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT id FROM capture_connection WHERE user_id = $1 AND provider = 'gmail' LIMIT 1`, e.Rep1).Scan(&connection)
			}); err != nil {
				t.Fatal(err)
			}
			if variant == "other_connection" {
				connection = ids.NewV7()
				if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, `INSERT INTO capture_connection(id,provider,user_id,status,account_label) VALUES($1,'gmail',$2,'connected','another@myco.example')`, connection, e.Rep1)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			count := 1
			if variant == "ambiguous" {
				count = 2
			}
			var staged []ids.UUID
			for range count {
				activity, _, err := activities.NewStore(e.DB()).LogActivity(ctx, activities.LogActivityInput{Kind: "email", Subject: new("intro"), Body: new("hello")})
				if err != nil {
					t.Fatal(err)
				}
				var delivery ids.UUID
				err = database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
					var err error
					stagedCc := []string{"copy@partner.example"}
					if variant == "overlapping_to_cc" {
						stagedCc = append(stagedCc, "buyer@partner.example")
					}
					var bcc []string
					if variant == "different_bcc" || variant == "matching_bcc" {
						bcc = []string{"blind@partner.example"}
					}
					delivery, err = deliveries.StageTx(ctx, tx, comms.StageInput{
						ActivityID: ids.From[ids.ActivityKind](ids.UUID(activity.Id)), Provider: "gmail", ConnectionID: connection,
						MessageID: ids.NewV7().String() + "@myco.example", Subject: " intro ", Body: "hello",
						Recipients: []string{"buyer@partner.example"}, Cc: stagedCc, Bcc: bcc,
					})
					return err
				})
				if err != nil {
					t.Fatal(err)
				}
				staged = append(staged, delivery)
				if variant == "parked" {
					if err := deliveries.Park(ctx, delivery, "retry ladder exhausted"); err != nil {
						t.Fatal(err)
					}
				}
				if variant == "handover" {
					if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
						_, err := tx.Exec(ctx, `UPDATE comms_outbound SET handover_at = $1 WHERE id = $2`, stagedAt, delivery)
						return err
					}); err != nil {
						t.Fatal(err)
					}
				}
			}
			to, cc := "buyer@partner.example", "copy@partner.example"
			if variant == "overlapping_to_cc" {
				cc = "buyer@partner.example, copy@partner.example"
			}
			if variant == "different_to" {
				to = "other@partner.example"
			}
			if variant == "different_cc" {
				cc = "other@partner.example"
			}
			raw := emailCC(captureOwner, "Mailbox owner", to, cc, "hand-sent@myco.example")
			if variant == "matching_bcc" {
				raw = []byte(strings.Replace(string(raw), "Subject: intro", "Bcc: blind@partner.example\r\nSubject: intro", 1))
			}
			if variant == "prefixed_subject" {
				raw = []byte(strings.Replace(string(raw), "Subject: intro", "Subject: Re: intro", 1))
			}
			env.syncSent(t, map[string]bool{"hand-sent@myco.example": variant != "unattested_from"}, raw)
			matched := variant == "pending" || variant == "parked" || variant == "overlapping_to_cc" || variant == "at_24_hours" || variant == "matching_bcc"
			for _, delivery := range staged {
				var status, reason string
				var sentCopy *ids.UUID
				if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
					return tx.QueryRow(ctx, `SELECT status, coalesce(reason, ''), sent_by_hand_activity_id FROM comms_outbound WHERE id = $1`, delivery).Scan(&status, &reason, &sentCopy)
				}); err != nil {
					t.Fatal(err)
				}
				if matched {
					if status != "parked" || reason != comms.SentByHandReason || sentCopy == nil {
						t.Fatalf("matching send remains %s/%s, copy=%v", status, reason, sentCopy)
					}
					if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
						var activityID ids.UUID
						if err := tx.QueryRow(ctx, `SELECT activity_id FROM comms_outbound WHERE id=$1`, delivery).Scan(&activityID); err != nil {
							return err
						}
						states, err := activities.EmailStatesFor(ctx, tx, []ids.UUID{activityID}, captureNow)
						if err != nil {
							return err
						}
						state := states[activityID]
						if state.Delivery.HandSentActivity == nil || *state.Delivery.HandSentActivity != *sentCopy || state.Delivery.HandSentProvider == nil || *state.Delivery.HandSentProvider != "gmail" || !state.Delivery.CanRetryDelivery {
							t.Fatalf("hand-sent presentation = %+v", state.Delivery)
						}
						if state.Move != "none" {
							t.Fatalf("stopped copy still awaits an answer: %s", state.Move)
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					outcome, _, err := comms.NewDispatcher(deliveries, nil, nil, nil, nil, nil, func() time.Time { return captureNow }, time.Hour, 3).DispatchWithWait(ctx, delivery)
					if err != nil || outcome != comms.OutcomeSkipped {
						t.Fatalf("stopped attempt ran: %v/%v", outcome, err)
					}
				} else if status != "pending" || sentCopy != nil {
					t.Fatalf("unmatched send changed: %s, copy=%v", status, sentCopy)
				}
			}
		})
	}
}

func TestSyncedHandSentMailHoldsTheScheduledMessageItRepeats(t *testing.T) {
	t.Parallel()
	for _, variant := range []string{"repeated", "attestation_missing", "scheduled_later"} {
		t.Run(variant, func(t *testing.T) {
			t.Parallel()
			env := newCaptureEnv(t)
			e := env.e
			// Every fixture mail is dated 4 June 2026, 08:00 UTC.
			scheduledAt := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
			if variant == "scheduled_later" {
				scheduledAt = time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)
			}
			var id ids.UUID
			if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(t.Context(), `
					INSERT INTO scheduled_send (scheduled_at, scheduled_tz, origin_kind, origin_links, payload, payload_version, scheduled_by, principal_kind, created_at)
					SELECT @created::timestamptz + interval '7 days', 'UTC', 'account', '[]',
					       jsonb_build_object('subject', 'intro', 'body', 'hello', 'consent_purpose', 'transactional', 'from_connection', c.id::text,
					         'recipients', '["buyer@partner.example","copy@partner.example"]'::jsonb, 'cc', '["copy@partner.example"]'::jsonb),
					       2, @seat, 'human', @created
					  FROM capture_connection c WHERE c.user_id = @seat AND c.provider = 'gmail'
					RETURNING id`, pgx.NamedArgs{"created": scheduledAt, "seat": e.Rep1}).Scan(&id)
			}); err != nil {
				t.Fatalf("seeding the scheduled message: %v", err)
			}

			env.syncSent(t, map[string]bool{"hand-sent@myco.example": variant != "attestation_missing"},
				emailCC(captureOwner, "Mailbox owner", "buyer@partner.example", "copy@partner.example", "hand-sent@myco.example"))

			var status, reason string
			var captured, cards int
			if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(t.Context(), `
					SELECT status, coalesce(held_reason, ''), (SELECT count(*) FROM activity WHERE source_id = 'hand-sent@myco.example'),
					       (SELECT count(*) FROM approval WHERE proposed_change->>'scheduled_send_id' = s.id::text AND status = 'pending')
					  FROM scheduled_send s WHERE id = $1`, id).Scan(&status, &reason, &captured, &cards)
			}); err != nil {
				t.Fatal(err)
			}
			wantStatus, wantReason, wantCards := "scheduled", "", 0
			if variant == "repeated" {
				wantStatus, wantReason, wantCards = "held", activities.HeldSentByHand, 1
			}
			if status != wantStatus || reason != wantReason || cards != wantCards || captured != 1 {
				t.Errorf("message %s/%q with %d cards and %d captured mails, want %s/%q, %d and 1",
					status, reason, cards, captured, wantStatus, wantReason, wantCards)
			}
		})
	}
}
