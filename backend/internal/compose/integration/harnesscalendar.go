// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A calendar meeting landed and called off through the real Sink, the rows a
// live calendar pull produces, for any suite that must not hand-insert them.

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CalendarSystem matches the provider used for captured meetings.
const CalendarSystem = recordfixture.CalendarSystem

// CalendarMeeting accepts the full harness for suites that also exercise merging.
type CalendarMeeting recordfixture.CalendarMeeting

func (m CalendarMeeting) Capture(t *testing.T, e *Env) ids.UUID {
	t.Helper()
	return recordfixture.CalendarMeeting(m).Capture(t, &e.Env)
}

func (m CalendarMeeting) CaptureThrough(t *testing.T, e *Env, sink *capture.Sink) ids.UUID {
	t.Helper()
	return recordfixture.CalendarMeeting(m).CaptureThrough(t, &e.Env, sink)
}

func (m CalendarMeeting) Cancel(t *testing.T, e *Env) {
	t.Helper()
	recordfixture.CalendarMeeting(m).Cancel(t, &e.Env)
}
