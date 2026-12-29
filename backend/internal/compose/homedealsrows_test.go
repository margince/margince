// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAContactWhoseGuardWasNotReadIsNotPermitted(t *testing.T) {
	t.Parallel()
	c := contacts.HomeContact{Name: "Dana", HasPhone: true, HasEmail: true}
	unknown := consent.ChannelGuards{
		Email: consent.ChannelGuard{Verdict: consent.VerdictUnknown, ReasonCode: consent.ReasonNoConnection},
		Phone: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonNoCallPath},
	}
	blocked := consent.ChannelGuards{
		Email: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonObjection},
		Phone: consent.ChannelGuard{Verdict: consent.VerdictBlocked, ReasonCode: consent.ReasonNoCallPath},
	}
	notRead := homeContactOf(c, consent.ChannelGuards{}, false, signalsNow)
	if notRead.Email.Permitted || notRead.Call.Permitted {
		t.Errorf("an unread guard permits a channel: %+v", notRead)
	}
	known := homeContactOf(c, unknown, true, signalsNow)
	if !known.Email.Permitted || known.Email.ConsentRecorded || !known.Call.Permitted {
		t.Errorf("an unknown answer must keep the channels and say no consent is recorded: %+v", known)
	}
	if got := homeContactOf(c, blocked, true, signalsNow); got.Email.Permitted || !got.Call.Permitted {
		t.Errorf("a blocked mail must close email only: %+v", got)
	}
	if got := homeContactOf(contacts.HomeContact{Name: "Dana", HasEmail: true}, unknown, true, signalsNow); got.Call.Permitted || !got.Email.Permitted {
		t.Errorf("no phone gives email only: %+v", got)
	}
	if got := homeContactOf(contacts.HomeContact{Name: "Dana"}, unknown, true, signalsNow); got.Call.Permitted || got.Email.Permitted {
		t.Errorf("no means permits nothing: %+v", got)
	}
}

func TestADealOwnerWhoseNameIsWithheldSendsNoId(t *testing.T) {
	t.Parallel()
	owner := ids.UUID{7}
	named := homeOwnerParty(homeFacts{users: map[ids.UUID]string{owner: "Anna Schmidt"}}, owner)
	if named.Name != "Anna Schmidt" || named.Id != openapi_types.UUID(owner) {
		t.Errorf("a named owner = %+v", named)
	}
	for _, users := range []map[ids.UUID]string{nil, {owner: ""}} {
		withheld := homeOwnerParty(homeFacts{users: users}, owner)
		if withheld == nil || withheld.Name != "" || withheld.Id != (openapi_types.UUID{}) {
			t.Errorf("an owner the reader may not name = %+v, want a party without id or name", withheld)
		}
	}
}

func TestAWaitingSentenceUsesTheNewestExchangeTheHomeReadFound(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{3}
	old, newer := signalsNow.Add(-10*24*time.Hour), signalsNow.Add(-2*24*time.Hour)
	shown := dealstatus.Shown{State: dealstatus.StateWaiting, Source: dealstatus.Source{Kind: dealstatus.SourceExchange}, EventAt: &old}
	f := homeFacts{lastExchange: map[ids.UUID]time.Time{deal: newer}}
	got := shown.WithLatestExchange(f.lastExchange[deal])
	if got.EventAt == nil || !got.EventAt.Equal(newer) {
		t.Fatalf("EventAt = %v, want the newer exchange %v", got.EventAt, newer)
	}
	sentence := dealstatus.HomeSentence("en", signalsNow, time.UTC, got, 0, false).Text
	if !strings.Contains(sentence, "2 days ago") {
		t.Errorf("sentence = %q, want the newer exchange", sentence)
	}
	older := homeFacts{lastExchange: map[ids.UUID]time.Time{deal: old.Add(-time.Hour)}}
	if kept := shown.WithLatestExchange(older.lastExchange[deal]); !kept.EventAt.Equal(old) {
		t.Errorf("an older read changed the date to %v", kept.EventAt)
	}
	act := dealstatus.Shown{State: dealstatus.StateActNow, EventAt: &old}
	if kept := act.WithLatestExchange(f.lastExchange[deal]); !kept.EventAt.Equal(old) {
		t.Error("only a waiting standing takes the newer exchange")
	}
}

