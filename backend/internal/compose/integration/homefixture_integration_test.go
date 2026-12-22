// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The 30-deal fixture of the Home standing: one seller with 29 deals of their
// own. The 30th is a teammate's deal on the seller's account, and the seller
// may not see its amount. Every deal has its own shape. The runs vary the small
// deal's buyer. The buyer asks by mail, in a call, in both, for next week, or
// shows readiness without a request.
//
// Names are invented and every address is on the reserved .test domain.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeNow is the instant Home is read: Monday, 20 minutes after the small
// deal's buyer wrote at 08:40.
var homeNow = monday.Add(9 * time.Hour)

// The shapes of the 30 deals. Each is one deal.
const (
	shapeSmall      = "small"
	shapeLarge      = "large"
	shapeMeeting    = "booked meeting next week"
	shapeReviewTask = "system review only"
	shapeHeld       = "meeting held yesterday"
	shapeProposal   = "proposal as attachment"
	shapeOldClose   = "close date over 120 days ago"
	shapeOwnMail    = "own mail only"
	shapeAway       = "out of office reply"
	shapeBounce     = "bounce"
	shapeDownload   = "download only"
	shapeMasked     = "masked amount"
	shapeDeadline   = "buyer deadline today"
	shapeTwo        = "two requests"
	shapeToday      = "own task today"
	shapeTomorrow   = "own task tomorrow"
	shapeReviewA    = "review mail a"
	shapeReviewB    = "review mail b"
)

// quietShapes are the deals with nothing in them but a stage and an amount.
var quietShapes = []string{
	"quiet 1", "quiet 2", "quiet 3", "quiet 4", "quiet 5", "quiet 6",
	"quiet 7", "quiet 8", "quiet 9", "quiet 10", "quiet 11", "quiet 12",
}

// smallMode is what the small deal's buyer did.
type smallMode int

const (
	smallMail smallMode = iota
	smallCall
	smallMailAndCall
	smallNextWeek
	smallReadiness
	smallSellerReadiness
)

// homeWords is the fixture's text in one language.
type homeWords struct {
	smallAsk, smallNextWeek, large, deadline, twoQuote, twoContract    string
	review, readyBudget, readyLegal, signingCopy, withdraw, contradict string
	paused, ownMail, proposal, callIntro, reverse                      string
}

var homeTexts = map[string]homeWords{
	"en": {
		smallAsk:      "Please call me before 11:00, we want to sign this week.",
		smallNextWeek: "Please call me next week, we want to sign soon.",
		large:         "We will get back to you after the procurement meeting next week.",
		deadline:      "Please send the quote by 12:30.",
		twoQuote:      "Could you send me the quote? Thanks.",
		twoContract:   "Please also send the contract by 16:00.",
		review:        "Here is the list of our sites, can you have a look?",
		readyBudget:   "Finance approved the budget for this.",
		readyLegal:    "Legal has no further comments on the draft.",
		signingCopy:   "Who will receive the signing copy?",
		withdraw:      "No need to call, I will sign online.",
		contradict:    "Sorry, we have to hold this. Please do not call us before we write.",
		paused:        "The project is paused until further notice.",
		ownMail:       "Following up on our last conversation.",
		proposal:      "The proposal is attached.",
		callIntro:     "Thanks for the walkthrough.",
		reverse:       "On second thought, please do call me today after all.",
	},
	"de": {
		smallAsk:      "Bitte rufen Sie mich vor 11 Uhr an, wir wollen diese Woche unterschreiben.",
		smallNextWeek: "Bitte rufen Sie mich nächste Woche an, wir wollen bald unterschreiben.",
		large:         "Wir melden uns nach dem Beschaffungstermin nächste Woche.",
		deadline:      "Bitte senden Sie mir das Angebot bis 12:30 Uhr.",
		twoQuote:      "Könnten Sie mir bitte das Angebot schicken? Danke.",
		twoContract:   "Bitte senden Sie auch den Vertrag bis 16:00 Uhr.",
		review:        "Hier ist die Liste unserer Standorte, können Sie das ansehen?",
		readyBudget:   "Das Budget dafür ist freigegeben.",
		readyLegal:    "Die Rechtsabteilung hat keine weiteren Anmerkungen zum Entwurf.",
		signingCopy:   "Wer erhält die Unterschriftsfassung?",
		withdraw:      "Ein Anruf ist nicht nötig, ich unterschreibe online.",
		contradict:    "Leider müssen wir das anhalten. Bitte rufen Sie uns nicht an, bevor wir schreiben.",
		paused:        "Das Projekt ist bis auf Weiteres pausiert.",
		ownMail:       "Ich melde mich zu unserem letzten Gespräch.",
		proposal:      "Das Angebot hängt an.",
		callIntro:     "Danke für die Vorführung.",
		reverse:       "Doch, bitte rufen Sie mich heute noch an.",
	},
	"mixed": {
		smallAsk:      "Bitte call me before 11:00, wir wollen this week unterschreiben.",
		smallNextWeek: "Bitte call me next week, wir wollen bald unterschreiben.",
		large:         "Wir melden uns after the procurement meeting next week.",
		deadline:      "Please schicken Sie das Angebot by 12:30.",
		twoQuote:      "Könnten Sie mir the quote schicken? Thanks.",
		twoContract:   "Please send auch den Vertrag by 16:00.",
		review:        "Hier ist the list unserer Standorte, can you look?",
		readyBudget:   "Das Budget ist approved.",
		readyLegal:    "Legal hat keine further Anmerkungen.",
		signingCopy:   "Wer receives die Unterschriftsfassung?",
		withdraw:      "No need to call, ich unterschreibe online.",
		contradict:    "Sorry, wir müssen das hold. Please nicht anrufen, bevor wir schreiben.",
		paused:        "Das Projekt is paused bis auf Weiteres.",
		ownMail:       "Ich follow up zu unserem Gespräch.",
		proposal:      "Das proposal hängt an.",
		callIntro:     "Danke für the walkthrough.",
		reverse:       "Doch, bitte call me heute noch.",
	},
}

