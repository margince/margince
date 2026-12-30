// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// stored counts the saved answers that still hold any text or evidence.
func (d adviceDay) stored(t *testing.T) int {
	t.Helper()
	var held int
	if err := d.Owner.QueryRow(d.wsCtx, `SELECT count(*) FROM home_advice_revision
 WHERE withdrawn_at IS NULL OR payload<>'{}' OR evidence<>'[]' OR facts_key<>''`).Scan(&held); err != nil {
		t.Fatal(err)
	}
	return held
}

func TestAdviceFollowsARenewedPassportAndEndsWithIt(t *testing.T) {
	t.Parallel()
	automatic := integration.AnyMap{"granted": true, "if_unanswered": true}
	d := setupAdviceWith(t, automatic)
	if err := d.publish(d.proposal); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(d.wsCtx, `UPDATE passport SET created_at=now()-interval '29 days',expires_at=now()+interval '1 day'
 WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')`); err != nil {
		t.Fatal(err)
	}
	before := d.reader(t).PassportID
	d.answerHome(t, automatic)
	d.ctx = d.homeReader(t)
	if d.reader(t).PassportID == before {
		t.Fatal("the grant kept its old passport")
	}
	if len(d.history(t, d.proposal.Line)) != 1 {
		t.Fatal("the renewal lost the advice")
	}
	d.answerHome(t, integration.AnyMap{"granted": false})
	if held := d.stored(t); held != 0 {
		t.Fatalf("%d answers kept their text after the reader declined", held)
	}
	d.answerHome(t, integration.AnyMap{"granted": true})
	d.ctx = d.homeReader(t)
	if len(d.history(t, d.proposal.Line)) != 0 {
		t.Fatal("a new grant brought back declined advice")
	}
}

func TestAdviceNamingAnErasedContactIsClearedWithoutACitation(t *testing.T) {
	t.Parallel()
	tombstone := func(kind, action string) func(*testing.T, adviceDay, ids.UUID) error {
		return func(_ *testing.T, d adviceDay, id ids.UUID) error {
			return database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
				_, err := storekit.AuditEvent(d.ctx, tx, action, kind, id, map[string]bool{"erased": true})
				return err
			})
		}
	}
	copies := func(kind string) func(*testing.T, adviceDay, ids.UUID) error {
		return func(_ *testing.T, d adviceDay, id ids.UUID) error {
			return database.WithTx(d.ctx, d.pool, func(tx pgx.Tx) error {
				return sellerday.EraseAdviceCopiesTx(d.ctx, tx, kind, []ids.UUID{id})
			})
		}
	}
	for name, erase := range map[string]func(*testing.T, adviceDay, ids.UUID) error{
		"request": func(t *testing.T, d adviceDay, id ids.UUID) error {
			return compose.ComposedEraser(d.pool, nil).EraseContact(d.human(t), id, "subject request")
		},
		"retention": func(t *testing.T, d adviceDay, id ids.UUID) error {
			service := compose.NewRetentionServiceFor(compose.InstallationDB(d.pool), nil, slog.New(slog.DiscardHandler))
			_, err := service.AnonymiseContacts(d.human(t), []ids.UUID{id}, privacy.PurgeOwnerRule,
				func(context.Context, pgx.Tx, ids.UUID) (bool, error) { return true, nil })
			return err
		},
		"lead":           tombstone("lead", "erase"),
		"lead retention": tombstone("lead", "anonymize"),
		"contact copies": copies("contact"),
		"lead copies":    copies("lead"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setupAdvice(t)
			contact := ids.MustParse(d.created(t, "/v1/contacts", integration.AnyMap{"linkedin_url": apptest.ContactProfile(), "full_name": "Mira Holt", "source": "manual"}))
			d.proposal.Access = d.prepare(t).Access
			d.proposal.Summary.Reason = "Mira Holt asked for pricing."
			if err := d.publish(d.proposal); err != nil {
				t.Fatal(err)
			}
			if err := erase(t, d, contact); err != nil {
				t.Fatal(err)
			}
			if held := d.stored(t); held != 0 {
				t.Fatalf("%d answers kept their text after the erasure", held)
			}
		})
	}
}

func (d adviceDay) reader(t *testing.T) principal.Principal {
	t.Helper()
	reader, ok := principal.Actor(d.ctx)
	if !ok {
		t.Fatal("no reader is signed in")
	}
	return reader
}

func (d adviceDay) human(t *testing.T) context.Context {
	t.Helper()
	reader := d.reader(t)
	reader.Type, reader.PassportID, reader.Scopes = principal.PrincipalHuman, ids.Nil, nil
	reader.ID = principal.HumanIDPrefix + reader.UserID.String()
	return principal.WithCorrelationID(principal.WithActor(d.wsCtx, reader), ids.NewV7())
}

func TestAdviceIsWithheldAfterTheReadersAccessNarrows(t *testing.T) {
	t.Parallel()
	for name, narrow := range map[string]string{
		"field mask": `INSERT INTO field_mask (role_key,object,field,condition) VALUES ('admin','deal','amount_minor','always')`,
		"role":       `UPDATE role SET permissions=jsonb_set(permissions,'{row_scope}','"own"') WHERE key='admin'`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setupAdvice(t)
			first := d.proposal
			second := d.proposal
			second.Expected, second.Generation = 1, 2
			for _, p := range []sellerday.AdviceProposal{first, second} {
				if err := d.publish(p); err != nil {
					t.Fatal(err)
				}
			}
			if len(d.history(t, first.Line)) != 2 {
				t.Fatal("the advice was hidden before the change")
			}
			if tag, err := d.Owner.Exec(d.wsCtx, narrow); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("narrow access: %v, %v", tag, err)
			}
			if history := d.history(t, first.Line); len(history) != 0 {
				t.Fatalf("%d answers survived the narrower access", len(history))
			}
			if err := d.publish(second); !errors.Is(err, apperrors.ErrConflict) {
				t.Fatalf("a replay of the earlier review returned %v", err)
			}
			second.Access = d.prepare(t).Access
			if err := d.publish(second); !errors.Is(err, apperrors.ErrConflict) {
				t.Fatalf("a replay took the new access for the old answer: %v", err)
			}
			third := second
			third.Expected, third.Generation = 2, 3
			if err := d.publish(third); err != nil {
				t.Fatal(err)
			}
			if history := d.history(t, first.Line); len(history) != 1 || history[0].Revision != 3 {
				t.Fatalf("want only the answer made after the change: %+v", history)
			}
		})
	}
}
