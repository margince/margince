// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	mailErasure = "erasure"
)

// MailStep identifies work a reader can pause independently.
type MailStep string

// PrivateAssessment and PrivateSuggestions apply only to the reader who opts out.
const (
	PrivateAssessment  MailStep = "private_assessment"
	PrivateSuggestions MailStep = "private_suggestions"
)

// MailChange names one choice so unrelated preferences survive a save.
type MailChange struct {
	Step    MailStep
	Enabled bool
}

// MailControls checks the reader's live rights for both preview and save.
type MailControls struct{ DB *database.DB }

type mailChoice struct {
	Revision        int64
	Assess, Suggest bool
}

// MailAvailability separates preference from effective permission.
type MailAvailability struct {
	Requested, Allowed bool
	Reason             string
}

// MailPolicy reflects both reader choices and installation limits.
type MailPolicy struct {
	Assessment, Model, Suggestions MailAvailability
}

// MailImpact binds confirmation to the choices and limits shown at preview.
type MailImpact struct {
	Change         MailChange
	Before, After  MailPolicy
	Version        string
	Backlog        int64
	AvoidableCalls *int64
	Unaffected     []string
}

type mailLimits struct{ queue, model, attention, suggestions, rights bool }

func currentLimits(ctx context.Context, rights bool) mailLimits {
	return mailLimits{capture.MailQueueEnabled(ctx), capture.ModelAssessmentEnabled(ctx), config.Enabled(ctx, activities.ShowMailAttention), config.Enabled(ctx, activities.ShowMailSuggestions), rights}
}

func (c mailChoice) resolve(limits mailLimits) MailPolicy {
	assessment := MailAvailability{Requested: c.Assess}
	switch {
	case !limits.rights:
		assessment.Reason = "access_lost"
	case !limits.queue:
		assessment.Reason = "queue_paused"
	case !c.Assess:
		assessment.Reason = "personal_pause"
	default:
		assessment.Allowed = true
	}
	model := assessment
	if assessment.Allowed && !limits.model {
		model.Allowed = false
		model.Reason = "model_paused"
	}
	suggestions := MailAvailability{Requested: c.Suggest}
	switch {
	case !c.Suggest:
		suggestions.Reason = "personal_pause"
	case !assessment.Allowed:
		suggestions.Reason = "assessment_required"
	case !limits.attention || !limits.suggestions:
		suggestions.Reason = "display_paused"
	default:
		suggestions.Allowed = true
	}
	return MailPolicy{Assessment: assessment, Model: model, Suggestions: suggestions}
}

func (c mailChoice) apply(change MailChange) (mailChoice, error) {
	switch change.Step {
	case PrivateAssessment:
		c.Assess = change.Enabled
	case PrivateSuggestions:
		c.Suggest = change.Enabled
	default:
		return mailChoice{}, apperrors.ErrInvalidArgument
	}
	return c, nil
}

// The lock also covers an absent row. A confirmation cannot slip between a
// worker's last check and the write it authorises.
func loadMailChoice(ctx context.Context, tx pgx.Tx, reader ids.UUID, write bool) (mailChoice, error) {
	lock := `SELECT pg_advisory_xact_lock_shared(hashtextextended(@key,0))`
	if write {
		lock = `SELECT pg_advisory_xact_lock(hashtextextended(@key,0))`
	}
	if _, err := tx.Exec(ctx, lock, pgx.NamedArgs{"key": "mail_choice:" + reader.String()}); err != nil {
		return mailChoice{}, err
	}
	var c mailChoice
	err := tx.QueryRow(ctx, `SELECT revision,assess,suggest FROM mail_choice WHERE user_id=@reader`, pgx.NamedArgs{homeReaderArg: reader}).Scan(&c.Revision, &c.Assess, &c.Suggest)
	if errors.Is(err, pgx.ErrNoRows) {
		return mailChoice{Assess: true, Suggest: true}, nil
	}
	return c, err
}

// Preview estimates the effect of one choice under current limits.
func (s MailControls) Preview(ctx context.Context, change MailChange) (MailImpact, error) {
	return s.change(ctx, change, nil)
}

