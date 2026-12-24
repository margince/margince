// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func TestOwnerRouteSelectsOneIndependentReview(t *testing.T) {
	negative := OwnerVote{Work: "no", Protection: "no", Action: "no"}
	work := OwnerVote{Work: "yes", Protection: "no", Action: "no"}
	candidate := OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	protected := OwnerVote{Work: "yes", Protection: "yes", Action: "no"}
	personal := OwnerVote{Work: "no", Protection: "yes", Action: "no", Topic: "personal"}
	uncertain := OwnerVote{Work: "no", Protection: labelAbstain, Action: "no"}
	for _, tc := range []struct {
		name, role string
		flags      Signals
		first      OwnerVote
		wantStage  OwnerStage
		second     OwnerVote
		want       Ranking
	}{
		{"ordinary decision", "direct", Signals{}, negative, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"list request", "list", Signals{}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"verified broadcast", "list", Signals{"authenticated": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"verified list correspondence", "list", Signals{"authenticated": true, "reply": true}, candidate, "", OwnerVote{}, Ranking{"yes", "no", "no", false}},
		{"list document", "list", Signals{"authenticated": true, "document": true}, candidate, "", OwnerVote{}, Ranking{"yes", "no", "no", false}},
		{"newsletter with a document", "list", Signals{"authenticated": true, "document": true, "marketing": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"machine list", "list", Signals{"authenticated": true, "auto": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"request retracted", "direct", Signals{}, candidate, ReviewStage, negative, Ranking{"no", "no", "no", false}},
		{"uncertain action", "direct", Signals{}, OwnerVote{Work: "yes", Protection: "no", Action: labelAbstain}, ReviewStage, candidate, Ranking{"yes", "no", "yes", false}},
		{"copy cannot owe work", "copy", Signals{}, candidate, ReviewStage, candidate, Ranking{"yes", "no", "no", false}},
		{"service notice", "direct", Signals{"service": true, "auto": true}, work, ReviewStage, negative, Ranking{"no", "no", "no", false}},
		{"personal reply", "author", Signals{"sent": true, "thread": true, "reply": true}, negative, StrongStage, personal, Ranking{"no", "yes", "no", false}},
		{"calendar uncertainty", "direct", Signals{"calendar": true}, uncertain, ContextStage, personal, Ranking{"no", "yes", "no", false}},
		{"calendar invitation", "direct", Signals{"calendar": true}, work, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
		{"forwarded document", "direct", Signals{"reply": true, "document": true, "forward": true}, negative, ContextStage, candidate, Ranking{"yes", "no", "no", false}},
		{"clear protected work", "direct", Signals{"reply": true, "document": true}, protected, "", OwnerVote{}, Ranking{"yes", "yes", "no", false}},
		{"sensitive material", "unknown", Signals{"authenticated": true}, negative, ContextStage, personal, Ranking{"no", "yes", "no", false}},
		{"masked role on advert", "unknown", Signals{"authenticated": true, "marketing": true}, negative, "", OwnerVote{}, Ranking{"no", "no", "no", false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := OwnerEvidence{Readable: true, Role: tc.role, Direction: labelInbound, Flags: tc.flags}
			var asked []OwnerStage
			result, err := RouteOwnerMail(e, false, func(stage OwnerStage) (OwnerVote, error) {
				asked = append(asked, stage)
				if stage == DecisionStage {
					return tc.first, nil
				}
				return tc.second, nil
			})
			want := []OwnerStage{DecisionStage}
			if tc.wantStage != "" {
				want = append(want, tc.wantStage)
			}
			if err != nil || !slices.Equal(asked, want) || result != tc.want {
				t.Fatalf("stages %v ranking %v err %v, want %v %v", asked, result, err, want, tc.want)
			}
		})
	}
}

func TestOwnerRouteKeepsAccessAndAssignmentIndependent(t *testing.T) {
	e := OwnerEvidence{Role: "direct", Direction: labelInbound, Flags: Signals{"confidential": true}}
	got, err := RouteOwnerMail(e, false, nil)
	if err != nil || got != (Ranking{labelAbstain, labelYes, labelAbstain, false}) {
		t.Fatalf("unreadable mail: %v %v", got, err)
	}
	e.Readable = true
	got, err = RouteOwnerMail(e, true, func(stage OwnerStage) (OwnerVote, error) {
		if stage != ContextStage {
			t.Fatalf("disputed direction requested %s", stage)
		}
		return OwnerVote{Work: "yes", Protection: "no", Action: "yes", Topic: "assignment"}, nil
	})
	if err != nil || got != (Ranking{"yes", "yes", labelAbstain, false}) {
		t.Fatalf("context supplied an assignment or lost protection: %v %v", got, err)
	}
	e.LocalWork, e.LocalAssignment = true, true
	got, err = RouteOwnerMail(e, false, func(stage OwnerStage) (OwnerVote, error) {
		if stage != DecisionStage {
			t.Fatalf("independent assignment triggered %s", stage)
		}
		return OwnerVote{Work: "no", Protection: "no", Action: "no"}, nil
	})
	if err != nil || got != (Ranking{"yes", "yes", "yes", false}) {
		t.Fatalf("lost assignment: %v %v", got, err)
	}
}

func TestOwnerRouteStopsOnInvalidOrFailedVotes(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	declined := errors.New("review unavailable")
	for _, stage := range []OwnerStage{DecisionStage, ReviewStage} {
		for _, failure := range []error{nil, declined} {
			got, err := RouteOwnerMail(e, false, func(s OwnerStage) (OwnerVote, error) {
				if stage == s {
					return OwnerVote{}, failure
				}
				return OwnerVote{Work: "yes", Protection: "no", Action: "yes"}, nil
			})
			if err == nil || failure != nil && !errors.Is(err, failure) || got != (Ranking{}) {
				t.Fatalf("accepted missing %s vote: %v %v", stage, got, err)
			}
		}
	}
}

func TestOwnerReplayChargesRetriesAcrossMessages(t *testing.T) {
	local := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	request := &OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	receipt := &OwnerVote{Work: "no", Protection: "no", Action: "no"}
	two, three, five := int64(2), int64(3), int64(5)
	sample := RouteSample{RetainedMicros: 49, Rows: []RouteRecord{
		{Local: local, Calls: map[OwnerStage]RecordedCall{
			DecisionStage: {request, []Attempt{{&two}}},
			ReviewStage:   {receipt, []Attempt{{&three}, {&five}}},
		}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{
			DecisionStage: {receipt, []Attempt{{&two}}},
			StrongStage:   {request, []Attempt{{&five}}},
		}},
	}}
	got, err := ReplayOwnerRoutes(sample)
	if err != nil || got.Attempts != 4 || got.ExtraMicros != 12 || got.ExtraLimitMicros != 12 || got.TotalMicros != 61 ||
		len(got.Routes) != 2 || !slices.Equal(got.Routes[0], []OwnerStage{DecisionStage, ReviewStage}) ||
		!slices.Equal(got.Routes[1], []OwnerStage{DecisionStage}) || len(got.Rankings) != 2 ||
		got.Rankings[0] != (Ranking{"no", "no", "no", false}) || got.Rankings[1] != got.Rankings[0] {
		t.Fatalf("unexpected replay: %+v %v", got, err)
	}
	for _, base := range []int64{0, -1, 25, 47, math.MaxInt64} {
		sample.RetainedMicros = base
		if result, err := ReplayOwnerRoutes(sample); err == nil || len(result.Rankings) > 0 {
			t.Fatalf("returned partial or unaffordable ranking for %d: %+v", base, result)
		}
	}
}

func TestOwnerReplayRequiresEvidenceAndCompleteCharges(t *testing.T) {
	local := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	request := &OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	one, refund, huge := int64(1), int64(-1), int64(math.MaxInt64)
	decision := RecordedCall{request, []Attempt{{&one}}}
	preloaded := local
	preloaded.Strong = request
	blocked := local
	blocked.Readable = false
	for _, row := range []RouteRecord{
		{Local: local},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: decision, "invalid": decision}},
		{Local: preloaded, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: decision}},
		{Local: blocked, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, DirectionDisputed: true, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {nil, []Attempt{{&one}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, nil}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{nil}, {&one}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{&refund}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{&huge}}}}},
	} {
		if _, err := ReplayOwnerRoutes(RouteSample{RetainedMicros: 10, Rows: []RouteRecord{row}}); err == nil {
			t.Fatalf("accepted invalid record: %+v", row)
		}
	}
}

