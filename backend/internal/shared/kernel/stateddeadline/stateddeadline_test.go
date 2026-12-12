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

func TestAClockTimeAfterADeadlineWordIsAMinuteOfTheDay(t *testing.T) {
	for text, want := range map[string]int{
		"Please call before 11:00, we want to sign this week.": 11 * 60,
		"Call me by 11am":                     11 * 60,
		"Call me by 9:30 am":                  9*60 + 30,
		"Call me until 2 pm":                  14 * 60,
		"Call me before 12am":                 0,
		"Bitte rufen Sie vor 11:00 an":        11 * 60,
		"Bitte rufen Sie bis 11 Uhr an":       11 * 60,
		"Bitte rufen Sie bis 11.30 Uhr an":    11*60 + 30,
		"Bitte spätestens um 16:45 melden":    16*60 + 45,
		"Hãy gọi cho tôi trước 11 giờ":        11 * 60,
		"Gọi trước 9:15":                      9*60 + 15,
		"Bitte rufen Sie vor 11:00 Uhr an.":   11 * 60,
		"Deadline: 17:00 today, please sign.": 17 * 60,
	} {
		got, ok := clockTime(text)
		if !ok || got != want {
			t.Errorf("clockTime(%q) = %d, %v; want %d", text, got, ok, want)
		}
	}
}

func TestANumberThatIsNotAClockTimeStatesNone(t *testing.T) {
	for _, text := range []string{
		"Please send it before 30 October",
		"Bis 30.10.2026 zurückschicken",
		"By 5 units at most",
		"We meet at 11:00",
		"Call before 25:00",
		"Call before 13 pm",
		"Call before 10:75",
		"",
	} {
		if got, ok := clockTime(text); ok {
			t.Errorf("clockTime(%q) = %d; want no time", text, got)
		}
	}
}

var nineToFive = Hours{StartMinute: 9 * 60}

func TestARequestNamesItsWindow(t *testing.T) {
	type want struct {
		day   string
		clock int
		timed bool
	}
	for text, w := range map[string]want{
		"Please call before 11:00, we want to sign this week.":     {"2026-10-22", 11 * 60, true},
		"Bitte rufen Sie bis 11 Uhr an, wir wollen unterschreiben": {"2026-10-22", 11 * 60, true},
		"Hãy gọi cho tôi trước 11 giờ":                             {"2026-10-22", 11 * 60, true},
		"Call me next week":                                        {"2026-10-26", 9 * 60, true},
		"Rufen Sie mich nächste Woche an":                          {"2026-10-26", 9 * 60, true},
		"Anh gọi cho em tuần sau nhé":                              {"2026-10-26", 9 * 60, true},
		"Call me next week, before 10:30":                          {"2026-10-26", 10*60 + 30, true},
		"Deadline: 2026-10-26":                                     {"2026-10-26", 0, false},
		"Please answer by Friday, October 30 before 14:00":         {"2026-10-30", 14 * 60, true},
	} {
		got, ok := Request(text, sentThursday, nineToFive)
		if !ok || got.Day.String() != w.day || got.Timed != w.timed || (w.timed && got.Minute != w.clock) {
			t.Errorf("Request(%q) = %+v, %v; want %+v", text, got, ok, w)
		}
	}
}

func TestNextWeekWithADayNamedStatesNoWindow(t *testing.T) {
	for _, text := range []string{
		"Call me next week on Tuesday",
		"Call me next week Tuesday",
		"Rufen Sie mich nächste Woche Dienstag an",
		"Call me Tuesday of next week",
		"Please reply by the end of next week",
		"Bitte bis Ende nächster Woche",
		"Call me this week",
		"We met last week",
		"",
	} {
		if got, ok := Request(text, sentThursday, nineToFive); ok {
			t.Errorf("Request(%q) = %+v; want no window", text, got)
		}
	}
}

func TestNextWeekStartsOnTheFirstWorkingDayOfTheSeller(t *testing.T) {
	got, ok := Request("Call me next week", sentThursday, Hours{StartMinute: 8*60 + 30, Workdays: []int{2, 3, 4, 5}})
	if !ok || got.Day.String() != "2026-10-27" || got.Minute != 8*60+30 {
		t.Fatalf("a Tuesday-to-Friday seller gets %+v, %v; want Tuesday 2026-10-27 at 08:30", got, ok)
	}
	sunday := Day{2026, time.October, 25}
	got, ok = Request("Call me next week", sunday, nineToFive)
	if !ok || got.Day.String() != "2026-10-26" {
		t.Fatalf("a request sent on Sunday gets %+v, %v; want the Monday after it", got, ok)
	}
	if _, ok := Request("Call me next week", Day{}, nineToFive); ok {
		t.Fatal("a request with no sent day named a window")
	}
}

func TestAClockTimeWithADayItCannotPlaceStatesNoWindow(t *testing.T) {
	for _, text := range []string{
		"Call me next week on Tuesday before 10:30",
		"Call me on Friday before 10:30",
		"Call me tomorrow before 10:30",
		"Rufen Sie mich morgen vor 10 Uhr an",
		"Can we talk on 30 October before 10:30?",
	} {
		if got, ok := Request(text, sentThursday, nineToFive); ok {
			t.Errorf("Request(%q) = %+v; want no window, not the sent day", text, got)
		}
	}
}

func TestAClockTimeWithTheSentDayNamedKeepsTheSentDay(t *testing.T) {
	for _, text := range []string{
		"Call me today before 10:30",
		"Guten Morgen, bitte rufen Sie bis 10:30 an",
		"Please call before 10:30, we want to sign this week.",
		"Bitte bis 10:30 anrufen, wir wollen diese Woche unterschreiben",
	} {
		got, ok := Request(text, sentThursday, nineToFive)
		if !ok || got.Day.String() != "2026-10-22" || got.Minute != 10*60+30 {
			t.Errorf("Request(%q) = %+v, %v; want 2026-10-22 at 10:30", text, got, ok)
		}
	}
}