// homeBuyer is the invented buyer of one deal.
type homeBuyer struct {
	company, name, address string
}

// homeBuyers names one buyer for each shape. The address of each is on .test.
var homeBuyers = map[string]homeBuyer{
	shapeSmall:      {"Brindle Works", "Mira Vale", "mira.vale@brindleworks.test"},
	shapeLarge:      {"Castell Freight", "Joren Castell", "joren@castellfreight.test"},
	shapeMeeting:    {"Orchard Lane Foods", "Tamsin Reed", "tamsin@orchardlane.test"},
	shapeReviewTask: {"Quillon Logistics", "Pavel Quill", "pavel@quillon.test"},
	shapeHeld:       {"Harrow Optics", "Ines Harrow", "ines@harrowoptics.test"},
	shapeProposal:   {"Fenwick Tools", "Colm Fenwick", "colm@fenwicktools.test"},
	shapeOldClose:   {"Marlow Textiles", "Edda Marlow", "edda@marlowtextiles.test"},
	shapeOwnMail:    {"Sedge Packaging", "Rurik Sedge", "rurik@sedgepack.test"},
	shapeAway:       {"Ashby Energy", "Lotte Ashby", "lotte@ashbyenergy.test"},
	shapeBounce:     {"Kestrel Labs", "Nils Kestrel", "nils@kestrellabs.test"},
	shapeDownload:   {"Vantor Marine", "Sabine Vantor", "sabine@vantormarine.test"},
	shapeMasked:     {"Ostrander Media", "Dag Ostrander", "dag@ostrandermedia.test"},
	shapeDeadline:   {"Pellam Dairy", "Ruth Pellam", "ruth@pellamdairy.test"},
	shapeTwo:        {"Runcorn Steel", "Anselm Runcorn", "anselm@runcornsteel.test"},
	shapeToday:      {"Tiller Farms", "Greta Tiller", "greta@tillerfarms.test"},
	shapeTomorrow:   {"Windle Print", "Oskar Windle", "oskar@windleprint.test"},
	shapeReviewA:    {"Yarrow Clinics", "Hanne Yarrow", "hanne@yarrowclinics.test"},
	shapeReviewB:    {"Zephyr Bikes", "Ivo Zephyr", "ivo@zephyrbikes.test"},
}

