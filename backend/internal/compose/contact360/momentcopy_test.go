// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestContactMomentCopyCensus(t *testing.T) {
	langcopytest.Census(t, momentWords)
	langcopytest.Census(t, noticeDutyWords)
	langcopytest.NoCount(t, map[string]langcopy.Phrase{"one day ago": momentWords.PromisedYesterday})
}

func TestEveryContactMomentRungKeepsItsEvidenceAndActionAcrossLanguages(t *testing.T) {
	pages := momentPages()
	pages["unnamed task"] = &contactsapi.Contact360{NextSteps: timelineOf(commonapi.Activity{Kind: "task", OccurredAt: now, DueAt: new(ahead(24))})}
	for _, lang := range textlang.Shipped {
		said := momentCopyFor(string(lang))
		fired := make(map[int]bool)
		for name, page := range pages {
			english, spoken := readerAttending(momentCopyFor("en"), page), readerAttending(said, page)
			original := english.deriveMoment(readerCtx(), now, page)
			translated := spoken.deriveMoment(readerCtx(), now, page)
			checkMomentLanguage(t, string(lang), name, original, translated)
			for i, rung := range spoken.ladder() {
				got, ok := rung(readerCtx(), now, page)
				want, englishFired := english.ladder()[i](readerCtx(), now, page)
				if ok != englishFired {
					t.Fatalf("%s changed whether rung %d fires", lang, i)
				}
				if !ok {
					continue
				}
				fired[i] = true
				if string(got.Rule) != momentLadderNames[i] {
					t.Fatalf("rung %d returned %s, want %s", i, got.Rule, momentLadderNames[i])
				}
				if !englishFired {
					t.Fatalf("%s added a rung", lang)
				}
				checkMomentLanguage(t, string(lang), name, want, got)
			}
		}
		if len(fired) != len(said.ladder()) {
			t.Fatalf("%s exercised %d of %d rungs", lang, len(fired), len(said.ladder()))
		}
	}
}

func checkMomentLanguage(t *testing.T, language, name string, original, translated commonapi.ContactMoment) {
	t.Helper()
	if language != "en" && (translated.Headline == original.Headline || translated.WhyNow == original.WhyNow || translated.RecommendedAction.Label == original.RecommendedAction.Label) {
		t.Fatalf("%s/%s retained English copy: %+v", language, name, translated)
	}
	if strings.Contains(translated.Headline+translated.WhyNow, "%!") {
		t.Fatal("unbound format parameter")
	}

	if original.SecondaryActions != nil && translated.SecondaryActions != nil {
		for i, action := range *translated.SecondaryActions {
			before := (*original.SecondaryActions)[i]
			if language != "en" && action.Label == before.Label {
				t.Fatalf("%s secondary action stayed English", language)
			}
			if strings.Contains(action.Label, "%!") {
				t.Fatal("secondary action has unbound format")
			}
			if action.BlockedReason != nil && (strings.Contains(*action.BlockedReason, "%!") || (language != "en" && before.BlockedReason != nil && *action.BlockedReason == *before.BlockedReason)) {
				t.Fatalf("%s invalid secondary reason", language)
			}
		}
	}
	for i, evidence := range translated.Evidence {
		if strings.Contains(evidence.Label, "%!") {
			t.Fatal("evidence caption has unbound format")
		}
		if evidence.Snippet != nil && evidence.Label != original.Evidence[i].Label {
			t.Fatal("quoted claim label changed")
		}
	}
	if !reflect.DeepEqual(momentFacts(original), momentFacts(translated)) {
		t.Fatalf("%s/%s changed card facts or action: %+v / %+v", language, name, original, translated)
	}
}

func momentFacts(moment commonapi.ContactMoment) commonapi.ContactMoment {
	moment.Headline = ""
	moment.WhyNow = ""
	moment.RecommendedAction.Label = ""
	moment.RecommendedAction.BlockedReason = nil
	if moment.SecondaryActions != nil {
		for i := range *moment.SecondaryActions {
			(*moment.SecondaryActions)[i].Label = ""
			(*moment.SecondaryActions)[i].BlockedReason = nil
		}
	}
	for i := range moment.Evidence {
		moment.Evidence[i].Label = ""
	}
	return moment
}

