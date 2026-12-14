// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The standing of 30 deals, read from a real database.
//
// Ten deals each in English, German and a mix of both. Run one holds the
// buyer's requests and the seller's own tasks. Run two adds the readiness
// signals the extractor would write for the same deals. Every standing is read
// with CurrentStandings, so the states, due times and owners come from the one
// function the Home list uses.

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// standingSent is a Monday. The requests are sent at 08:00 UTC and the deals
// are read two hours later.
var standingSent = time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)

// standingCase is one deal of the fixture. It holds what the buyer wrote in
// each language, and the standing before and after the readiness run.
type standingCase struct {
	name string
	// ask maps a language to the request bodies of the deal, one mail each.
	ask map[string][]string
	// thanks is a mail that asks for nothing.
	thanks bool
	// task is an open task of the seller's own, due tomorrow.
	task bool
	// pieces are readiness pieces, each a separate message, by kind.
	pieces []string
	// together puts every piece in one message.
	together bool
	one, two expectation
}

type expectation struct {
	state   dealstatus.State
	owner   dealstatus.Owner
	source  dealstatus.SourceKind
	timed   bool
	more    int
	pieces  int
	dueKind dueKind
}

type dueKind int

const (
	dueNone dueKind = iota
	dueClock
	dueNextWeek
	dueEndOfToday
	dueTomorrow
	dueSuggested
)

var standingCases = []standingCase{
	{
		name: "clock",
		ask: map[string][]string{
			"en":    {"Please send the quote by 14:00."},
			"de":    {"Bitte senden Sie mir das Angebot bis 14:00 Uhr."},
			"mixed": {"Hallo, bitte schick mir das Angebot. Please by 14:00 would be perfect."},
		},
		one: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, dueKind: dueClock},
		two: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, dueKind: dueClock},
	},
	{
		name: "next week",
		ask: map[string][]string{
			"en":    {"Please send the quote next week."},
			"de":    {"Bitte senden Sie mir das Angebot nächste Woche."},
			"mixed": {"Bitte send the quote next week, danke."},
		},
		one: expectation{state: dealstatus.StateScheduled, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, dueKind: dueNextWeek},
		two: expectation{state: dealstatus.StateScheduled, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, dueKind: dueNextWeek},
	},
	{
		name: "undated",
		ask: map[string][]string{
			"en":    {"Could you send me the quote? Thanks."},
			"de":    {"Könnten Sie mir bitte das Angebot schicken? Danke."},
			"mixed": {"Könnten Sie mir the quote schicken? Thanks."},
		},
		one: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, dueKind: dueEndOfToday},
		two: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, dueKind: dueEndOfToday},
	},
	{
		name: "two requests",
		ask: map[string][]string{
			"en":    {"Could you send me the quote? Thanks.", "Please also send the contract by 14:00."},
			"de":    {"Könnten Sie mir bitte das Angebot schicken? Danke.", "Bitte senden Sie auch den Vertrag bis 14:00 Uhr."},
			"mixed": {"Könnten Sie mir the quote schicken? Thanks.", "Please send auch den Vertrag by 14:00."},
		},
		one: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, more: 1, dueKind: dueClock},
		two: expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, timed: true, more: 1, dueKind: dueClock},
	},
	{
		name:   "thanks only",
		thanks: true,
		one:    expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer},
		two:    expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer},
	},
	{
		name: "nothing",
		one:  expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceNone},
		two:  expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceNone},
	},
	{
		name:   "two pieces from two messages",
		pieces: []string{buyerreadiness.BudgetConfirmed, buyerreadiness.LegalCleared},
		one:    expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer},
		two:    expectation{state: dealstatus.StateSuggested, owner: dealstatus.OwnerMargince, source: dealstatus.SourceReadiness, timed: true, pieces: 2, dueKind: dueSuggested},
	},
	{
		name:     "two pieces from one message",
		pieces:   []string{buyerreadiness.BudgetConfirmed, buyerreadiness.LegalCleared},
		together: true,
		one:      expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer},
		two:      expectation{state: dealstatus.StateWaiting, owner: dealstatus.OwnerBuyer, pieces: 1},
	},
	{
		name: "request beats readiness",
		ask: map[string][]string{
			"en":    {"Could you send me the quote? Thanks."},
			"de":    {"Könnten Sie mir bitte das Angebot schicken? Danke."},
			"mixed": {"Könnten Sie mir the quote schicken? Thanks."},
		},
		pieces: []string{buyerreadiness.SigningCopyAsked, buyerreadiness.StartDateAsked},
		one:    expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, dueKind: dueEndOfToday},
		two:    expectation{state: dealstatus.StateActNow, owner: dealstatus.OwnerBuyer, source: dealstatus.SourceRequest, dueKind: dueEndOfToday, pieces: 2},
	},
	{
		name: "own task tomorrow",
		task: true,
		one:  expectation{state: dealstatus.StateScheduled, owner: dealstatus.OwnerSeller, source: dealstatus.SourceTask, dueKind: dueTomorrow},
		two:  expectation{state: dealstatus.StateScheduled, owner: dealstatus.OwnerSeller, source: dealstatus.SourceTask, dueKind: dueTomorrow},
	},
}