// Confirm rejects a preview if the reader's choices or limits have changed.
func (s MailControls) Confirm(ctx context.Context, preview MailImpact) (MailImpact, error) {
	return s.change(ctx, preview.Change, &preview.Version)
}

func (s MailControls) change(ctx context.Context, change MailChange, expected *string) (MailImpact, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return MailImpact{}, apperrors.ErrPermissionDenied
	}
	reader := actor.UserID
	var impact MailImpact
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		live, active, err := seatAuthorityTx(ctx, tx, reader)
		if err != nil {
			return err
		}
		if !active {
			return apperrors.ErrPermissionDenied
		}
		rights := mailWorkRights(live)
		current, err := loadMailChoice(ctx, tx, reader, expected != nil)
		if err != nil {
			return err
		}
		next, err := current.apply(change)
		if err != nil {
			return err
		}
		limits := currentLimits(ctx, rights)
		impact = MailImpact{
			Change: change, Before: current.resolve(limits), After: next.resolve(limits),
			Version:    fmt.Sprintf("2/%s/%d/%v/%s/%t", reader, current.Revision, limits, change.Step, change.Enabled),
			Unaffected: []string{"mail_sync", "privacy", mailErasure, sharedLabels, "accepted_work"},
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM capture_import WHERE user_id=@reader AND mail_due_at IS NOT NULL`, pgx.NamedArgs{homeReaderArg: reader}).Scan(&impact.Backlog); err != nil {
			return err
		}
		if !impact.Before.Model.Allowed || impact.After.Model.Allowed {
			impact.AvoidableCalls = new(int64)
		}
		return impact.commit(ctx, tx, reader, expected, current, next)
	})
	if err != nil && !errors.Is(err, apperrors.ErrConflict) {
		return MailImpact{}, err
	}
	return impact, err
}

func writeMailChoice(ctx context.Context, tx pgx.Tx, reader ids.UUID, c mailChoice, change MailChange) error {
	args := pgx.NamedArgs{homeReaderArg: reader, homeRevisionKey: c.Revision + 1, "assess": c.Assess, "suggest": c.Suggest}
	if _, err := tx.Exec(ctx, `INSERT INTO mail_choice(user_id,revision,assess,suggest) VALUES(@reader,@revision,@assess,@suggest)
 ON CONFLICT(user_id) DO UPDATE SET revision=excluded.revision,assess=excluded.assess,suggest=excluded.suggest`, args); err != nil {
		return err
	}
	before := map[string]bool{string(change.Step): !change.Enabled}
	after := map[string]bool{string(change.Step): change.Enabled}
	audit, err := storekit.Audit(ctx, tx, "update", entityUser, reader, before, after)
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", entityUser, reader, eventsapi.InternalEventReportingChanged{Object: entityUser, Action: "mail_choice"})
}

func mailWorkRights(ctx context.Context) bool {
	return auth.Allows(ctx, "activity", principal.ActionRead) && auth.AllowsWrite(ctx, "activity", principal.ActionUpdate)
}

var errMailPaused = errors.New("mail assessment paused")

func withCurrentMailPolicy(ctx context.Context, db *database.DB, reader ids.UUID, fn func(context.Context, pgx.Tx) error) error {
	return db.Tx(ctx, func(tx pgx.Tx) error {
		live, err := agentForTx(identityServiceFor(db), reader, "agent:mail_assessment")(ctx, tx)
		if err != nil {
			return err
		}
		choice, err := loadMailChoice(ctx, tx, reader, false)
		if err != nil {
			return err
		}
		state := choice.resolve(currentLimits(ctx, mailWorkRights(live)))
		if !state.Model.Allowed {
			return errMailPaused
		}
		return fn(database.WithHeldTx(live, tx), tx)
	})
}

func (impact MailImpact) commit(ctx context.Context, tx pgx.Tx, reader ids.UUID, expected *string, current, next mailChoice) error {
	if expected == nil {
		return nil
	}
	if *expected != impact.Version {
		return apperrors.ErrConflict
	}
	if current == next {
		return nil
	}
	return writeMailChoice(ctx, tx, reader, next, impact.Change)
}