// homeFixture is the seeded world and the deals in it, by shape.
type homeFixture struct {
	*requestWorld
	lang   string
	mode   smallMode
	deal   map[string]ids.UUID
	order  []string
	buyers map[string]ids.UUID
	small  homeSmall
	words  homeWords
	rep3   ids.UUID
	// shift moves every instant of the fixture, so that the seller's own clock
	// reads what a UTC seller's clock reads in the plain fixture. It is zero
	// unless the seller sits in another zone. locale is the seller's display
	// language, empty for the installation's.
	shift  time.Duration
	locale string
	rooms  *dealrooms.Store
	files  *activities.Store
	// answers are the owed verdicts the fixture stored, by the mail body they
	// were stored for. They stand in for the model's answers. The corpus case
	// for the fixture's language holds the same pairs.
	answers []homeAnswer
}

// homeAnswer is one stored verdict and the words of the mail it is for.
type homeAnswer struct{ body, verdict string }

// homeSmall is what the small deal's buyer wrote, so a run can cite it.
type homeSmall struct {
	mail, call  ids.UUID
	mailMessage string
}

// buildHomeFixture seeds the 30 deals. Nothing is read from them yet.
func buildHomeFixture(t *testing.T, lang string, mode smallMode) *homeFixture {
	t.Helper()
	return buildHomeFixtureFor(t, lang, mode, "", "")
}

// buildHomeFixtureFor seeds the 30 deals for a seller in the given zone who
// reads Home in the given display language. An empty zone leaves the seller
// as the plain fixture has them. A zone gives the seller working hours of 09:00
// to 17:00 on weekdays there. It also moves every instant of the fixture by the
// zone's offset. The seller's clock then shows the plain fixture's times.
func buildHomeFixtureFor(t *testing.T, lang string, mode smallMode, zone, locale string) *homeFixture {
	t.Helper()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	h := &homeFixture{
		requestWorld: w, lang: lang, mode: mode, words: homeTexts[lang], locale: locale,
		deal: map[string]ids.UUID{}, buyers: map[string]ids.UUID{}, rep3: e.Rep3,
		rooms: dealrooms.NewStore(e.DB()),
		files: activities.NewStore(e.DB()).WithRecordZone(func(context.Context, pgx.Tx) (*time.Location, error) { return time.UTC, nil }),
	}
	if zone != "" {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		_, offset := monday.In(loc).Zone()
		h.shift = -time.Duration(offset) * time.Second
		w.hours(e.Rep1, zone, 9*60)
	}
	stages := h.openStages()
	amounts := map[string]int64{shapeSmall: 500_000, shapeLarge: 14_000_000}
	shapes := []string{
		shapeSmall, shapeLarge, shapeMeeting, shapeReviewTask, shapeHeld, shapeProposal, shapeOldClose, shapeOwnMail,
		shapeAway, shapeBounce, shapeDownload, shapeMasked, shapeDeadline, shapeTwo, shapeToday, shapeTomorrow, shapeReviewA, shapeReviewB,
	}
	shapes = append(shapes, quietShapes...)
	for i, shape := range shapes {
		owner := e.Rep1
		if shape == shapeMasked {
			owner = e.Rep3
		}
		id := w.e.SeedDeal(t, h.dealName(shape), w.pipeline, stages[i%len(stages)], &owner)
		amount, fixed := amounts[shape]
		if !fixed {
			amount = 1_000_000 + int64(i)*100_000
		}
		e.WsExec(t, `UPDATE deal SET amount_minor = $2, currency = 'EUR' WHERE id = $1`, id, amount)
		if shape == shapeMasked {
			// A teammate's deal on the seller's account: Home lists it for the account owner.
			e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, id, w.company)
		}
		h.deal[shape] = id
		h.order = append(h.order, shape)
		if buyer, ok := homeBuyers[shape]; ok {
			h.buyers[shape] = e.SeedContact(t, buyer.name, &owner)
			if shape == shapeSmall {
				e.WsExec(t, `INSERT INTO contact_email (id, contact_id, email, email_type, is_primary, source, captured_by)
					VALUES ($1, $2, $3, 'work', true, 'manual', 'human:fixture')`, ids.NewV7(), h.buyers[shape], buyer.address)
			}
		}
	}
	h.fillShapes()
	return h
}