func TestUnknownContactRoleDoesNotBecomeARecordedRoleInTranslation(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		said := momentCopyFor(language)
		label := dealrole.Label(dealrole.EconomicBuyer, language)
		for _, role := range []*string{nil, new(""), new("  "), new("contact"), new("Key contact"), new("economic_buyer"), new(" Economic_Buyer")} {
			got := said.recordedSeat(role)
			known := role != nil && dealrole.Recorded(*role) != ""
			if known && got != fmt.Sprintf(said.Say(momentWords.RecordedRole), label) {
				t.Errorf("%s lost the translated role: %q", language, got)
			}
			if !known && got != said.Say(momentWords.Stakeholder) {
				t.Errorf("%s named a typed role: %q", language, got)
			}
		}
	}
}

func TestUnnamedTaskNeverInventsAnEmailSubject(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		task := commonapi.Activity{Kind: "task", OccurredAt: now}
		got := momentCopyFor(language).openPromiseFrom(readerCtx(), now, task)
		if got.RecommendedAction.Destination == nil || got.RecommendedAction.Destination.Prefill == nil {
			t.Fatal("composer intent lost")
		}
		if (*got.RecommendedAction.Destination.Prefill)[prefillSubject] != "" {
			t.Fatalf("%s invented a subject", language)
		}
		if got.Headline == "" || len(got.Evidence) != 1 || got.Evidence[0].Label == "" {
			t.Fatal("unnamed task lost display caption")
		}
	}
}

func TestUndatedTaskUsesTheRecordDayInEveryLanguage(t *testing.T) {
	task := commonapi.Activity{Kind: "task", OccurredAt: time.Date(2026, 8, 3, 20, 0, 0, 0, time.UTC)}
	for _, language := range []string{"en", "de", "vi"} {
		said := momentCopyFor(language)
		said.zone = time.FixedZone("UTC+7", 7*60*60)
		if got := said.openPromiseWhyNow(now, task); !strings.Contains(got, "2026-08-04") {
			t.Fatalf("%s used another day: %s", language, got)
		}
	}
}

func TestAnUndatedDayTaskUsesItsOwnDate(t *testing.T) {
	task := commonapi.Activity{
		Kind: "task", OccurredAt: time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC),
		OccurredPrecision: commonapi.OccurredPrecisionOccurredPrecisionDay,
	}
	said := momentCopyFor("en")
	said.zone = time.FixedZone("UTC+14", 14*60*60)
	if got := said.openPromiseWhyNow(now, task); !strings.Contains(got, "2026-08-03") {
		t.Fatalf("a day task logged on 3 Aug reads %q", got)
	}
}

