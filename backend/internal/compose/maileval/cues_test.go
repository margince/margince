// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"slices"
	"testing"
)

func TestAPrivacyCueAsksTheModelAndTakesItsAnswer(t *testing.T) {
	inbound := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleDirect, Flags: Signals{"authenticated": true, "reply": true, "personnel": true}}
	sent := OwnerEvidence{Readable: true, Direction: labelOutbound, Role: roleAuthor, Flags: Signals{"sent": true}}
	for _, tc := range []struct {
		name, subject, body string
		mail                OwnerEvidence
	}{
		{"payroll software", "Re: Payroll software recommendations?", "Which tool do you like best?", inbound},
		{"sent invoice", "Billing", "The invoice totals EUR 124.50.", sent},
	} {
		e := tc.mail.WithCurrentText(tc.subject, tc.body)
		if !e.privacyCue() {
			t.Fatalf("%s: no cue in %+v", tc.name, e.Flags)
		}
		for _, answer := range []string{"no", labelYes} {
			asked := 0
			got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
				if stage == PrivacyStage {
					asked++
					return OwnerVote{Work: labelAbstain, Protection: answer, Action: labelAbstain}, nil
				}
				return OwnerVote{Work: labelYes, Protection: "no", Action: "no"}, nil
			})
			if err != nil || asked != 1 || got.Protection != answer {
				t.Errorf("%s: asked %d times, answer %s: %+v %v", tc.name, asked, answer, got, err)
			}
		}
	}
}

func TestAPrivacyCueProtectsMailUntilAModelAnswers(t *testing.T) {
	cue := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleDirect, Flags: Signals{"authenticated": true, "reply": true, "personnel": true}}
	marked := cue
	marked.Flags = Signals{"authenticated": true, "confidential": true}
	open := func(stage, _ OwnerStage) (OwnerVote, error) {
		if stage == ContextStage || stage == CheckStage {
			return OwnerVote{Work: labelYes, Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: .95}}, nil
		}
		return OwnerVote{Work: labelYes, Protection: "no", Action: "no"}, nil
	}
	for _, tc := range []struct {
		name     string
		mail     OwnerEvidence
		disputed bool
	}{
		{"disputed direction", cue, true},
		{"marked confidential", marked, false},
	} {
		if got, err := SelectOwnerMail(tc.mail, tc.disputed, open); err != nil || got.Protection != labelYes {
			t.Errorf("%s: %+v %v", tc.name, got, err)
		}
	}
	if got := cue.rank(); got.Protection != labelYes {
		t.Errorf("before any answer: %+v", got)
	}
	offline := errors.New("privacy model offline")
	got, err := SelectOwnerMail(cue, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
		if stage == PrivacyStage {
			return OwnerVote{}, offline
		}
		return open(stage, purpose)
	})
	if !errors.Is(err, offline) || got != (Ranking{}) {
		t.Errorf("failed privacy question: %+v %v", got, err)
	}
}

func TestAVerifiedPrivateListReplyLetsTheModelJudgeTheWork(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleList, Flags: Signals{"bulk": true, "marketing": true, "thread": true, "authenticated": true, "reply": true}}
	e = e.WithCurrentText("Re: Payroll review", "Please see my comments below.")
	for _, work := range []string{labelYes, "no"} {
		got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
			return OwnerVote{Work: work, Protection: labelYes, Action: "no"}, nil
		})
		if err != nil || got != (Ranking{Work: work, Protection: labelYes, ActionCandidate: "no"}) {
			t.Errorf("model said %s: %+v %v", work, got, err)
		}
	}
}

func TestMeetingNotesTakeTheModelsWorkAnswerAndAssignNothing(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleDirect, Flags: Signals{"authenticated": true, "auto": true, meetingNotesCue: true}}
	for _, tc := range []struct {
		first, review string
		asked         []OwnerStage
		want          string
	}{
		{labelYes, "", []OwnerStage{DecisionStage}, labelYes},
		{"no", "", []OwnerStage{DecisionStage}, "no"},
		{labelAbstain, labelYes, []OwnerStage{DecisionStage, ReviewStage}, labelYes},
		{labelAbstain, labelAbstain, []OwnerStage{DecisionStage, ReviewStage}, labelAbstain},
	} {
		var asked []OwnerStage
		got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
			asked = append(asked, stage)
			work := tc.first
			if stage == ReviewStage {
				work = tc.review
			}
			return OwnerVote{Work: work, Protection: "no", Action: labelYes}, nil
		})
		if err != nil || got != (Ranking{Work: tc.want, Protection: "no", ActionCandidate: "no"}) || !slices.Equal(asked, tc.asked) {
			t.Errorf("first %s, review %s: %+v after %v, %v", tc.first, tc.review, got, asked, err)
		}
	}
}