// monday is the seller's Monday midnight, and now the instant Home is read.
func (h *homeFixture) monday() time.Time { return monday.Add(h.shift) }
func (h *homeFixture) now() time.Time    { return homeNow.Add(h.shift) }

func (h *homeFixture) dealName(shape string) string {
	if buyer, ok := homeBuyers[shape]; ok {
		return buyer.company + " rollout"
	}
	return "Reedmoor " + shape
}

// openStages lists the open stages of the default pipeline.
func (h *homeFixture) openStages() []ids.StageID {
	pipeline, err := h.e.Deals.DefaultPipeline(h.e.Admin())
	if err != nil {
		h.t.Fatal(err)
	}
	var out []ids.StageID
	for _, stage := range *pipeline.Stages {
		if stage.Semantic == "open" {
			out = append(out, ids.From[ids.StageKind](ids.UUID(stage.Id)))
		}
	}
	return out
}

// fillShapes writes what each shape consists of, through the product's writers.
func (h *homeFixture) fillShapes() {
	h.fillSmall()
	h.inbound(shapeLarge, h.words.large, activities.OwedVerdictInformsUs, h.now().Add(-26*time.Hour))
	h.fillMeeting()
	h.fillSystemReview()
	h.fillHeld()
	h.fillProposal()
	// A close date is a calendar day, not an instant, so the zone shift leaves it on the seller's day.
	h.e.WsExec(h.t, `UPDATE deal SET expected_close_date = $2 WHERE id = $1`, h.deal[shapeOldClose], homeNow.AddDate(0, 0, -130).Format(time.DateOnly))
	h.outbound(shapeOwnMail, h.words.ownMail, h.now().Add(-30*time.Hour), nil)
	h.fillAutomatic()
	h.fillDownload()
	h.inbound(shapeDeadline, h.words.deadline, activities.OwedVerdictAsksUs, h.monday().Add(8*time.Hour+30*time.Minute))
	h.inbound(shapeTwo, h.words.twoQuote, activities.OwedVerdictAsksUs, h.monday().Add(7*time.Hour))
	h.inbound(shapeTwo, h.words.twoContract, activities.OwedVerdictAsksUs, h.monday().Add(7*time.Hour+10*time.Minute))
	h.dayTask(shapeToday, "Send the reference list", h.monday().Add(24*time.Hour-time.Second), h.e.Rep1)
	h.task(shapeTomorrow, "Book the site visit", h.now().Add(27*time.Hour), h.e.Rep1)
	h.inbound(shapeReviewA, h.words.review, "", h.monday().Add(6*time.Hour))
	h.inbound(shapeReviewB, h.words.review, "", h.monday().Add(7*time.Hour+30*time.Minute))
	h.classify(h.now())
}

func (h *homeFixture) buyer(shape string) homeBuyer { return homeBuyers[shape] }

