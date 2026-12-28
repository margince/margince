// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestAReminderGivesTheTimeOnTheDayItWasDue(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 1, 12, 12, 30, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		now  time.Time
		lang textlang.Lang
		want string
	}{
		"the same day":    {due.Add(2 * time.Minute), textlang.English, "The first reply was due at 12:30."},
		"the same day de": {due.Add(2 * time.Minute), textlang.German, "Die erste Antwort war um 12:30 Uhr fällig."},
		"days later":      {due.AddDate(0, 0, 3), textlang.English, "The first reply was due on 2026-01-12."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, err := dueSentence(due, test.now).Render(test.lang); err != nil || got != test.want {
				t.Fatalf("got %q (%v), want %q", got, err, test.want)
			}
		})
	}
}

// A queued mail leaves only while the lead still stands as the reminder says.
func TestAReminderMailStandsForTheOwnerItWasWrittenFor(t *testing.T) {
	t.Parallel()
	reader, other := ids.NewV7(), ids.NewV7()
	due := systemtext.Sentence("notice.lead_sla.due_at", systemtext.Text("12:30"))
	for name, test := range map[string]struct {
		why   string
		owner *ids.UUID
		want  bool
	}{
		"nobody has it":              {nobodyHasIt, nil, true},
		"somebody has it now":        {nobodyHasIt, &other, false},
		"the backup took it":         {nobodyHasItBackup, &reader, false},
		"its owner":                  {"", &reader, true},
		"its former owner":           {"", &other, false},
		"it was given back":          {"", nil, false},
		"the backup of a left owner": {ownerLeftBackup, &other, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := due
			if test.why != "" {
				body = systemtext.Sequence(due, systemtext.Sentence(test.why))
			}
			attempt := notices.EmailAttempt{Recipient: ids.From[ids.UserKind](reader), Notice: notices.Notice{SystemText: &systemtext.Message{Version: 1, Body: body}}}
			var lead commonapi.Lead
			if test.owner != nil {
				lead.OwnerId = new(openapi_types.UUID(*test.owner))
			}
			if got, _ := writtenFor(attempt, lead); got != test.want {
				t.Fatalf("stands = %v, want %v", got, test.want)
			}
		})
	}
}
