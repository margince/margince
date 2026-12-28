// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// MailInstructions names the instructions a judgment of this mail would run under now.
// It answers empty when the caller may not read them.
type MailInstructions func(context.Context, pgx.Tx, MailSnapshot) (string, error)

// WithMailInstructions lets the store tell a decision made under earlier instructions.
// Without it no decision counts as outdated.
func (s *Store) WithMailInstructions(present MailInstructions) *Store {
	clone := *s
	clone.mailInstructions = present
	return &clone
}

// WithMailInstructions wires the same comparison into the email the app opens.
func (h Handlers) WithMailInstructions(present MailInstructions) Handlers {
	h.store = h.store.WithMailInstructions(present)
	return h
}

// assessedMailTx reads the mail and marks a decision made under other instructions.
func (s *Store) assessedMailTx(ctx context.Context, tx pgx.Tx, id, reader ids.UUID, write bool) (MailSnapshot, error) {
	mail, err := mailSnapshotTx(ctx, tx, id, reader, write)
	if err != nil {
		return mail, err
	}
	d := &mail.Decision
	if s.mailInstructions == nil || d.Origin != mailMachine || d.Configuration == "" {
		return mail, nil
	}
	present, err := s.mailInstructions(ctx, tx, mail)
	if err != nil {
		return MailSnapshot{}, fmt.Errorf("read the present mail instructions: %w", err)
	}
	d.InstructionsChanged = present != "" && present != d.Configuration
	return mail, nil
}
