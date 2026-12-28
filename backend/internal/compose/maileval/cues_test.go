// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/activities"
)

func TestOrdinaryVoteCannotClearPrivacyCue(t *testing.T) {
	for _, flags := range []Signals{{"confidential": true}, {"security": true}, {"legal": true, "reply": true}} {
		mail := OwnerEvidence{Flags: flags, Decision: &OwnerVote{Protection: "no"}}
		if got := mail.protection(); got != labelYes {
			t.Errorf("flags %v: protection %q", flags, got)
		}
	}
}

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
	marked.Flags = Signals{"authenticated": true, "reply": true, "personnel": true, "confidential": true}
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

func TestWordingNeverOverrulesAModelThatSeesNoWork(t *testing.T) {
	weak := &OwnerConfidence{Work: .6, Protection: .95, Action: .95}
	for _, tc := range []struct {
		name, role, direction string
		flags                 Signals
	}{
		{"signature phrase", roleDirect, labelInbound, Signals{"authenticated": true, "signature": true}},
		{"signature phrase with a personnel word", roleDirect, labelInbound, Signals{"signature": true, "personnel": true}},
		{"financial word on a document", roleDirect, labelInbound, Signals{"authenticated": true, "document": true, "financial": true, "reply": true}},
		{"legal word on a forwarded file", roleAuthor, labelOutbound, Signals{"sent": true, "document": true, "forward": true, "legal": true, "reply": true}},
	} {
		e := OwnerEvidence{Readable: true, Role: tc.role, Direction: tc.direction, Flags: tc.flags}
		got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
			switch stage {
			case DecisionStage:
				return OwnerVote{Work: "no", Protection: "no", Action: "no", Confidence: weak}, nil
			case PrivacyStage:
				return OwnerVote{Work: labelAbstain, Protection: "no", Action: labelAbstain}, nil
			case CheckStage:
				return OwnerVote{Work: "no", Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: .95}}, nil
			default:
				return OwnerVote{Work: "no", Protection: "no", Action: "no"}, nil
			}
		})
		if err != nil || got != (Ranking{Work: "no", Protection: "no", ActionCandidate: "no"}) {
			t.Errorf("%s: %+v %v", tc.name, got, err)
		}
	}
}

func TestACalendarSubjectFromAHumanSenderIsNotACalendarMessage(t *testing.T) {
	for _, tc := range []struct {
		origin       string
		attached, on bool
	}{
		{"human", false, false},
		{"human", true, true},
		{"machine", false, true},
	} {
		e, _ := ObserveOwnerMail(activities.MailEvidence{
			Subject: "Accepted: price proposal for 2027", Origin: tc.origin,
			Delivery: activities.MailDelivery{Direction: labelInbound, Calendar: tc.attached},
		}, false)
		if e.Flags["calendar"] != tc.on {
			t.Errorf("%+v: %+v", tc, e.Flags)
		}
	}
}
