// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package stateddeadline

import (
	"testing"
	"time"
)

var sentThursday = Day{2026, time.October, 22}

func TestADeadlineWordFollowedByOneDayStatesThatDay(t *testing.T) {
	for text, want := range map[string]string{
		"Request for materials | Deadline: 2026-10-26":      "2026-10-26",
		"Please send the logo | Deadline: 27 October":       "2026-10-27",
		"Bitte bis 30.10.2026 zurückschicken":               "2026-10-30",
		"Could you send it by Friday, October 30?":          "2026-10-30",
		"Unterlagen fällig am 3. November 2026":             "2026-11-03",
		"Deadline: 5 Jan":                                   "2027-01-05",
		"We need the signed copy no later than 2 November.": "2026-11-02",
	} {
		got, ok := In(text, sentThursday)
		if !ok || got.String() != want {
			t.Errorf("In(%q) = %s, %v; want %s", text, got, ok, want)
		}
	}
}

func TestNoDeadlineWordOrNoSingleDayStatesNothing(t *testing.T) {
	for _, text := range []string{
		"Meeting notes from 27 October",
		"Please send it before 30 October",
		"Deadline: 10/11/2026",
		"Deadline: 31 April 2026",
		"Please reply by email",
		"My hobby 2026-10-26 is painting",
		"Overdue 30.10.2026",
		"Deadline: next week",
		"",
	} {
		if got, ok := In(text, sentThursday); ok {
			t.Errorf("In(%q) = %s; want no day", text, got)
		}
	}
}

func TestThisWeekIsTheFridayOfTheWeekItWasWrittenIn(t *testing.T) {
	for sent, want := range map[Day]string{
		{2026, time.October, 19}: "2026-10-23",
		sentThursday:             "2026-10-23",
		{2026, time.October, 23}: "2026-10-23",
		{2026, time.October, 25}: "2026-10-23",
	} {
		got, ok := ThisWeek("I will send it to you this week to sign.", sent, nil)
		if !ok || got.String() != want {
			t.Errorf("ThisWeek sent %s = %s, %v; want %s", sent, got, ok, want)
		}
	}
	for _, words := range []string{"next week", "diese Woche", "tuần này", "by the end of the week"} {
		_, ok := ThisWeek(words, sentThursday, nil)
		if ok != (words != "next week") {
			t.Errorf("ThisWeek(%q) = %v", words, ok)
		}
	}
}

func TestThisWeekEndsOnTheSendersLastWorkingDay(t *testing.T) {
	got, ok := ThisWeek("this week", sentThursday, []int{1, 2, 3, 4})
	if !ok || got.String() != "2026-10-22" {
		t.Fatalf("a Monday-to-Thursday week ends %s, %v; want 2026-10-22", got, ok)
	}
	got, ok = ThisWeek("this week", sentThursday, []int{1, 2, 3, 4, 5, 6})
	if !ok || got.String() != "2026-10-24" {
		t.Fatalf("a six-day week ends %s, %v; want 2026-10-24", got, ok)
	}
}

func TestTodayAndTomorrowAfterADeadlineWordCountFromTheSentDay(t *testing.T) {
	for text, want := range map[string]string{
		"Please answer by today.":       "2026-10-22",
		"Please answer by tomorrow.":    "2026-10-23",
		"Bitte antworten Sie bis heute": "2026-10-22",
		"Bitte bis morgen antworten":    "2026-10-23",
		"Hạn hôm nay":                   "2026-10-22",
		"Hạn ngày mai":                  "2026-10-23",
	} {
		got, ok := In(text, sentThursday)
		if !ok || got.String() != want {
			t.Errorf("In(%q) = %s, %v; want %s", text, got, ok, want)
		}
	}
	for _, text := range []string{"We spoke today.", "Let us talk tomorrow.", "Morgen sehen wir uns."} {
		if got, ok := In(text, sentThursday); ok {
			t.Errorf("In(%q) = %s; want no deadline without a deadline word", text, got)
		}
	}
	if got, ok := In("Please answer by today.", Day{}); ok {
		t.Errorf("a relative day with no sent day gave %s", got)
	}
}

func TestADeadlineInWordsIsAsked(t *testing.T) {
	for _, text := range []string{
		"Can you send it by Friday?",
		"Please reply by the end of next week.",
		"Send me the signed offer within eleven days.",
		"Please answer within 3 working days.",
		"We need it before Monday.",
		"Deadline: next week",
		"Please confirm by close of business.",
		"Bitte antworten Sie bis Freitag.",
		"Bitte bis Ende nächster Woche zurückschicken.",
		"Bitte bis zum Monatsende bestätigen.",
		"Bitte innerhalb von zehn Tagen antworten.",
		"Vui lòng trả lời trước thứ Sáu.",
		"Anh gửi lại trong vòng ba ngày nhé.",
		"Vui lòng xác nhận trước cuối tháng.",
		"Please answer by March.",
		"Please send it within the last week of December.",
		"Bitte schick es innerhalb der letzten 3 Tage des Monats.",
		"Please send it within the last week in December.",
		"Bitte schick es innerhalb der letzten 3 Tage im Monat.",
		"Please answer within 3 working days. Last year it took longer.",
		"Hạn chót: năm sau.",
		"Bitte antworten Sie bis Ende März.",
	} {
		if !AskedInWords(text) {
			t.Errorf("AskedInWords(%q) = false; want the deadline it names", text)
		}
	}
}

func TestADayWithoutADeadlineWordOrInThePastAsksNothing(t *testing.T) {
	for _, text := range []string{
		"We met on Friday and talked about the offer.",
		"I stopped by yesterday.",
		"Can you send the offer back?",
		"Wir haben uns letzte Woche gesehen.",
		"Chúng tôi đã gặp nhau tuần trước.",
		"Please reply by email.",
		"We met last March.",
		"We met within the last 3 days.",
		"We met within the past week of December.",
		"We met within the last week in May.",
		"Wir haben uns innerhalb der vergangenen Woche des Monats getroffen.",
		"Wir haben in den letzten 3 Tagen telefoniert.",
		"Wir haben uns innerhalb der letzten drei Tage getroffen.",
		"Chúng tôi đã gặp nhau trong vòng ba ngày qua.",
		"Hạn chót: năm ngoái.",
		"",
	} {
		if AskedInWords(text) {
			t.Errorf("AskedInWords(%q) = true; want no deadline", text)
		}
	}
}
