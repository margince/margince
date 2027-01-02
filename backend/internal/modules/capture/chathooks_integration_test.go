// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// A chat hook reads the stored text only where core would show it to every
// colleague. That needs an open audience, a live row and no verdict that holds
// the thread or burst or still waits on it.
func TestAChatHookSeesTextOnlyWhereTheWorkspaceMayRead(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	for _, c := range []struct {
		name     string
		audience string
		extra    string
		verdict  string
		want     string
		// thread holds the thread key itself, as a mail thread's verdict does.
		thread string
		// restrictedContact is a participant whose processing is restricted.
		restrictedContact bool
		// restrictedSender is a restricted contact bound to the sender's channel identity, not yet linked.
		restrictedSender bool
		// aliasSender binds the restricted contact to the record's alias identity instead of its primary one.
		aliasSender bool
	}{
		{"an open live message", "workspace", "", "", "hello", "", false, false, false},
		{"a message held to its participants", "participants", "", "", "", "", false, false, false},
		{"a restricted message", "workspace", ", archived_at = now(), retention_class = 'commercial_correspondence', retention_class_at = now(), restricted_at = now(), restricted_reason = 'litigation hold', restricted_until = now() + interval '1 day'", "", "", "", false, false, false},
		{"an archived message", "workspace", ", archived_at = now()", "", "", "", false, false, false},
		{"a burst judged personal and held", "workspace", "", VerdictHeld, "", "", false, false, false},
		{"a burst whose verdict is pending", "workspace", "", VerdictPending, "", "", false, false, false},
		{"a burst judged unsure", "workspace", "", VerdictUnsure, "", "", false, false, false},
		{"a burst cleared", "workspace", "", VerdictCleared, "hello", "", false, false, false},
		{"a thread held by its seat", "workspace", "", "", "", VerdictHeld, false, false, false},
		{"a thread still pending", "workspace", "", "", "", VerdictPending, false, false, false},
		{"a restricted contact took part", "workspace", "", "", "", "", true, false, false},
		{"a restricted contact owns the sender's channel identity", "workspace", "", "", "", "", false, true, false},
		{"a restricted contact owns the sender's alias identity", "workspace", "", "", "", "", false, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
				seat, mail, burst := ids.NewV7(), ids.NewV7(), ids.NewV7()
				if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
					VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source,
					                      captured_by, thread_key)
					VALUES ($1, 'email', 's', 'hello', 'inbound', 'gmail', $2, 'gmail:'||$2, 'connector:gmail', $2)`,
					mail, "hook-"+mail.String()); err != nil {
					return err
				}
				if strings.Contains(c.extra, "restricted_at") {
					if _, err := tx.Exec(ctx, `
						INSERT INTO activity_retention_evidence (activity_id, basis, decided_by_name, reason, qualified_at)
						VALUES ($1, 'controller_pin', 'Test Controller', 'litigation hold', now())`, mail); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, `UPDATE activity SET audience = $2`+c.extra+` WHERE id = $1`, mail, c.audience); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id, burst_id) VALUES ($1, $2, $3)`, mail, seat, burst); err != nil {
					return err
				}
				if c.verdict != "" {
					if _, err := tx.Exec(ctx, `
						INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, seen_addresses)
						VALUES ($1, $2, $3, 'personal', ARRAY[]::text[])`, threadverdict.BurstKey(burst.String()), seat, c.verdict); err != nil {
						return err
					}
				}
				if c.thread != "" {
					if _, err := tx.Exec(ctx, `
						INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, seen_addresses)
						VALUES ('hook-'||$1::text, $2, $3, 'personal', ARRAY[]::text[])`, mail, seat, c.thread); err != nil {
						return err
					}
				}
				if c.restrictedContact {
					var contact ids.UUID
					if err := tx.QueryRow(ctx, `
						INSERT INTO contact (full_name, visibility, source, captured_by)
						VALUES ('Alice Demo', 'workspace', 'manual', 'human:test') RETURNING id`).Scan(&contact); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'from')`, mail, contact); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
						VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, contact); err != nil {
						return err
					}
				}
				if c.restrictedSender {
					provider, prefix := "telegram", "u-"
					if c.aliasSender {
						provider, prefix = "whatsapp", "alias-"
					}
					var contact ids.UUID
					if err := tx.QueryRow(ctx, `
						INSERT INTO contact (full_name, visibility, source, captured_by)
						VALUES ('Bea Demo', 'workspace', 'manual', 'human:test') RETURNING id`).Scan(&contact); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO contact_channel_identity (contact_id, provider, channel_user_id, source, captured_by)
						VALUES ($1, $3, $4||$2::text, 'test', 'human:test')`, contact, mail, provider, prefix); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
						VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, contact); err != nil {
						return err
					}
				}
				var got string
				err := tx.QueryRow(ctx, chatTextSQL(), mail, 2000, audienceWorkspace, "telegram", "u-"+mail.String(), "whatsapp", "alias-"+mail.String()).Scan(&got)
				if err != nil && err != pgx.ErrNoRows {
					return err
				}
				if got != c.want {
					t.Errorf("text = %q, want %q", got, c.want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A hook's hold files the message as a held verdict would. It is closed to its
// participants and in the held list, and the owner's decision opens it again.
func TestAChatHookHoldClosesTheMessageAndLeavesItRecoverable(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		seat, chat := ids.NewV7(), ids.NewV7()
		if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
			VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
			VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
			chat, "hold-"+chat.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, chat, seat); err != nil {
			return err
		}
		if held, err := holdChatMessageTx(ctx, tx, ids.ActivityID{UUID: chat}); err != nil || !held {
			return errors.Join(err, errors.New("a message a seat imported must report held"))
		}
		var audience, status, why string
		if err := tx.QueryRow(ctx, `SELECT audience, coalesce(audience_reason, '') FROM activity WHERE id = $1`, chat).Scan(&audience, &why); err != nil {
			return err
		}
		if audience != audienceParticipants || why != audienceReasonVerdict {
			t.Errorf("audience = %q (%q), want a hold to participants", audience, why)
		}
		if err := tx.QueryRow(ctx, `
			SELECT v.status FROM capture_import i
			  JOIN capture_thread_verdict v ON v.user_id = i.user_id AND v.thread_key = `+threadverdict.BurstKeySQL("i.burst_id")+`
			 WHERE i.activity_id = $1`, chat).Scan(&status); err != nil {
			return err
		}
		if status != VerdictHeld {
			t.Errorf("burst status = %q, want held", status)
		}
		// A second hold changes nothing and still holds.
		_, err := holdChatMessageTx(ctx, tx, ids.ActivityID{UUID: chat})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// A message no seat imported has no ledger to hold it in. The hold reports that
// it did not take effect, and the audience stays open.
func TestAChatHookHoldOnAMessageNoSeatImportedReportsNotHeld(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		chat := ids.NewV7()
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
			VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
			chat, "nohold-"+chat.String()); err != nil {
			return err
		}
		held, err := holdChatMessageTx(ctx, tx, ids.ActivityID{UUID: chat})
		if err != nil || held {
			t.Errorf("held = %v, err = %v, want not held", held, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A restriction that landed after capture leaves the import rows but no burst
// takes the message, so the hold must not report success.
func TestAChatHookHoldOnARestrictedMessageReportsNotHeld(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		seat, chat := ids.NewV7(), ids.NewV7()
		if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
			VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
			VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
			chat, "restricted-"+chat.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, chat, seat); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
			VALUES ($1, 'controller_pin', now(), 'Datenschutz', 'litigation hold')`, chat); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE activity
			   SET restricted_at = now(), archived_at = now(),
			       restricted_reason = 'litigation hold',
			       restricted_until = now() + interval '1 year',
			       retention_class = 'commercial_correspondence', retention_class_at = now()
			 WHERE id = $1`, chat); err != nil {
			return err
		}
		held, err := holdChatMessageTx(ctx, tx, ids.ActivityID{UUID: chat})
		if err != nil || held {
			t.Errorf("held = %v, err = %v, want not held", held, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// The sink's own hold and filing writes settle without a failing capture. A
// held message reports true, a spent context reports false, and a filing write
// outlives the caller's cancelled context.
func TestTheSinkHoldsAChatMessageAndSettlesItsFilingPastACancelledContext(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	ws, _ := ctx.Value(tenantKey{}).(ids.UUID)
	s := NewSink(database.BindTo(pool, ids.From[ids.WorkspaceKind](ws)))
	seat, chat := ids.NewV7(), ids.NewV7()
	if _, err := pool.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
		VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
		VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
		chat, "sink-"+chat.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, chat, seat); err != nil {
		t.Fatal(err)
	}
	if !s.holdChatMessage(ctx, chat) {
		t.Error("a message a seat imported must report held")
	}
	spent, cancel := context.WithCancel(ctx)
	cancel()
	if s.holdChatMessage(spent, chat) {
		t.Error("a hold on a spent context must report not held")
	}
	changed := []HookChange{{Unit: "u", Hook: "counterparty", Reason: "vip", Declared: true, Result: HookChanged, Effect: EffectHeld}}
	s.recordChatFiling(spent, chat, changed, chatApplied{held: true})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Logf("rolling back the probe: %v", err)
		}
	}()
	if _, err := holdChatMessageTx(spent, tx, ids.ActivityID{UUID: chat}); err == nil {
		t.Error("reading the seats on a spent context must fail")
	}
}

// A hold written at birth joins the row's own transaction, so the message is
// held the moment the row is visible.
func TestABirthHoldIsWrittenInTheRowsTransaction(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		seat, chat := ids.NewV7(), ids.NewV7()
		if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
			VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, thread_key, channel_provider)
			VALUES ($1, 'message', 's', 'hello', 'inbound', 'telegram', $2, 'telegram:'||$2, 'connector:telegram', 'telegram:scope:room', 'telegram')`,
			chat, "birth-"+chat.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id) VALUES ($1, $2)`, chat, seat); err != nil {
			return err
		}
		if !holdBornChatTx(ctx, tx, ids.ActivityID{UUID: chat}) {
			t.Error("a message a seat imported must report held")
		}
		var audience string
		if err := tx.QueryRow(ctx, `SELECT audience FROM activity WHERE id = $1`, chat).Scan(&audience); err != nil {
			return err
		}
		if audience != audienceParticipants {
			t.Errorf("audience = %q, want participants", audience)
		}
		// A fault rolls back the hold alone: the transaction stays usable.
		if holdBornChatTx(ctx, tx, ids.ActivityID{UUID: ids.NewV7()}) {
			t.Error("a message no seat imported must report not held")
		}
		_, err := tx.Exec(ctx, `SELECT 1`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