var readinessWords = map[string]map[string]string{
	buyerreadiness.BudgetConfirmed:  {"en": "Finance approved the budget.", "de": "Das Budget ist freigegeben.", "mixed": "Das Budget ist approved."},
	buyerreadiness.LegalCleared:     {"en": "Legal has no comments.", "de": "Die Rechtsabteilung hat keine Anmerkungen.", "mixed": "Legal hat keine Anmerkungen."},
	buyerreadiness.SigningCopyAsked: {"en": "Please send the signing copy.", "de": "Bitte schicken Sie die Unterschriftsfassung.", "mixed": "Bitte send the signing copy."},
	buyerreadiness.StartDateAsked:   {"en": "When can you start?", "de": "Wann können Sie starten?", "mixed": "Wann can you start?"},
}

type standingDeal struct {
	id    ids.UUID
	lang  string
	spec  standingCase
	mails []ids.UUID
}

// thirtyDeals is the 30-deal fixture, filed and classified, with what a later
// run needs to add readiness to it.
type thirtyDeals struct {
	fixture []standingDeal
	now     time.Time
	company ids.UUID
	// serial is how many mails the fixture filed, which dates a later mail before them.
	serial  int
	capture func(deal ids.UUID, body, verdict string, sentAt time.Time) ids.UUID
}

