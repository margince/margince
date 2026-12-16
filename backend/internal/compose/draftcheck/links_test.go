// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const (
	ownBookingLink = "https://app.example.test/book/anna"
	inventedBody   = "Hello Anna,\n\nwould you like a short call next week? You can pick a time here: https://calendar.example.com/invented/call\n\nBest regards"
)

func linkFindingsOf(body string, supplied ...string) []Finding {
	var band convstate.Band
	on := Grounds{FirstName: "Anna", Links: supplied}
	return append(Body(body, textlang.English, band, on), Formatting(body, textlang.English, on)...)
}

func TestInventedLinkIsAFinding(t *testing.T) {
	t.Parallel()
	found := linkFindingsOf(inventedBody)
	if len(found) == 0 {
		t.Fatal("a link nobody supplied passed every check")
	}
	if found[0].Rule != RuleInventedLink || found[0].Rule.Severity() != Claim {
		t.Errorf("finding is %v, want the invented-link claim", found[0].Rule)
	}
}

func TestASuppliedLinkPasses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		body     string
		supplied []string
	}{
		"the sender's booking link": {
			"Hello Anna,\n\nPick a time here: " + ownBookingLink + "\n\nBest regards", []string{ownBookingLink},
		},
		"a link in the instruction": {
			"Hello Anna,\n\nThe agenda is at https://docs.example.test/agenda.\n\nBest regards",
			LinksIn("send them https://docs.example.test/agenda"),
		},
		"another spelling of the same address": {
			"Hello Anna,\n\nPick a time here: http://WWW.app.example.test/book/anna/.\n\nBest regards", []string{ownBookingLink},
		},
		"no link at all": {"Hello Anna,\n\nWould Tuesday suit you?\n\nBest regards", nil},
	} {
		if found := linkFindingsOf(c.body, c.supplied...); len(found) != 0 {
			t.Errorf("%s: flagged %v", name, found)
		}
	}
}

func TestALinkThatIsNotSuppliedIsFlaggedWhateverItLooksLike(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"another page of the same host": "Hello Anna,\n\nPick a time: https://app.example.test/book/someone-else\n\nBest regards",
		"a bare host with a path":       "Hello Anna,\n\nPick a time: calendar.example.com/anna/30min\n\nBest regards",
		"a www address":                 "Hello Anna,\n\nPick a time: www.example.org\n\nBest regards",
	} {
		if !InventsLink(body, []string{ownBookingLink}) {
			t.Errorf("%s: passed", name)
		}
	}
}

func TestAPausedBookingLinkIsNotSuppliedSoItIsFlagged(t *testing.T) {
	t.Parallel()
	body := "Hello Anna,\n\nPick a time here: " + ownBookingLink + "\n\nBest regards"
	if !InventsLink(body, nil) {
		t.Fatal("the booking link passed although none was supplied")
	}
}

func TestACompanyNameWithADomainIsNotALink(t *testing.T) {
	t.Parallel()
	if InventsLink("Hello Anna,\n\nI work with the team at Acme.com on 24/7 support, about 1.5/2 hours a day.", nil) {
		t.Fatal("a company name or a ratio was read as a link")
	}
}

func TestTheCorrectionNamesTheLinkToRemove(t *testing.T) {
	t.Parallel()
	feedback := Feedback(linkFindingsOf(inventedBody))
	if !strings.Contains(feedback, "https://calendar.example.com/invented/call") {
		t.Errorf("the correction does not name the link: %q", feedback)
	}
	if strings.Contains(feedback, "Open on the substance") {
		t.Errorf("a link fault earned the opener rewrite: %q", feedback)
	}
}

func TestLinksInTrimsTheSentenceAroundALink(t *testing.T) {
	t.Parallel()
	got := LinksIn("See https://a.example.test/x, or (https://b.example.test/y).")
	want := []string{"https://a.example.test/x", "https://b.example.test/y"}
	if !slices.Equal(got, want) {
		t.Fatalf("LinksIn = %v, want %v", got, want)
	}
}

