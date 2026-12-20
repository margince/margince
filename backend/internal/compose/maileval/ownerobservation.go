// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

var (
	ownerCalendar       = regexp.MustCompile(`(?i)^(invitation|canceled event|accepted|declined|updated invitation|einladung|angenommen|abgelehnt|zusagen|absage|akzeptiert|event updated|tentative|meeting invitation|cancelled):`)
	ownerSignature      = regexp.MustCompile(`(?i)docusign|hellosign|signature requested|review and sign|signing link|signatur angefordert|bitte unterzeichnen|has requested a signature|sign electronically|unterzeichnung|signing invitation|signature request`)
	ownerService        = regexp.MustCompile(`(?i)comment|kommentar|mention|erwähnt|shared (?:a|with)|document|folder|spreadsheet|presentation`)
	ownerMarketing      = regexp.MustCompile(`(?i)unsubscribe|book (a|your) demo|opt.out|newsletter|abmelden|click here|view (this|in) (email|your browser)|sales outreach|remove you from|no longer wish|stop receiving|our platform`)
	ownerSecurity       = regexp.MustCompile(`(?i)passcode|one.time (?:password|code)|verification code|security alert|security code|access token|password (?:reset|change)|security notification|sign.in attempt|bestätigungscode|sicherheitswarnung|account security|2fa|two.factor authentication|otp code|reset your password|authentication code|login code`)
	ownerSensitive      = regexp.MustCompile(`(?i)confidential|vertraulich|privileged|nda\b|geheim|secret|^private\b|do not forward|private and personal|strictly private`)
	ownerPersonnel      = regexp.MustCompile(`(?i)payroll|personnel|salary|bonus|compensation|bewerb|employment|lebenslauf|recruit|hiring|application|\bcv\b|candidate|interview|gehalt|termination|performance review|arbeitsvertrag|payslip|job offer|onboarding`)
	ownerFinancial      = regexp.MustCompile(`(?i)invest|funding|capital|shareholder|financ|tax|steuer|bank|m&a|loans?|valuation|equity|\bboard\b|fundrais|acqui[rs]|audit|beteiligung|anteile|gesellschaft|finanz|geschäftsführer|term sheet|cap table|balance sheet|dividend|equity|convertible|merger`)
	ownerLegal          = regexp.MustCompile(`(?i)lawyer|legal|litigation|counsel|anwalt|kanzlei|notar|gericht|dispute|lawsuit|settlement`)
	ownerAcknowledgment = regexp.MustCompile(`(?i)^(okay|ok|thanks|thank you|danke|vielen dank|noted|cheers|done)[!. ]*$`)
	ownerThread         = regexp.MustCompile(`(?i)^\s*(re|aw|tr|wg|fwd?|sv|antwort|antw|r|ré)\s*:`)
)

// ObserveOwnerMail builds the local projection for both capture and recording.
// File names contribute topic cues locally and never enter a provider request.
func ObserveOwnerMail(e activities.MailEvidence, signing bool) (OwnerEvidence, bool) {
	d := e.Delivery
	role := e.Role.Role
	if role == "" {
		role = labelUnknown
	}
	direction := labelInbound
	if d.Sent {
		direction = labelOutbound
	}
	titles := e.Subject + " " + d.FileTitles
	current := e.Subject + " " + e.Authored
	thread := ownerThread.MatchString(e.Subject)
	flags := Signals{
		"authenticated": d.Authenticated, "auto": e.Origin == "machine", "bulk": d.List, "calendar": d.Calendar || ownerCalendar.MatchString(e.Subject),
		"sent": d.Sent, "thread": thread, "reply": thread || len(e.Prior) > 0,
		"forward": mailsubject.IsForward(e.Subject), "document": d.Document, "signature": signing || ownerSignature.MatchString(current),
		"humanFile": e.DocumentState == "unread" && e.Origin == activities.OriginHuman, "service": e.Wrapper != "" || ownerService.MatchString(e.Subject),
		"legal": ownerLegal.MatchString(titles), "personnel": ownerPersonnel.MatchString(titles),
		"financial": ownerFinancial.MatchString(titles), "confidential": capture.ExplicitlyConfidential(e.Subject), "sensitive": ownerSensitive.MatchString(titles),
		"security": ownerSecurity.MatchString(current), "ack": ownerAcknowledgment.MatchString(strings.TrimSpace(e.Authored)),
		marketingCue: ownerMarketing.MatchString(e.Subject + " " + textcut.Runes(e.Authored, 1100)),
	}
	for k, on := range flags {
		if !on {
			delete(flags, k)
		}
	}
	local := OwnerEvidence{Readable: true, Role: role, Direction: direction, Flags: flags}
	return local.WithCurrentText(e.Subject, e.Authored), d.Direction != direction
}
