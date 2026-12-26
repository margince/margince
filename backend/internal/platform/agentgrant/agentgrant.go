// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package agentgrant is the seam between the rep's standing answer and the
// credential that answer commits.
//
// TWO HALVES OF ONE FACT, IN TWO MODULES. What records that a rep agreed to an
// agent working overnight is a row owned by agents/runner. What actually
// authorizes the run is a passport owned by identity. Neither module may import
// the other, and the two must commit TOGETHER: a mint committed beside a failed
// grant is live authority nothing points at, and a grant committed beside a
// failed mint claims an authority that does not exist.
//
// So the module holding the credential takes this port, and compose supplies
// the implementation. The transaction belongs to the caller for exactly that
// reason — a port that opened its own would reintroduce the two-writes problem
// it exists to remove.
package agentgrant

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// HomeDefaultLabel is display text. Only the grant row records provenance.
const HomeDefaultLabel = "Home review (default)"

const (
	StateGranted  = "granted"
	StateDeclined = "declined"
)

// Answer is one rep's standing answer for one agent, as a reader sees it.
type Answer struct {
	Spec  string
	State string
	// PassportID is the credential the answer named, present exactly when
	// granted. Nil means the rep declined.
	PassportID *ids.PassportID
	// CredentialUsable is whether that passport is live RIGHT NOW — not
	// revoked, not expired. It is read from the passport rather than stored,
	// because it changes at a moment nothing writes to the grant row: a stored
	// copy would say "granted" about a credential that stopped working hours
	// ago.
	CredentialUsable bool
	// PassportScopes is what the credential was minted with. The grant table
	// can say what a passport HOLDS; only the module that mints them knows what
	// an agent NEEDS, so the comparison belongs on the reader's side of this
	// port rather than behind it.
	PassportScopes []string
	Defaulted      bool
	DecidedAt      time.Time
	// StoppedAt is when a standing yes lost its credential. Nil while it works,
	// and for a rep who said no.
	StoppedAt *time.Time
}

// Store is what the credential-holding module needs from the grant table.
//
// Every method that can give or keep a yes reads the rep from the ACTING
// PRINCIPAL and takes no user id. That is the security property, not a
// convenience. An argument would let one human answer for another. A standing
// grant exists so that no admin can turn it on for somebody. The one method that
// names a member only takes a yes away.
type Store interface {
	// MyAnswerTx reads the acting rep's own answer inside the caller's
	// transaction. found=false means they were never asked.
	MyAnswerTx(ctx context.Context, tx pgx.Tx, spec string) (Answer, bool, error)
	// RecordAnswerTx writes the acting rep's answer inside the caller's
	// transaction, replacing any previous one — a rep who declined and later
	// changes their mind is giving a NEW answer to the same question.
	RecordAnswerTx(ctx context.Context, tx pgx.Tx, answer Answer) error
	// RenewAnswerTx points the acting rep's standing yes at the credential that
	// replaces the one it lost. The answer keeps its date and its origin.
	RenewAnswerTx(ctx context.Context, tx pgx.Tx, spec string, passport ids.PassportID) error
	// ResumedTx is called once the acting rep's standing yes works again, to
	// settle what they were told about the stop.
	ResumedTx(ctx context.Context, tx pgx.Tx) error
	// DeclineNamingTx turns off what the acting rep allowed with this credential,
	// because they ended it themselves.
	DeclineNamingTx(ctx context.Context, tx pgx.Tx, passport ids.PassportID) error
	// WithdrawMemberTx turns off every standing yes of a member who leaves.
	WithdrawMemberTx(ctx context.Context, tx pgx.Tx, member ids.UserID) error
}