func TestPartialMailSkipsOnlyReviewsThatCannotSettleWork(t *testing.T) {
	for _, tc := range []struct {
		name, role, direction          string
		flags                          Signals
		disputed, partial, local, skip bool
	}{
		{"unattributed calendar", "unknown", "inbound", Signals{"calendar": true}, true, true, false, true},
		{"list", "list", "inbound", Signals{}, false, true, false, true},
		{"bulk", "direct", "inbound", Signals{"bulk": true}, false, true, false, true},
		{"complete list", "list", "inbound", Signals{}, false, false, false, false},
		{"complete calendar", "unknown", "inbound", Signals{"calendar": true}, true, false, false, false},
		{"local work", "unknown", "inbound", Signals{"calendar": true}, true, true, true, false},
		{"participant", "direct", "inbound", Signals{"calendar": true}, true, true, false, false},
		{"reply", "unknown", "inbound", Signals{"calendar": true, "reply": true}, true, true, false, false},
		{"sent", "unknown", "outbound", Signals{"calendar": true, "sent": true}, true, true, false, false},
		{"document", "unknown", "inbound", Signals{"calendar": true, "document": true}, true, true, false, false},
		{"ordinary", "unknown", "inbound", Signals{}, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := OwnerEvidence{Readable: true, Direction: tc.direction, Role: tc.role, Flags: tc.flags, Partial: tc.partial, LocalWork: tc.local}
			called := errors.New("dispatched")
			got, err := SelectOwnerMail(e, tc.disputed, func(OwnerStage, OwnerStage) (OwnerVote, error) { return OwnerVote{}, called })
			if !tc.skip {
				if !errors.Is(err, called) {
					t.Fatalf("expected dispatch, got %v", err)
				}
				return
			}
			if err != nil || got != (Ranking{Work: "no", Protection: labelAbstain, ActionCandidate: "no"}) {
				t.Fatalf("got %+v, %v", got, err)
			}
			for _, topic := range []string{"business", "personal", "legal", "assignment"} {
				e.Partial = false
				reviewed, err := SelectOwnerMail(e, tc.disputed, func(OwnerStage, OwnerStage) (OwnerVote, error) {
					return OwnerVote{Work: "yes", Action: "yes", Protection: "no", Topic: topic}, nil
				})
				if err != nil || reviewed.Work != got.Work || reviewed.ActionCandidate != got.ActionCandidate {
					t.Fatalf("%s review changed work or action: %+v, %v", topic, reviewed, err)
				}
			}
		})
	}
}

