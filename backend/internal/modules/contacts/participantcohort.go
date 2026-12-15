// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ParticipantCohortFiler files newly resolved participants through capture's policy.
type ParticipantCohortFiler func(context.Context, pgx.Tx, []ids.UUID, ids.ContactID) ([]ids.UUID, error)

// WithParticipantCohortFiler connects contact creation to captured participants.
func (s *Store) WithParticipantCohortFiler(file ParticipantCohortFiler) *Store {
	s.participantCohortFiler = file
	return s
}

// WithParticipantCohortFiler connects contact creation to captured participants.
func (p *Provider) WithParticipantCohortFiler(file ParticipantCohortFiler) *Provider {
	p.store.WithParticipantCohortFiler(file)
	return p
}

// WithParticipantCohortFiler connects contact creation to captured participants.
func (h Handlers) WithParticipantCohortFiler(file ParticipantCohortFiler) Handlers {
	h.store.WithParticipantCohortFiler(file)
	return h
}

func (s *Store) fileParticipantCohort(ctx context.Context, tx pgx.Tx, held []ids.UUID, contact ids.ContactID) ([]ids.UUID, error) {
	if s.participantCohortFiler == nil {
		return nil, nil
	}
	return s.participantCohortFiler(ctx, tx, held, contact)
}
