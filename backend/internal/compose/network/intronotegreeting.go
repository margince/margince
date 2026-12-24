// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package network

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// checkSurnameGreeting refuses a made-up first name for a contact known only by
// a surname. The first line greets that surname, or nobody.
func checkSurnameGreeting(body string, facts noteFacts) error {
	titles, first, surname := draftfloor.SplitName(facts.contact)
	if first != "" || surname == "" {
		return nil
	}
	neutral := draftfloor.Greeting(noteLang(facts.lang), convstate.BandFresh, "")
	line, _, _ := strings.Cut(norm.NFC.String(body), "\n")
	if strings.TrimSpace(line) == neutral || greetsBySurname(line, titles, surname) {
		return nil
	}
	return fmt.Errorf("network: no first name is known, so the greeting must name %q whole or be %q alone", surname, neutral)
}

// greetsBySurname reports a greeting that holds the whole surname and no other
// name. salutation.Opening alone stops at the lower-case "van" of "van Dijk".
func greetsBySurname(line, titles, surname string) bool {
	name := regexp.QuoteMeta(norm.NFC.String(surname))
	if titles != "" {
		name = `(?:` + regexp.QuoteMeta(titles) + `\s+)?` + name
	}
	at := regexp.MustCompile(`(?i)` + name).FindStringIndex(line)
	if at == nil {
		return false
	}
	greeting, ok := salutation.Opening(line[:at[0]] + line[at[1]:])
	return ok && greeting.Closed && greeting.End >= at[0] && len(greeting.Names) == 0
}