// fillSmall writes the small deal. It has a next step and a champion that
// today's admission rules let pass. Then it writes what its buyer did in this run.
func (h *homeFixture) fillSmall() {
	deal := h.deal[shapeSmall]
	h.task(shapeSmall, "Prepare the order form", h.now().Add(10*24*time.Hour), h.e.Rep1)
	h.e.WsExec(h.t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'manual', 'human:fixture')`, h.buyers[shapeSmall], deal)
	at := h.monday().Add(8*time.Hour + 40*time.Minute)
	switch h.mode {
	case smallMail:
		h.small.mail, h.small.mailMessage = h.inboundIn(shapeSmall, "", h.words.smallAsk, activities.OwedVerdictAsksUs, at)
	case smallNextWeek:
		h.small.mail = h.inbound(shapeSmall, h.words.smallNextWeek, activities.OwedVerdictAsksUs, at)
	case smallCall:
		h.small.call = h.callRequest(h.words.smallAsk, h.monday().Add(8*time.Hour+30*time.Minute))
	case smallMailAndCall:
		// The call is the day before: a call on the mail's own day counts as an answer to it.
		h.small.call = h.callRequest(h.words.smallAsk, h.monday().Add(-16*time.Hour+30*time.Minute))
		h.small.mail = h.inbound(shapeSmall, h.words.smallAsk, activities.OwedVerdictAsksUs, at)
	case smallSellerReadiness:
		first := h.transcriptOf(shapeSmall, "Budget call", "Rowan Seller: "+h.words.readyBudget, h.monday().Add(-4*24*time.Hour), h.buyers[shapeSmall])
		second := h.transcriptOf(shapeSmall, "Legal call", "Rowan Seller: "+h.words.readyLegal, h.monday().Add(-2*24*time.Hour), h.buyers[shapeSmall])
		h.readiness(shapeSmall, first, "budget_confirmed", h.words.readyBudget, h.monday().Add(-4*24*time.Hour))
		h.readiness(shapeSmall, second, "legal_cleared", h.words.readyLegal, h.monday().Add(-2*24*time.Hour))
	case smallReadiness:
		h.small.call = h.transcript(shapeSmall, "Budget call", h.words.readyBudget, h.monday().Add(-4*24*time.Hour))
		h.small.mail = h.inbound(shapeSmall, h.words.readyLegal, activities.OwedVerdictInformsUs, h.monday().Add(-2*24*time.Hour))
		h.readiness(shapeSmall, h.small.call, "budget_confirmed", h.words.readyBudget, h.monday().Add(-4*24*time.Hour))
		h.readiness(shapeSmall, h.small.mail, "legal_cleared", h.words.readyLegal, h.monday().Add(-2*24*time.Hour))
	}
}

// mailAddress is the seller's connected mailbox.
func (h *homeFixture) mailAddress() string { return h.mailbox(h.e.Rep1) }

func (h *homeFixture) raw(from, to, subject, inReplyTo, body string, sent time.Time, extra ...string) ([]byte, string) {
	h.serial++
	id := fmt.Sprintf("home-%d-%d@%s", h.serial, sent.Unix(), strings.Split(strings.Split(from, "@")[1], ".")[0]+".test")
	lines := []string{
		"From: " + from, "To: " + to, "Subject: " + subject, "Message-ID: <" + id + ">",
		"Date: " + sent.Format(time.RFC1123Z), "MIME-Version: 1.0",
	}
	if inReplyTo != "" {
		lines = append(lines, "In-Reply-To: <"+inReplyTo+">", "References: <"+inReplyTo+">")
	}
	lines = append(lines, extra...)
	lines = append(lines, "", body)
	return []byte(strings.Join(lines, "\r\n")), id
}

// inbound captures one mail from the shape's buyer and files it on the deal.
// It also files it on the buyer and labels it. The verdict stays unset when empty.
func (h *homeFixture) inbound(shape, body, verdict string, sent time.Time) ids.UUID {
	h.t.Helper()
	id, _ := h.inboundIn(shape, "", body, verdict, sent)
	return id
}

// inboundIn is inbound as a reply to a message-id, and returns its own message-id.
func (h *homeFixture) inboundIn(shape, inReplyTo, body, verdict string, sent time.Time) (ids.UUID, string) {
	h.t.Helper()
	buyer := h.buyer(shape)
	subject := "Rollout " + buyer.company
	raw, msgID := h.raw(buyer.address, h.mailAddress(), subject, inReplyTo,
		body, sent, "Content-Type: text/plain; charset=utf-8",
		"Authentication-Results: mx.google.com; dmarc=pass header.from="+strings.Split(buyer.address, "@")[1])
	activity := captureThrough(h.t, h.e, "gmail", h.e.Rep1, h.mailAddress(), raw)
	owner := integration.OwnerConn(h.t)
	integration.LinkActivity(h.t, owner, activity, "contact", h.buyers[shape])
	integration.LinkActivity(h.t, owner, activity, "deal", h.deal[shape])
	if _, err := h.e.LabelCapture(h.judge, activity, "commitment"); err != nil {
		h.t.Fatal(err)
	}
	if verdict != "" {
		h.answers = append(h.answers, homeAnswer{body: body, verdict: verdict})
		if _, err := h.e.Activities.SetOwedVerdict(h.judge, activity, verdict, "prompts-test", sent); err != nil {
			h.t.Fatal(err)
		}
	}
	return activity, msgID
}

// outbound captures one mail of the seller to the shape's buyer.
func (h *homeFixture) outbound(shape, body string, sent time.Time, attachment []string) {
	h.t.Helper()
	buyer := h.buyer(shape)
	extra := []string{"Content-Type: text/plain; charset=utf-8"}
	text := body
	if attachment != nil {
		extra = []string{"Content-Type: multipart/mixed; boundary=\"b1\""}
		text = strings.Join(append([]string{"--b1", "Content-Type: text/plain; charset=utf-8", "", body, "--b1"}, attachment...), "\r\n")
	}
	raw, _ := h.raw(h.mailAddress(), buyer.address, "Rollout "+buyer.company, "", text, sent, extra...)
	activity := captureThrough(h.t, h.e, "gmail", h.e.Rep1, h.mailAddress(), raw)
	owner := integration.OwnerConn(h.t)
	integration.LinkActivity(h.t, owner, activity, "contact", h.buyers[shape])
	integration.LinkActivity(h.t, owner, activity, "deal", h.deal[shape])
}

// task writes one open task of the seller's on the deal, due at the instant.
func (h *homeFixture) task(shape, subject string, due time.Time, assignee ids.UUID) {
	h.t.Helper()
	seller := ids.From[ids.UserKind](assignee)
	if _, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, DueHasTime: true, Source: "manual", AssigneeID: &seller,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal[shape]}},
	}); err != nil {
		h.t.Fatal(err)
	}
}

// dayTask writes one open task of the seller's that names a day and no time of day.
// It acts for the whole of that day, where a task with a time waits for its instant.
func (h *homeFixture) dayTask(shape, subject string, due time.Time, assignee ids.UUID) {
	h.t.Helper()
	seller := ids.From[ids.UserKind](assignee)
	if _, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, DueHasTime: false, Source: "manual", AssigneeID: &seller,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal[shape]}},
	}); err != nil {
		h.t.Fatal(err)
	}
}

// meeting logs a meeting with the buyer on the deal.
func (h *homeFixture) meeting(shape, subject, status string, at time.Time) {
	h.t.Helper()
	host := ids.From[ids.UserKind](h.e.Rep1)
	if _, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, OccurredAt: &at, MeetingStatus: &status, HostUserID: &host, Source: "manual",
		Links: []activities.ActivityLinkInput{
			{EntityType: "deal", EntityID: h.deal[shape]}, {EntityType: "contact", EntityID: h.buyers[shape]},
		},
	}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *homeFixture) fillMeeting() {
	h.meeting(shapeMeeting, "Planning call", "booked", h.monday().Add(8*24*time.Hour+10*time.Hour))
}

// fillSystemReview writes a review the product made itself, due today. A
// colleague of the product is nobody's promise, so the deal is not due.
func (h *homeFixture) fillSystemReview() {
	system := principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:quiet_review", Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
	subject, due := "Review this quiet deal", h.now().Add(8*time.Hour)
	seller := ids.From[ids.UserKind](h.e.Rep1)
	if _, _, err := h.e.Activities.LogActivity(system, activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, DueHasTime: true, Source: "system", AssigneeID: &seller,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal[shapeReviewTask]}},
	}); err != nil {
		h.t.Fatal(err)
	}
}

// fillHeld files, today, a meeting that took place yesterday.
func (h *homeFixture) fillHeld() {
	h.meeting(shapeHeld, "Site visit", "held", h.now().Add(-24*time.Hour))
}

func (h *homeFixture) fillProposal() {
	pdf := []string{
		"Content-Type: application/pdf; name=\"proposal.pdf\"", "Content-Disposition: attachment; filename=\"proposal.pdf\"",
		"Content-Transfer-Encoding: base64", "", "JVBERi0xLjQKJSBwcm9wb3NhbAo=", "--b1--",
	}
	h.outbound(shapeProposal, h.words.proposal, h.now().Add(-22*time.Hour), pdf)
}

// fillAutomatic runs the two automatic replies through the connector's own
// rule. The product drops both before they reach the timeline, so each deal
// holds only the seller's own mail.
func (h *homeFixture) fillAutomatic() {
	for shape, subject := range map[string]string{shapeAway: "Out of office", shapeBounce: "Delivery Status Notification (Failure)"} {
		h.outbound(shape, h.words.ownMail, h.now().Add(-40*time.Hour), nil)
		h.droppedAutomatic(shape, subject)
	}
}

// transcript logs a call whose body is the buyer saying text.
func (h *homeFixture) transcript(shape, subject, text string, at time.Time) ids.UUID {
	h.t.Helper()
	return h.transcriptOf(shape, subject, h.buyer(shape).name+": "+text, at, h.buyers[shape])
}

// transcriptOf logs a call with the given body. The seller and each given
// contact attend it, and it is filed on the shape's deal and on those contacts.
func (h *homeFixture) transcriptOf(shape, subject, body string, at time.Time, attendees ...ids.UUID) ids.UUID {
	h.t.Helper()
	source := "transcript"
	links := []activities.ActivityLinkInput{{EntityType: "deal", EntityID: h.deal[shape]}}
	for _, contact := range attendees {
		links = append(links, activities.ActivityLinkInput{EntityType: "contact", EntityID: contact})
	}
	activity, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, Body: &body, OccurredAt: &at, SourceSystem: &source, Source: "manual", Links: links,
	})
	if err != nil {
		h.t.Fatal(err)
	}
	h.e.WsExec(h.t, `INSERT INTO activity_participant (activity_id, user_id, role) VALUES ($1, $2, 'attendee')`, activity.Id, h.e.Rep1)
	for _, contact := range attendees {
		h.e.WsExec(h.t, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'attendee')`, activity.Id, contact)
	}
	return ids.UUID(activity.Id)
}

