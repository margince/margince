// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package calendarmethod

import (
	"regexp"
	"strings"
)

// A guest can write a question in a REPLY. Only a bare response or a
// provider's stock acknowledgement is safe to discard, never the subject alone.
const (
	replyMethod   = "REPLY"
	responseTitle = `^(event )?(accepted|declined|tentative(ly accepted)?|zugesagt|abgelehnt|mit vorbehalt|[Đđ]ã chấp nhận|[Đđ]ã từ chối|có thể tham dự)\s*:`
	headers       = `^\s*((from|to|cc|sent|subject|date):[^\r\n]*[\r\n]+)*\s*`
	replyText     = `([^\r\n!?.]{1,100} )?((has )?(tentatively )?(accepted|declined)( (your|this|the) invitation( to the event)?)?|hat (die einladung )?(zugesagt|abgelehnt|mit vorbehalt zugesagt)|đã (chấp nhận|từ chối)( lời mời này)?)`
	// The organizer copy can repeat the whole meeting description. Match
	// both ends so that guest comments above or below it still reach review.
	stamp         = `(Mon|Tue|Wed|Thu|Fri|Sat|Sun)[a-z]*,? [a-z]+ [0-9]{1,2},[^\r\n!?]*`
	organizerCopy = `[\r\n]+[^\r\n!?]*Time - [^\r\n!?]+\s+((Location|Join|Description|Organizer|Guests|Google Meet|When|Where)[\s\S]*)?` +
		`~~//~~\s+Sent by Google Calendar:\s+https://calendar\.google\.com/calendar/\s+You are receiving this email because you are the event organizer\.`
	eventStamp   = `(: [^\r\n!?]+, scheduled [^\r\n!?]+|\.[\r\n]+[^\r\n!?]+[\r\n]+` + stamp + `(` + organizerCopy + `)?)`
	responseBody = headers + `(` + replyText + `(` + eventStamp + `|[.:]?))?\s*$`
)

var (
	titlePattern = regexp.MustCompile("(?i)" + responseTitle)
	bodyPattern  = regexp.MustCompile("(?i)" + responseBody)
)

// IsNotice separates calendar traffic from messages that need a human reply.
func IsNotice(method, subject, body string) bool {
	return IsInvitation(method) || (method == replyMethod && titlePattern.MatchString(subject) && bodyPattern.MatchString(body))
}

// InvitationSQL is IsInvitation for the activity under alias.
func InvitationSQL(alias string) string {
	return "coalesce(" + alias + ".calendar_method, '') IN ('" + strings.Join(invitations, "', '") + "')"
}

// NoticeSQL mirrors IsNotice. A CASE avoids reading the body of ordinary mail.
func NoticeSQL(alias string) string {
	return "(CASE WHEN " + alias + ".calendar_method='" + replyMethod + "' THEN coalesce(" + alias + ".subject,'') ~* '" + responseTitle + "' AND coalesce(" + alias + ".body,'') ~* '" + responseBody + "' ELSE " + InvitationSQL(alias) + " END)"
}
