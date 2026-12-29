// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"strings"
	"testing"
	"time"
)

func TestAPolicyWithMoreRulesThanAreMatchedRefusesTheSite(t *testing.T) {
	rules := func(n int) string { return strings.Repeat("Disallow: /private*x\n", n) }
	for name, tc := range map[string]struct {
		body    string
		allowed bool
	}{
		"at the limit":              {"User-agent: *\n" + rules(maxRobotsRules), true},
		"over the limit":            {"User-agent: *\n" + rules(maxRobotsRules+1), false},
		"over the limit, allowing":  {"User-agent: *\n" + strings.Repeat("Allow: /\n", maxRobotsRules+1), false},
		"another bot's rules":       {"User-agent: other\n" + rules(maxRobotsRules+1) + "User-agent: *\nDisallow: /private\n", true},
		"over the limit, naming us": {"User-agent: " + robotsAgentProduct + "\nCrawl-delay: 3\n" + rules(maxRobotsRules+1), false},
	} {
		policy := parseRobots(tc.body)
		if got := policy.allows("/about"); got != tc.allowed {
			t.Errorf("%s: /about allowed = %v, want %v", name, got, tc.allowed)
		}
		if name == "over the limit, naming us" && policy.crawlDelay != 3*time.Second {
			t.Errorf("%s: the delay it asks for read as %s", name, policy.crawlDelay)
		}
	}
}
