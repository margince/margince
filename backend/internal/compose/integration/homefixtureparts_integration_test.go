// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The parts of the Home fixture that need more than a mail or a task.
// They are the automatic replies the connector drops and the deal-room
// download. They also include the readiness the extractor stores.

import (
	"context"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// droppedAutomatic runs an out-of-office reply or a delivery failure through
// the connector's own rule and checks it never becomes an activity.
func (h *homeFixture) droppedAutomatic(shape, subject string) {
	h.t.Helper()
	buyer := h.buyer(shape)
	from, extra := buyer.address, []string{"Content-Type: text/plain; charset=utf-8", "Auto-Submitted: auto-replied"}
	if shape == shapeBounce {
		from = "mailer-daemon@" + strings.SplitN(buyer.address, "@", 2)[1]
		extra = []string{"Content-Type: text/plain; charset=utf-8"}
	}
	raw, _ := h.raw(from, h.mailAddress(), subject, "", "I am away until the 21st.", homeNow.Add(-20*time.Hour), extra...)
	parsed, err := mailmap.Parse(raw, h.mailAddress())
	if err != nil {
		h.t.Fatalf("parsing the automatic reply: %v", err)
	}
	if reason, skipped := parsed.SkipReason(); !skipped {
		h.t.Fatalf("the connector keeps an automatic reply of %q (reason %q), want it dropped", shape, reason)
	}
}

// fillDownload gives the deal a room whose one buyer downloaded one document
// and did nothing else, through the room's own writers.
func (h *homeFixture) fillDownload() {
	h.t.Helper()
	ctx := h.e.As(h.e.AdminUser, nil, principal.Permissions{
		RoleKeys: []string{"admin"},
		Objects: map[string]principal.ObjectGrant{
			"deal": {Create: true, Read: true, Update: true}, "deal_room": {Create: true, Read: true, Update: true, Delete: true},
			"contact": {Create: true, Read: true, Update: true}, "activity": {Create: true, Read: true, Update: true},
		},
		RowScope: principal.RowScopeAll,
	})
	deal := h.deal[shapeDownload]
	room, err := h.rooms.CreateRoom(ctx, dealrooms.CreateRoomInput{
		DealID: ids.From[ids.DealKind](deal), Title: "Vantor Marine room", Source: "manual",
	})
	if err != nil {
		h.t.Fatalf("creating the deal room: %v", err)
	}
	roomID := ids.From[ids.DealRoomKind](ids.UUID(room.Id))
	buyer := h.buyer(shapeDownload)
	invited, err := h.rooms.InviteParticipant(ctx, roomID, dealrooms.InviteInput{
		FullName: buyer.person, Email: buyer.address, Capability: "view", Source: "manual",
	})
	if err != nil {
		h.t.Fatalf("inviting the buyer: %v", err)
	}
	var attachment ids.UUID
	if err := integration.OwnerConn(h.t).QueryRow(context.Background(), `INSERT INTO attachment (entity_type, entity_id, filename, source, captured_by, storage_key)
		VALUES ('deal', $1, 'proposal.pdf', 'manual', 'human:fixture', 'fixture/proposal.pdf') RETURNING id`, deal).Scan(&attachment); err != nil {
		h.t.Fatalf("filing the proposal file: %v", err)
	}
	doc, err := h.rooms.AddDocument(ctx, roomID, dealrooms.AddDocumentInput{AttachmentID: attachment, GroupKey: "commercial", Source: "manual"})
	if err != nil {
		h.t.Fatalf("putting the proposal in the room: %v", err)
	}
	issued, err := h.rooms.ExchangeCredential(ctx, invited.Credential)
	if err != nil {
		h.t.Fatalf("signing the buyer in: %v", err)
	}
	session, err := h.rooms.ResolveSession(ctx, issued.Token)
	if err != nil {
		h.t.Fatalf("resolving the buyer's session: %v", err)
	}
	if err := h.rooms.NoteDocumentDelivered(ctx, session, ids.From[ids.DealRoomDocumentKind](ids.UUID(doc.Id))); err != nil {
		h.t.Fatalf("recording the download: %v", err)
	}
}

// readiness stores one piece of readiness on the shape's deal, as the extractor does.
func (h *homeFixture) readiness(shape string, message ids.UUID, kind, passage string, at time.Time) {
	h.t.Helper()
	seedReadiness(h.t, h.e, h.deal[shape], h.company, message, kind, passage, at)
}
