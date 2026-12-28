// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// A colleague's "not about this deal" and "none of them". The decline goes
// through the HTTP handler the API serves; mail arrives through the production
// sink, and the repair runs as its data task does.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// decline posts body to the decline route as ctx's principal.
func decline(ctx context.Context, t *testing.T, e *testworkspace.TwoTeams, mail ids.UUID, body string) (int, activitiesapi.ActivityDealDecline) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/activities/"+mail.String()+"/deal-decline", strings.NewReader(body))
	activities.NewHandlers(e.DB()).DeclineActivityDeal(rec, req.WithContext(ctx), commonapi.Id(mail))
	var out activitiesapi.ActivityDealDecline
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("reading the decline's answer: %v", err)
		}
	}
	return rec.Code, out
}

func dealBody(deal ids.UUID) string { return `{"deal_id":"` + deal.String() + `"}` }

// wantMark fails unless the mail's link to deal carries want, spelled
// "relevance/source", or no mark when want is empty.
func wantMark(t *testing.T, e *testworkspace.TwoTeams, sourceID string, deal ids.UUID, want string) {
	t.Helper()
	query := `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = '` + deal.String() + `'
		WHERE a.source_id = '` + sourceID + `' AND coalesce(l.deal_relevance || '/' || l.relevance_source, '') = '` + want + `'`
	if n := countRows(t, e, query); n != 1 {
		t.Fatalf("%s's link to deal %s is not marked %q", sourceID, deal, want)
	}
}

// asColleague is the deal world's colleague with other grants, or as another
// kind of principal.
func asColleague(w dealWorld, kind principal.PrincipalType, objects map[string]principal.ObjectGrant) context.Context {
	actor, _ := principal.Actor(w.ctx)
	actor.Type = kind
	if kind == principal.PrincipalAgent {
		actor.ID = "agent:decline-test"
		actor.PassportID, actor.OnBehalfOf = ids.NewV7(), actor.UserID
	}
	if objects != nil {
		actor.Permissions.Objects = objects
	}
	return principal.WithActor(w.ctx, actor)
}

// The sole open deal files the mail, and a later capture copies the deal's
// project onto it. The colleague declines the deal: the deal link stays,
// marked unrelated, and the project comes off. A live capture and the repair
// change neither.
func TestADeclinedDealStaysOffForCaptureAndTheRepair(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	rollout := w.project(t, "Rollout")
	deal := w.dealOnProject(t, "Acme rollout", rollout.ID)
	raw := mailFrom("alice@acme.example", "dec1@acme.example", "", "invoice")
	env.sync(t, raw)
	env.sync(t, raw)
	wantDeals(t, e, "dec1@acme.example", deal)
	if got := linkedProject(t, e, "dec1@acme.example"); got != rollout.ID {
		t.Fatalf("the mail is on project %s, want the deal's project %s", got, rollout.ID)
	}

	mail := activityOf(t, e, "dec1@acme.example")
	status, out := decline(w.ctx, t, e, mail, dealBody(deal))
	if status != http.StatusOK || !out.MarkedUnrelated || out.Unlinked || !out.ProjectUnfiled || out.ProjectKept {
		t.Fatalf("the decline answered %d %+v, want the deal marked and its project taken off", status, out)
	}
	if len(out.DeclinedDealIds) != 1 || ids.UUID(out.DeclinedDealIds[0]) != deal {
		t.Fatalf("the decline names %v, want %s", out.DeclinedDealIds, deal)
	}
	wantDeals(t, e, "dec1@acme.example", deal)
	wantMark(t, e, "dec1@acme.example", deal, "unrelated/human")
	if got := linkedProject(t, e, "dec1@acme.example"); !got.IsZero() {
		t.Fatalf("the project %s that came from the declined deal stayed", got)
	}

	env.sync(t, raw)
	wantMark(t, e, "dec1@acme.example", deal, "unrelated/human")
	if got := linkedProject(t, e, "dec1@acme.example"); !got.IsZero() {
		t.Fatalf("a live capture filed the mail under %s again", got)
	}
	if changed := newRepairer(e, w).run(t); changed != 0 {
		t.Fatalf("the repair changed %d mails, want the declined one left as marked", changed)
	}
	wantDeals(t, e, "dec1@acme.example", deal)
	wantMark(t, e, "dec1@acme.example", deal, "unrelated/human")
	relinks := `SELECT count(*) FROM audit_log WHERE action = 'activity_relink' AND entity_id = '` + mail.String() + `'`
	before := countRows(t, e, relinks)
	if again, _ := decline(w.ctx, t, e, mail, dealBody(deal)); again != http.StatusOK {
		t.Fatalf("declining the same deal again answered %d, want the same success", again)
	}
	if after := countRows(t, e, relinks); after != before {
		t.Fatalf("declining the same deal again wrote %d audit rows, want none", after-before)
	}
}