func TestAHomeRowServesWhetherItsSentenceStatesAnAbsence(t *testing.T) {
	t.Parallel()
	d := deals.HomeDeal{ID: ids.UUID{4}}
	f := homeFacts{now: signalsNow, deals: []deals.HomeDeal{d}}
	if got := homeRowOf(f, d).Sentence.StatesAbsence; got == nil || !*got {
		t.Errorf("a deal nobody assessed serves states_absence %v, want true", got)
	}
	asked := signalsFacts(d.ID, actNowOnRequest(t, ids.UUID{5}, signalsNow.Add(-time.Hour)))
	if row := homeRowOf(asked, asked.deals[0]); row.Sentence.StatesAbsence != nil {
		t.Errorf("%q serves states_absence, want it left out", row.Sentence.Text)
	}
}

func TestABuyersWordsLoggedByAColleagueAreNoColleagueTouch(t *testing.T) {
	t.Parallel()
	logger := ids.UUID{7}
	logged := func(kind commonapi.ActivityKind, direction commonapi.ActivityDirection) commonapi.Activity {
		return commonapi.Activity{Kind: kind, Direction: &direction, CreatedBy: &commonapi.PrincipalAttribution{
			ActorType: commonapi.PrincipalAttributionActorTypeHuman, ActorId: "human:" + openapi_types.UUID(logger).String(),
		}}
	}
	for _, kind := range []commonapi.ActivityKind{commonapi.ActivityKindEmail, commonapi.ActivityKindMessage} {
		if by, ok := homeColleagueBy(logged(kind, commonapi.ActivityDirectionInbound)); ok {
			t.Errorf("an inbound %s is credited to %v", kind, by)
		}
		if by, ok := homeColleagueBy(logged(kind, commonapi.ActivityDirectionOutbound)); !ok || by != logger {
			t.Errorf("an outbound %s is credited to %v, want the colleague who sent it", kind, by)
		}
	}
	if by, ok := homeColleagueBy(logged(commonapi.ActivityKindCall, commonapi.ActivityDirectionInbound)); !ok || by != logger {
		t.Errorf("a call the colleague took is credited to %v, want the colleague", by)
	}
}

func TestHomePrivateCheckOpensOnlyItsVisibleSupportingTask(t *testing.T) {
	deal, task, rep, assignee := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	why := "Ask the owner to confirm the date."
	priority := attention.PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{
		{ID: "deal:" + deal.String(), Action: "check", Why: why, Evidence: task.String()},
	}}, true)
	d := deals.HomeDeal{ID: deal, OwnerID: &rep}
	f := homeFacts{
		reader: rep, now: signalsNow, priorities: priority, deals: []deals.HomeDeal{d},
		users:   map[ids.UUID]string{assignee: "Kim"},
		sources: map[ids.UUID]activities.HomeSource{task: {ID: task, FollowUpMove: &commonapi.WorklistMove{Action: commonapi.WorklistMoveActionDraftReply}, Kind: "task", TaskTitle: new("Confirm date"), TaskAssignee: &assignee, CreatedAt: signalsNow}},
	}
	if ids := homeCited(f); len(ids) != 1 || ids[0] != task {
		t.Fatalf("wrong supporting activities %v", ids)
	}
	row := homeRowOf(f, d)
	if row.Action != nil && row.Action.FollowUpMove != nil {
		t.Fatal("private check offered a customer reply")
	}
	s := row.Source
	if row.Sentence.Text != why || s.Ref == nil || ids.UUID(s.Ref.Id) != task || s.Kind != commonapi.HomeDealSourceKindTask || s.TaskAssigneeId == nil || ids.UUID(*s.TaskAssigneeId) != assignee || s.TaskAssignee == nil || *s.TaskAssignee != "Kim" || !row.CountsForToday || row.Action != nil {
		t.Fatalf("private check: %+v, source: %+v", row, s)
	}
	f.reader = assignee
	if self := homeRowOf(f, d); self.Source.TaskAssigneeId != nil {
		t.Fatal("private check addressed to the reader")
	}
	f.reader = rep
	delete(f.users, assignee)
	if hidden := homeRowOf(f, d); hidden.Source.TaskAssigneeId != nil || hidden.Source.TaskAssignee != nil {
		t.Fatal("hidden assignee was disclosed")
	}
	delete(f.sources, task)
	if hidden := homeRowOf(f, d); hidden.Source.Ref != nil || hidden.Source.TaskTitle != nil {
		t.Fatal("hidden task was disclosed")
	}
	f.sources[task] = activities.HomeSource{ID: task, Kind: "task", TaskDone: true}
	f.priorities.ReconcileChecks(f.sources, f.now)
	if settled := homeRowOf(f, d); settled.PrivateCheck != nil || settled.Sentence.Text == why || f.priorities.Review.Decisions[0].Action != briefapi.HomeDecisionActionUnknown {
		t.Fatalf("closed task still prompts a check: %+v", settled)
	}
}

