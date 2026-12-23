// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// How long a message or a meeting raises a quiet lead, on Home and in the
// seller's own Leads list.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// untouched writes an open lead with no activity and scores it from its fields.
func (w *leadWorld) untouched(name, title, origin string) ids.UUID {
	w.t.Helper()
	id := ids.NewV7()
	if _, err := w.owner.Exec(context.Background(),
		`INSERT INTO lead (id, full_name, title, email, status, source, origin, captured_by, owner_id, created_at, score)
		 VALUES ($1, $2, $3, $4, 'new', 'manual', $5, 'human:x', $6, $7, 0)`,
		id, name, title, id.String()+"@example.test", origin, w.e.Rep1, w.now.AddDate(-3, 0, 0)); err != nil {
		w.t.Fatal(err)
	}
	w.rescore(id)
	return id
}

func (w *leadWorld) rescore(id ids.UUID) {
	w.t.Helper()
	if err := w.e.Contacts.RecomputeLeadScore(w.seller(w.e.Rep1), ids.From[ids.LeadKind](id), w.now); err != nil {
		w.t.Fatal(err)
	}
}

func (w *leadWorld) wrote(id ids.UUID, at time.Time) {
	w.t.Helper()
	w.mailWith(id, "inbound", w.emailOf(id), &at, nil)
	w.answer(id)
	w.rescore(id)
}

func (w *leadWorld) met(id ids.UUID, at time.Time) {
	w.t.Helper()
	if _, _, err := w.e.Activities.LogActivity(w.seller(w.e.Rep1), activities.LogActivityInput{
		Kind: "meeting", Subject: new("Site visit"), OccurredAt: &at, MeetingStatus: new("held"), Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}},
	}); err != nil {
		w.t.Fatal(err)
	}
	w.answer(id)
	w.rescore(id)
}

func (w *leadWorld) booked(id ids.UUID, at time.Time) {
	w.t.Helper()
	if _, _, err := w.e.Activities.LogActivity(w.seller(w.e.Rep1), activities.LogActivityInput{
		Kind: "meeting", Subject: new("Kick-off"), OccurredAt: &at, MeetingStatus: new("booked"), CounterpartyEmail: w.emailOf(id), Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}},
	}); err != nil {
		w.t.Fatal(err)
	}
	w.rescore(id)
}

func (w *leadWorld) quietNames(ctx context.Context) []string {
	w.t.Helper()
	section := w.home(ctx).Leads
	if section.Folded == nil || section.Folded.Entries == nil {
		w.t.Fatalf("no quiet leads: %+v", section)
	}
	var names []string
	for _, row := range *section.Folded.Entries {
		names = append(names, row.Name)
	}
	return names
}

func (w *leadWorld) myLeadNames() []string {
	w.t.Helper()
	owner := ids.From[ids.UserKind](w.e.Rep1)
	leads, _, err := w.e.Contacts.SetClock(func() time.Time { return w.now }).ListLeads(w.seller(w.e.Rep1), contacts.ListLeadsInput{OwnerID: &owner})
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, lead := range leads {
		names = append(names, *lead.FullName)
	}
	return names
}

func TestOldEngagementStopsRaisingAQuietLeadOnHomeAndInMyLeads(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	longAgo, lately := w.now.AddDate(-2, 0, 0), w.now.AddDate(0, 0, -20)

	w.wrote(w.untouched("Old reply", "", "other"), longAgo)
	w.untouched("Referred chief", "CEO", "referral")
	w.met(w.untouched("Old meeting", "CEO", "referral"), longAgo)
	w.met(w.untouched("Recent meeting", "", "other"), lately)
	w.booked(w.untouched("Booked far ahead", "", "other"), w.now.AddDate(0, 0, 75))
	hidden := w.untouched("Reply the reader cannot see", "", "other")
	w.wrote(hidden, lately)
	w.e.WsExec(t, `UPDATE activity SET audience='participants' WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id=$1)`, hidden)
	buyer := w.untouched("Confirmed buyer", "", "other")
	if _, err := w.e.Contacts.SetLeadManualSignal(w.seller(w.e.Rep1), ids.From[ids.LeadKind](buyer), contacts.SetLeadManualSignalInput{
		Factor: "buyer_evidence", Band: "interest", SignalKind: "fact", Reason: "Asked for a price.",
	}); err != nil {
		t.Fatal(err)
	}

	want := []string{"Confirmed buyer", "Recent meeting", "Booked far ahead", "Old meeting", "Referred chief", "Old reply", "Reply the reader cannot see"}
	if got := w.quietNames(w.seller(w.e.Rep1)); !slices.Equal(got, want) {
		t.Errorf("Home = %v, want %v", got, want)
	}
	if got := w.myLeadNames(); !slices.Equal(got, want) {
		t.Errorf("My leads = %v, want %v", got, want)
	}
}

func TestHomeKeepsAConfirmedBuyerBehindMoreHigherScoresThanItShows(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.e.WsExec(t, `INSERT INTO lead(full_name,status,source,captured_by,owner_id,score,created_at)
 SELECT 'Quiet '||i,'new','manual','human:test',$1,90,$2 FROM generate_series(1,$3::int)i`, w.e.Rep1, w.now, contacts.QuietCardLimit+10)
	buyer := w.untouched("Overridden buyer", "", "other")
	if _, err := w.e.Contacts.SetLeadManualSignal(w.seller(w.e.Rep1), ids.From[ids.LeadKind](buyer), contacts.SetLeadManualSignalInput{
		Factor: "buyer_evidence", Band: "interest", SignalKind: "fact", Reason: "Asked for a price.",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.e.Contacts.UpdateLead(w.seller(w.e.Rep1), ids.From[ids.LeadKind](buyer), contacts.UpdateLeadInput{
		Score: new(10), ScoreOverrideReason: new("Budget next year"),
	}); err != nil {
		t.Fatal(err)
	}
	for name, reader := range map[string]context.Context{
		"every field":            w.seller(w.e.Rep1),
		"no reason for override": w.maskedSeller(w.e.Rep1, "score_override_reason"),
	} {
		if got := w.quietNames(reader); got[0] != "Overridden buyer" {
			t.Errorf("%s: first quiet lead = %s, want the confirmed buyer", name, got[0])
		}
	}
}
