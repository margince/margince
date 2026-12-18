// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
	sentence := dealstatus.HomeSentence("en", signalsNow, time.UTC, got, 0, false)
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

func TestABuyersWordsLoggedByAColleagueAreNoColleagueTouch(t *testing.T) {
	t.Parallel()
	logger := ids.UUID{7}
	logged := func(kind crmcontracts.ActivityKind, direction crmcontracts.ActivityDirection) crmcontracts.Activity {
		return crmcontracts.Activity{Kind: kind, Direction: &direction, CreatedBy: &crmcontracts.PrincipalAttribution{
			ActorType: crmcontracts.PrincipalAttributionActorTypeHuman, ActorId: "human:" + openapi_types.UUID(logger).String(),
		}}
	}
	for _, kind := range []crmcontracts.ActivityKind{crmcontracts.ActivityKindEmail, crmcontracts.ActivityKindMessage} {
		if by, ok := homeColleagueBy(logged(kind, crmcontracts.ActivityDirectionInbound), ids.UUID{}); ok {
			t.Errorf("an inbound %s is credited to %v", kind, by)
		}
		if by, ok := homeColleagueBy(logged(kind, crmcontracts.ActivityDirectionOutbound), ids.UUID{}); !ok || by != logger {
			t.Errorf("an outbound %s is credited to %v, want the colleague who sent it", kind, by)
		}
	}
	if by, ok := homeColleagueBy(logged(crmcontracts.ActivityKindCall, crmcontracts.ActivityDirectionInbound), ids.UUID{}); !ok || by != logger {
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
		sources: map[ids.UUID]activities.HomeSource{task: {ID: task, FollowUpMove: &crmcontracts.WorklistMove{Action: crmcontracts.WorklistMoveActionDraftReply}, Kind: "task", TaskTitle: new("Confirm date"), TaskAssignee: &assignee, CreatedAt: signalsNow}},
	}
	if ids := homeCited(f); len(ids) != 1 || ids[0] != task {
		t.Fatalf("wrong supporting activities %v", ids)
	}
	row := homeRowOf(f, d)
	if row.Action != nil && row.Action.FollowUpMove != nil {
		t.Fatal("private check offered a customer reply")
	}
	s := row.Source
	if row.Sentence.Text != why || s.Ref == nil || ids.UUID(s.Ref.Id) != task || s.Kind != crmcontracts.HomeDealSourceKindTask || s.TaskAssigneeId == nil || ids.UUID(*s.TaskAssigneeId) != assignee || s.TaskAssignee == nil || *s.TaskAssignee != "Kim" || !row.CountsForToday || row.Action != nil {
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
	f.priorities.ReconcileChecks(f.sources)
	if settled := homeRowOf(f, d); settled.PrivateCheck != nil || settled.Sentence.Text == why || f.priorities.Review.Decisions[0].Action != crmcontracts.HomeDecisionActionUnknown {
		t.Fatalf("closed task still prompts a check: %+v", settled)
	}
}

func TestAnAdvisoryCitationCannotRetargetALiveAction(t *testing.T) {
	deal, mail, other := ids.NewV7(), ids.NewV7(), ids.NewV7()
	f := homeFacts{priorities: attention.PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{
		{ID: "deal:" + deal.String(), Action: "act", Why: "Reply on the original thread.", Evidence: other.String()},
	}}, true), sources: map[ids.UUID]activities.HomeSource{other: {ID: other, Kind: "email"}}}
	original := &crmcontracts.AttentionSubject{Id: openapi_types.UUID(mail), Type: crmcontracts.AttentionSubjectTypeActivity}
	for _, kind := range []crmcontracts.HomeDealActionKind{crmcontracts.HomeDealActionKindEmail, crmcontracts.HomeDealActionKindCall, crmcontracts.HomeDealActionKindOpenTask, crmcontracts.HomeDealActionKindOpenMeetingBrief} {
		row := crmcontracts.HomeDealRow{Id: openapi_types.UUID(deal), Source: crmcontracts.HomeDealSource{Kind: crmcontracts.HomeDealSourceKindRequest, Ref: original}, Action: &crmcontracts.HomeDealAction{Kind: kind}}
		citeDealAdvice(f, &row)
		if row.Source.Ref != original || row.Source.Kind != crmcontracts.HomeDealSourceKindRequest {
			t.Fatalf("%s moved to %+v", kind, row.Source)
		}
	}
}
