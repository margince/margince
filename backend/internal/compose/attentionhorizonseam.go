// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What the reader's calendar says past today's meetings lane: whether it feeds
// the lane at all, from capture's connections, and the next customer meeting,
// through the same gated activity list and meeting dials the lane reads.

import (
	"context"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/workmeetings"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
)

// attentionMeetingHorizon reads the calendar providers calendarBackingResolver
// reads, so the scheduler and the Worklist ask about the same connections.
type attentionMeetingHorizon struct {
	registry *capture.Registry
	store    *activities.Store
}

func (h attentionMeetingHorizon) Calendar(ctx context.Context) (crmcontracts.ReaderCalendar, error) {
	return readerCalendar(ctx, h.registry)
}

func (h attentionMeetingHorizon) NextCustomerMeeting(
	ctx context.Context, window attention.MeetingWindow,
) (crmcontracts.Contact360NextMeeting, bool, error) {
	return (workmeetings.Meetings{Store: h.store}).NextCustomerMeeting(ctx, window)
}