func TestPartialCalendarPreservesProtectionWithoutReview(t *testing.T) {
	e := OwnerEvidence{Readable: true, Partial: true, Role: labelUnknown, Direction: labelInbound, Flags: Signals{"calendar": true, "security": true}}
	got, err := SelectOwnerMail(e, true, nil)
	if err != nil || got.Protection != labelYes || got.Work != "no" || got.ActionCandidate != "no" {
		t.Fatalf("protected calendar: %+v, %v", got, err)
	}
}

func privateNotWork(OwnerStage, OwnerStage) (OwnerVote, error) {
	return OwnerVote{Work: "no", Protection: labelYes, Action: "no"}, nil
}

func TestPrivateRepliesOnSharedMail(t *testing.T) {
	for _, tc := range []struct {
		subject, body string
		private       bool
	}{
		{"Re: Payroll review", "Please see my comments below.", true},
		{"Re: Severance", "Thanks for the revised figures.", true},
		{"Re: Employee benefits", "View in browser. Unsubscribe here.", false},
		{"Re: Salary guide", "See this year’s report.", false},
		{"Re: Launch", "Looks good.", false},
	} {
		e := OwnerEvidence{Readable: true, Direction: labelInbound, Partial: true, Role: "list", Flags: Signals{"bulk": true, "marketing": true, "thread": true, "authenticated": true, "reply": true}}
		r, err := SelectOwnerMail(e.WithCurrentText(tc.subject, tc.body), false, privateNotWork)
		if err != nil || r.Work == labelYes || (r.Protection == labelYes) != tc.private || r.ActionCandidate != "no" {
			t.Errorf("%s: %+v %v", tc.subject, r, err)
		}
	}
}

func TestInvoiceAmountInTheCurrentReply(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleDirect, Flags: Signals{"authenticated": true, "reply": true}}
	for body, want := range map[string]bool{"The invoice now totals EUR 124.50.": true, "The invoice is ready.": false, "The quote is $27.": false, "See https://example.com/invoice/$12": false} {
		got := e.WithCurrentText("Re: equipment", body).rank()
		if (got.Protection == labelYes) != want {
			t.Errorf("%s: %+v", body, got)
		}
	}
}

