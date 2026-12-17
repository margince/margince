// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// The set reader the ranked queue asks about every account on a page, held
// against the page it must agree with.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A queue row about an account and the account's own page answer "who wrote
// last" with the same two dates, and the set read leaves out what the record
// read would refuse: a colleague's private account, and an archived one.
func TestTheSetLastTouchAgreesWithTheCompanyPage(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	company := e.SeedCompany(t, "Scale Commerce", &e.Rep1)
	employee := e.SeedContact(t, "Christian Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)
	inbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "their reply", "inbound", company360Clock.Add(-30*time.Hour))
	recordfixture.LinkActivity(t, owner, inbound, "contact", employee)
	recordfixture.LinkActivitySender(t, owner, inbound, employee)
	outbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "our nudge", "outbound", company360Clock.Add(-2*time.Hour))
	recordfixture.LinkActivity(t, owner, outbound, "contact", employee)

	// Accounts are readable by every seat; capture privacy is what hides one.
	private := e.SeedCompany(t, "Elsewhere AG", &e.Rep3)
	e.MakeCapturePrivate(t, "company", private, e.Rep3)
	theirs := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "their account", "inbound", company360Clock.Add(-4*time.Hour))
	recordfixture.LinkToCompany(t, e, theirs, private)
	archived := e.SeedCompany(t, "Closed GmbH", &e.Rep1)
	retired := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "before we closed", "inbound", company360Clock.Add(-6*time.Hour))
	recordfixture.LinkToCompany(t, e, retired, archived)
	if _, err := e.Contacts.ArchiveCompany(e.Admin(), ids.From[ids.CompanyKind](archived), nil); err != nil {
		t.Fatalf("archiving the company: %v", err)
	}

	view, err := company360Service(e).Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	strip := view.StateStrip
	if strip == nil || strip.Engagement == nil || strip.Engagement.LastInboundAt == nil || strip.Engagement.LastOutboundAt == nil {
		t.Fatalf("the page's engagement strip is %+v, want both dates for an account written both ways", strip)
	}

	asked := []ids.UUID{company, private, archived}
	touched := lastTouchFor(rep, t, e, asked)
	if len(touched) != 1 {
		t.Fatalf("the rep's set read answered %d companies, want only their live account: %+v", len(touched), touched)
	}
	got, ok := touched[ids.From[ids.CompanyKind](company)]
	if !ok {
		t.Fatal("the set read left out the rep's own account")
	}
	assertSameInstant(t, "set read last inbound", got.InboundAt, *strip.Engagement.LastInboundAt)
	assertSameInstant(t, "set read last outbound", got.OutboundAt, *strip.Engagement.LastOutboundAt)

	// The private account is absent because the rep may not read it, not
	// because nothing happened there; the archived one is absent for everybody.
	holder := lastTouchFor(e.As(e.Rep3, []ids.UUID{e.Team2}, testworkspace.AccountRepPerms), t, e, asked)
	if _, ok := holder[ids.From[ids.CompanyKind](private)]; !ok {
		t.Error("the private account's holder is refused it too, so the rep's absence proves nothing")
	}
	if _, ok := lastTouchFor(e.Admin(), t, e, asked)[ids.From[ids.CompanyKind](archived)]; ok {
		t.Error("the set read answers an archived company")
	}
}

// A caller who may not read activity is refused outright, which is what the
// queue reports as a withheld pair rather than an account nobody wrote to.
func TestTheSetLastTouchRefusesAReaderWithoutTheActivityGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := e.SeedCompany(t, "Scale Commerce", &e.Rep1)
	noActivity := principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects:  map[string]principal.ObjectGrant{"company": {Read: true}, "contact": {Read: true}},
		RowScope: principal.RowScopeTeam,
	}
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, noActivity)
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := company360svc.LastTouchFor(ctx, tx, []ids.CompanyID{ids.From[ids.CompanyKind](company)}, company360Clock, company360svc.AssembleOptions{})
		return err
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a reader without activity read got %v, want a permission refusal", err)
	}
}