// 23:00 and 01:00 in Bangkok share a UTC date. Only the record zone makes it tomorrow.
func TestADeadlineAfterMidnightIsDueTomorrowInTheRecordZone(t *testing.T) {
	bangkok := time.FixedZone("UTC+7", 7*60*60)
	lateEvening := time.Date(2026, 8, 4, 23, 0, 0, 0, bangkok)
	tomorrowMorning := time.Date(2026, 8, 5, 1, 0, 0, 0, bangkok)
	task := commonapi.Activity{Kind: "task", OccurredAt: now, DueAt: &tomorrowMorning}
	claim := contactsapi.ConversationClaim{DueAt: &tomorrowMorning}
	for _, tc := range []struct{ lang, want string }{
		{"en", "Due tomorrow."}, {"de", "Morgen fällig."}, {"vi", "Đến hạn ngày mai."},
	} {
		said := momentCopyFor(tc.lang)
		said.zone = bangkok
		if got := said.openPromiseWhyNow(lateEvening, task); got != tc.want {
			t.Errorf("%s task: %q, want %q", tc.lang, got, tc.want)
		}
		if got := said.openClaimWhyNow(lateEvening, claim); got != tc.want {
			t.Errorf("%s claim: %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestContactEvidenceFallbackCaptionsFollowLanguage(t *testing.T) {
	for _, tc := range []struct{ lang, inbound, outbound, meeting string }{
		{"en", "Their last message", "Last message to them", "Meeting"},
		{"de", "Letzte Nachricht des Kontakts", "Letzte Nachricht an den Kontakt", "die Besprechung"},
		{"vi", "Tin nhắn gần nhất của họ", "Tin nhắn gần nhất gửi cho họ", "Cuộc họp"},
	} {
		said := momentCopyFor(tc.lang)
		if got := said.inboundEvidence(&contactsapi.Contact360{}, now, nil).Label; got != tc.inbound {
			t.Errorf("inbound %s: %s", tc.lang, got)
		}
		if got := said.outboundEvidence(&contactsapi.Contact360{}, now, nil)[0].Label; got != tc.outbound {
			t.Errorf("outbound %s: %s", tc.lang, got)
		}
		page := &contactsapi.Contact360{NextMeeting: &commonapi.Contact360NextMeeting{StartsAt: ahead(24)}}
		meeting, ok := readerAttending(said, page).meetingPrepMoment(readerCtx(), now, page)
		if !ok || meeting.Evidence[0].Label != tc.meeting {
			t.Fatalf("%s meeting fallback: %+v", tc.lang, meeting)
		}
	}
}

// Every colleague who opens the contact reads the gone-quiet copy. Most of
// them sent nothing, so it never says the reader wrote the last message.
func TestTheGoneQuietCopyNeverClaimsTheReaderSentTheLastMessage(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		said := momentCopyFor(language)
		outbound := now.AddDate(0, 0, -40)
		moment, ok := said.goneQuietMoment(readerCtx(), now, &contactsapi.Contact360{LastOutboundAt: &outbound})
		if !ok {
			t.Fatalf("%s: no gone-quiet moment for a 40-day silence", language)
		}
		for _, claim := range []string{"Your last", "Ihre letzte", "của bạn"} {
			if strings.Contains(moment.WhyNow, claim) || strings.Contains(moment.Evidence[0].Label, claim) {
				t.Errorf("%s: %q / %q says the reader sent it", language, moment.WhyNow, moment.Evidence[0].Label)
			}
		}
	}
}

// A day message counts from the date it names. Its stored noon UTC is already
// the next morning in Kiritimati, which would make each count a day short.
func TestADayMessageCountsFromItsOwnDate(t *testing.T) {
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	said := momentCopyFor("en")
	said.zone = kiritimati
	read := time.Date(2026, 8, 20, 9, 0, 0, 0, kiritimati)
	day := commonapi.OccurredPrecisionOccurredPrecisionDay
	outbound := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC).AddDate(0, 0, -40)
	quiet, ok := said.goneQuietMoment(readerCtx(), read,
		&contactsapi.Contact360{LastOutboundAt: &outbound, LastOutboundPrecision: &day})
	if !ok || !strings.Contains(quiet.Headline, "40 days") {
		t.Fatalf("a day message sent 40 days ago reads %q, want 40 days", quiet.Headline)
	}

	// 23:00 on 19 Aug in Kiritimati, 39 dates after the day message.
	inbound := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	back, ok := said.reEngagedMoment(readerCtx(), read, &contactsapi.Contact360{
		LastOutboundAt: &outbound, LastOutboundPrecision: &day, LastLiveInboundAt: &inbound,
	})
	if !ok || !strings.Contains(back.Headline, "39 days") {
		t.Fatalf("a reply 39 days after a day message reads %q, want 39 days", back.Headline)
	}
}

// The headline and the explanation count from one anchor, the last outbound.
// An older reply from them must not give the headline a second, larger age.
func TestTheGoneQuietHeadlineAndExplanationCountFromOneDate(t *testing.T) {
	outbound := now.AddDate(0, 0, -10)
	olderReply := now.AddDate(0, 0, -60)
	quiet, ok := momentCopyFor("en").goneQuietMoment(readerCtx(), now,
		&contactsapi.Contact360{LastOutboundAt: &outbound, LastInboundAt: &olderReply})
	if !ok {
		t.Fatal("no gone-quiet moment for a 10-day-old unanswered message")
	}
	for _, said := range []string{quiet.Headline, quiet.WhyNow} {
		if !strings.Contains(said, "10 days") || strings.Contains(said, "60 days") {
			t.Errorf("%q does not count from the last outbound (10 days)", said)
		}
	}
	if !strings.Contains(quiet.WhyNow, "messages you can access") {
		t.Errorf("%q does not qualify the absence by what the reader can access", quiet.WhyNow)
	}
}
