// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"testing"
	"time"
)

func TestASessionLifetimeLongerThanTheAbsoluteOneIsRefused(t *testing.T) {
	day := 24 * time.Hour
	cases := map[string]struct {
		lifetimes SessionLifetimes
		refused   bool
	}{
		"the defaults":                      {DefaultSessionLifetimes(), false},
		"a shorter admin window":            {SessionLifetimes{Idle: 14 * day, Absolute: 30 * day, AdminIdle: time.Hour}, false},
		"idle equal to absolute":            {SessionLifetimes{Idle: 7 * day, Absolute: 7 * day}, false},
		"idle above absolute":               {SessionLifetimes{Idle: 14 * day, Absolute: 7 * day}, true},
		"admin idle above absolute":         {SessionLifetimes{Idle: day, Absolute: 7 * day, AdminIdle: 8 * day}, true},
		"admin idle above idle":             {SessionLifetimes{Idle: 5 * time.Minute, Absolute: day, AdminIdle: time.Hour}, true},
		"no absolute lifetime":              {SessionLifetimes{Idle: day}, true},
		"an idle window under five minutes": {SessionLifetimes{Idle: time.Minute, Absolute: 7 * day}, true},
		"a negative admin window":           {SessionLifetimes{Idle: day, Absolute: 7 * day, AdminIdle: -time.Hour}, true},
	}
	for name, c := range cases {
		if err := c.lifetimes.Fault(); (err != nil) != c.refused {
			t.Errorf("%s: Fault() = %v, want refused=%v", name, err, c.refused)
		}
	}
}
