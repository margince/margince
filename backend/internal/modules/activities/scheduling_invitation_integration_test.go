// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"cmp"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

type invitationCalendar struct {
	requests   []connector.CalendarAppointment
	fail       bool
	busy       []connector.CalendarInterval
	canceled   int
	lookupErr  error
	inspectErr error
	checkErr   error
	listErr    error
	busyErr    error
	// saved runs once the provider holds the event, before its receipt is filed.
	saved func()
	// contacts are the addresses ResolveAttendees answers as a visible contact.
	contacts map[string]ids.UUID
	// contactName is the name it answers for each of them, unless empty.
	contactName string
	// leads are the addresses it answers as a visible lead, with a name, as a
	// resolver that leaked one would.
	leads map[string]ids.UUID
	// invitees are the address each linked contact or lead is invited at.
	invitees map[ids.UUID]string
	// reconnectedAt is when the host last granted the calendar.
	reconnectedAt time.Time
	// judging runs while Blocker judges the calendar.
	judging func()
}

func (c *invitationCalendar) Check(context.Context, ids.UserID, string) error { return c.checkErr }
func (c *invitationCalendar) Busy(context.Context, ids.UserID, string, string, time.Time, time.Time) ([]connector.CalendarInterval, error) {
	if c.busyErr != nil {
		return nil, c.busyErr
	}
	return c.busy, nil
}

func (c *invitationCalendar) Save(_ context.Context, _ ids.UserID, _ string, in connector.CalendarAppointment) (connector.CalendarReceipt, error) {
	c.requests = append(c.requests, in)
	if c.fail {
		return connector.CalendarReceipt{}, connector.ErrUnreachable
	}
	if c.saved != nil {
		c.saved()
	}
	receipt := connector.CalendarReceipt{EventID: in.RequestID, UID: in.RequestID + "@calendar.test", URL: "https://calendar.example.test/event"}
	if in.VideoCall {
		receipt.VideoURL = "https://meet.example.test/" + in.RequestID
	}
	return receipt, nil
}

// Respond is never reached by a booking.
func (c *invitationCalendar) Respond(context.Context, ids.UserID, string, string) error {
	return errors.New("a booking answered an invitation")
}

func (c *invitationCalendar) Cancel(context.Context, ids.UserID, string, string, string) error {
	c.canceled++
	return nil
}