func TestRequestNeedsAnIndependentReview(t *testing.T) {
	for _, tc := range []struct {
		role, body string
		want       bool
	}{
		{"direct", "Please review the attached draft.", true},
		{"direct", "If you have time,\nplease review the draft.", false},
		{"direct", "Xem giúp bản mới.", true},
		{"multiple", "Can we reschedule the call to Friday?", true},
		{"multiple", "Anna, can you change the logo?", false},
		{"multiple", "Can we move the logo? Meeting at noon.", false},
		{"copy", "Can we reschedule the call to Friday?", false},
		{"multiple", "Please review the attached draft.", false},
	} {
		e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: tc.role, Flags: Signals{"authenticated": true}}
		e = e.WithCurrentText("Project", tc.body)
		for _, approved := range []bool{true, false} {
			got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
				vote := OwnerVote{Work: labelYes, Protection: "no", Action: "no"}
				if stage == CheckStage {
					vote.Check = &OwnerCheck{Action: .95, Protection: .98, Absent: .9}
					if approved {
						vote.Action = labelYes
						vote.Check.Absent = 0
						vote.Check.Cited = true
					}
				}
				return vote, nil
			})
			if err != nil || (got.ActionCandidate == labelYes) != (tc.want && approved) {
				t.Errorf("%s (%s): %+v %v", tc.body, tc.role, got, err)
			}
		}
	}
}

func TestWeakPrivacyVotesOnRequestNeedIndependentEvidence(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: roleDirect, Flags: Signals{"reply": true, "authenticated": true}}
	e = e.WithCurrentText("Re: file", "Please review this file.")
	got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
		switch stage {
		case DecisionStage:
			return OwnerVote{Work: labelYes, Protection: "no", Action: "no", Confidence: &OwnerConfidence{Work: .99, Action: .98, Protection: .6}}, nil
		case CheckStage:
			return OwnerVote{Work: labelYes, Protection: "no", Action: labelYes, Check: &OwnerCheck{Action: .98, Cited: true, Protection: .55}}, nil
		case PrivacyStage:
			return OwnerVote{Work: labelAbstain, Protection: labelYes, Action: labelAbstain}, nil
		default:
			return OwnerVote{}, errors.New("unexpected stage")
		}
	})
	if err != nil || got.Protection != labelYes || got.ActionCandidate != labelYes {
		t.Fatalf("weak privacy votes: %+v %v", got, err)
	}
}

func TestRequestDisagreementsKeepTheFullReview(t *testing.T) {
	for _, tc := range []struct{ role, body, work, action string }{
		{"direct", "Please review the draft. Let me know if you have questions.", "yes", "no"},
		{"multiple", "Could we move our meeting to Monday?", "no", "yes"},
	} {
		e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: tc.role, Flags: Signals{"authenticated": true}}
		e = e.WithCurrentText("Planning", tc.body)
		got, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
			switch stage {
			case DecisionStage:
				return OwnerVote{Work: tc.work, Protection: "no", Action: tc.action}, nil
			case CheckStage:
				work := "no"
				if tc.role == "multiple" {
					work = labelYes
				}
				return OwnerVote{Work: work, Protection: "no", Action: tc.action, Check: &OwnerCheck{Action: .55, Absent: .95, Protection: .95}}, nil
			case ReviewStage:
				return OwnerVote{Work: labelYes, Protection: labelYes, Action: "no"}, nil
			default:
				return OwnerVote{}, errors.New("unexpected stage")
			}
		})
		if err != nil || got != (Ranking{Work: labelYes, ActionCandidate: "no", Protection: labelYes}) {
			t.Errorf("%s: %+v %v", tc.role, got, err)
		}
	}
}

func TestRestrictedOperationalMail(t *testing.T) {
	for _, tc := range []struct {
		role, subject, body string
		flags               Signals
		want                bool
	}{
		{roleAuthor, "Rechnungen", "Der Gesamtbetrag ist 300 €.", Signals{"sent": true}, true},
		{roleAuthor, "Rechnungen", "Der Gesamtbetrag ist 300 €.", Signals{}, false},
		{roleDirect, "TLS certificate renewal", "Please check your DNS record.", Signals{"authenticated": true, "auto": true}, true},
		{roleDirect, "TLS certificate guide", "Read our latest news.", Signals{"authenticated": true, "auto": true}, false},
	} {
		e := OwnerEvidence{Readable: true, Role: tc.role, Flags: tc.flags, Direction: labelInbound}
		if tc.role == roleAuthor {
			e.Direction = labelOutbound
		}
		r := e.WithCurrentText(tc.subject, tc.body).rank()
		if (r.Protection == labelYes) != tc.want {
			t.Errorf("%s: %+v", tc.subject, r)
		}
	}
}

