// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// A partner whose employer has an open deal of its own sits on a customer's
// deal. Their proven mail weighs both deals as one set: the topic check picks
// one, says neither, or leaves a colleague to choose among both.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// employerWorld is the demo setup: Example Advisory has "Partner training",
// Example Retail has "Warehouse rollout", and carol of Example Advisory sits
// on the rollout.
type employerWorld struct {
	dealWorld
	carol, training, rollout ids.UUID
}

func newEmployerWorld(t *testing.T, e *testworkspace.TwoTeams) employerWorld {
	t.Helper()
	w := newDealWorld(t, e)
	advisory := w.at(t, "Example Advisory")
	p := employerWorld{dealWorld: w}
	p.training = advisory.deal(t, "Partner training")
	p.rollout = w.at(t, "Example Retail").deal(t, "Warehouse rollout")
	p.carol = w.employee(t, "carol@advisory.example", advisory.customer)
	w.stakeholder(t, p.carol, p.rollout)
	return p
}

// aboutOnly answers "about" for the deal whose name the prompt line shows,
// and a confident "not about" for every other deal.
func aboutOnly(name string) func(string) (string, float64) {
	return func(shown string) (string, float64) {
		if name != "" && strings.Contains(shown, name) {
			return "about", 0.97
		}
		return "not_about", 0.97
	}
}

// The topic check weighs the employer's deal and the seat's deal together, and
// files the mail only on the one it is about. A confident "neither" files
// nothing and asks nobody.
func TestAPartnersMailWeighsTheEmployersDealAndTheirSeatTogether(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, about, subject string
		want                 func(p employerWorld) []ids.UUID
	}{
		{
			"rollout feedback", "Warehouse rollout", "Example Retail warehouse rollout feedback",
			func(p employerWorld) []ids.UUID { return []ids.UUID{p.rollout} },
		},
		{
			"training feedback", "Partner training", "Partner training feedback",
			func(p employerWorld) []ids.UUID { return []ids.UUID{p.training} },
		},
		{
			"neither", "", "Holiday greetings",
			func(employerWorld) []ids.UUID { return nil },
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			env := newCaptureEnv(t)
			p := newEmployerWorld(t, env.e)
			env.topic.answer = aboutOnly(c.about)
			env.sync(t, authenticated(mailFrom("carol@advisory.example", "pw1@advisory.example", "", c.subject), "advisory.example"))

			wantDeals(t, env.e, "pw1@advisory.example", c.want(p)...)
			if n, _ := whichDealQuestions(t, env.e); n != 0 {
				t.Fatalf("%d deal questions for a mail the check placed, want none", n)
			}
			if prompt := strings.Join(env.topic.sent(), "\n"); !strings.Contains(prompt, "Warehouse rollout") || !strings.Contains(prompt, "Partner training") {
				t.Fatalf("the topic check did not weigh both deals:\n%s", prompt)
			}
		})
	}
}

// A seat proves nothing when the sender is not proven. An unauthenticated
// mail from the partner stays with the employer's deal, as before.
func TestAnUnprovenPartnersSeatAddsNoDeal(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	p := newEmployerWorld(t, env.e)
	env.sync(t, mailFrom("carol@advisory.example", "pw2@advisory.example", "", "Partner training feedback"))

	wantDeals(t, env.e, "pw2@advisory.example", p.training)
	for _, prompt := range env.topic.sent() {
		if strings.Contains(prompt, "Warehouse rollout") {
			t.Fatalf("an unproven sender's seat reached the topic check:\n%s", prompt)
		}
	}
}

