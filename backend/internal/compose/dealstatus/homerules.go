// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// What Home needs from a stored standing beyond its state. That is the fixed
// sentence the row says, the order of the list and the day an item is due.
// The state itself stays with standingOf and StateAt.

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

var homeWords = struct {
	Request, RequestOverdue, Task, TaskOverdue                                              langcopy.Phrase
	Meeting, Check, Readiness, Exchange, Waiting, WaitingSince, Held, Scheduled, ActNowNone langcopy.Phrase
	WindowPassed, Pending, Paused, PastForecast                                             langcopy.Phrase
}{
	PastForecast:   langcopy.Phrase{En: "The expected close date of %s has passed.", De: "Das erwartete Abschlussdatum %s ist verstrichen.", Vi: "Đã qua ngày dự kiến chốt giao dịch %s."},
	Pending:        langcopy.Phrase{En: "Not assessed yet.", De: "Noch nicht eingeschätzt.", Vi: "Chưa đánh giá."},
	Paused:         langcopy.Phrase{En: "Follow-up resumes %s.", De: "Nachfassen geht %s weiter.", Vi: "Tiếp tục liên hệ %s."},
	Request:        langcopy.Phrase{En: "The buyer's request is due %s.", De: "Die Anfrage der Käuferseite ist %s fällig.", Vi: "Yêu cầu của bên mua đến hạn %s."},
	RequestOverdue: langcopy.Phrase{En: "The buyer's request is overdue.", De: "Die Anfrage der Käuferseite ist überfällig.", Vi: "Yêu cầu của bên mua đã quá hạn."},
	Task:           langcopy.Phrase{En: "An open task is due %s.", De: "Eine offene Aufgabe ist %s fällig.", Vi: "Một việc cần làm đến hạn %s."},
	TaskOverdue:    langcopy.Phrase{En: "An open task is overdue.", De: "Eine offene Aufgabe ist überfällig.", Vi: "Một việc cần làm đã quá hạn."},
	Meeting:        langcopy.Phrase{En: "A meeting is booked %s.", De: "Eine Besprechung ist %s geplant.", Vi: "Cuộc họp đã được lên lịch %s."},
	Check:          langcopy.Phrase{En: "Margince checks this deal again %s.", De: "Margince prüft diesen Deal %s erneut.", Vi: "Margince sẽ xem lại deal này %s."},
	Readiness:      langcopy.Phrase{En: "The buyer shows readiness to buy in %d separate messages. A call is suggested.", De: "Die Käuferseite zeigt in %d getrennten Nachrichten Kaufbereitschaft. Ein Anruf wird vorgeschlagen.", Vi: "Bên mua thể hiện sẵn sàng mua trong %d tin nhắn riêng biệt. Nên gọi điện."},
	Exchange:       langcopy.Phrase{En: "Review the message.", De: "Prüfe die Nachricht.", Vi: "Xem lại tin nhắn."},
	Waiting:        langcopy.Phrase{En: "No next step recorded.", De: "Kein nächster Schritt eingetragen.", Vi: "Chưa ghi nhận bước tiếp theo."},
	WaitingSince:   langcopy.Phrase{En: "The last exchange was %s.", De: "Der letzte Austausch war %s.", Vi: "Trao đổi gần nhất là %s."},
	Held:           langcopy.Phrase{En: "Some activity on this deal is unavailable.", De: "Einige Aktivitäten zu diesem Deal sind nicht verfügbar.", Vi: "Một số hoạt động của giao dịch này không hiển thị."},
	Scheduled:      langcopy.Phrase{En: "Next date: %s.", De: "Nächster Termin: %s.", Vi: "Mốc tiếp theo: %s."},
	WindowPassed:   langcopy.Phrase{En: "The buyer's window has passed. Offer a new time.", De: "Das Zeitfenster der Käuferseite ist vorbei. Biete einen neuen Termin an.", Vi: "Khung giờ bên mua đã qua. Hãy đề xuất một thời điểm mới."},
	ActNowNone:     langcopy.Phrase{En: "This deal needs you today.", De: "Dieser Deal braucht dich heute.", Vi: "Deal này cần bạn hôm nay."},
}

// HomeEvidence records which facts can support the sentence for this reader.
type HomeEvidence struct {
	PastForecast *time.Time
	Withheld     bool
	Stored       bool
	Newest       time.Time
	PauseEndsAt  *time.Time
}

