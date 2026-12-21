// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"strconv"
	"strings"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/noticekeys"
)

// ClassMeetingBooking holds what a guest did on a booking page: booked, moved
// or canceled a meeting with the reader.
const ClassMeetingBooking = "meeting_booking"

// The three changes a guest makes on a booking page. Each is told to the host
// and to every colleague the meeting holds time for.
const (
	KindBookingMade     = noticekeys.BookingMadeKind
	KindBookingMoved    = noticekeys.BookingMovedKind
	KindBookingCanceled = noticekeys.BookingCanceledKind
)

// mailedAsTheyLand is the classes a seat may have mailed one notice at a time.
var mailedAsTheyLand = []string{ClassApprovalPending, ClassWebsiteLead, ClassMeetingBooking}

// BookingKey holds the invitation activity across moves. Its version distinguishes retries from new changes.
func BookingKey(kind string, meeting ids.UUID, version int64) string {
	return kind + ":" + meeting.String() + ":" + strconv.FormatInt(version, 10)
}

// Keep the guest as the stored target for erasure and mail authorization.
// An unnamed notice must never reveal a meeting through its key.
func (n Notice) readerTarget(ctx context.Context, key string) Target {
	class, ok := classOf(n.Kind)
	if !ok || class != ClassMeetingBooking {
		return resolvedNoticeTarget(n.Target, n.Kind, n.SystemText)
	}
	if !auth.ReadGranted(ctx, "activity") || !n.Target.Named() || (n.Target.Type != "contact" && n.Target.Type != "lead") {
		return Target{}
	}
	_, rest, _ := strings.Cut(key, ":")
	raw, v, _ := strings.Cut(rest, ":")
	id, err := ids.Parse(raw)
	if err != nil || id.IsZero() {
		return Target{}
	}
	version, err := strconv.ParseInt(v, 10, 64)
	if err != nil || version < 1 || key != BookingKey(n.Kind, id, version) {
		return Target{}
	}
	return Target{Type: "activity", ID: id}
}