// A decline keeps the mail on its deal, marked. Once a second deal fits the
// mail better, the refile pass still leaves it alone. A colleague judged it,
// so only a colleague's relink moves it.
func TestADeclinedMailIsNotMovedToAnotherDealByItself(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	alice := w.employee(t, "alice@acme.example", w.customer)
	first := w.deal(t, "Acme rollout")
	env.sync(t, mailFrom("alice@acme.example", "dec2@acme.example", "", "status"))
	wantDeals(t, e, "dec2@acme.example", first)

	if status, _ := decline(w.ctx, t, e, activityOf(t, e, "dec2@acme.example"), dealBody(first)); status != http.StatusOK {
		t.Fatalf("the decline answered %d", status)
	}
	second := w.deal(t, "Acme reporting")
	w.stakeholder(t, alice, second)
	refile(t, refiler(env, w), ids.From[ids.ActivityKind](activityOf(t, e, "dec2@acme.example")))
	wantDeals(t, e, "dec2@acme.example", first)
	wantMark(t, e, "dec2@acme.example", first, "unrelated/human")
}

// "None of them" declines every deal the question offered, on the mail and
// on the rest of its conversation, and closes the question. When one of
// those deals later becomes the company's only open deal, nothing files the
// conversation on it.
func TestNoneOfThemDeclinesEveryOfferedDealAndClosesTheQuestion(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	operations := w.deal(t, "Acme operations")
	w.deal(t, "Acme reporting")
	env.syncSent(t, map[string]bool{"none1@myco.example": true},
		email(captureOwner, "", "alice@acme.example", "none1@myco.example", ""))
	env.sync(t, authenticated(mailFrom("alice@acme.example", "none2@acme.example", "none1@myco.example", "Re: project"), "acme.example"))
	if n := openQuestions(t, e); n != 1 {
		t.Fatalf("%d open deal questions, want 1", n)
	}

	status, out := decline(w.ctx, t, e, activityOf(t, e, "none2@acme.example"), `{}`)
	if status != http.StatusOK || out.QuestionsClosed != 1 || len(out.DeclinedDealIds) != 2 {
		t.Fatalf("none of them answered %d %+v, want both deals declined and the question closed", status, out)
	}
	if n := openQuestions(t, e); n != 0 {
		t.Fatalf("%d deal questions still open, want 0", n)
	}
	if status, _ := decline(w.ctx, t, e, activityOf(t, e, "none2@acme.example"), `{}`); status != http.StatusUnprocessableEntity {
		t.Fatalf("none of them with no open question answered %d, want 422", status)
	}

	archiver := asColleague(w, principal.PrincipalHuman, map[string]principal.ObjectGrant{"deal": {Read: true, Update: true, Delete: true}})
	if _, err := w.store.ArchiveDeal(archiver, ids.From[ids.DealKind](operations), nil); err != nil {
		t.Fatalf("archiving one of the offered deals: %v", err)
	}
	newRepairer(e, w).run(t)
	wantDeals(t, e, "none1@myco.example")
	wantDeals(t, e, "none2@acme.example")
}