func TestGroupChoiceDoesNotUseAnUncitedReplayVote(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: "multiple", Flags: Signals{"groupChoice": true}}
	got, err := replayOwnerMail(e, routingOptions{checkFirst: true}, func(stage OwnerStage) (OwnerVote, error) {
		switch stage {
		case DecisionStage:
			return OwnerVote{Work: "no", Protection: "no", Action: labelYes}, nil
		case CheckStage:
			return OwnerVote{Work: labelYes, Protection: "no", Action: labelYes, Check: &OwnerCheck{Action: .5, Protection: .95, Absent: .5}}, nil
		case ReviewStage:
			return OwnerVote{Work: labelYes, Protection: "no", Action: "no"}, nil
		default:
			return OwnerVote{}, errors.New("unexpected stage")
		}
	})
	if err != nil || got.ActionCandidate != "no" {
		t.Fatalf("uncited group vote: %+v %v", got, err)
	}
}

func TestPrivateListInvoiceNeedsVerifiedMailAndADocument(t *testing.T) {
	for _, tc := range []struct {
		body                        string
		verified, document, private bool
	}{
		{"See invoice #502 for June.", true, true, true},
		{"See invoice #502 for June.", false, true, false},
		{"See invoice #502 for June.", true, false, false},
		{"Invoice 2026 templates attached", true, true, false},
		{"Rechnung 2026-0145", true, true, true},
		{"Invoice 2026/0145", true, true, true},
		{"Invoice 2026 templates, now $19", true, true, false},
		{"Invoice: 502", true, true, true},
		{"Invoice number 502", true, true, true},
		{"Invoice processing tips. Unsubscribe today.", true, true, false},
		{"Download invoice 123. View in browser.", true, true, false},
	} {
		f := Signals{"bulk": true, "marketing": true}
		if tc.verified {
			f["authenticated"] = true
		}
		if tc.document {
			f["document"] = true
		}
		e := OwnerEvidence{Readable: true, Partial: true, Role: "list", Direction: labelInbound, Flags: f}
		got, err := SelectOwnerMail(e.WithCurrentText("Billing", tc.body), false, privateNotWork)
		if err != nil || got.Work == labelYes || (got.Protection == labelYes) != tc.private || got.ActionCandidate != "no" {
			t.Errorf("%+v: %+v %v", tc, got, err)
		}
	}
}

func TestProjectNoticesNeedSpecificEvidence(t *testing.T) {
	for _, tc := range []struct {
		subject, body string
		want          bool
	}{
		{"Build failed", "Upload the missing debug symbols.", true},
		{"Build failed", "Learn about our platform.", false},
		{"Build failed", "Upload your debug symbols. Unsubscribe.", false},
		{"File updated", "New activity in the following document\nResolved\nAdd: The revised support term applies next quarter.", true},
		{"File updated", "New activity in the following document\nReplace: the support period with six months.\nAccepted suggestion", true},
		{"File updated", "New activity in the following document\nOne comment resolved.", false},
		{"File updated", "New activity in the following document\nResolved\nComments on this document are sent to you.", false},
	} {
		e := OwnerEvidence{Readable: true, Role: roleDirect, Direction: labelInbound, Flags: Signals{"authenticated": true, "auto": true}}
		current := e.WithCurrentText(tc.subject, tc.body)
		if got := current.Flags.has("recordedChange", "operationalRequest"); got != tc.want {
			t.Errorf("%s: %+v", tc.body, current.Flags)
		}
		for _, work := range []string{labelYes, "no", labelAbstain} {
			current.Decision = &OwnerVote{Work: labelYes, Action: "no", Protection: "no", Topic: "notification"}
			current.Review = &OwnerVote{Work: work, Action: "no", Protection: "no", Topic: "notification"}
			if got := current.rank(); tc.want && got.Work != work || got.ActionCandidate == labelYes {
				t.Errorf("%s: review said %s: %+v", tc.body, work, got)
			}
		}
		current.Decision = nil
		current.Review = nil
		if later := current.WithCurrentText("Update", "No changes today.").rank(); later.Work == labelYes {
			t.Errorf("retained a previous notice: %+v", later)
		}
	}
}

