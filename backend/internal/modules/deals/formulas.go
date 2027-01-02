// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The stalled-deal rule: a deterministic boolean over the deal's idle base
// (IdleSinceSQL), stable under a fixed clock. "The customer asked us to wait" and "a meeting is booked
// ahead" suppress it. The Go predicate stamps the wire flag and the SQL clause
// filters lists. TestDealsByStageStalledFilterAgreesWithIsStalled (compose
// package, integration lane) keeps the two from drifting.

import (
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/idlebase"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// StalledThresholdDays is the §8 tunable: open deals idle longer than
// this are stalled unless a wait suppresses it. It is the answer to "has this
// deal stalled" — a status the whole product agrees on.
const StalledThresholdDays = 60

// QuietThresholdDays is a shorter idle window for surfaces that want to notice
// a deal going quiet BEFORE it meets the stalled bar — a morning queue nudging
// a rep at three weeks rather than reporting a two-month-old fact.
//
// It is a second THRESHOLD, never a second predicate: IsQuietFor and QuietSQL
// below take the window as an argument, so the rule itself does not fork. A
// surface asking at this window is asking the same question with a different
// patience, which is why the copy beside it must name the window it used —
// "quiet 19 days" and "stalled" are different claims about the same deal.
const QuietThresholdDays = 19

// IsStalled is IsQuietFor at the stalled threshold. waitUntil is PauseEndsSQL,
// meetingAhead MeetingAheadSQL and seatTouch SeatTouchSQL, all read with
// lastActivityAt. Idle compares UTC instants, never calendar days.
func IsStalled(status string, createdAt time.Time, lastActivityAt, seatTouch, waitUntil *time.Time, meetingAhead bool, now time.Time) bool {
	return IsQuietFor(StalledThresholdDays, status, createdAt, lastActivityAt, seatTouch, waitUntil, meetingAhead, now)
}

// IdleSinceSQL is idlebase.SinceTouched with SeatTouchSQL at instant. greatest skips
// the NULL of a deal no seat has touched.
func IdleSinceSQL(alias, instant string) string {
	return "greatest(" + idlebase.SQL(alias) + ", " + SeatTouchSQL(alias, instant) + ")"
}

// SeatTouchSQL is the newest exchange at instant with a contact seated on the
// deal, wherever it was filed, or NULL: the seatTouch IsQuietFor takes.
func SeatTouchSQL(alias, instant string) string {
	return "(SELECT max(seat_touch.occurred_at) " + seatTouchesSQL(alias, instant) + ")"
}

// seatTouchesSQL is the `FROM` and `WHERE` of the exchanges with the deal's seats
// that count at instant. An exchange judged unrelated or uncertain for this
// deal does not count, nor does a personal one or one no human wrote. Neither
// does a meeting nothing says is about the deal.
func seatTouchesSQL(alias, instant string) string {
	deal := dealTable
	if alias != "" {
		deal = alias
	}
	return `FROM relationship seat
		JOIN activity_link seat_link ON seat_link.contact_id = seat.contact_id
		JOIN activity seat_touch ON seat_touch.id = seat_link.activity_id
		WHERE seat.deal_id = ` + deal + `.id AND ` + dealseat.CurrentAtSQL("seat", instant) + `
		  AND seat_touch.archived_at IS NULL AND ` + auth.ActivityReadableClause("seat_touch") + `
		  AND ` + auth.WorkspaceAudienceSQL("seat_touch") + `
		  AND ` + relstrength.InteractionCountsAtSQL("seat_touch", instant) + `
		  AND ` + relstrength.DealProgressSQL("seat_touch", deal+".id")
}

// IsQuietFor is IsStalled with the idle window named by the caller. Every rule
// bar the number is identical — a closed deal is never quiet, an explicit
// deferral suppresses it, and idle is measured the same way.
//
// Held by: TestIsQuietForIsTheSameRuleAtADifferentWindow
// (backend/internal/modules/deals/formulas_test.go), which asserts the two
// answer identically across the idle range rather than trusting the delegation.
func IsQuietFor(days int, status string, createdAt time.Time, lastActivityAt, seatTouch, waitUntil *time.Time, meetingAhead bool, now time.Time) bool {
	if DealStatus(status) != DealOpen {
		return false // closed deals never stall
	}
	if now.Sub(idlebase.SinceTouched(createdAt, lastActivityAt, seatTouch)) <= time.Duration(days)*24*time.Hour {
		return false
	}
	return !QuietSuppressed(waitUntil, meetingAhead, now)
}

// QuietSuppressed says a running pause or a meeting booked ahead silences every
// "gone quiet" rule at now, whatever its window. waitUntil is PauseEndsSQL's
// instant; meetingAhead is MeetingAheadSQL's answer.
func QuietSuppressed(waitUntil *time.Time, meetingAhead bool, now time.Time) bool {
	return meetingAhead || (waitUntil != nil && now.Before(*waitUntil))
}

// QuietSuppressedSQL is QuietSuppressed judged at the SQL instant named. It is
// never NULL, so a caller may scan it into a bool.
func QuietSuppressedSQL(alias, instant string) string {
	return fmt.Sprintf(`(%[1]s OR (%[2]swait_until IS NOT NULL AND %[3]s < %[4]s))`,
		MeetingAheadSQL(alias), columnPrefix(alias), instant, PauseEndsSQL(alias))
}

// StalledSQL is the list-filter spelling of IsStalled (true branch);
// callers negate it for stalled=false. Takes the query's table alias —
// deal_read.go's own list query reads the unaliased `deal` table (alias
// ""), but a caller that JOINs a table sharing a column name this
// expression touches (compose/report.go's deals-by-stage joins `stage`,
// which also has created_at) MUST qualify every column or the reference
// is ambiguous SQL, not merely wrong. One spelling, parameterized, rather
// than a second copy that only agrees by accident.
func StalledSQL(alias string) string {
	return QuietSQL(alias, StalledThresholdDays)
}

// QuietSQL is StalledSQL with the idle window named by the caller — the SQL
// half of IsQuietFor, and the same one-spelling rule. The window is an int
// formatted into an interval literal rather than a bound parameter because
// this expression is composed into larger statements whose placeholders are
// numbered by their own callers; an int is not attacker-reachable.
func QuietSQL(alias string, days int) string {
	return quietAtSQL(alias, days, "now()")
}

// quietAtSQL is QuietSQL judged at the instant the SQL expression instant names.
// The seat arm is IdleSince's later seat touch, asked as an EXISTS so a list
// stops at the first exchange inside the window.
func quietAtSQL(alias string, days int, instant string) string {
	bound := fmt.Sprintf("%s - interval '%d days'", instant, days)
	return fmt.Sprintf(`(%[1]sstatus = 'open'
		AND %[2]s < %[3]s
		AND NOT EXISTS (SELECT 1 %[4]s
		  AND seat_touch.occurred_at >= %[3]s) -- occurred_at raw: IsQuietFor measures the same stored instant
		AND NOT %[5]s)`,
		columnPrefix(alias), idlebase.SQL(alias), bound, seatTouchesSQL(alias, instant), QuietSuppressedSQL(alias, instant))
}

// PauseEndsSQL is the instant a deal's pause ends. That is the start of the
// picked wait_until day in the owner's own time zone. The installation's zone
// applies when the owner has none. The function deal_pause_ends_at holds the rule.
// Every reader compares this instant, so none cuts the day at UTC midnight.
// The zone is the owner's, not the viewer's, so all readers judge one deal alike.
func PauseEndsSQL(alias string) string {
	if alias == "" {
		alias = dealTable
	}
	return "deal_pause_ends_at(" + alias + ")"
}

// MeetingAheadSQL is true when the deal has a meeting nobody called off that
// its stored clock has not reached. That is a meeting still to come, or one
// that started before the refold job moved the clock to it. The
// audience is spelled as in last_activity_of_deal, so a meeting only some
// colleagues may see changes no number everyone reads. A personal meeting, or
// one nothing says is about the deal, defers nothing
// (relstrength.DealProgressSQL).
func MeetingAheadSQL(alias string) string {
	deal := "deal"
	if alias != "" {
		deal = alias
	}
	return `EXISTS (SELECT 1 FROM activity_link ahead_link
		JOIN activity ahead ON ahead.id = ahead_link.activity_id
		WHERE ahead_link.deal_id = ` + deal + `.id AND ahead.archived_at IS NULL
		  AND ahead.kind = 'meeting' AND ` + relstrength.MeetingNotCalledOffSQL("ahead") +
		auth.OriginIsEngagement("ahead") + ` AND ` + auth.WorkspaceAudienceSQL("ahead") + ` AND ` + relstrength.DealProgressSQL("ahead", "ahead_link.deal_id") + `
		  AND coalesce(` + deal + `.last_activity_at, '-infinity') < ahead.occurred_at -- occurred_at raw: the stored clock holds an occurred_at
		)`
}

// LastActivityDaySQL says the activity the deal's stored clock names is a day
// entry, so days since it count from its own date. The clock holds that row's
// occurred_at, which is how the row is found.
func LastActivityDaySQL(deal string) string {
	return occurredday.ClockIsDaySQL(occurredday.LinkedClockRowsSQL("deal_id", deal+".id",
		occurredday.DealClockAdmitsSQL(deal+".id")), deal+".last_activity_at")
}

// PartnerSourcedSQL is the list-filter spelling of "this deal is
// partner-sourced" (true branch); callers negate it for
// partner_sourced=false. Attribution presence, not a value match — same
// alias-qualification reason as StalledSQL: a caller that joins another
// table sharing a column name this expression touches must qualify it or
// the reference is ambiguous SQL.
func PartnerSourcedSQL(alias string) string {
	return columnPrefix(alias) + "partner_company_id IS NOT NULL"
}

// columnPrefix renders a query's table alias as a column prefix — "" for
// deal_read.go's own unaliased query, "t." for a caller that names it.
func columnPrefix(alias string) string {
	if alias == "" {
		return ""
	}
	return alias + "."
}