func lastTouchFor(ctx context.Context, t *testing.T, e *recordfixture.Env, companies []ids.UUID) map[ids.CompanyID]company360svc.LastTouch {
	t.Helper()
	wanted := make([]ids.CompanyID, 0, len(companies))
	for _, id := range companies {
		wanted = append(wanted, ids.From[ids.CompanyKind](id))
	}
	var out map[ids.CompanyID]company360svc.LastTouch
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		touched, err := company360svc.LastTouchFor(ctx, tx, wanted, company360Clock, company360svc.AssembleOptions{})
		out = touched
		return err
	}); err != nil {
		t.Fatalf("reading the accounts' last touch: %v", err)
	}
	return out
}

// A called-off meeting moves neither direction clock.
//
// The last_contact tile already skips one, through InteractionCountsSQL. The
// direction arms did not, so one statement answered the same question two
// ways. The tile said the account had gone quiet while the inbound clock read
// the date of a meeting nobody attended.
func TestACalledOffMeetingMovesNeitherDirectionClock(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	company := e.SeedCompany(t, "Scale Commerce", &e.Rep1)
	// A meeting is with a contact and the account follows, which the schema
	// refuses to let a fixture shortcut.
	employee := e.SeedContact(t, "Christian Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)

	// The real touch, a day back in each direction.
	inbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "their reply", "inbound",
		company360Clock.Add(-26*time.Hour))
	recordfixture.LinkActivity(t, owner, inbound, "contact", employee)
	recordfixture.LinkActivitySender(t, owner, inbound, employee)
	outbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "our nudge", "outbound",
		company360Clock.Add(-25*time.Hour))
	recordfixture.LinkActivity(t, owner, outbound, "contact", employee)

	// Newer than both, and called off in each direction.
	for _, dir := range []string{"inbound", "outbound"} {
		meeting := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "the "+dir+" meeting nobody took", dir,
			company360Clock.Add(-1*time.Hour))
		calledOff(t, owner, meeting)
		recordfixture.LinkActivity(t, owner, meeting, "contact", employee)
	}

	touched := lastTouchFor(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), t, e, []ids.UUID{company})
	got := touched[ids.From[ids.CompanyKind](company)]
	if got.InboundAt == nil || !got.InboundAt.Equal(company360Clock.Add(-26*time.Hour)) {
		t.Errorf("last inbound = %v, want the reply at -26h: a canceled meeting moved the clock", got.InboundAt)
	}
	if got.OutboundAt == nil || !got.OutboundAt.Equal(company360Clock.Add(-25*time.Hour)) {
		t.Errorf("last outbound = %v, want the nudge at -25h: a canceled meeting moved the clock", got.OutboundAt)
	}
}

// A meeting that happened is a touch: it is the account's last contact. It is
// nobody writing, so the "they wrote" clock stays on their reply, as the
// contact page's does. A logged meeting has no direction; an inbound one would
// need an employee to have sent it.
func TestAMeetingThatHappenedIsTheLastContactButNoLetter(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	company := e.SeedCompany(t, "Scale Commerce", &e.Rep1)
	employee := e.SeedContact(t, "Christian Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)

	older := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "their reply", "inbound",
		company360Clock.Add(-26*time.Hour))
	recordfixture.LinkActivity(t, owner, older, "contact", employee)
	recordfixture.LinkActivitySender(t, owner, older, employee)
	met := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "the meeting we had", "inbound",
		company360Clock.Add(-2*time.Hour))
	held(t, owner, met)
	if _, err := owner.Exec(context.Background(), `UPDATE activity SET direction = NULL WHERE id = $1`, met); err != nil {
		t.Fatalf("logging the meeting without a direction: %v", err)
	}
	recordfixture.LinkActivity(t, owner, met, "contact", employee)

	touched := lastTouchFor(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), t, e, []ids.UUID{company})
	got := touched[ids.From[ids.CompanyKind](company)]
	if got.Contact == nil || !got.Contact.At.Equal(company360Clock.Add(-2*time.Hour)) {
		t.Errorf("last contact = %+v, want the meeting at -2h: a meeting that happened is a touch", got.Contact)
	}
	if got.InboundAt == nil || !got.InboundAt.Equal(company360Clock.Add(-26*time.Hour)) {
		t.Errorf("last inbound = %v, want their reply at -26h: a meeting is nobody writing", got.InboundAt)
	}
}