// DescribeForecast keeps the label and the sentence on the owner's day.
// A held deal still shows its date but makes no request to change it.
func (facts *HomeEvidence) DescribeForecast(row *commonapi.HomeDealRow, d deals.HomeDeal, now time.Time, ownerZone *time.Location, held bool) {
	if d.ForecastClose == nil {
		return
	}
	past := d.PastForecast(now, ownerZone)
	row.ExpectedCloseDate = deals.WireDate(d.ForecastClose)
	row.ExpectedClosePast = &past
	if past && !held {
		facts.PastForecast = d.ForecastClose
	}
}

// HomeSaid is a row's sentence. StatesAbsence marks one that only says what is
// not recorded, not assessed or not readable.
type HomeSaid struct {
	Text          string
	StatesAbsence bool
}

// Sentence is the row's sentence as Home serves it.
func (said HomeSaid) Sentence(madeAt time.Time) commonapi.HomeDealSentence {
	sentence := commonapi.HomeDealSentence{Text: said.Text, MadeBy: commonapi.HomeDealSentenceMadeByRule, MadeAt: madeAt}
	if said.StatesAbsence {
		sentence.StatesAbsence = new(true)
	}
	return sentence
}

// HomeContext applies the visibility and pause of the deal before describing
// the latest exchange. An exchange alone says nothing about who should reply.
func HomeContext(language string, now time.Time, loc *time.Location, shown Shown, readiness int, facts HomeEvidence) HomeSaid {
	said := statusCopyFor(language)
	switch {
	case facts.Withheld:
		return HomeSaid{Text: said.Say(homeWords.Held), StatesAbsence: true}
	case facts.PauseEndsAt != nil:
		return HomeSaid{Text: fmt.Sprintf(said.Say(homeWords.Paused), said.until(daysUntil(now, loc, facts.PauseEndsAt)))}
	case facts.PastForecast != nil && (shown.State == StateWaiting || shown.State == StateReview):
		return HomeSaid{Text: fmt.Sprintf(said.Say(homeWords.PastForecast), facts.PastForecast.Format(time.DateOnly))}
	case !facts.Stored:
		return HomeSaid{Text: said.Say(homeWords.Pending), StatesAbsence: true}
	}
	return HomeSentence(language, now, loc, shown.WithLatestExchange(facts.Newest), readiness, false)
}

// WithLatestExchange dates the waiting sentence without changing the evidence on the row.
func (shown Shown) WithLatestExchange(newest time.Time) Shown {
	if shown.State == StateWaiting && (shown.Source.Kind == SourceExchange || shown.Source.Kind == SourceNone) &&
		!newest.IsZero() && (shown.EventAt == nil || newest.After(*shown.EventAt)) {
		shown.Source.Kind, shown.EventAt = SourceExchange, &newest
	}
	return shown
}

// HomeSentence is the one sentence a Home row says, from the fixed rules: the
// state and the source the standing rests on. withheld says the standing rests
// on an exchange the reader may not open.
func HomeSentence(language string, now time.Time, loc *time.Location, shown Shown, readiness int, withheld bool) HomeSaid {
	said := statusCopyFor(language)
	if withheld {
		return HomeSaid{Text: said.Say(homeWords.Held), StatesAbsence: true}
	}
	switch {
	case WindowPassed(shown, now):
		return HomeSaid{Text: said.Say(homeWords.WindowPassed)}
	case shown.State == StateSuggested:
		return HomeSaid{Text: fmt.Sprintf(said.Say(homeWords.Readiness), max(readiness, suggestionMinReadiness))}
	case shown.State == StateReview:
		return HomeSaid{Text: said.Say(homeWords.Exchange)}
	case shown.State == StateWaiting:
		if shown.Source.Kind == SourceExchange && shown.EventAt != nil {
			return HomeSaid{Text: fmt.Sprintf(said.Say(homeWords.WaitingSince), said.spell(-daysUntil(now, loc, shown.EventAt)))}
		}
		return HomeSaid{Text: said.Say(homeWords.Waiting), StatesAbsence: true}
	case shown.DueAt == nil:
		return HomeSaid{Text: said.Say(homeWords.ActNowNone)}
	}
	words, dated := homeDueWords(shown, deadline.DayPassed(*shown.DueAt, now, loc))
	if !dated {
		return HomeSaid{Text: said.Say(words)}
	}
	return HomeSaid{Text: fmt.Sprintf(said.Say(words), said.until(daysUntil(now, loc, shown.DueAt)))}
}

// WindowPassed says the buyer named a time of day, and it is behind us. The
// row then asks for a new time instead of keeping the old deadline. It is a
// reading of the clock, so a row changes at that instant with no write.
func WindowPassed(shown Shown, now time.Time) bool {
	return shown.State == StateActNow && shown.Owner == OwnerBuyer && shown.DueHasTime &&
		shown.Source.Kind == SourceRequest && deadline.Passed(shown.DueAt, now)
}

