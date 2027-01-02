// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A buyer's words change a deal only where they are about that deal, and one
// message moves its probability once.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// quoteTopic judges every passage alike: own for the deal a change is for, and
// rest for each other deal. during runs while the pass waits for the answer.
type quoteTopic struct {
	own, rest  string
	confidence float64
	during     func()
	calls      int
}

func (q *quoteTopic) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	q.calls++
	if q.during != nil {
		q.during()
	}
	return dealTopicStub{answer: func(refs []string) string {
		verdicts := []string{q.own}
		for range refs[1:] {
			verdicts = append(verdicts, q.rest)
		}
		return verdictsReply(q.confidence, verdicts...)(refs)
	}}.Complete(ctx, req)
}

// aboutEveryQuote finds every passage to be about the deal it changes.
var aboutEveryQuote = completerFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
	return (&quoteTopic{own: dealTopicAbout, rest: dealTopicNotAbout, confidence: 0.95}).Complete(ctx, req)
})

type completerFunc func(context.Context, model.Request) (model.Response, error)

func (f completerFunc) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	return f(ctx, req)
}

// openBeside files the note on a second open deal too.
func (v *dealVerdictEnv) openBeside(t *testing.T, name string, filed bool) ids.UUID {
	t.Helper()
	owner := ids.From[ids.UserKind](v.Rep1)
	other, err := v.Deals.CreateDeal(v.Admin(), deals.CreateDealInput{
		Source: "manual", Name: name, PipelineID: v.pipeline, StageID: v.stage, OwnerID: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	company := ids.NewV7()
	v.WsExec(t, `INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Northwind', 'manual', 'human:test')`, company)
	v.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = ANY($2)`, company, []ids.UUID{v.deal, ids.UUID(other.Id)})
	if filed {
		v.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, v.note, ids.UUID(other.Id))
	}
	return ids.UUID(other.Id)
}

// everyOutcome is the receipt of a night that dropped all three changes for why.
func everyOutcome(why string) string {
	return "set_amount=" + why + ",set_close_date=" + why + ",set_probability=" + why
}

func TestWordsAboutOtherWorkChangeNothingOnTheDeal(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		topic     *quoteTopic
		beside    bool
		filedBoth bool
		relevant  bool
		want      string
	}{
		"about other work": {
			topic: &quoteTopic{own: dealTopicNotAbout, confidence: 0.95}, want: everyOutcome("dropped:other_deal"),
		},
		"about the buyer's other deal": {
			topic: &quoteTopic{own: dealTopicNotAbout, rest: dealTopicAbout, confidence: 0.95}, beside: true,
			want: everyOutcome("dropped:other_deal"),
		},
		"about both deals": {
			topic: &quoteTopic{own: dealTopicAbout, rest: dealTopicAbout, confidence: 0.95}, beside: true,
			want: everyOutcome("dropped:unclear_deal"),
		},
		"about this deal, with the other not ruled out": {
			topic: &quoteTopic{own: dealTopicAbout, rest: dealTopicUnsure, confidence: 0.95}, beside: true,
			want: everyOutcome("dropped:unclear_deal"),
		},
		"about this deal without confidence": {
			topic: &quoteTopic{own: dealTopicAbout, confidence: 0.5}, want: everyOutcome("dropped:unclear_deal"),
		},
		"naming no work while another deal is open": {
			topic: &quoteTopic{own: dealTopicUnsure, rest: dealTopicUnsure, confidence: 0.95}, beside: true,
			want: everyOutcome("dropped:unclear_deal"),
		},
		"naming no work in a mail a colleague placed on both deals": {
			topic: &quoteTopic{own: dealTopicUnsure, rest: dealTopicUnsure, confidence: 0.95}, beside: true, filedBoth: true, relevant: true,
			want: everyOutcome("dropped:unclear_deal"),
		},
		"naming no work in a mail a colleague placed here": {
			topic: &quoteTopic{own: dealTopicUnsure, rest: dealTopicUnsure, confidence: 0.95}, beside: true, relevant: true,
			want: everyOutcome("applied"),
		},
		"naming no work with no other deal open": {
			topic: &quoteTopic{own: dealTopicUnsure, confidence: 0.95}, want: everyOutcome("applied"),
		},
		"about this deal beside another": {
			topic: &quoteTopic{own: dealTopicAbout, rest: dealTopicNotAbout, confidence: 0.95}, beside: true, filedBoth: true,
			want: everyOutcome("applied"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := setupDealVerdict(t)
			v.pass.topics = tc.topic
			if tc.beside {
				v.openBeside(t, "Cafeteria repaint", tc.filedBoth)
			}
			if tc.relevant {
				v.placeHere(t)
			}
			before := v.field(t, "amount_minor")
			v.run(t)
			if got := v.outcomes(t); got != tc.want {
				t.Fatalf("outcomes = %s, want %s", got, tc.want)
			}
			if changed := v.field(t, "amount_minor") != before; changed != strings.Contains(tc.want, "applied") {
				t.Errorf("the amount changed: %t, with outcomes %s", changed, tc.want)
			}
		})
	}
}

// placeHere is a colleague saying the note is about the deal.
func (v *dealVerdictEnv) placeHere(t *testing.T) {
	t.Helper()
	note, err := ids.Parse(v.note)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Activities.SetDealRelevance(v.Admin(), ids.From[ids.ActivityKind](note), v.deal, relstrength.DealRelevant); err != nil {
		t.Fatal(err)
	}
}

func TestWithNoModelToPlaceTheWordsNothingChanges(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.pass.topics = nil
	v.run(t)
	if got := v.outcomes(t); got != everyOutcome("dropped:unclear_deal") {
		t.Fatalf("outcomes = %s, want every change dropped", got)
	}
}

func TestADealOpenedWhileTheWordsAreJudgedStopsTheWrite(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	topic := &quoteTopic{own: dealTopicAbout, rest: dealTopicNotAbout, confidence: 0.95}
	opened := false
	topic.during = func() {
		// The last question, so every digest was already taken.
		if topic.calls == 2 && !opened {
			opened = true
			v.openBeside(t, "Cafeteria repaint", false)
		}
	}
	v.pass.topics = topic
	v.run(t)
	if got := v.outcomes(t); got != everyOutcome(deals.VerdictDroppedMoved) {
		t.Fatalf("outcomes = %s, want the whole write stopped", got)
	}
	// The deal's own records did not change, so only the receipt asks again.
	if n := v.WsCount(t, `SELECT count(*) FROM assurance_deal_receipt WHERE deal_id = $1 AND verdict_next_due_at = $2::date + 1`,
		v.deal, v.now); n != 1 {
		t.Fatal("the stopped verdict is not due the next day")
	}
}

func TestOneMessageMovesTheProbabilityOnce(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	first := v.field(t, "win_probability_override")

	again := func(name, want string) {
		t.Helper()
		v.now = v.now.Add(time.Hour)
		v.lane.probability++
		v.run(t)
		if got := v.outcomes(t); !strings.Contains(got, "set_probability="+want) {
			t.Fatalf("%s: outcomes = %s, want the probability %s", name, got, want)
		}
	}
	note := v.note
	v.logBuyerMessage(t, "Where do we send the paperwork?")
	again("after an unrelated message", deals.VerdictDroppedWeighed)
	v.lane.also = v.logBuyerMessage(t, "The parking is behind the building.")
	again("citing an unrelated message as well", deals.VerdictDroppedWeighed)
	if got := v.field(t, "win_probability_override"); got != first {
		t.Fatalf("probability = %s, want the first change kept at %s", got, first)
	}
	v.undo(t, deals.VerdictProbabilityCorrection)
	v.logBuyerMessage(t, "Thanks for the call.")
	// The cited message is older than the Undo, so the owner's edit answers first.
	again("after an Undo", dealverdict.DroppedHumanEdit)
	if n := v.WsCount(t, `SELECT count(*) FROM deal_correction WHERE deal_id = $1 AND correction = $2`,
		v.deal, deals.VerdictProbabilityCorrection); n != 1 {
		t.Fatalf("probability corrections = %d, want the first one only", n)
	}
	v.lane.also = ""
	v.note = v.logBuyerMessage(t, "The board met again and holds at 45,000 EUR a year.")
	again("after new words from the buyer", deals.VerdictApplied)
	if note == v.note {
		t.Fatal("the new message reused the old one, so this case proves nothing")
	}
}

// Two passes that read the deal before either wrote decide the same change.
func TestTheWriteAsksAgainWhetherAMessageWasWeighed(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.run(t)
	var read dealVerdictRead
	if err := database.WithTx(v.Admin(), v.Pool, func(tx pgx.Tx) error {
		var err error
		read, err = readDealVerdict(v.Admin(), tx, v.deal, nil, v.now, v.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	result, err := v.Deals.ApplyVerdict(v.Admin(), deals.VerdictInput{
		DealID: ids.From[ids.DealKind](v.deal), Owner: v.Rep1, Seen: read.state.Seen,
		Changes: []deals.VerdictChange{{
			Correction: deals.VerdictProbabilityCorrection, Probability: 5, NewestCitedAt: v.now,
			Evidence: map[string]any{deals.CitedActivitiesEvidenceKey: []string{v.note}},
		}},
		Allowed:       func(context.Context, pgx.Tx, string) (bool, error) { return true, nil },
		EvidenceHolds: func(context.Context, pgx.Tx) (bool, error) { return true, nil },
		Record: func(context.Context, pgx.Tx, []deals.VerdictChange) (ids.UUID, error) {
			t.Error("the same message moved the probability twice")
			return ids.Nil, nil
		},
		AsOwner: agentForTx(v.pass.users, v.Rep1, marginceActorID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Outcomes) != 1 || result.Outcomes[0] != deals.VerdictDroppedWeighed {
		t.Fatalf("outcomes = %v, want the weighed message refused", result.Outcomes)
	}
}