func TestAnAdvisoryCitationCannotRetargetALiveAction(t *testing.T) {
	deal, mail, other := ids.NewV7(), ids.NewV7(), ids.NewV7()
	f := homeFacts{priorities: attention.PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{
		{ID: "deal:" + deal.String(), Action: "act", Why: "Reply on the original thread.", Evidence: other.String()},
	}}, true), sources: map[ids.UUID]activities.HomeSource{other: {ID: other, Kind: "email"}}}
	original := &commonapi.AttentionSubject{Id: openapi_types.UUID(mail), Type: commonapi.AttentionSubjectTypeActivity}
	for _, kind := range []commonapi.HomeDealActionKind{commonapi.HomeDealActionKindEmail, commonapi.HomeDealActionKindCall, commonapi.HomeDealActionKindOpenTask, commonapi.HomeDealActionKindOpenMeetingBrief} {
		row := commonapi.HomeDealRow{Id: openapi_types.UUID(deal), Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: original}, Action: &commonapi.HomeDealAction{Kind: kind}}
		citeDealAdvice(f, &row)
		if row.Source.Ref != original || row.Source.Kind != commonapi.HomeDealSourceKindRequest {
			t.Fatalf("%s moved to %+v", kind, row.Source)
		}
	}
}

func TestAHomeRowCarriesItsQuoteOnce(t *testing.T) {
	t.Parallel()
	mail, words := ids.UUID{6}, "Please send the revised price."
	f := homeFacts{sources: map[ids.UUID]activities.HomeSource{mail: {ID: mail, Kind: "email", Excerpt: &words}}}
	ref := &commonapi.AttentionSubject{Id: openapi_types.UUID(mail), Type: commonapi.AttentionSubjectTypeActivity}
	for name, tc := range map[string]struct {
		source commonapi.HomeDealSource
		want   bool
	}{
		"a request":                     {commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: ref}, true},
		"a mail already excerpted":      {commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindExchange, Ref: ref, EmailExcerpt: &words}, false},
		"a task already titled":         {commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindTask, Ref: ref, TaskTitle: &words}, false},
		"a source the reader is denied": {commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest}, false},
		"no source":                     {commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindNone, Ref: ref}, false},
	} {
		if got := homeExcerpt(f, tc.source); (got != nil) != tc.want {
			t.Errorf("%s: excerpt %v, want one: %v", name, got, tc.want)
		}
	}
}

func TestAHomeRowQuotesTheSourceItsAdviceCites(t *testing.T) {
	t.Parallel()
	deal, meeting, words := ids.NewV7(), ids.NewV7(), "Rollout plan"
	d := deals.HomeDeal{ID: deal}
	f := homeFacts{
		now: signalsNow, deals: []deals.HomeDeal{d},
		priorities: attention.PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{
			{ID: "deal:" + deal.String(), Action: "wait", Why: "The rollout was planned.", Evidence: meeting.String()},
		}}, true),
		sources: map[ids.UUID]activities.HomeSource{meeting: {ID: meeting, Kind: "meeting", OccurredAt: signalsNow, Excerpt: &words}},
	}
	source := homeRowOf(f, d).Source
	if source.Ref == nil || ids.UUID(source.Ref.Id) != meeting || source.Excerpt == nil || *source.Excerpt != words {
		t.Fatalf("the cited meeting reads %+v", source)
	}
	delete(f.sources, meeting)
	if hidden := homeRowOf(f, d).Source; hidden.Excerpt != nil || hidden.Ref != nil {
		t.Fatalf("a meeting the reader may not open reads %+v", hidden)
	}
}
