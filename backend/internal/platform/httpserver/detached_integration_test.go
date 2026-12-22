// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package httpserver

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestRequestChecksIncludeTheDetachedMailOutcome(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		actor := principal.Principal{Type: principal.PrincipalHuman, ID: "human:sender"}
		ctx, checks := RecordRequestChecksForTest(principal.WithActor(t.Context(), actor))
		relay := make(chan struct{})
		DetachedSend{
			What:   "invitation",
			Budget: time.Minute,
			Send: func(context.Context) (bool, error) {
				<-relay
				return true, nil
			},
			Record: func(ctx context.Context, _ error) {
				if err := auth.RequireAny(ctx, "user_admin", principal.ActionCreate, principal.ActionUpdate); err == nil {
					t.Error("sender without grants passed the mail outcome check")
				}
			},
		}.Start(ctx)
		result := make(chan auth.RecordedCall, 1)
		go func() { result <- checks() }()
		synctest.Wait()
		close(relay)
		if got := (<-result).Refused; !slices.Equal(got, []string{"user_admin.create|update"}) {
			t.Errorf("recorded refusals %v, want the mail outcome refusal", got)
		}
	})
}
