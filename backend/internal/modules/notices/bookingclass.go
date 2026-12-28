// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/noticekeys"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ClassMeetingBooking holds what a guest did on a booking page: booked, moved
// or canceled a meeting with the reader.
const ClassDealRoom = "deal_room"

// KindRoomBuyerWrote lets sellers choose how to receive buyer comments.
const KindRoomBuyerWrote = "deal_room_buyer_wrote"

const ClassMeetingBooking = "meeting_booking"

// The three changes a guest makes on a booking page. Each is told to the host
// and to every colleague the meeting holds time for.
const (
	KindBookingMade     = noticekeys.BookingMadeKind
	KindBookingMoved    = noticekeys.BookingMovedKind
	KindBookingCanceled = noticekeys.BookingCanceledKind
)

// mailedAsTheyLand is the classes a seat may have mailed one notice at a time.
// They are mailed until the seat chooses otherwise.
var mailedAsTheyLand = []string{ClassApprovalPending, ClassWebsiteLead, ClassLeadSLA, ClassMeetingBooking, ClassDealRoom}

// IsBooking distinguishes guest changes from team invitations that need a decision.
func IsBooking(kind string) bool {
	class, ok := classOf(kind)
	return ok && class == ClassMeetingBooking
}

// BookingKey holds the invitation activity across moves. Its version distinguishes retries from new changes.
func BookingKey(kind string, meeting ids.UUID, version int64) string {
	return kind + ":" + meeting.String() + ":" + strconv.FormatInt(version, 10)
}

// Keep the guest for erasure and mail authorization. Only a live meeting
// the reader may open can replace the guest as a destination.
func (n *Notice) resolveTarget(key string) {
	n.Target = resolvedNoticeTarget(n.Target, n.Kind, n.SystemText)
	n.websitePost, _, _ = postOfWebsiteLeadKey(n.Kind, key)
	if !IsBooking(n.Kind) {
		return
	}
	if !n.Target.Named() || (n.Target.Type != "contact" && n.Target.Type != "lead") {
		return
	}
	_, rest, _ := strings.Cut(key, ":")
	raw, v, _ := strings.Cut(rest, ":")
	id, err := ids.Parse(raw)
	if err != nil || id.IsZero() {
		return
	}
	version, err := strconv.ParseInt(v, 10, 64)
	if err != nil || version < 1 || key != BookingKey(n.Kind, id, version) {
		return
	}
	n.booking = id
}

type bookingLinks []*Notice

func (b *bookingLinks) add(n *Notice) {
	if !n.booking.IsZero() {
		*b = append(*b, n)
	}
}

func (b bookingLinks) bind(ctx context.Context, tx pgx.Tx) error {
	if len(b) == 0 || !auth.Allows(ctx, "activity", principal.ActionRead) {
		return nil
	}
	meetings := make([]ids.UUID, len(b))
	for i, n := range b {
		meetings[i] = n.booking
	}
	visible, err := auth.ActivityContentSubset(ctx, tx, meetings, true)
	if err != nil {
		return err
	}
	for _, n := range b {
		n.canOpenBooking = visible[n.booking]
	}
	return nil
}

// ReaderTarget keeps the guest record out of booking links, even when the meeting is hidden.
func (n Notice) ReaderTarget() Target {
	if !IsBooking(n.Kind) {
		return n.Target
	}
	if !n.canOpenBooking {
		return Target{}
	}
	return Target{Type: "activity", ID: n.booking}
}

// BindBookingLink checks the meeting after the mail worker assumes the recipient’s permissions.
func (s *Store) BindBookingLink(ctx context.Context, n *Notice) error {
	n.canOpenBooking = false
	if n.booking.IsZero() || !auth.Allows(ctx, "activity", principal.ActionRead) {
		return nil
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error { return bookingLinks{n}.bind(ctx, tx) })
}