func TestALinkDiffersFromTheSuppliedOneOnlyWhereItsAddressDoes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ supplied, body string }{
		"a supplied link inside another host's query": {"https://trusted.test/b", "Hello Anna,\n\nPick a time: www.evil.test/a?u=https://trusted.test/b\n\nBest regards"},
		"a query value without its trailing slash":    {"https://example.test/path?token=abc/", "Hello Anna,\n\nPick a time: https://example.test/path?token=abc\n\nBest regards"},
	} {
		if !InventsLink(c.body, []string{c.supplied}) {
			t.Errorf("%s: passed as supplied", name)
		}
	}
}

func TestTheCheckComparesTheWholeAddressAReaderOpens(t *testing.T) {
	t.Parallel()
	supplied := []string{"https://trusted.test/b"}
	for name, link := range map[string]string{
		"an unclosed parenthesis":   "https://trusted.test/b(x.test",
		"a quote inside the path":   "https://trusted.test/b'x",
		"a host behind user info":   "other.test@trusted.test/b",
		"an angle bracket and more": "https://trusted.test/b<x>",
	} {
		if !InventsLink("Hello Anna,\n\nPick a time: "+link+"\n\nBest regards", supplied) {
			t.Errorf("%s: %s passed as the supplied link", name, link)
		}
	}
	for name, prose := range map[string]string{
		"a link in parentheses":     "(see https://trusted.test/b).",
		"a link before a full stop": "Pick a time: https://trusted.test/b.",
		"a link in angle brackets":  "Pick a time: <https://trusted.test/b>",
		"a link in quotation marks": `Pick a time: "https://trusted.test/b"!`,
		"a link before a question":  "Did https://trusted.test/b work?",
		"a link closing a bracket":  "[https://trusted.test/b]",
	} {
		if InventsLink("Hello Anna,\n\n"+prose+"\n\nBest regards", supplied) {
			t.Errorf("%s: refused %q", name, prose)
		}
	}
}

func TestEveryAddressInsideALinkIsChecked(t *testing.T) {
	t.Parallel()
	body := "Hello Anna,\n\nPick a time: https://trusted.test/b#\"https://other.test/x\n\nBest regards"
	if !InventsLink(body, []string{"https://trusted.test/b"}) {
		t.Fatal("an address inside a supplied link's fragment passed")
	}
}

func TestAnAddressInsideOurOwnLinkIsNotSuppliedAlone(t *testing.T) {
	t.Parallel()
	supplied := LinksIn(`Our page: https://trusted.test/b#"https://other.test/x`)
	if !InventsLink("Hello Anna,\n\nPick a time: https://other.test/x\n\nBest regards", supplied) {
		t.Fatal("an address found only inside one of our links passed as supplied")
	}
}

func TestOnlyTheSpellingsOfOneAddressCompareEqual(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ supplied, link string }{
		"user info in another case":      {"https://user:Secret@trusted.test/b", "https://user:secret@trusted.test/b"},
		"a hidden character in the host": {"https://trusted.test/b", "https://trusted\u200b.test/b"},
		"another scheme":                 {"https://trusted.test/b", "ftp://trusted.test/b"},
		"a root link nobody supplied":    {"https://trusted.test/b", "calendar.example.test/"},
	} {
		if !InventsLink("Hello Anna,\n\nPick a time: "+c.link+"\n\nBest regards", []string{c.supplied}) {
			t.Errorf("%s: %q passed as %q", name, c.link, c.supplied)
		}
	}
	for name, c := range map[string]struct{ supplied, body string }{
		"the host in capitals":                 {"https://user:Secret@trusted.test/b", "See https://user:Secret@TRUSTED.test/b"},
		"a link the instruction ended in NBSP": {LinksIn("send https://trusted.test/b\u00a0please")[0], "See https://trusted.test/b please"},
		"German quotation marks":               {"https://trusted.test/b", "Siehe „https://trusted.test/b“."},
		"a closing ellipsis":                   {"https://trusted.test/b", "See https://trusted.test/b…"},
	} {
		if InventsLink("Hello Anna,\n\n"+c.body+"\n\nBest regards", []string{c.supplied}) {
			t.Errorf("%s: refused %q", name, c.body)
		}
	}
}
