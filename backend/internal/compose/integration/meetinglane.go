// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// LaneDay is a fixed morning: the lanes take their window as arguments, so
// no part of these tests reads the wall clock.
var LaneDay = time.Date(2026, time.March, 10, 6, 0, 0, 0, time.UTC)

// BookMeeting logs one meeting through the real activity writer at a chosen
// instant, optionally with a status.
func BookMeeting(t *testing.T, e *Env, subject string, at time.Time, status string) ids.UUID {
	t.Helper()
	in := activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
		OccurredAt: &at, Source: provenance.RecordSourceManual,
	}
	if status != "" {
		in.MeetingStatus = &status
	}
	row, _, err := e.Activities.LogActivity(e.Admin(), in)
	if err != nil {
		t.Fatalf("booking %q: %v", subject, err)
	}
	return ids.UUID(row.Id)
}

// TodayAt uses today's date for the database window. A fixed hour keeps
// the set of meetings still ahead independent of when the test runs.
func TodayAt(offset time.Duration) time.Time {
	return occurredday.Date(time.Now()).Add(offset)
}
