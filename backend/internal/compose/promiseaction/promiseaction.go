// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package promiseaction recognizes promises in quoted meeting evidence.
package promiseaction

import (
	"regexp"
	"slices"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

var (
	beforeInvite      = regexp.MustCompile(`(?i)\bsend\s+(.+?)\s+(?:an?\s+)?(?:calendar\s+)?invit(?:e|ation)\b`)
	genericGuest      = regexp.MustCompile(`(?i)^(?:for|on|at|the|a|an|our|your|my|their|us|me|them|you|him|her|everyone|tomorrow|next|this|all|team|demo|meeting|call)\b`)
	invitation        = regexp.MustCompile(`(?i)\b(?:invite|invitation)(?:s)?\s+(?:to\s+)?(.+)`)
	guestEnd          = regexp.MustCompile(`(?i)\s+(?:to|for|on|at)\s+|[.;!?]`)
	guestAnd          = regexp.MustCompile(`(?i)\s*(?:,|&|\band\b)\s*`)
	promisedGuestName = regexp.MustCompile(`^[\pL\pM'-]+(?:\s+[\pL\pM'-]+)+$`)
)

// Guests keeps names in the promise even when no contact exists.
// Keep the source wording too: a summary can omit one of several guests.
func Guests(summary, quote string) []string {
	var guests []string
	for _, text := range []string{summary, quote} {
		match := invitation.FindStringSubmatch(text)
		if match == nil || genericGuest.MatchString(match[1]) {
			match = beforeInvite.FindStringSubmatch(text)
			if match == nil || genericGuest.MatchString(match[1]) {
				continue
			}
		}
		for _, guest := range guestAnd.Split(guestEnd.Split(match[1], 2)[0], -1) {
			name := strings.TrimSpace(guest)
			if !promisedGuestName.MatchString(name) {
				return []string{""}
			}
			if !slices.Contains(guests, name) {
				guests = append(guests, name)
			}
		}
	}
	return guests
}

// Work distinguishes a promised invitation from other work.
func Work(summary string) *commonapi.TaskType {
	action := strings.ToLower(strings.TrimSpace(summary))
	if strings.Contains(action, " chat") || strings.Contains(action, "internally") || strings.Contains(action, "wishes") {
		return new(commonapi.TaskTypeDo)
	}
	verb, _, _ := strings.Cut(action, " ")
	switch verb {
	case "reply", "respond", "antworten":
		return new(commonapi.TaskTypeReply)
	case "send", "email", "mail", "contact", "call", "senden", "gửi":
		return new(commonapi.TaskTypeReachOut)
	case "meet", "schedule", "invite", "treffen", "hẹn":
		return new(commonapi.TaskTypeMeet)
	case "review", "check", "prüfen", "xem":
		return new(commonapi.TaskTypeReview)
	case "decide", "choose", "entscheiden", "quyết":
		return new(commonapi.TaskTypeDecide)
	default:
		return new(commonapi.TaskTypeDo)
	}
}