// callRequest files the small buyer's ask from a call transcript the way the
// transcript reading does, through the activities store's request writer.
func (h *homeFixture) callRequest(ask string, at time.Time) ids.UUID {
	h.t.Helper()
	call := h.transcript(shapeSmall, "Call with the buyer", ask, at)
	buyer := h.buyer(shapeSmall)
	books := principal.WithActor(h.e.Admin(), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:transcript_read", Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll, Objects: integration.AccountRepPerms.Objects,
		},
	})
	err := database.WithTx(books, h.e.Pool, func(tx pgx.Tx) error {
		filed, err := h.files.FileTranscriptRequestTx(books, tx, activities.TranscriptRequest{
			Source: ids.From[ids.ActivityKind](call), Buyer: ids.From[ids.ContactKind](h.buyers[shapeSmall]), Party: buyer.name, Ask: ask, AsOf: at.Add(time.Hour),
		})
		if err == nil && !filed {
			err = errors.New("the request in the call was not filed")
		}
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return call
}

// standings reads every deal's standing as the seller, in the order Home lists them.
func (h *homeFixture) standings(reader context.Context, now time.Time) (map[ids.UUID]dealstatus.Standing, []string) {
	h.t.Helper()
	svc := dealstatus.NewService(h.e.Pool, h.e.Deals, h.e.Activities, dealrooms.NewStore(h.e.DB()), func() time.Time { return now })
	dealIDs := make([]ids.UUID, 0, len(h.deal))
	for _, id := range h.deal {
		dealIDs = append(dealIDs, id)
	}
	got, err := svc.CurrentStandings(reader, dealIDs)
	if err != nil {
		h.t.Fatalf("reading the standings: %v", err)
	}
	if len(got) != len(h.deal) {
		h.t.Fatalf("%d standings for %d deals", len(got), len(h.deal))
	}
	list := make([]dealstatus.Standing, 0, len(got))
	for _, standing := range got {
		list = append(list, standing)
	}
	dealstatus.Sort(list)
	byDeal := map[ids.UUID]string{}
	for shape, id := range h.deal {
		byDeal[id] = shape
	}
	order := make([]string, 0, len(list))
	for _, standing := range list {
		order = append(order, byDeal[standing.DealID])
	}
	return got, order
}

// read reads the standings as the seller with the signal grant the readiness needs.
func (h *homeFixture) read() (map[ids.UUID]dealstatus.Standing, []string) {
	return h.standings(h.reader(h.e.Rep1), h.now())
}

// shapeOf names a deal's shape.
func (h *homeFixture) shapeOf(id ids.UUID) string {
	for shape, deal := range h.deal {
		if deal == id {
			return shape
		}
	}
	return ""
}