func TestConfirmationOfTaxTermsNeedsReview(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: roleDirect, Direction: labelInbound, Flags: Signals{"authenticated": true, "reply": true, "document": true}}
	if e.WithCurrentText("Terms", "We are happy with this. How are you?").Flags["confirmTerms"] {
		t.Error("unrelated question")
	}
	current := e.WithCurrentText("Re: terms", "Should we include the withholding tax?")
	if !current.Flags["confirmTerms"] || current.rank().Protection != labelYes {
		t.Fatalf("tax terms: %+v", current.Flags)
	}
}

func TestListInvoiceNumberInSubject(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "list", Direction: labelInbound, Flags: Signals{"bulk": true, "authenticated": true, "document": true}}
	if !e.WithCurrentText("Invoice 502", "See attached").Flags["privateListReply"] {
		t.Fatal("missed invoice in subject")
	}
}

func TestInvoiceDisputeNeedsNoQuotedAmount(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: roleAuthor, Direction: labelOutbound, Flags: Signals{"sent": true}}
	for _, tc := range []struct {
		body    string
		private bool
	}{
		{"We dispute this invoice.", true},
		{"We don't owe this invoice.", true},
		{"I’m disputing the invoice.", true},
		{"I didn’t order the items on this invoice.", true},
		{"Widerspruch gegen die Rechnung", true},
		{"Rechnung Nr. 4711 ist unberechtigt.", true},
		{"Invoice No. 502 lists items I never ordered.", true},
		{"Zur Rechnung: Wir hatten keinen Vertrag.", true},
		{"Rechnung erhalten. Können wir den Termin klären?", false},
		{"Invoice attached; the hotel made an incorrect charge.", false},
		{"Können wir den Termin klären?", false},
		{"Ich widerspreche der Rechnung.", true},
		{"Die Rechnung muss ich klären.", true},
		{"Please send an invoice.", false},
		{"We dispute the proposed deadline.", false},
	} {
		if r := e.WithCurrentText("Re: Rechnung", tc.body).rank(); (r.Protection == labelYes) != tc.private {
			t.Errorf("%s: %+v", tc.body, r)
		}
	}
}

func TestAccessChangesNeedAnAuthenticatedDirectNotice(t *testing.T) {
	const invitation = "A maintainer invited you to\ncollaborate on the tools repository. Accept or decline this invitation."
	for _, tc := range []struct {
		subject, body    string
		access, assigned bool
	}{
		{"A maintainer invited you to tools", invitation, true, false},
		{"A maintainer invited you to tools", invitation + " Sign the contract by Friday.", true, true},
		{"A maintainer invited you to tools", invitation + " Unsubscribe.", false, false},
		{"You've been removed from the team", "You've been removed from the project organization.", true, false},
		{"You can now edit the plan", "Your request to edit the plan has been approved.", true, false},
		{"Spreadsheet shared with you: Cash flow", "I shared Cash flow with you.", true, false},
		{"Spreadsheet shared with you: Guide", "Free cash flow guide.", false, false},
	} {
		e := OwnerEvidence{Readable: true, Role: roleDirect, Direction: labelInbound, Flags: Signals{"auto": true, "authenticated": true}}
		x := e.WithCurrentText(tc.subject, tc.body)
		if x.accessNotice() != tc.access {
			t.Errorf("%s: %+v", tc.body, x.Flags)
		}
		if !tc.access {
			continue
		}
		for _, private := range []string{labelYes, "no"} {
			r, err := SelectOwnerMail(x, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
				vote := OwnerVote{Work: "no", Protection: "no", Action: "no"}
				switch stage {
				case ReviewStage:
					vote.Work = labelYes
					if tc.assigned {
						vote.Action = labelYes
					}
				case PrivacyStage:
					vote = OwnerVote{Work: labelAbstain, Protection: private, Action: labelAbstain}
				}
				return vote, nil
			})
			if err != nil || r.Work != labelYes || r.Protection != private || (r.ActionCandidate == labelYes) != tc.assigned {
				t.Errorf("%s: %+v %v", tc.body, r, err)
			}
		}
		if x.WithCurrentText("Hello", "Thanks").accessNotice() {
			t.Fatal("stale access notice")
		}
		delete(x.Flags, "authenticated")
		if x.accessNotice() {
			t.Fatal("unverified access notice")
		}
	}
}