// When the check cannot tell, the colleague who sent the mail is asked once,
// and offered both deals. The same mail captured again asks nothing more, and
// the colleague's choice stands.
func TestAnAmbiguousPartnersMailOffersBothDealsOnceAndKeepsTheChoice(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	p := newEmployerWorld(t, e)
	sent := email(captureOwner, "", "carol@advisory.example", "pw3@myco.example", "")
	env.syncSent(t, map[string]bool{"pw3@myco.example": true}, sent)
	env.syncSent(t, map[string]bool{"pw3@myco.example": true}, sent)

	wantDeals(t, e, "pw3@myco.example")
	if n, _ := whichDealQuestions(t, e); n != 1 {
		t.Fatalf("%d deal questions, want exactly 1", n)
	}
	store := activities.NewStore(e.DB())
	queue, err := store.ListLinkSuggestions(p.ctx)
	if err != nil {
		t.Fatalf("reading the queue: %v", err)
	}
	offered := map[ids.UUID]ids.UUID{}
	for _, suggestion := range queue {
		offered[ids.UUID(suggestion.EntityId)] = ids.UUID(suggestion.Id)
	}
	if len(queue) != 2 || offered[p.rollout].IsZero() || offered[p.training].IsZero() {
		t.Fatalf("the question offers %+v, want the rollout and the training once each", queue)
	}
	if _, err := store.AcceptLinkSuggestion(p.ctx, offered[p.rollout]); err != nil {
		t.Fatalf("choosing the rollout: %v", err)
	}
	env.syncSent(t, map[string]bool{"pw3@myco.example": true}, sent)
	wantDeals(t, e, "pw3@myco.example", p.rollout)
}

// More eligible deals than one check weighs are never checked. A check over
// some of them could file the mail on the wrong one with confidence. The
// colleague is offered all of them instead.
func TestMoreEligibleDealsThanOneCheckWeighsAskAColleague(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	for i := range capturemod.DealTopicCandidates + 1 {
		w.deal(t, "Acme stream "+string(rune('A'+i)))
	}
	env.topic.answer = aboutOnly("Acme stream A")
	env.syncSent(t, map[string]bool{"pw4@myco.example": true}, email(captureOwner, "", "alice@acme.example", "pw4@myco.example", ""))

	wantDeals(t, e, "pw4@myco.example")
	if asked := env.topic.asked(); asked != 0 {
		t.Fatalf("the topic check was asked %d times over a truncated set, want never", asked)
	}
	if n := countRows(t, e, `SELECT count(*) FROM activity_link_suggestion
		 WHERE unit IS NULL AND entity_type = 'deal' AND status = 'pending'`); n != capturemod.DealTopicCandidates+1 {
		t.Fatalf("the question offers %d deals, want all %d", n, capturemod.DealTopicCandidates+1)
	}
}

// A past "none" answered for the employer's deal alone is weighed again once
// the partner's seat joins the set. A second pass files nothing twice and asks
// nothing. A mail a colleague filed by hand keeps their choice.
func TestTheRefileWeighsAPastNoneAgainWhenTheSetChanges(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	advisory := w.at(t, "Example Advisory")
	training := advisory.deal(t, "Partner training")
	rollout := w.at(t, "Example Retail").deal(t, "Warehouse rollout")
	carol := w.employee(t, "carol@advisory.example", advisory.customer)
	env.topic.answer = aboutOnly("Warehouse rollout")
	for _, id := range []string{"pw5@advisory.example", "pw6@advisory.example"} {
		env.sync(t, authenticated(mailFrom("carol@advisory.example", id, "", "Warehouse rollout feedback"), "advisory.example"))
		wantDeals(t, e, id)
	}
	w.stakeholder(t, carol, rollout)
	byHand := ids.From[ids.ActivityKind](activityOf(t, e, "pw6@advisory.example"))
	if _, err := activities.NewStore(e.DB()).RelinkActivity(w.ctx, byHand,
		activities.RelinkActivityInput{EntityType: "deal", EntityID: training}); err != nil {
		t.Fatalf("filing the second mail on the training by hand: %v", err)
	}

	r := refiler(env, w)
	for range 2 {
		refile(t, r, ids.From[ids.ActivityKind](activityOf(t, e, "pw5@advisory.example")))
		refile(t, r, byHand)
	}
	wantDeals(t, e, "pw5@advisory.example", rollout)
	wantDeals(t, e, "pw6@advisory.example", training)
	if n, _ := whichDealQuestions(t, e); n != 0 {
		t.Fatalf("%d deal questions after two passes, want none", n)
	}
}
