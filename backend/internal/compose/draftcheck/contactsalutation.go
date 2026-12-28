// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

var neutralVietnamesePair = regexp.MustCompile(`(?i)\banh/chị`)

var addressedTitle = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(mr|mrs|ms|miss|herr|frau|hr\.|fr\.|ông|bà|anh|chị|cô|chú)\.?\s+\p{L}`)

var genderedOpening = regexp.MustCompile(`(?i)^(?:sehr\s+geehrte[r]?|liebe[r]?)(?:$|[^\p{L}])`)

// A title is permitted only by the named recipient's stored choice.
// Group mail and familiar greetings use the neutral floor instead.
func wrongSalutation(opening string, envelope draftfloor.Envelope, to Grounds) bool {
	title := greetingSalutation(opening)
	if title == "" {
		return false
	}
	if len(to.CoRecipients) > 0 || !envelope.Formal() || strings.TrimSpace(to.LastName) == "" {
		return true
	}
	return title != envelope.Salutation
}

func greetingSalutation(opening string) string {
	var choice string
	if genderedOpening.MatchString(opening) && strings.HasPrefix(strings.ToLower(opening), "sehr") {
		choice = "ms"
		if strings.HasPrefix(strings.ToLower(opening), "sehr geehrter") {
			choice = "mr"
		}
	}
	for _, found := range addressedTitle.FindAllStringSubmatch(neutralVietnamesePair.ReplaceAllString(opening, " "), -1) {
		value := strings.TrimSuffix(strings.ToLower(found[1]), ".")
		switch value {
		case "herr", "hr", "ông", "anh", "chú":
			value = "mr"
		case "frau", "fr", "bà", "chị", "cô":
			value = "ms"
		}
		if choice != "" && choice != value {
			return "mixed"
		}
		choice = value
	}
	return choice
}