// The decline answers by the caller's access, for a member and an agent
// alike. It is 403 without the grants it needs, the deal update included, and
// 404 for a message or a deal the caller cannot reach. An agent's decline takes the deal's own project link
// off too, as a member's does, and the audit row names the agent. An agent
// that cannot read projects keeps the link and says so.
func TestADeclineAnswersByTheCallersAccess(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	rollout := w.project(t, "Rollout")
	deal := w.dealOnProject(t, "Acme rollout", rollout.ID)
	raw := mailFrom("alice@acme.example", "dec3@acme.example", "", "status")
	env.sync(t, raw)
	env.sync(t, raw)
	mail := activityOf(t, e, "dec3@acme.example")

	readOnly := map[string]principal.ObjectGrant{"activity": {Read: true}, "deal": {Read: true, Update: true}}
	noDeals := map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}}
	readDeals := map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "deal": {Read: true}}
	for _, c := range []struct {
		name string
		ctx  context.Context
		mail ids.UUID
		body string
		want int
	}{
		{"without activity update", asColleague(w, principal.PrincipalHuman, readOnly), mail, dealBody(deal), http.StatusForbidden},
		{"without the deal read", asColleague(w, principal.PrincipalHuman, noDeals), mail, dealBody(deal), http.StatusForbidden},
		{"an agent without activity update", asColleague(w, principal.PrincipalAgent, readOnly), mail, dealBody(deal), http.StatusForbidden},
		{"an agent without the deal read", asColleague(w, principal.PrincipalAgent, noDeals), mail, dealBody(deal), http.StatusForbidden},
		{"without the deal update", asColleague(w, principal.PrincipalHuman, readDeals), mail, dealBody(deal), http.StatusForbidden},
		{"a message nobody has", w.ctx, ids.NewV7(), dealBody(deal), http.StatusNotFound},
		{"a deal nobody has", w.ctx, mail, dealBody(ids.NewV7()), http.StatusNotFound},
	} {
		if status, _ := decline(c.ctx, t, e, c.mail, c.body); status != c.want {
			t.Errorf("%s: the decline answered %d, want %d", c.name, status, c.want)
		}
	}
	wantMark(t, e, "dec3@acme.example", deal, "relevant/classifier")

	noProjects := map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "deal": {Read: true, Update: true}}
	status, out := decline(asColleague(w, principal.PrincipalAgent, noProjects), t, e, mail, dealBody(deal))
	if status != http.StatusOK || !out.MarkedUnrelated || out.ProjectUnfiled || !out.ProjectKept {
		t.Fatalf("the decline of an agent that cannot read projects answered %d %+v, want the deal marked and the project kept", status, out)
	}
	wantMark(t, e, "dec3@acme.example", deal, "unrelated/human")
	if got := linkedProject(t, e, "dec3@acme.example"); got != rollout.ID {
		t.Fatalf("the decline of an agent that cannot read projects left project %s, want %s", got, rollout.ID)
	}

	// A second mail on the same deal, captured the same way, for the agent
	// that holds the project grant.
	other := mailFrom("alice@acme.example", "dec4@acme.example", "", "status")
	env.sync(t, other)
	env.sync(t, other)
	if got := linkedProject(t, e, "dec4@acme.example"); got != rollout.ID {
		t.Fatalf("the second mail is on project %s, want the deal's project %s", got, rollout.ID)
	}
	mail = activityOf(t, e, "dec4@acme.example")
	status, out = decline(asColleague(w, principal.PrincipalAgent, nil), t, e, mail, dealBody(deal))
	if status != http.StatusOK || !out.MarkedUnrelated || !out.ProjectUnfiled || out.ProjectKept {
		t.Fatalf("the agent's decline answered %d %+v, want the deal marked and its project taken off", status, out)
	}
	wantMark(t, e, "dec4@acme.example", deal, "unrelated/human")
	if got := linkedProject(t, e, "dec4@acme.example"); !got.IsZero() {
		t.Fatalf("the agent's decline left project %s, want it taken off with the deal", got)
	}
	undone := `SELECT count(*) FROM audit_log WHERE entity_id = '` + mail.String() + `'
		AND evidence->>'cause' = 'project_filing_undone' AND actor_type = 'agent' AND actor_id = 'agent:decline-test'`
	if n := countRows(t, e, undone); n != 1 {
		t.Fatalf("%d audit rows record the agent taking the project back, want 1", n)
	}
}

// The question is answered in the link suggestion queue. Rejecting a deal
// Margince suggested declines it on the conversation, as "none of them" does.
// Accepting another files the conversation there and closes the rest.
func TestTheDealQuestionIsAnsweredInTheLinkSuggestionQueue(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	operations := w.deal(t, "Acme operations")
	reporting := w.deal(t, "Acme reporting")
	rollout := w.deal(t, "Acme rollout")
	env.syncSent(t, map[string]bool{"queue1@myco.example": true},
		email(captureOwner, "", "alice@acme.example", "queue1@myco.example", ""))
	env.sync(t, authenticated(mailFrom("alice@acme.example", "queue2@acme.example", "queue1@myco.example", "Re: project"), "acme.example"))
	store := activities.NewStore(e.DB())
	queue, err := store.ListLinkSuggestions(w.ctx)
	if err != nil {
		t.Fatalf("reading the queue: %v", err)
	}
	suggested := map[ids.UUID]ids.UUID{}
	for _, suggestion := range queue {
		suggested[ids.UUID(suggestion.EntityId)] = ids.UUID(suggestion.Id)
	}
	if len(queue) != 3 || len(suggested) != 3 {
		t.Fatalf("the queue holds %+v, want one suggestion for each of the three deals", queue)
	}

	if _, err := store.RejectLinkSuggestion(w.ctx, suggested[operations]); err != nil {
		t.Fatalf("rejecting a suggested deal: %v", err)
	}
	declined := `SELECT count(*) FROM audit_log WHERE after->>'declined' = 'true' AND after->>'entity_id' = '` + operations.String() + `'`
	if n := countRows(t, e, declined); n != 2 {
		t.Fatalf("rejecting the deal wrote %d declines, want one on each mail of the conversation", n)
	}
	if _, err := store.AcceptLinkSuggestion(w.ctx, suggested[reporting]); err != nil {
		t.Fatalf("accepting a suggested deal: %v", err)
	}
	wantDeals(t, e, "queue1@myco.example", reporting)
	wantDeals(t, e, "queue2@acme.example", reporting)
	if n := openQuestions(t, e); n != 0 {
		t.Fatalf("%d deal questions still open after the answer, want 0", n)
	}
	if n := countRows(t, e, `SELECT count(*) FROM activity_link_suggestion
		 WHERE status = 'rejected' AND entity_id = '`+rollout.String()+`'`); n != 1 {
		t.Fatalf("the deal not chosen was closed %d times, want once as rejected", n)
	}
}
