// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package notices

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Mutation: drop countedOnTheBadge from the badge count or from centreColumns,
// or drop retracted_at from inTheReadersCentre, and this fails.
func TestTheCentresUnreadMarksAddUpToItsBadge(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	reader := e.asUser(e.recipient)
	if _, err := e.store.SaveNotificationPreference(reader, classAutomation, DeliveryOff); err != nil {
		t.Fatalf("switching a class off: %v", err)
	}
	waiting := e.seedNotice(t, e.recipient, "A lead’s first response is overdue")
	muted, err := e.store.Create(e.engineCtx(), NewNotice{
		Recipient: e.recipient, Kind: "automation", Subject: "A deal you own changed stage",
	})
	if err != nil {
		t.Fatalf("raising the muted notice: %v", err)
	}
	unanswerable := e.seedLeadSLAWithNoInquiry(t)
	settled := e.seedNotice(t, e.recipient, "A lead’s first response was overdue")
	if err := e.store.MarkRead(reader, settled); err != nil {
		t.Fatalf("settling one notice: %v", err)
	}
	withdrawn := e.seedWithdrawn(t)

	lines, badges := e.walkCentre(t, reader)
	if _, listed := lines[withdrawn]; listed {
		t.Errorf("the withdrawn notice %s is still listed in the centre", withdrawn)
	}
	want := map[ids.UUID]bool{waiting: true, muted: false, unanswerable: false, settled: false}
	for id, counted := range want {
		got, listed := lines[id]
		if !listed {
			t.Errorf("notice %s is missing from the centre", id)
			continue
		}
		if got != counted {
			t.Errorf("notice %s is listed with counted=%v, want %v", id, got, counted)
		}
	}
	marks := 0
	for _, counted := range lines {
		if counted {
			marks++
		}
	}
	for _, badge := range badges {
		if badge != marks {
			t.Errorf("a page's unread_count is %d, and its lines carry %d counted marks", badge, marks)
		}
	}
}

// walkCentre reads every page of the centre through the wire shape, two lines
// at a time. It answers each line's counted flag and each page's badge.
func (e *noticeEnv) walkCentre(t *testing.T, reader context.Context) (map[ids.UUID]bool, []int) {
	t.Helper()
	lines := map[ids.UUID]bool{}
	var badges []int
	cursor := ""
	for {
		page, err := e.store.ListFor(reader, 2, cursor)
		if err != nil {
			t.Fatalf("ListFor: %v", err)
		}
		wire := centrePageWire(page)
		badges = append(badges, wire.UnreadCount)
		for _, item := range wire.Items {
			lines[ids.UUID(item.Id)] = item.Counted
		}
		if wire.NextCursor == nil {
			return lines, badges
		}
		cursor = *wire.NextCursor
	}
}

// seedLeadSLAWithNoInquiry records an unread response-time alert on a lead
// that never wrote in, which the badge leaves out.
func (e *noticeEnv) seedLeadSLAWithNoInquiry(t *testing.T) ids.UUID {
	t.Helper()
	lead := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO lead (id, source, captured_by) VALUES ($1, 'manual', 'system')`, lead); err != nil {
		t.Fatalf("seeding a lead with no inquiry: %v", err)
	}
	id, err := e.store.Create(e.engineCtx(), NewNotice{
		Recipient: e.recipient, Kind: "lead_sla", Subject: "A lead’s first response is overdue",
		Target: Target{Type: "lead", ID: lead},
	})
	if err != nil {
		t.Fatalf("raising the alert on a lead with no inquiry: %v", err)
	}
	return id
}

func (e *noticeEnv) seedWithdrawn(t *testing.T) ids.UUID {
	t.Helper()
	key := "centre_count:" + ids.NewV7().String()
	id, err := e.store.Create(e.engineCtx(), NewNotice{
		Recipient: e.recipient, Kind: KindMeetingTeamRequest, Subject: "Ada added you to the booking link", DedupeKey: key,
	})
	if err != nil {
		t.Fatalf("raising the notice to withdraw: %v", err)
	}
	if err := e.store.db.Tx(e.engineCtx(), func(tx pgx.Tx) error {
		_, err := e.store.Retract(e.engineCtx(), tx, key)
		return err
	}); err != nil {
		t.Fatalf("withdrawing the notice: %v", err)
	}
	return id
}
