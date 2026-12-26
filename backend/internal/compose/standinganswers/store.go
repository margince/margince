// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package standinganswers joins a member's standing overnight answer to the
// credential it commits. agents/runner owns the answer, and identity owns the
// passport that makes the answer mean something. Neither may import the other,
// so this adapter is the runner store behind identity's agentgrant port. No
// method can say yes for a member it names.
package standinganswers

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/overnightnotice"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/agentgrant"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Store adapts the runner's standing-grant store to the port
// identity holds.
type Store struct {
	store *runner.Store
	specs []string
}

// New is the store over db, for the agents this build asks a member about.
func New(db *database.DB, specs []string) Store {
	return Store{store: runner.NewStore(db), specs: specs}
}

// MyAnswerTx reads the acting rep's own answer. The store's method takes no
// user id, so neither can this.
func (a Store) MyAnswerTx(ctx context.Context, tx pgx.Tx, spec string) (agentgrant.Answer, bool, error) {
	grant, found, err := a.store.MyGrantTx(ctx, tx, spec)
	if err != nil || !found {
		return agentgrant.Answer{}, false, err
	}
	return agentgrant.Answer{
		Spec:             grant.Spec,
		State:            grant.State,
		PassportID:       grant.PassportID,
		CredentialUsable: grant.CredentialUsable,
		PassportScopes:   grant.PassportScopes,
		Defaulted:        grant.Defaulted,
		DecidedAt:        grant.DecidedAt,
		StoppedAt:        grant.StoppedAt,
	}, true, nil
}

// RecordAnswerTx writes the acting rep's answer, and settles what they were told
// once nothing of theirs is stopped.
func (a Store) RecordAnswerTx(ctx context.Context, tx pgx.Tx, answer agentgrant.Answer) error {
	if err := runner.RecordStandingGrantTx(ctx, tx, answer); err != nil {
		return err
	}
	return a.ResumedTx(ctx, tx)
}

// RenewAnswerTx names the credential that replaces the one a yes lost.
func (a Store) RenewAnswerTx(ctx context.Context, tx pgx.Tx, spec string, passport ids.PassportID) error {
	return runner.RenewGrantTx(ctx, tx, spec, passport)
}

// ResumedTx settles what the acting rep was told about a stop, once nothing of
// theirs is stopped.
func (a Store) ResumedTx(ctx context.Context, tx pgx.Tx) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	return overnightnotice.SettleTx(ctx, tx, ids.From[ids.UserKind](actor.UserID), a.specs)
}

// DeclineNamingTx turns off what the acting rep allowed with one credential of theirs.
func (a Store) DeclineNamingTx(ctx context.Context, tx pgx.Tx, passport ids.PassportID) error {
	if err := runner.DeclineGrantsNamingTx(ctx, tx, passport); err != nil {
		return err
	}
	return a.ResumedTx(ctx, tx)
}

// WithdrawMemberTx turns off every yes of a member who leaves.
func (a Store) WithdrawMemberTx(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	return runner.WithdrawMemberGrantsTx(ctx, tx, member)
}