// seedThirtyDeals files the 30 deals of the fixture for Rep1, as mail the
// owed-work classifier has judged, and returns the clock they are read at.
func seedThirtyDeals(t *testing.T, e *integration.Env) thirtyDeals {
	t.Helper()
	pipeline, open, _ := integration.DealFixture(t, e)
	company := e.SeedCompany(t, "Standing Buyer", &e.Rep1)
	contact := e.SeedContact(t, "The buyer", &e.Rep1)
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO capture_connection (user_id, provider, mail_posture, account_label) VALUES ($1, 'gmail', 'shared', (SELECT email FROM app_user WHERE id=$1))`, e.Rep1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	receiver := scalar[string](t, e, `SELECT email FROM app_user WHERE id = $1`, e.Rep1)
	judge := principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})

	var fixture []standingDeal
	serial := 0
	capture := func(deal ids.UUID, body, verdict string, sentAt time.Time) ids.UUID {
		serial++
		raw := []byte(strings.Join([]string{
			"From: buyer@customer.test", "To: " + receiver,
			"Subject: Quote " + fmt.Sprint(serial), fmt.Sprintf("Message-ID: <standing-%d@customer.test>", serial),
			"Date: " + sentAt.Format(time.RFC1123Z), "Content-Type: text/plain; charset=utf-8; format=flowed", "",
			body,
		}, "\r\n"))
		message := captureThrough(t, e, "gmail", e.Rep1, receiver, raw)
		integration.LinkActivity(t, integration.OwnerConn(t), message, "contact", contact)
		integration.LinkActivity(t, integration.OwnerConn(t), message, "deal", deal)
		if _, err := e.LabelCapture(judge, message, "commitment"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Activities.SetOwedVerdict(judge, message, verdict, "prompts-test", sentAt); err != nil {
			t.Fatal(err)
		}
		return message
	}

	for _, lang := range []string{"en", "de", "mixed"} {
		for _, spec := range standingCases {
			deal := e.SeedDeal(t, fmt.Sprintf("%s (%s)", spec.name, lang), pipeline, open, &e.Rep1)
			d := standingDeal{id: deal, lang: lang, spec: spec}
			for _, body := range spec.ask[lang] {
				d.mails = append(d.mails, capture(deal, body, activities.OwedVerdictAsksUs, standingSent.Add(time.Duration(serial)*time.Minute)))
			}
			if spec.thanks {
				capture(deal, "Thanks, received.", activities.OwedVerdictInformsUs, standingSent)
			}
			if spec.task {
				assignee := ids.From[ids.UserKind](e.Rep1)
				subject := "Send the reference list"
				due := standingSent.Add(2*time.Hour + 24*time.Hour)
				if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
					Kind: "task", Subject: &subject, DueAt: &due, Source: "manual", AssigneeID: &assignee,
					Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
				}); err != nil {
					t.Fatal(err)
				}
			}
			fixture = append(fixture, d)
		}
	}
	if len(fixture) != 30 {
		t.Fatalf("the fixture holds %d deals, want 30", len(fixture))
	}

	now := standingSent.Add(2 * time.Hour)
	classifier := compose.NewOwedClassifier(e.Pool, nil, func() time.Time { return now.Add(-time.Hour) }, slog.New(slog.DiscardHandler))
	if err := classifier.RunWorkspace(judge, 0); err != nil {
		t.Fatal(err)
	}

	return thirtyDeals{fixture: fixture, now: now, company: company, serial: serial, capture: capture}
}

func TestHomeStandingsOfThirtyDealsInTwoRuns(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	fixture, now, company, capture, serial := seeded.fixture, seeded.now, seeded.company, seeded.capture, seeded.serial
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now })
	dealIDs := make([]ids.UUID, 0, len(fixture))
	for _, d := range fixture {
		dealIDs = append(dealIDs, d.id)
	}
	reads := standingExpectations{t: t, e: e, now: now}
	reads.load()

	run := func(label string, want func(standingCase) expectation) {
		standings, err := svc.CurrentStandings(reader, dealIDs)
		if err != nil {
			t.Fatalf("%s: reading the standings: %v", label, err)
		}
		for _, d := range fixture {
			got, ok := standings[d.id]
			if !ok {
				t.Errorf("%s: %s (%s) has no standing", label, d.spec.name, d.lang)
				continue
			}
			reads.check(fmt.Sprintf("%s: %s (%s)", label, d.spec.name, d.lang), got, want(d.spec))
		}
		if len(standings) != len(fixture) {
			t.Errorf("%s: %d standings for %d deals", label, len(standings), len(fixture))
		}
	}
	run("run one", func(c standingCase) expectation { return c.one })

	for _, d := range fixture {
		var cited []ids.UUID
		for i, kind := range d.spec.pieces {
			if i == 0 || !d.spec.together {
				body := citedBody(d, kind)
				cited = append(cited, capture(d.id, body, activities.OwedVerdictInformsUs, standingSent.Add(-time.Duration(serial)*time.Minute)))
			}
			message := cited[len(cited)-1]
			seedReadiness(t, e, d.id, company, message, kind, readinessWords[kind][d.lang], standingSent.Add(time.Duration(i)*time.Minute))
		}
	}
	run("run two", func(c standingCase) expectation { return c.two })
}

// seedReadiness writes the signal the extractor writes for one buyer passage.
func seedReadiness(t *testing.T, e *integration.Env, deal, company, message ids.UUID, kind, passage string, at time.Time) {
	t.Helper()
	ctx := principal.SystemActing(context.Background(), "agent:signal-scan")
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := signals.RecordDerived(ctx, tx, signals.DerivedSignal{
			Kind: buyerreadiness.SignalKind, CompanyID: company, DealID: deal,
			Summary: passage, Severity: "info",
			Fingerprint: fmt.Sprintf("readiness:%s:%s:%s", kind, message, deal),
			Evidence: []signals.DerivedEvidence{{
				ActivityID: message, Snippet: passage,
				Fields: map[string]any{buyerreadiness.FieldKey: kind, "passage": passage},
			}},
		}, at)
		return err
	})
	if err != nil {
		t.Fatalf("recording the readiness of %s: %v", kind, err)
	}
}

// standingExpectations turns an expectation's due kind into the moment the
// product must give, from the installation zone and the seller's own hours.
type standingExpectations struct {
	t      *testing.T
	e      *integration.Env
	now    time.Time
	zone   *time.Location
	hours  identity.WorkingHours
	hoursL *time.Location
}

func (x *standingExpectations) load() {
	x.t.Helper()
	err := database.WithTx(x.e.Admin(), x.e.Pool, func(tx pgx.Tx) error {
		name, err := identity.TimezoneAppliedTx(x.e.Admin(), tx)
		if err != nil {
			return err
		}
		if x.zone, err = time.LoadLocation(name); err != nil {
			return err
		}
		hours, _, err := identity.WorkingHoursOf(x.e.As(x.e.Rep1, []ids.UUID{x.e.Team1}, integration.AccountRepPerms), tx, ids.From[ids.UserKind](x.e.Rep1))
		if err != nil {
			return err
		}
		x.hours = hours
		x.hoursL, err = hours.Location()
		return err
	})
	if err != nil {
		x.t.Fatalf("reading the zone and the seller's hours: %v", err)
	}
}

func (x *standingExpectations) due(kind dueKind) time.Time {
	day := x.now.In(x.zone)
	switch kind {
	case dueClock:
		return time.Date(day.Year(), day.Month(), day.Day(), 0, 14*60, 0, 0, x.hoursL)
	case dueNextWeek:
		monday := time.Date(2026, 9, 21, 0, x.hours.StartMinute, 0, 0, x.hoursL)
		return monday
	case dueEndOfToday:
		return time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 59, 0, x.zone)
	case dueTomorrow:
		next := day.AddDate(0, 0, 1)
		return time.Date(next.Year(), next.Month(), next.Day(), 23, 59, 59, 0, x.zone)
	}
	x.t.Fatalf("no due instant is defined for kind %d", kind)
	return time.Time{}
}

func (x *standingExpectations) check(label string, got dealstatus.Standing, want expectation) {
	x.t.Helper()
	if got.State != want.state || got.Owner != want.owner {
		x.t.Errorf("%s: state %s owner %s, want %s and %s", label, got.State, got.Owner, want.state, want.owner)
	}
	if want.source != "" && got.Source.Kind != want.source {
		x.t.Errorf("%s: source %s, want %s", label, got.Source.Kind, want.source)
	}
	if got.MoreRequests != want.more {
		x.t.Errorf("%s: %d more requests, want %d", label, got.MoreRequests, want.more)
	}
	if len(got.Readiness) != want.pieces && want.pieces != 0 {
		x.t.Errorf("%s: %d readiness pieces, want %d", label, len(got.Readiness), want.pieces)
	}
	switch want.dueKind {
	case dueNone:
		if got.DueAt != nil {
			x.t.Errorf("%s: due %v, want none", label, got.DueAt)
		}
	case dueSuggested:
		if got.DueAt == nil || got.DueAt.Before(x.now) || !got.DueHasTime {
			x.t.Errorf("%s: suggested time %v, want a time of day not before %v", label, got.DueAt, x.now)
		}
	default:
		due := x.due(want.dueKind)
		if got.DueAt == nil || !got.DueAt.Equal(due) || got.DueHasTime != want.timed {
			x.t.Errorf("%s: due %v (time of day %v), want %v (%v)", label, got.DueAt, got.DueHasTime, due, want.timed)
		}
	}
	if got.Move.Action != dealstatus.ActionNone && got.MoveWithheld {
		x.t.Errorf("%s: a withheld move still carries an action", label)
	}
}

// A deal the reader may read but not change keeps its standing, while its
// amount comes back null and named in masked_fields.
func TestAStandingSurvivesAMaskedAmount(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mine := e.SeedDeal(t, "Mine", pipeline, open, &e.Rep1)
	theirs := e.SeedDeal(t, "Theirs", pipeline, open, &e.Rep3)
	for _, id := range []ids.UUID{mine, theirs} {
		e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, id)
	}
	perms := integration.AccountRepPerms
	perms.Objects = map[string]principal.ObjectGrant{
		"deal": {Read: true, Update: true}, "pipeline": {Read: true}, "activity": {Read: true}, "signal": {Read: true},
	}
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)

	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return clocktest.Now(t) })
	standings, err := svc.CurrentStandings(rep, []ids.UUID{mine, theirs})
	if err != nil {
		t.Fatalf("reading the standings: %v", err)
	}
	for name, id := range map[string]ids.UUID{"own deal": mine, "masked deal": theirs} {
		if got, ok := standings[id]; !ok || got.State != dealstatus.StateWaiting {
			t.Errorf("%s: standing %+v (present %v), want Waiting", name, got, ok)
		}
	}
	own, err := e.Deals.GetDeal(rep, ids.From[ids.DealKind](mine), 0)
	if err != nil || own.AmountMinor == nil {
		t.Fatalf("own deal amount = %v, err %v, want it readable", own.AmountMinor, err)
	}
	other, err := e.Deals.GetDeal(rep, ids.From[ids.DealKind](theirs), 0)
	if err != nil {
		t.Fatal(err)
	}
	if other.AmountMinor != nil || other.MaskedFields == nil || !slices.Contains(*other.MaskedFields, "amount_minor") {
		t.Errorf("masked deal: amount %v, masked_fields %v, want a null amount named as masked", other.AmountMinor, other.MaskedFields)
	}
}

// citedBody is the mail text a readiness piece cites. Pieces that share one
// message share its text, so the mail holds every passage cited from it.
func citedBody(d standingDeal, kind string) string {
	if !d.spec.together {
		return readinessWords[kind][d.lang]
	}
	var all []string
	for _, k := range d.spec.pieces {
		all = append(all, readinessWords[k][d.lang])
	}
	return strings.Join(all, " ")
}