// calledOff turns a seeded activity into a meeting nobody attended.
func calledOff(t *testing.T, owner *pgx.Conn, id ids.UUID) {
	t.Helper()
	setMeeting(t, owner, id, "canceled")
}

// held turns one into a meeting that took place.
func held(t *testing.T, owner *pgx.Conn, id ids.UUID) {
	t.Helper()
	setMeeting(t, owner, id, "held")
}

func setMeeting(t *testing.T, owner *pgx.Conn, id ids.UUID, status string) {
	t.Helper()
	if _, err := owner.Exec(context.Background(),
		`UPDATE activity SET kind = 'meeting', meeting_status = $2 WHERE id = $1`, id, status); err != nil {
		t.Fatalf("making activity %s a %s meeting: %v", id, status, err)
	}
}

// Each company's direction clocks come from its own current employees, in one
// read over several companies. A contact who left an account for another one
// moves the new account's clocks and no longer moves the old one's.
func TestTheSetLastTouchReadsEachCompanysOwnRoster(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	oldAccount := e.SeedCompany(t, "Former Employer GmbH", &e.Rep1)
	newAccount := e.SeedCompany(t, "New Employer AG", &e.Rep1)
	stayer := e.SeedContact(t, "Sam Stayer", &e.Rep1)
	mover := e.SeedContact(t, "Mia Mover", &e.Rep1)
	left := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	employAt(t, e, stayer, oldAccount, nil)
	employAt(t, e, mover, oldAccount, &left)
	employAt(t, e, mover, newAccount, nil)

	stayerReply := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "stayer reply", "inbound", company360Clock.Add(-30*time.Hour))
	recordfixture.LinkActivity(t, owner, stayerReply, "contact", stayer)
	recordfixture.LinkActivitySender(t, owner, stayerReply, stayer)
	ourNudge := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "nudge to stayer", "outbound", company360Clock.Add(-2*time.Hour))
	recordfixture.LinkActivity(t, owner, ourNudge, "contact", stayer)
	moverOnOldAccount := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "mover writes about the old account", "inbound", company360Clock.Add(-3*time.Hour))
	recordfixture.LinkToCompany(t, e, moverOnOldAccount, oldAccount)
	recordfixture.LinkActivitySender(t, owner, moverOnOldAccount, mover)
	moverReply := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "mover reply", "inbound", company360Clock.Add(-1*time.Hour))
	recordfixture.LinkActivity(t, owner, moverReply, "contact", mover)
	recordfixture.LinkActivitySender(t, owner, moverReply, mover)

	touched := lastTouchFor(rep, t, e, []ids.UUID{oldAccount, newAccount})
	old := touched[ids.From[ids.CompanyKind](oldAccount)]
	if old.InboundAt == nil || !old.InboundAt.Equal(company360Clock.Add(-30*time.Hour)) {
		t.Errorf("former employer's last inbound = %v, want the stayer's reply at -30h: a contact who left moved its clock", old.InboundAt)
	}
	if old.OutboundAt == nil || !old.OutboundAt.Equal(company360Clock.Add(-2*time.Hour)) {
		t.Errorf("former employer's last outbound = %v, want the nudge at -2h", old.OutboundAt)
	}
	fresh := touched[ids.From[ids.CompanyKind](newAccount)]
	if fresh.InboundAt == nil || !fresh.InboundAt.Equal(company360Clock.Add(-1*time.Hour)) {
		t.Errorf("new employer's last inbound = %v, want the mover's reply at -1h", fresh.InboundAt)
	}
	if fresh.OutboundAt != nil {
		t.Errorf("new employer's last outbound = %v, want none: the stayer's nudge belongs to the other account", fresh.OutboundAt)
	}
}
