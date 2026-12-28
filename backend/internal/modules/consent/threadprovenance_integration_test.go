// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// Both phases of the thread question, staging by anchor and transmit by key, need captured mail.
func TestOnlyCapturedAuthenticatedMailOpensAThreadForAReply(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		capturedBy    string
		authenticated bool
		supported     bool
	}{
		"captured and authenticated":  {"connector:gmail", true, true},
		"captured, sender unproven":   {"connector:gmail", false, false},
		"typed by a member":           {"human:x", false, false},
		"typed, marked authenticated": {"human:x", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupResolve(t)
			anchor := e.inboundFrom(t, "their-thread", e.address, clocktest.Now(t).Add(-time.Hour))
			if _, err := e.owner.Exec(context.Background(),
				`UPDATE activity SET captured_by = $2, inbound_sender_authenticated = $3 WHERE id = $1`,
				anchor, row.capturedBy, row.authenticated); err != nil {
				t.Fatal(err)
			}
			for phase, req := range map[string]commsauthz.Request{
				"by anchor":     {AnchorActivityID: anchor},
				"by thread key": {ThreadKey: "their-thread"},
			} {
				got := e.resolve(t, req)
				replied := got.Supported && got.Basis == commsauthz.BasisSubjectInitiatedCorrespondence
				if replied != row.supported {
					t.Errorf("%s: resolved %q supported=%v, want thread support %v", phase, got.Category, got.Supported, row.supported)
				}
			}
		})
	}
}
