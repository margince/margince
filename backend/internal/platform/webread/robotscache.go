// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"strings"
	"time"
)

// The cache is shared by every read in the process and its keys are hosts that
// callers name, so it is bounded by entries and by the bytes it retains.
const (
	maxRobotsEntries = 1024
	maxRobotsBytes   = 8 << 20
	// robotsRuleCost is what one rule holds besides its path.
	robotsRuleCost = 32
)

type robotsEntry struct {
	policy  robotsPolicy
	fetched time.Time
	cost    int
}

// robotsCache holds one policy per scheme://host. The caller locks it.
type robotsCache struct {
	entries map[string]robotsEntry
	bytes   int
}

func (c *robotsCache) get(origin string) (robotsEntry, bool) {
	entry, ok := c.entries[origin]
	return entry, ok
}

// put stores a policy, evicting the oldest until it fits. A policy too large to
// ever fit is not kept, and is fetched again on the next read.
func (c *robotsCache) put(origin string, policy robotsPolicy, fetched time.Time) {
	c.remove(origin)
	// The rule paths are slices of the fetched body and would keep all of it
	// alive; a copy retains only what is matched.
	rules := make([]robotsRule, len(policy.rules))
	cost := len(origin)
	for i, r := range policy.rules {
		rules[i] = robotsRule{path: strings.Clone(r.path), allow: r.allow}
		cost += len(r.path) + robotsRuleCost
	}
	if cost > maxRobotsBytes {
		return
	}
	policy.rules = rules
	for len(c.entries) >= maxRobotsEntries || c.bytes+cost > maxRobotsBytes {
		c.remove(c.oldest())
	}
	if c.entries == nil {
		c.entries = map[string]robotsEntry{}
	}
	c.entries[origin] = robotsEntry{policy: policy, fetched: fetched, cost: cost}
	c.bytes += cost
}

func (c *robotsCache) oldest() string {
	var origin string
	var at time.Time
	for key, entry := range c.entries {
		if origin == "" || entry.fetched.Before(at) {
			origin, at = key, entry.fetched
		}
	}
	return origin
}

func (c *robotsCache) remove(origin string) {
	entry, ok := c.entries[origin]
	if !ok {
		return
	}
	c.bytes -= entry.cost
	delete(c.entries, origin)
}
