// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTheRobotsCacheStaysWithinItsBounds(t *testing.T) {
	t.Parallel()
	start := time.Unix(1_700_000_000, 0)
	large := robotsPolicy{rules: []robotsRule{{path: "/" + strings.Repeat("a", 1<<20)}}}
	var cache robotsCache
	for i := range 20 {
		cache.put(fmt.Sprintf("https://h%d.example", i), large, start.Add(time.Duration(i)*time.Second))
	}
	if cache.bytes > maxRobotsBytes || len(cache.entries) >= 20 {
		t.Fatalf("retained %d bytes in %d entries, want at most %d bytes", cache.bytes, len(cache.entries), maxRobotsBytes)
	}
	if _, ok := cache.get("https://h19.example"); !ok {
		t.Error("the newest policy was not cached")
	}
	if _, ok := cache.get("https://h0.example"); ok {
		t.Error("the oldest policy was not evicted")
	}

	for i := range maxRobotsEntries + 50 {
		cache.put(fmt.Sprintf("https://s%d.example", i), robotsPolicy{}, start.Add(time.Duration(100+i)*time.Second))
	}
	if len(cache.entries) > maxRobotsEntries {
		t.Fatalf("%d entries, want at most %d", len(cache.entries), maxRobotsEntries)
	}
}

func TestAReplacedRobotsPolicyIsCountedOnce(t *testing.T) {
	t.Parallel()
	policy := robotsPolicy{rules: []robotsRule{{path: "/private"}}}
	var cache robotsCache
	cache.put("https://a.example", policy, time.Unix(1, 0))
	once := cache.bytes
	cache.put("https://a.example", policy, time.Unix(2, 0))
	if cache.bytes != once {
		t.Fatalf("retained %d bytes after a refresh, want %d", cache.bytes, once)
	}
}
