// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// A contact who accepts a meeting has answered our mail. The History badge on
// the mail, the Worklist's waiting-for-a-reply card and the contact page's
// Next bar read that from one rule, so they clear together.

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// surfaces is what each reader says about the mail we sent and the contact it went to.
type surfaces struct {
	chip     crmcontracts.EmailSummaryMove
	worklist bool
	nextBar  crmcontracts.ContactMomentRule
}

func readSurfaces(t *testing.T, e *recordfixture.Env, mail ids.UUID, contact ids.ContactID, now time.Time) surfaces {
	t.Helper()
	var out surfaces
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		moves, err := activities.MailMovesFor(e.Admin(), tx, []ids.UUID{mail}, now)
		out.chip = moves[mail]
		return err
	}); err != nil {
		t.Fatalf("reading the mail's badge: %v", err)
	}
	waiting, _, err := e.Activities.AwaitingReplies(e.Admin(), now)
	if err != nil {
		t.Fatalf("reading the Worklist: %v", err)
	}
	out.worklist = slices.ContainsFunc(waiting, func(row activities.AwaitingReply) bool { return row.ActivityID == mail })
	out.nextBar = contactMoment(e.Admin(), t, contactPageAsOf(e, now), contact).Rule
	return out
}

func (s surfaces) waiting() bool {
	return s.chip == crmcontracts.EmailSummaryMoveWaitingForThem && s.worklist && s.nextBar == crmcontracts.ContactMomentRuleAwaitingReply
}

func (s surfaces) cleared() bool {
	return s.chip != crmcontracts.EmailSummaryMoveWaitingForThem && !s.worklist && s.nextBar != crmcontracts.ContactMomentRuleAwaitingReply
}

// plainThread is a customer contact we wrote to once, with no promise in the
// mail. The contact page's Next bar then has only the wait to say.
func plainThread(t *testing.T) (*recordfixture.Env, recordfixture.PromiseThread, ids.UUID) {
	t.Helper()
	e, p, company := promiseThreadAtAccount(t)
	e.WsExec(t, `UPDATE company SET status = 'customer' WHERE id = $1`, company)
	e.WsExec(t, `UPDATE conversation_claim SET status = 'dismissed' WHERE id = $1`, p.Claim.Id)
	return e, p, ids.UUID(p.Claim.SourceActivityId)
}

func lenaMeeting(p recordfixture.PromiseThread, event string, response string) recordfixture.CalendarMeeting {
	return recordfixture.CalendarMeeting{
		Event: event, At: p.SentAt.AddDate(0, 0, 14),
		Links:   []datasource.EntityRef{{Type: "contact", ID: p.Contact.UUID}},
		Parties: []connector.MessageParticipant{{Email: p.Address, Role: connector.ParticipantRoleAttendee, Response: response}},
	}
}

func TestEverySurfaceClearsWaitingWhenTheContactAcceptsAndNoneWhenTheyHaveNot(t *testing.T) {
	t.Parallel()
	for response, clears := range map[string]bool{
		connector.ResponseAccepted:    true,
		connector.ResponseNeedsAction: false,
		connector.ResponseDeclined:    false,
	} {
		t.Run(response, func(t *testing.T) {
			e, p, mail := plainThread(t)
			now := p.SentAt.AddDate(0, 0, 4)
			before := readSurfaces(t, e, mail, p.Contact, now)
			if !before.waiting() {
				t.Fatalf("before the meeting the surfaces read %+v, want all three waiting", before)
			}
			lenaMeeting(p, "evt-surfaces", response).Capture(t, e)
			after := readSurfaces(t, e, mail, p.Contact, now)
			if clears && !after.cleared() {
				t.Errorf("an accepted meeting left the surfaces at %+v, want none waiting", after)
			}
			if !clears && !after.waiting() {
				t.Errorf("a %s meeting changed the surfaces to %+v, want all three still waiting", response, after)
			}
		})
	}
}