func TestInvitationDeliveryKeepsOneActivityAndOneProviderIdentity(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	clock := time.Date(2026, 10, 5, 6, 0, 0, 0, time.UTC)
	calendar := &invitationCalendar{fail: true}
	store := e.store(nil).WithClock(func() time.Time { return clock }).WithWorkingHours(func(context.Context, ids.UserID) (WorkingHours, error) { return fallbackWorkingHours(), nil }).WithSchedulingCalendar(calendar).WithMeetingVault(keyvault.NewMemory()).WithPublicBaseURL("https://crm.example.com")
	profile := defaultSchedulingProfile()
	profile.Provider = "gcal"
	profile.Enabled = true
	name := "Test Host"
	profile.HostName = &name
	profile.BufferMinutes = 0
	if _, err := store.SaveSchedulingProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	contact := ids.NewV7()
	args := schedulingArgs{}
	if _, err := e.owner.Exec(ctx, `INSERT INTO contact(id,full_name,source,captured_by)VALUES(`+args.add(contact)+`,'Guest','manual','human:test')`, args...); err != nil {
		t.Fatal(err)
	}
	in := activitiesapi.MeetingInvitationRequest{ContactId: commonapi.Id(contact), AttendeeEmail: "guest@example.test", Subject: "Project meeting", Description: "Discuss project delivery.", Start: clock.Add(3 * time.Hour), End: clock.Add(3*time.Hour + 30*time.Minute)}
	preview, err := store.PreviewInvitation(ctx, ids.From[ids.UserKind](e.rep), in)
	if err != nil {
		t.Fatal(err)
	}
	var staged int
	if err := e.owner.QueryRow(ctx, `SELECT count(*) FROM meeting_invitation`).Scan(&staged); err != nil {
		t.Fatal(err)
	}
	if staged != 0 || len(calendar.requests) != 0 {
		t.Fatal("preview reserved or delivered an invitation")
	}
	invited, err := store.CreateInvitation(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvitationRefusesActivityArchive(t, e, store, ids.UUID(invited.Id))
	if invited.Status != "pending" || invited.ManagementToken == nil {
		t.Fatalf("unexpected pending result: %+v", invited)
	}
	if err := store.DeliverInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calendar.requests) != 1 {
		t.Fatalf("delivery requests: %d", len(calendar.requests))
	}
	actual := calendar.requests[0]
	if preview.Subject != actual.Subject || actual.Description != preview.Description+"\n\nReschedule or cancel: https://crm.example.com/#/book/manage-"+*invited.ManagementToken || preview.Location != actual.Location || preview.VideoCall != actual.VideoCall || preview.EmailReminder != actual.EmailReminder || preview.CalendarID != actual.CalendarID || !preview.Start.Equal(actual.Start) || !preview.End.Equal(actual.End) || len(preview.Attendees) != 1 || preview.Attendees[0] != actual.Attendees[0] {
		t.Fatalf("preview differs from delivered invitation: %+v / %+v", preview, actual)
	}
	pending, err := store.Invitation(ctx, ids.UUID(invited.Id))
	if err != nil || pending.Status != "pending" {
		t.Fatalf("uncertain send must stay pending: %+v %v", pending, err)
	}
	if _, err := store.CreateInvitation(ctx, in); err == nil {
		t.Fatal("uncertain provider result released the reservation")
	}
	calendar.fail = false
	clock = clock.Add(2 * time.Minute)
	if err := store.DeliverInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	booked, err := store.Invitation(ctx, ids.UUID(invited.Id))
	if err != nil || booked.Status != "confirmed" {
		t.Fatalf("confirmation: %+v %v", booked, err)
	}
	assertInvitationRefusesActivityArchive(t, e, store, ids.UUID(invited.Id))
	if len(calendar.requests) != 2 || calendar.requests[0].RequestID != calendar.requests[1].RequestID {
		t.Fatal("retry changed the durable provider identity")
	}
	next := in
	next.Start = in.End
	next.End = in.End.Add(30 * time.Minute)
	if _, err := store.CreateInvitation(ctx, next); err != nil {
		t.Fatalf("adjacent half-hour slot should be free: %v", err)
	}
	canceled, err := store.ChangeInvitation(ctx, ids.UUID(invited.Id), commonapi.MeetingInvitationChange{Action: "cancel", Version: booked.Version})
	if err != nil || canceled.Status != "canceling" {
		t.Fatalf("cancel: %+v %v", canceled, err)
	}
	if err := store.DeliverInvitations(ctx); err != nil {
		t.Fatal(err)
	}
	state, err := store.Invitation(ctx, ids.UUID(invited.Id))
	if err != nil || state.Status != "canceled" || calendar.canceled != 1 {
		t.Fatalf("canceled: %+v %v calls=%d", state, err, calendar.canceled)
	}
	if released, err := store.GetActivity(onAFullSeat(ctx, t), ids.From[ids.ActivityKind](ids.UUID(invited.Id)), storekit.LiveOnly); err != nil || released.Archivable == nil || !*released.Archivable {
		t.Errorf("the host reads the meeting as not archivable (%v) once its invitation is canceled, want archivable", err)
	}
	if _, err := store.CreateInvitation(ctx, in); err != nil {
		t.Fatalf("acknowledged cancellation did not release slot: %v", err)
	}
	var count int
	if err := e.owner.QueryRow(ctx, `SELECT count(*) FROM activity WHERE kind='meeting'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("delivery retry duplicated the CRM meeting: %d", count)
	}
}

func TestAnInvitationOutsideTheCallersAudienceReadsAsNotFound(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	host := e.as(principal.RowScopeAll)
	clock := time.Date(2026, 10, 5, 6, 0, 0, 0, time.UTC)
	store := e.store(nil).WithClock(func() time.Time { return clock }).WithWorkingHours(func(context.Context, ids.UserID) (WorkingHours, error) { return fallbackWorkingHours(), nil }).WithSchedulingCalendar(&invitationCalendar{}).WithMeetingVault(keyvault.NewMemory()).WithPublicBaseURL("https://crm.example.com")
	profile := defaultSchedulingProfile()
	profile.Provider = "gcal"
	profile.Enabled = true
	name := "Test Host"
	profile.HostName = &name
	if _, err := store.SaveSchedulingProfile(host, profile); err != nil {
		t.Fatal(err)
	}
	contact := ids.NewV7()
	args := schedulingArgs{}
	if _, err := e.owner.Exec(host, `INSERT INTO contact(id,full_name,source,captured_by)VALUES(`+args.add(contact)+`,'Guest','manual','human:test')`, args...); err != nil {
		t.Fatal(err)
	}
	invited, err := store.CreateInvitation(host, activitiesapi.MeetingInvitationRequest{ContactId: commonapi.Id(contact), AttendeeEmail: "guest@example.test", Subject: "Acquisition talks", Start: clock.Add(3 * time.Hour), End: clock.Add(3*time.Hour + 30*time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.UUID(invited.Id)
	colleague := principal.WithActor(host, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.other.String(), UserID: e.other,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})
	if seen, err := store.Invitation(colleague, id); err != nil || seen.Subject != "Acquisition talks" {
		t.Fatalf("a workspace-audience meeting must stay readable to a colleague: %+v %v", seen, err)
	}

	if _, err := store.SetAudience(host, ids.From[ids.ActivityKind](id), SetAudienceInput{Audience: "selected", Members: []AudienceMember{{SubjectType: "user", SubjectID: e.rep}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Invitation(colleague, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a colleague outside the audience read the meeting: err = %v, want ErrNotFound", err)
	}
	if _, err := store.GetActivity(colleague, ids.From[ids.ActivityKind](id), storekit.LiveOnly); err != nil {
		t.Fatalf("the colleague must still discover the withheld meeting on the timeline: %v", err)
	}
	if kept, err := store.Invitation(host, id); err != nil || kept.Subject != "Acquisition talks" {
		t.Fatalf("the host lost their own meeting: %+v %v", kept, err)
	}
	guest := principal.WithActor(host, principal.Principal{Type: principal.PrincipalSystem, ID: "system:public_booking"})
	if viaToken, err := store.Invitation(guest, id); err != nil || viaToken.Subject != "Acquisition talks" {
		t.Fatalf("the guest's management link lost the meeting: %+v %v", viaToken, err)
	}
}

func TestInvitationPolicyRejectsBusyAndOutOfHoursBeforeWriting(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	now := monday(6)
	calendar := &invitationCalendar{busy: []connector.CalendarInterval{{Start: monday(10), End: monday(12)}}}
	store := e.store(nil).WithClock(func() time.Time { return now }).WithWorkingHours(func(context.Context, ids.UserID) (WorkingHours, error) { return fallbackWorkingHours(), nil }).WithSchedulingCalendar(calendar).WithMeetingVault(keyvault.NewMemory()).WithPublicBaseURL("https://crm.example.com")
	profile := defaultSchedulingProfile()
	profile.Provider = "gcal"
	profile.Enabled = true
	name := "Test Host"
	profile.HostName = &name
	if _, err := store.SaveSchedulingProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	for _, start := range []time.Time{monday(3), monday(10), monday(18)} {
		_, err := store.CreateInvitation(ctx, activitiesapi.MeetingInvitationRequest{ContactId: commonapi.Id(ids.NewV7()), AttendeeEmail: "guest@example.test", Subject: "Meeting", Start: start, End: start.Add(30 * time.Minute)})
		if err == nil {
			t.Fatalf("accepted unavailable time %v", start)
		}
		var conflict *SlotTakenError
		var invalid *SchedulingArgumentError
		if !errors.As(err, &conflict) && !errors.As(err, &invalid) {
			t.Fatalf("unexpected refusal %v", err)
		}
	}
	var count int
	if err := e.owner.QueryRow(ctx, `SELECT count(*) FROM meeting_invitation`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("invalid requests wrote %d invitations", count)
	}
}

func (c *invitationCalendar) Lookup(context.Context, ids.UserID, string, connector.CalendarAppointment) (*connector.CalendarReceipt, error) {
	return nil, c.lookupErr
}

func (c *invitationCalendar) CheckRecipient(context.Context, ids.UserID, ids.UUID, string) error {
	return nil
}

// ResolveAttendees answers an address in contacts as that contact, and every
// other one as host-named.
func (c *invitationCalendar) ResolveAttendees(_ context.Context, _ ids.UserID, addresses []string) ([]connector.CalendarAttendee, error) {
	out := make([]connector.CalendarAttendee, 0, len(addresses))
	for _, address := range addresses {
		if id, ok := c.contacts[address]; ok {
			name := cmp.Or(c.contactName, "Contact "+address)
			out = append(out, connector.CalendarAttendee{Address: address, Basis: connector.AttendeeContact, ID: id, Name: name, AskConsent: true})
			continue
		}
		if id, ok := c.leads[address]; ok {
			out = append(out, connector.CalendarAttendee{Address: address, Basis: connector.AttendeeLead, ID: id, Name: "Lead " + address, AskConsent: true})
			continue
		}
		out = append(out, connector.CalendarAttendee{Address: address, Basis: connector.AttendeeHostNamed})
	}
	return out, nil
}

func (c *invitationCalendar) HostMayWrite(context.Context, pgx.Tx, ids.UserID, string, ids.UUID) (bool, error) {
	return true, nil
}

func (c *invitationCalendar) InviteeAddress(_ context.Context, _ ids.UserID, kind string, id ids.UUID, _ []string) (string, ids.UUID, error) {
	if kind == linkEntityLead {
		return c.invitees[id], ids.Nil, nil
	}
	return c.invitees[id], id, nil
}

func (c *invitationCalendar) ReconnectedSince(_ context.Context, _ ids.UserID, _ string, since time.Time) (bool, error) {
	return c.reconnectedAt.After(since), nil
}

// Blocker reads a refused Check as an unusable calendar, as the seam does.
func (c *invitationCalendar) Blocker(context.Context, ids.UserID, string) (activitiesapi.SchedulingProfileBlocker, error) {
	if c.judging != nil {
		c.judging()
	}
	blocker := activitiesapi.SchedulingProfileBlockerNone
	if c.checkErr != nil {
		blocker = activitiesapi.SchedulingProfileBlockerCalendarUnavailable
	}
	return blocker, nil
}

func (c *invitationCalendar) List(context.Context, ids.UserID, string) ([]connector.CalendarOption, error) {
	if c.listErr != nil {
		return nil, c.listErr
	}
	return []connector.CalendarOption{{ID: "primary", Name: "Calendar", Writable: true, Primary: true}}, nil
}

func (c *invitationCalendar) Inspect(context.Context, ids.UserID, string, string, string) (connector.CalendarState, error) {
	if c.inspectErr != nil {
		return connector.CalendarState{}, c.inspectErr
	}
	if len(c.requests) == 0 {
		return connector.CalendarState{}, connector.ErrUnreachable
	}
	last := c.requests[len(c.requests)-1]
	return connector.CalendarState{Start: last.Start, End: last.End}, nil
}

// assertInvitationRefusesActivityArchive asks the host and a delete holder.
// A live invitation keeps the meeting, so neither reads it archivable or
// archives it.
func assertInvitationRefusesActivityArchive(t *testing.T, e *sendEnv, store *Store, invitationID ids.UUID) {
	t.Helper()
	id := ids.From[ids.ActivityKind](invitationID)
	for who, ctx := range map[string]context.Context{
		"the host": onAFullSeat(e.as(principal.RowScopeAll), t), "a delete holder": onAFullSeat(e.asArchiver(), t),
	} {
		read, err := store.GetActivity(ctx, id, storekit.LiveOnly)
		if err != nil {
			t.Fatalf("%s reading the invited meeting: %v", who, err)
		}
		if read.Archivable == nil || *read.Archivable {
			t.Errorf("%s reads a meeting a live invitation holds as archivable, want not archivable", who)
		}
		for _, decide := range []func() error{
			func() error { return store.RefuseArchiveActivity(ctx, id) },
			func() error { _, err := store.ArchiveActivity(ctx, id, nil); return err },
		} {
			var refusal *SchedulingArgumentError
			if err := decide(); !errors.As(err, &refusal) || refusal.Code != "calendar_managed" {
				t.Fatalf("%s: active invitation archive refusal: %v", who, err)
			}
		}
	}
	if _, err := store.GetActivity(e.asArchiver(), id, storekit.LiveOnly); err != nil {
		t.Fatalf("refused archive changed the meeting: %v", err)
	}
}
