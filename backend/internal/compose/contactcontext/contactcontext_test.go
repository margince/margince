// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactcontext_test

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactcontext"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

// The employer reading, including the two cases that make it a refusal rather
// than a lookup: a row that is not the current primary, and one with no
// company name. "Used to work at" is a different sentence from "works at",
// and a draft that gets it wrong tells somebody about a job they have left.
func TestCurrentEmployerRefusesAnythingButTheCurrentPrimary(t *testing.T) {
	name := "Beispiel Maschinenbau GmbH"

	cases := []struct {
		name string
		rows []contactsapi.Contact360Employment
		want string
	}{
		{name: "no employments at all", rows: nil, want: ""},
		{
			name: "the current primary",
			rows: []contactsapi.Contact360Employment{{IsCurrentPrimary: true, CompanyName: &name}},
			want: name,
		},
		{
			name: "a past role is not where they work now",
			rows: []contactsapi.Contact360Employment{{IsCurrentPrimary: false, CompanyName: &name}},
			want: "",
		},
		{
			name: "a current row with no company name",
			rows: []contactsapi.Contact360Employment{{IsCurrentPrimary: true}},
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			view := contactsapi.Contact360{}
			if c.rows != nil {
				view.Employments = &struct {
					Data []contactsapi.Contact360Employment `json:"data"`
					Page commonapi.PageInfo                 `json:"page"`
				}{Data: c.rows}
			}
			if got := contactcontext.CurrentEmployer(view); got != c.want {
				t.Errorf("CurrentEmployer = %q, want %q", got, c.want)
			}
		})
	}
}

// A section missing because the reader lacks the grant is different from one
// that is empty, and every prose surface carries the distinction so a writer
// stays silent about the subject rather than inferring around the gap.
func TestOmittedNamesCarriesTheSectionsTheReaderCouldNotSee(t *testing.T) {
	if got := contactcontext.OmittedNames(nil); got != nil {
		t.Errorf("nothing omitted should answer nil, got %+v", got)
	}
	got := contactcontext.OmittedNames([]contactsapi.Contact360SectionsOmitted{
		contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNextMeeting,
	})
	if len(got) != 1 || got[0] != "next_meeting" {
		t.Errorf("OmittedNames = %+v, want [next_meeting]", got)
	}
}

// Empty means the thing never happened, which the prose surfaces state honestly
// — "we have never written to them" rather than a zero date reading as year one.
// A day entry is its date, never the noon it is stored at.
func TestStampAnswersEmptyForSomethingThatNeverHappened(t *testing.T) {
	if got := contactcontext.StampOf(nil, nil); got != "" {
		t.Errorf("StampOf(nil) = %q, want empty", got)
	}
	at := time.Date(2026, 8, 12, 12, 0, 0, 0, time.UTC)
	if got := contactcontext.StampOf(&at, nil); got != "2026-08-12T12:00:00Z" {
		t.Errorf("an instant stamps %q", got)
	}
	day := commonapi.OccurredPrecisionOccurredPrecisionDay
	if got := contactcontext.StampOf(&at, &day); got != "2026-08-12" {
		t.Errorf("a day entry stamps %q, want its date", got)
	}
}