func TestAContactOnlyCopiedInDoesNotAnswerTheMailByAcceptingAMeeting(t *testing.T) {
	t.Parallel()
	e, p, _ := plainThread(t)
	copied := e.SeedThreadContact(t, "Cory Cc", "cory@kunde.example")
	at := p.SentAt.AddDate(0, 0, 1)
	direction, subject := "outbound", "Re: Listing details"
	row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &direction, OccurredAt: &at, Source: "manual", ThreadKey: "thread-cc",
		CounterpartyEmail: p.Address, EmailFrom: "rep@margince.example", EmailTo: []string{p.Address}, EmailCc: []string{"cory@kunde.example"},
		CounterpartyOutboundAttested: true,
		Links: []activities.ActivityLinkInput{
			{EntityType: "contact", EntityID: p.Contact.UUID}, {EntityType: "contact", EntityID: copied.UUID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mail := ids.UUID(row.Id)
	now := at.AddDate(0, 0, 4)
	if before := readSurfaces(t, e, mail, p.Contact, now); !before.waiting() {
		t.Fatalf("before the meeting the surfaces read %+v, want all three waiting", before)
	}
	recordfixture.CalendarMeeting{
		Event: "evt-cc", At: at.AddDate(0, 0, 14), Links: []datasource.EntityRef{{Type: "contact", ID: copied.UUID}},
		Parties: []connector.MessageParticipant{{Email: "cory@kunde.example", Role: connector.ParticipantRoleAttendee, Response: connector.ResponseAccepted}},
	}.Capture(t, e)
	if after := readSurfaces(t, e, mail, p.Contact, now); !after.waiting() {
		t.Errorf("the copied contact's acceptance cleared the addressee's wait: %+v", after)
	}
	recordfixture.CalendarMeeting{
		Event: "evt-addressee", At: at.AddDate(0, 0, 15), Links: []datasource.EntityRef{{Type: "contact", ID: p.Contact.UUID}},
		Parties: []connector.MessageParticipant{{Email: p.Address, Role: connector.ParticipantRoleAttendee, Response: connector.ResponseAccepted}},
	}.Capture(t, e)
	if after := readSurfaces(t, e, mail, p.Contact, now); !after.cleared() {
		t.Errorf("the addressee's acceptance left the surfaces at %+v, want none waiting", after)
	}
}

func TestAPendingGuestWhoLaterAcceptsClearsEverySurfaceAndOneWhoThenDeclinesRestoresThem(t *testing.T) {
	t.Parallel()
	e, p, mail := plainThread(t)
	now := p.SentAt.AddDate(0, 0, 4)
	lenaMeeting(p, "evt-answers-late", connector.ResponseNeedsAction).Capture(t, e)
	if got := readSurfaces(t, e, mail, p.Contact, now); !got.waiting() {
		t.Fatalf("a pending guest left the surfaces at %+v, want all three waiting", got)
	}
	lenaMeeting(p, "evt-answers-late", connector.ResponseAccepted).Capture(t, e)
	if got := readSurfaces(t, e, mail, p.Contact, now); !got.cleared() {
		t.Fatalf("the guest accepting left the surfaces at %+v, want none waiting", got)
	}
	lenaMeeting(p, "evt-answers-late", connector.ResponseDeclined).Capture(t, e)
	if got := readSurfaces(t, e, mail, p.Contact, now); !got.waiting() {
		t.Fatalf("the guest declining after all left the surfaces at %+v, want all three waiting", got)
	}
}

func TestAcceptingClearsTheWaitForThatAddresseeOnlyWhileTheOtherStillWaits(t *testing.T) {
	t.Parallel()
	e, p, _ := plainThread(t)
	bob := e.SeedThreadContact(t, "Bob Buyer", "bob@kunde.example")
	at := p.SentAt.AddDate(0, 0, 1)
	direction, subject := "outbound", "Re: Listing details"
	row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &direction, OccurredAt: &at, Source: "manual", ThreadKey: "thread-two",
		CounterpartyEmail: p.Address, EmailFrom: "rep@margince.example", EmailTo: []string{p.Address, "bob@kunde.example"},
		CounterpartyOutboundAttested: true,
		Links: []activities.ActivityLinkInput{
			{EntityType: "contact", EntityID: p.Contact.UUID}, {EntityType: "contact", EntityID: bob.UUID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mail := ids.UUID(row.Id)
	now := at.AddDate(0, 0, 4)
	recordfixture.CalendarMeeting{
		Event: "evt-alice", At: at.AddDate(0, 0, 14), Links: []datasource.EntityRef{{Type: "contact", ID: p.Contact.UUID}},
		Parties: []connector.MessageParticipant{{Email: p.Address, Role: connector.ParticipantRoleAttendee, Response: connector.ResponseAccepted}},
	}.Capture(t, e)
	alice, other := readSurfaces(t, e, mail, p.Contact, now), readSurfaces(t, e, mail, bob, now)
	if alice.nextBar == crmcontracts.ContactMomentRuleAwaitingReply {
		t.Errorf("the contact who accepted still reads as awaited: %+v", alice)
	}
	if other.nextBar != crmcontracts.ContactMomentRuleAwaitingReply {
		t.Errorf("the other addressee's page stopped waiting: %+v", other)
	}
	if other.chip != crmcontracts.EmailSummaryMoveWaitingForThem || !other.worklist {
		t.Errorf("the mail stopped waiting while an addressee has not answered: %+v", other)
	}
	recordfixture.CalendarMeeting{
		Event: "evt-bob", At: at.AddDate(0, 0, 15), Links: []datasource.EntityRef{{Type: "contact", ID: bob.UUID}},
		Parties: []connector.MessageParticipant{{Email: "bob@kunde.example", Role: connector.ParticipantRoleAttendee, Response: connector.ResponseAccepted}},
	}.Capture(t, e)
	if after := readSurfaces(t, e, mail, bob, now); !after.cleared() {
		t.Errorf("both addressees accepted and the surfaces read %+v, want none waiting", after)
	}
}
