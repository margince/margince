// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// contendedPreviewer meets another writer of the thread on its first question,
// and allows the send on every later one.
type contendedPreviewer struct {
	stubConsentGate
	env   *sendEnv
	asked int
}

func (g *contendedPreviewer) Preview(ctx context.Context, _ commsauthz.Request) (commsauthz.DecisionSet, error) {
	g.asked++
	if g.asked > 1 {
		return commsauthz.DecisionSet{}, nil
	}
	return commsauthz.DecisionSet{}, database.WithTx(ctx, g.env.pool, func(tx pgx.Tx) error {
		return storekit.RetryThreadTransaction(ctx, tx)
	})
}

// The preview's snapshot is aborted by a contended thread, so the whole preview
// runs again instead of answering the caller with the conflict.
func TestAPreviewThatMetAnotherWriterOfTheThreadIsAskedAgain(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	gate := &contendedPreviewer{env: e}

	if _, err := e.store(stubUnsubscribeLinker{token: testUnsubscribeTok, ok: true}).PreviewSendExecution(
		e.as(principal.RowScopeAll), FromActivity(anchor), soloSendInput("transactional"), gate); err != nil {
		t.Fatalf("previewing on a thread that was busy once → %v, want an answer", err)
	}
	if gate.asked < 2 {
		t.Fatalf("the gate was asked %d times, want the preview to be run again", gate.asked)
	}
}

func TestAPreviewOfAReplyToAMissingMessageNeverReachesTheGate(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	gate := &contendedPreviewer{env: e}

	_, err := e.store(stubUnsubscribeLinker{}).PreviewSendExecution(
		e.as(principal.RowScopeAll), FromActivity(ids.New[ids.ActivityKind]()), soloSendInput("transactional"), gate)
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("previewing a reply to a missing message → %v, want not found", err)
	}
	if gate.asked != 0 {
		t.Fatalf("the gate was asked %d times about a message nobody can answer", gate.asked)
	}
}
