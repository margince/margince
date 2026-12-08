// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The session lifetimes an installation gets when its operator sets none.
const (
	DefaultSessionIdle     = 14 * 24 * time.Hour
	DefaultSessionAbsolute = 30 * 24 * time.Hour
)

// SessionLifetimes bound a browser session: Idle is how long it lives unused,
// Absolute how long it lives at all. AdminIdle, when set, is a shorter idle
// window for a member whose roles allow an admin act.
type SessionLifetimes struct {
	Idle, Absolute, AdminIdle time.Duration
}

// DefaultSessionLifetimes are the lifetimes with nothing set.
func DefaultSessionLifetimes() SessionLifetimes {
	return SessionLifetimes{Idle: DefaultSessionIdle, Absolute: DefaultSessionAbsolute}
}

// minimumSessionIdle keeps an idle window well above stampInterval. A session in
// use records that use once per stampInterval, so a shorter window ends it.
const minimumSessionIdle = 5 * time.Minute

// Fault refuses lifetimes that cannot hold together. An idle window longer than
// the absolute lifetime would never end a session. A session opens on Idle, so
// a longer admin window would never be reached.
func (l SessionLifetimes) Fault() error {
	if l.Idle < minimumSessionIdle || l.Absolute < minimumSessionIdle || (l.AdminIdle != 0 && l.AdminIdle < minimumSessionIdle) {
		return fmt.Errorf("session lifetimes must be at least %s", minimumSessionIdle)
	}
	if l.Idle > l.Absolute {
		return fmt.Errorf("the session idle lifetime %s is longer than the absolute lifetime %s", l.Idle, l.Absolute)
	}
	if l.AdminIdle > l.Idle {
		return fmt.Errorf("the admin idle lifetime %s is longer than the idle lifetime %s", l.AdminIdle, l.Idle)
	}
	return nil
}

// idleFor is the idle window of a member holding perms.
func (l SessionLifetimes) idleFor(perms principal.Permissions) time.Duration {
	if l.AdminIdle > 0 && auth.AllowsAnAdminAct(perms) {
		return l.AdminIdle
	}
	return l.Idle
}

// WithSessionLifetimes sets the lifetimes of the sessions this service opens
// and admits.
func (s *Service) WithSessionLifetimes(l SessionLifetimes) *Service {
	s.lifetimes = l
	return s
}

// sessionLifetimes are the configured lifetimes, or the defaults on a service
// built without them.
func (s *Service) sessionLifetimes() SessionLifetimes {
	if s.lifetimes.Idle == 0 {
		return DefaultSessionLifetimes()
	}
	return s.lifetimes
}

// WithSessionLifetimes sets the lifetimes on the service these handlers serve.
func (h Handlers) WithSessionLifetimes(l SessionLifetimes) Handlers {
	h.svc.WithSessionLifetimes(l)
	return h
}
