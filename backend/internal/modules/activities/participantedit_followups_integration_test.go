// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"strings"
	"testing"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A transcript is read by the meeting's guests. An edit of the guests moves its
// readers in the same write, with no wait for the drift sweep.
func TestEditingAMeetingsColleaguesMovesItsTranscriptReadersAtOnce(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Transcript guests")
	a := e.seedColleagueContact(t, "Transcript guest", "workspace")
	meeting := e.logEntry(t, "meeting", deal, []ids.UUID{a}, e.other)
	if _, err := meetingStore(e).SetAudience(meetingCtx(e), meeting,
		SetAudienceInput{Audience: string(commonapi.ActivityAudienceParticipants)}); err != nil {
		t.Fatalf("limiting the meeting to its guests: %v", err)
	}
	created, err := transcriptOf(t, e, meeting, a, deal)
	if err != nil {
		t.Fatalf("logging the transcript: %v", err)
	}
	transcript := ids.From[ids.ActivityKind](ids.UUID(created.Id))
	if !colleagueReads(t, e, transcript) {
		t.Fatal("a guest of the meeting cannot read its transcript")
	}

	if _, err := e.store(nil).UpdateActivity(e.asDealOwner(), meeting, UpdateActivityInput{AttendeeUserIDs: userIDs()}); err != nil {
		t.Fatalf("removing the colleague: %v", err)
	}
	if colleagueReads(t, e, transcript) {
		t.Fatal("a colleague taken off the meeting still reads its transcript")
	}
	if _, err := e.store(nil).UpdateActivity(e.asDealOwner(), meeting, UpdateActivityInput{AttendeeUserIDs: userIDs(e.other)}); err != nil {
		t.Fatalf("adding the colleague back: %v", err)
	}
	if !colleagueReads(t, e, transcript) {
		t.Fatal("a colleague added to the meeting cannot read its transcript")
	}
	if n := sweepTranscripts(t, e); n != 0 {
		t.Fatalf("the sweep still found %d drifted transcript(s) after the edit", n)
	}
}

// What an editor is told never depends on a link whose target they cannot see.
func TestAnAttendeeEditAnswersTheSameWithAndWithoutAHiddenLink(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	seen := e.seedColleagueContact(t, "Seen", "workspace")
	hidden := e.seedColleagueContact(t, "Hidden", "owner")
	all := e.hiddenContactLogger()
	bare := e.logCallOnContacts(all, t, seen)
	shadowed := e.logCallOnContacts(all, t, seen, hidden)

	refuse := func(id ids.ActivityID) *AttendeeListError {
		_, err := e.store(nil).UpdateActivity(e.as(principal.RowScopeAll), id, UpdateActivityInput{AttendeeContactIDs: contactIDs()})
		var refused *AttendeeListError
		if !errors.As(err, &refused) {
			t.Fatalf("removing the last contact the editor sees → %v, want an attendee list refusal", err)
		}
		return refused
	}
	without, with := refuse(bare), refuse(shadowed)
	if *without != *with || with.Code != "would_leave_unfiled" {
		t.Fatalf("without a hidden link %+v, with one %+v, want the same would_leave_unfiled", *without, *with)
	}
	if !sameIDs(e.attendeesOf(t, shadowed).linked, seen, hidden) {
		t.Fatal("a refused edit changed the links")
	}
}

// A hidden link takes part in the ceiling, and the refusal never gives a total.
func TestTheLinkLimitRefusalNamesNoTotalThatCountsHiddenLinks(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	seen := e.seedColleagueContact(t, "Seen", "workspace")
	extra := e.seedColleagueContact(t, "Extra", "workspace")
	id := e.logCallOnContacts(e.hiddenContactLogger(), t, seen)
	for range maxActivityLinks - 1 {
		hidden := e.seedColleagueContact(t, "Hidden filler", "owner")
		e.exec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, hidden)
	}
	_, err := e.store(nil).UpdateActivity(e.as(principal.RowScopeAll), id, UpdateActivityInput{AttendeeContactIDs: contactIDs(seen, extra)})
	var refused *AttendeeListError
	if !errors.As(err, &refused) || refused.Code != "too_many_links" {
		t.Fatalf("filing a 26th record → %v, want too_many_links", err)
	}
	for _, digit := range "0123456789" {
		if strings.Contains(strings.ReplaceAll(refused.Message, "25", ""), string(digit)) {
			t.Fatalf("the refusal %q carries a number besides the ceiling", refused.Message)
		}
	}
}

// hiddenContactLogger is the owner of the contacts the editor cannot see, who
// may log an entry that names them.
func (e *sendEnv) hiddenContactLogger() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.other.String(), UserID: e.other,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true},
				"contact":  {Read: true}, "deal": {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *sendEnv) logCallOnContacts(ctx context.Context, t *testing.T, contacts ...ids.UUID) ids.ActivityID {
	t.Helper()
	subject := "Contacts only"
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{Kind: activitiesapi.CreateActivityRequestKind("call"), Subject: &subject, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	for _, contact := range contacts {
		in.Links = append(in.Links, ActivityLinkInput{EntityType: "contact", EntityID: contact})
	}
	in.LinksFromRequest = true
	logged, _, err := e.store(nil).LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("logging the call: %v", err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(logged.Id))
}

func (e *sendEnv) roleOf(t *testing.T, id ids.ActivityID, contact ids.UUID) string {
	t.Helper()
	var role string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT role FROM activity_participant WHERE activity_id = $1 AND contact_id = $2`, id, contact).Scan(&role); err != nil {
		t.Fatalf("reading a contact's role: %v", err)
	}
	return role
}

// After an edit every contact holds the role logging would give it: an inbound
// entry names a sender only while one contact is on it.
func TestAnEditGivesContactsTheRolesLoggingWould(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Roles")
	a := e.seedColleagueContact(t, "Role one", "workspace")
	b := e.seedColleagueContact(t, "Role two", "workspace")
	inbound := string(commonapi.ActivityDirectionInbound)
	id := e.logDirected(e.asDealOwner(), t, "call", &inbound, deal, []ids.UUID{a})
	if got := e.roleOf(t, id, a); got != "from" {
		t.Fatalf("a lone contact logs as %q, want from", got)
	}
	update := func(list ...ids.UUID) {
		if _, err := e.store(nil).UpdateActivity(e.asDealOwner(), id, UpdateActivityInput{AttendeeContactIDs: contactIDs(list...)}); err != nil {
			t.Fatalf("editing the contacts: %v", err)
		}
	}
	update(a, b)
	if first, second := e.roleOf(t, id, a), e.roleOf(t, id, b); first != "cc" || second != "cc" {
		t.Fatalf("two contacts hold %q and %q, want neither as the sender", first, second)
	}
	update(b)
	if got := e.roleOf(t, id, b); got != "from" {
		t.Fatalf("the lone survivor holds %q, want from", got)
	}
}