// homeDueWords picks the phrase for a standing with a due day. dated says the
// phrase takes that day.
func homeDueWords(shown Shown, overdue bool) (words langcopy.Phrase, dated bool) {
	if shown.State == StateScheduled {
		return homeWords.Scheduled, true
	}
	var due, late langcopy.Phrase
	switch shown.Source.Kind {
	case SourceRequest:
		due, late = homeWords.Request, homeWords.RequestOverdue
	case SourceTask:
		due, late = homeWords.Task, homeWords.TaskOverdue
	case SourceMeeting:
		return homeWords.Meeting, true
	case SourceReview:
		return homeWords.Check, true
	default:
		return homeWords.ActNowNone, false
	}
	if overdue {
		return late, false
	}
	return due, true
}

// daysUntil counts calendar days in loc from now's day to the due day, so a
// change of clocks between them does not move the count.
func daysUntil(now time.Time, loc *time.Location, due *time.Time) int {
	if due == nil {
		return 0
	}
	return -occurredday.DaysSince(occurredday.Moment{At: *due}, now, loc)
}

// HomeEntry is one deal in the order Home lists them.
type HomeEntry struct {
	DealID ids.UUID
	// Loc is the deal owner's zone, which ends the day an undated Act now
	// falls on. Nil reads the zone OrderHome is given.
	Loc   *time.Location
	Shown Shown
	// Soft is the summed weight of the deal's softer readiness signals. It
	// breaks a tie inside a state and decides nothing else.
	Soft float64
	// Colleague says the deal belongs to somebody else than the reader. Those
	// deals are listed after the reader's own.
	Colleague bool
}

// stateRank is the place of a state in the list: the order the states win in.
func stateRank(state State) int {
	switch state {
	case StateActNow:
		return 0
	case StateSuggested:
		return 1
	case StateReview:
		return 2
	case StateScheduled:
		return 3
	default:
		return 4
	}
}

// OrderHome sorts entries in the order Home lists deals: the reader's own
// first, then a colleague's, each group by state in the order states win.
// Act now goes by due time, and one without a time sorts at the end of today.
// Suggested goes by suggested time, Review by newest event, Scheduled and
// Waiting by next date with undated last. Ties fall to the softer readiness
// signals, then to the deal id so one read is stable.
func OrderHome(entries []HomeEntry, now time.Time, loc *time.Location) {
	endOfToday := func(e HomeEntry) time.Time {
		if e.Loc != nil {
			return dayEnd(now, e.Loc)
		}
		return dayEnd(now, loc)
	}
	slices.SortStableFunc(entries, func(a, b HomeEntry) int {
		if c := cmp.Compare(boolRank(a.Colleague), boolRank(b.Colleague)); c != 0 {
			return c
		}
		if c := cmp.Compare(stateRank(a.Shown.State), stateRank(b.Shown.State)); c != 0 {
			return c
		}
		byEvent := func() int { return newestFirst(a.Shown.EventAt, b.Shown.EventAt) }
		var c int
		switch a.Shown.State {
		case StateActNow:
			c = compareTimes(orDefault(a.Shown.DueAt, endOfToday(a)), orDefault(b.Shown.DueAt, endOfToday(b)))
		case StateSuggested:
			c = compareTimes(a.Shown.DueAt, b.Shown.DueAt)
			if c == 0 {
				c = byEvent()
			}
		case StateReview:
			c = byEvent()
		default:
			// Scheduled and Waiting rest on no request, so a softer signal may lift
			// a deal above one whose last exchange is newer.
			c = compareTimes(a.Shown.DueAt, b.Shown.DueAt)
			if c == 0 {
				c = cmp.Compare(b.Soft, a.Soft)
			}
			if c == 0 {
				c = byEvent()
			}
		}
		if c != 0 {
			return c
		}
		if c := cmp.Compare(b.Soft, a.Soft); c != 0 {
			return c
		}
		return slices.Compare(a.DealID[:], b.DealID[:])
	})
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func orDefault(t *time.Time, fallback time.Time) *time.Time {
	if t == nil {
		return &fallback
	}
	return t
}

// compareTimes orders two optional times, the earlier first and a nil one last.
func compareTimes(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return a.Compare(*b)
}

// newestFirst orders two optional times, the later first and a nil one last.
func newestFirst(a, b *time.Time) int {
	if a == nil || b == nil {
		return compareTimes(a, b)
	}
	return b.Compare(*a)
}