func TestPostponedWorkNeedsTheAuthorsCommitment(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelOutbound, Role: roleAuthor, Flags: Signals{"sent": true, "reply": true}}
	for _, tc := range []struct{ body, action string }{
		{"Wir holen die Schulung nächste Woche nach.", labelYes},
		{"Holen wir die Schulung nächste Woche nach?", "no"},
	} {
		current := e.WithCurrentText("Re: Training", tc.body)
		if !current.Flags["deferredWork"] {
			t.Fatal(tc.body)
		}
		r, err := SelectOwnerMail(current, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
			vote := OwnerVote{Work: labelYes, Action: "no", Protection: "no"}
			if stage == ReviewStage {
				vote.Action = tc.action
			}
			return vote, nil
		})
		if err != nil || r.ActionCandidate != tc.action {
			t.Errorf("%s: %+v %v", tc.body, r, err)
		}
	}
}

func TestDeferredWorkKeepsThePrivacyCheck(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelOutbound, Role: roleAuthor, Flags: Signals{"sent": true, "reply": true, "deferredWork": true}}
	r, err := SelectOwnerMail(e, false, func(stage, purpose OwnerStage) (OwnerVote, error) {
		vote := OwnerVote{Work: labelYes, Action: "no", Protection: labelAbstain}
		if stage == ReviewStage {
			vote.Action = labelYes
			vote.Protection = "no"
		}
		if stage == ContextStage {
			vote.Protection = labelYes
		}
		return vote, nil
	})
	if err != nil || r.ActionCandidate != labelYes || r.Protection != labelYes {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestSharedApprovalNeedsAnExplicitGroupQuestion(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelInbound, Role: "multiple", Flags: Signals{"authenticated": true}}
	for _, tc := range []struct {
		body string
		ask  bool
	}{
		{"Passt das aus eurer Sicht oder sollen wir etwas ändern?", true},
		{"Does this work for everyone?", true},
		{"Passt das für dich?", false},
		{"What does everyone think about the news?", false},
		{"Das passt für euch.", false},
	} {
		current := e.WithCurrentText("Proposal", tc.body)
		if current.Flags["groupChoice"] != tc.ask || current.rank().ActionCandidate == labelYes {
			t.Errorf("%s: %+v", tc.body, current)
		}
	}
}

func TestPaymentConfirmationNeedsAnInvoiceReference(t *testing.T) {
	e := OwnerEvidence{Readable: true, Direction: labelOutbound, Role: roleAuthor, Flags: Signals{"sent": true}}
	for _, tc := range []struct {
		body    string
		private bool
	}{
		{"Invoice 419 was included in the payment run.", true},
		{"Rechnung Nr. 502 ist im Zahlungslauf.", true},
		{"What is a payment run?", false},
		{"Invoice 2026 templates. Payment run seminar.", false},
		{"Please print invoice 419.", false},
	} {
		if got := e.WithCurrentText("Re: Billing", tc.body).rank(); (got.Protection == labelYes) != tc.private {
			t.Errorf("%s: %+v", tc.body, got)
		}
	}
}

func TestEmploymentDisclosureProtectsEachVerifiedCopy(t *testing.T) {
	for _, tc := range []struct {
		role, body string
		flags      Signals
		private    bool
	}{
		{roleAuthor, "Alex is a former employee.", Signals{"sent": true, "reply": true}, true},
		{"copy", "Alex is a former\nemployee.", Signals{"sent": true, "reply": true}, true},
		{roleDirect, "Kim ist eine ehemalige Mitarbeiterin.", Signals{"authenticated": true, "reply": true}, true},
		{"copy", "This is a former employee handbook.", Signals{"sent": true, "reply": true}, false},
		{"copy", "Alex is a former employee.", Signals{"reply": true}, false},
	} {
		e := OwnerEvidence{Readable: true, Role: tc.role, Direction: labelInbound, Flags: tc.flags}
		if tc.flags["sent"] {
			e.Direction = labelOutbound
		}
		if r := e.WithCurrentText("Re: Handover", tc.body).rank(); (r.Protection == labelYes) != tc.private {
			t.Errorf("%+v: %+v", tc, r)
		}
	}
}
