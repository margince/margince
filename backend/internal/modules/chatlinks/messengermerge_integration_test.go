// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestMessengerMergeKeepsTheSurvivorsRoomAndUncertainReceipt(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{RecordCompany, RecordDeal} {
		t.Run(kind, func(t *testing.T) {
			client := &receiptClient{sendErr: messaging.ErrDeliveryUnknown}
			e, in := setupUnlinkedMessenger(t, client)
			ctx := e.seatWith(e.rep, principal.RowScopeOwn, map[string]principal.ObjectGrant{RecordCompany: {Read: true, Update: true}, RecordDeal: {Read: true, Update: true}, RecordProject: {Read: true, Update: true}})
			from, to := e.deal, e.second
			if kind == RecordCompany {
				from, to = e.company, ids.NewV7()
				e.exec(t, `INSERT INTO company(id,display_name,owner_id,source,captured_by) VALUES($1,'Survivor',$2,'manual','system')`, to, e.rep)
			}
			e.linkMessengerRoom(ctx, t, kind, from, in.Conversation)
			original, err := e.store.SendMessenger(ctx, kind, from, "slack", in)
			if err != nil || original.State != "unknown" {
				t.Fatalf("initial send: %+v %v", original, err)
			}
			err = e.store.db.Tx(ctx, func(tx pgx.Tx) error {
				if kind == RecordCompany {
					return MoveCompanyRefsTx(ctx, tx, from, to)
				}
				_, err := MoveDealRefsTx(ctx, tx, from, to)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			moved, err := e.store.MessengerAttempt(ctx, kind, to, "slack", in.RequestID)
			if err != nil || moved.ID != original.ID || moved.contentHash != original.contentHash || moved.State != "unknown" {
				t.Fatalf("moved receipt: %+v %v", moved, err)
			}
			if _, err := e.store.SendMessenger(ctx, kind, to, "slack", in); !errors.Is(err, apperrors.ErrConflict) {
				t.Fatalf("relocated request was resent: %v", err)
			}
			room, err := e.store.MessengerConversation(ctx, kind, to, "slack", "ROOM")
			if err != nil || room.Unresolved == nil || room.Unresolved.RequestID != in.RequestID {
				t.Fatalf("unknown send hidden after merge: %+v %v", room, err)
			}
			in.RequestID = ids.NewV7()
			if _, err := e.store.SendMessenger(ctx, kind, to, "slack", in); !errors.Is(err, ErrMessengerDeliveryNeedsReview) || client.sends.Load() != 1 {
				t.Fatalf("merge bypassed delivery review: %v sends=%d", err, client.sends.Load())
			}
		})
	}
}

func TestDeletedRecordKeepsDeliveryEvidenceButCannotExposeItsRoomOrReceipt(t *testing.T) {
	t.Parallel()
	client := &receiptClient{sendErr: messaging.ErrDeliveryUnknown}
	e, in := setupUnlinkedMessenger(t, client)
	ctx := e.seat(e.rep)
	e.linkMessengerRoom(ctx, t, RecordDeal, e.second, in.Conversation)
	receipt, err := e.store.SendMessenger(ctx, RecordDeal, e.second, "slack", in)
	if err != nil || receipt.State != "unknown" {
		t.Fatalf("send=%+v %v", receipt, err)
	}
	e.exec(t, `DELETE FROM deal WHERE id=$1`, e.second)
	if got := e.count(t, `SELECT count(*) FROM chat_send_attempt WHERE id=$1`, receipt.ID); got != 1 {
		t.Fatal("record deletion erased delivery uncertainty")
	}
	if _, err := e.store.MessengerAttempt(ctx, RecordDeal, e.second, "slack", in.RequestID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("deleted record receipt: %v", err)
	}
	if _, err := e.store.MessengerConversation(ctx, RecordDeal, e.second, "slack", in.Conversation); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("deleted record room: %v", err)
	}
}
