// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Pipeline/stage configuration beyond create (B-EP02): bounded config
// mutations, each a first-class fact per events.md §5.3b — renames and
// probability changes ride stage.updated, reorders ride ONE
// pipeline.updated with the position delta (never N stage.updated).

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// cleanLadderName is the one rule for a pipeline's or stage's name. Zero-width
// runes are dropped before the name is judged, so "\u200bAlpha" cannot sit beside
// "Alpha" and read as a free name.
func cleanLadderName(field, raw string) (string, error) {
	name, err := httperr.RequireNonBlank(field, values.WithoutZeroWidth(raw))
	if err != nil {
		return "", err
	}
	return name, httperr.RequireWithin(field, name, values.TextLabelCharacters)
}

type UpdatePipelineInput struct {
	BillingAskedFromStageID *ids.StageID
	BillingStageSet         bool
	DealNameTemplate        *string
	DealNameTemplateSet     bool
	Name                    *string
	IsDefault               *bool
	Position                *int
	IfVersion               *int64
}

func (s *Store) UpdatePipeline(ctx context.Context, id ids.PipelineID, in UpdatePipelineInput) (crmcontracts.Pipeline, error) {
	if err := auth.Require(ctx, "pipeline", principal.ActionUpdate); err != nil {
		return crmcontracts.Pipeline{}, err
	}
	if in.Name != nil {
		name, err := cleanLadderName("name", *in.Name)
		if err != nil {
			return crmcontracts.Pipeline{}, err
		}
		in.Name = &name
	}
	in, err := in.withCleanTemplate()
	if err != nil {
		return crmcontracts.Pipeline{}, err
	}
	var out crmcontracts.Pipeline
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.RefuseArchived(ctx, tx, "pipeline", id.UUID); err != nil {
			return err
		}
		if in.IsDefault != nil && *in.IsDefault {
			if err := lockPromotion(ctx, tx, id); err != nil {
				return err
			}
		}
		// The row lock makes the read below and the update one race-free unit.
		lock, err := storekit.LockRow(ctx, tx, "pipeline", id.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		current, err := readPipelineConfig(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.IfVersion != nil && *in.IfVersion != current.version {
			return apperrors.ErrVersionSkew
		}
		if err := validateBillingStage(ctx, tx, id, in.BillingAskedFromStageID, in.BillingStageSet); err != nil {
			return err
		}
		// An update naming no field changes nothing, and an audit row for it
		// would record a transition that never happened.
		if patch := pipelineUpdatePatch(current, in); !patch.Empty() {
			promoting := in.IsDefault != nil && *in.IsDefault
			if err := writePipelineUpdate(ctx, tx, lock, id, patch, promoting); err != nil {
				return err
			}
		}
		if out, err = readPipeline(ctx, tx, id); err != nil {
			return fmt.Errorf("read updated pipeline: %w", err)
		}
		return nil
	})
	return out, err
}

// writePipelineUpdate commits the patch, its audit row and the one
// pipeline.updated event as a unit. The event's changed_fields is the patch's
// after-image, so the trail and the wire body report the same touched fields,
// and the before-image beside it says what each of them held first.
func writePipelineUpdate(ctx context.Context, tx pgx.Tx, lock storekit.RowLock,
	id ids.PipelineID, patch *storekit.Patch, promoting bool,
) error {
	// Exactly one default pipeline: promoting this one demotes the incumbent
	// in the same transaction.
	if promoting {
		if _, err := tx.Exec(ctx,
			`UPDATE pipeline SET is_default = false WHERE is_default AND id <> $1`, id); err != nil {
			return fmt.Errorf("demote incumbent default pipeline: %w", err)
		}
	}
	if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
		if refused := pipelineUniqueRefusal(err); refused != nil {
			return refused
		}
		return fmt.Errorf("update pipeline: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "pipeline", id.UUID, patch.Before(), patch.After())
	if err != nil {
		return fmt.Errorf("audit pipeline update: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, crmcontracts.PublicEventPipelineUpdated{
		ChangedFields: patch.After(),
	}); err != nil {
		return fmt.Errorf("emit pipeline.updated: %w", err)
	}
	return nil
}

type CreateStageInput struct {
	PipelineID     ids.PipelineID
	Name           string
	Position       int
	Semantic       string
	WinProbability *int
	// NameTranslations is the name in further UI languages, nil for none.
	NameTranslations map[string]string
}

func (s *Store) CreateStage(ctx context.Context, in CreateStageInput) (crmcontracts.Stage, error) {
	if err := auth.Require(ctx, "pipeline", principal.ActionUpdate); err != nil {
		return crmcontracts.Stage{}, err
	}
	if in.Semantic == "" {
		in.Semantic = string(SemanticOpen)
	}
	if _, err := ParseStageSemantic(in.Semantic); err != nil {
		return crmcontracts.Stage{}, err
	}
	if err := refuseAgentSemanticChange(ctx, string(SemanticOpen), &in.Semantic); err != nil {
		return crmcontracts.Stage{}, err
	}
	if err := checkStagePosition(in.Position); err != nil {
		return crmcontracts.Stage{}, err
	}
	name, err := cleanLadderName("name", in.Name)
	if err != nil {
		return crmcontracts.Stage{}, err
	}
	in.Name = name
	translations, err := labeltranslation.Normalize(stageNameTranslationsField, closingNames(in.Name, in.NameTranslations))
	if err != nil {
		return crmcontracts.Stage{}, err
	}
	probability := stageProbability(in.Semantic, in.WinProbability)
	var out crmcontracts.Stage
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		// The pipeline row before the insert, as every ladder write takes it: a
		// reorder holding it would otherwise wait on this insert's position
		// while this insert waited on the pipeline.
		if err := lockLadder(ctx, tx, in.PipelineID); err != nil {
			return err
		}
		var stageID ids.StageID
		err := tx.QueryRow(ctx, `
			INSERT INTO stage (pipeline_id, name, position, semantic, win_probability, name_translations)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id`,
			in.PipelineID, in.Name, in.Position, in.Semantic, probability, translations).Scan(&stageID)
		if err != nil {
			if refused := stageUniqueRefusal(err, &in.Name, &in.Position); refused != nil {
				return refused
			}
			return fmt.Errorf("insert stage: %w", err)
		}
		if err := markLadderChanged(ctx, tx, in.PipelineID); err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "create", "stage", stageID.UUID, nil,
			stageCreateImage(in.PipelineID, in.Name, in.Semantic, translations))
		if err != nil {
			return fmt.Errorf("audit stage create: %w", err)
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, stageID.UUID, stageCreatedPayload(in.PipelineID, in.Name, in.Position, in.Semantic, probability)); err != nil {
			return fmt.Errorf("emit stage.created: %w", err)
		}
		// An open stage created at the end of the ladder lands after the closing
		// pair; it goes in front of them here rather than by a second request.
		if err := putOpenFirst(ctx, tx, auditID, in.PipelineID); err != nil {
			return err
		}
		if out, err = readStage(ctx, tx, stageID, storekit.LiveOnly); err != nil {
			return fmt.Errorf("read created stage: %w", err)
		}
		return nil
	})
	return out, err
}

// stageCreateImage is the audit image of a stage's creation, shared by every
// writer that inserts a stage.
func stageCreateImage(pipelineID ids.PipelineID, name, semantic string, translations map[string]string) map[string]any {
	return map[string]any{
		"pipeline_id": pipelineID, stageNameField: name, stageSemanticField: semantic,
		stageNameTranslationsField: translations,
	}
}

// stageCreatedPayload builds the stage.created wire payload from
// CreateStage's resolved inputs — the ONE place that maps the local
// values onto the published schema, so a future field rename shows up
// here rather than at an independently-drifting map literal.
func stageCreatedPayload(pipelineID ids.PipelineID, name string, position int, semantic string, winProbability int) crmcontracts.PublicEventStageCreated {
	return crmcontracts.PublicEventStageCreated{
		PipelineId:     openapi_types.UUID(pipelineID.UUID),
		Name:           name,
		Position:       position,
		Semantic:       semantic,
		WinProbability: winProbability,
	}
}

func (s *Store) GetStage(ctx context.Context, id ids.StageID) (crmcontracts.Stage, error) {
	if err := auth.Require(ctx, "pipeline", principal.ActionRead); err != nil {
		return crmcontracts.Stage{}, err
	}
	var out crmcontracts.Stage
	err := s.Tx(ctx, func(tx pgx.Tx) (err error) {
		out, err = readStage(ctx, tx, id, storekit.IncludeArchived)
		return err
	})
	return out, err
}

func (s *Store) ListStages(ctx context.Context, pipelineID *ids.PipelineID, archived storekit.ArchivedFilter) ([]crmcontracts.Stage, error) {
	if err := auth.Require(ctx, "pipeline", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []crmcontracts.Stage
	err := s.Tx(ctx, func(tx pgx.Tx) (err error) {
		var args []any
		where := predicateAlways
		if pipelineID != nil {
			args = append(args, *pipelineID)
			where = storekit.SQLf("s.pipeline_id = $%d", len(args))
		}
		if archived == storekit.LiveOnly {
			where += " AND s.archived_at IS NULL"
		}
		out, err = readStages(ctx, tx, where, args)
		return err
	})
	return out, err
}

// stageNameTranslationsField is the column and the request field the
// translated stage names travel in.
const stageNameTranslationsField = "name_translations"

// stageNameField is the key a stage's name travels under in an audit image.
const stageNameField = "name"

type UpdateStageInput struct {
	// NameTranslations replaces the stored map when set.
	NameTranslations map[string]string
	Name             *string
	Position         *int
	Semantic         *string
	WinProbability   *int
	IfVersion        *int64
}

func (s *Store) UpdateStage(ctx context.Context, id ids.StageID, in UpdateStageInput) (crmcontracts.Stage, error) {
	if err := auth.Require(ctx, "pipeline", principal.ActionUpdate); err != nil {
		return crmcontracts.Stage{}, err
	}
	if in.Position != nil {
		if err := checkStagePosition(*in.Position); err != nil {
			return crmcontracts.Stage{}, err
		}
	}
	if in.Name != nil {
		name, err := cleanLadderName("name", *in.Name)
		if err != nil {
			return crmcontracts.Stage{}, err
		}
		in.Name = &name
	}
	if in.NameTranslations != nil {
		translations, err := labeltranslation.Normalize(stageNameTranslationsField, in.NameTranslations)
		if err != nil {
			return crmcontracts.Stage{}, err
		}
		in.NameTranslations = translations
	}
	var out crmcontracts.Stage
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.RefuseArchived(ctx, tx, "stage", id.UUID); err != nil {
			return err
		}
		// The pipeline row first, then the stage's own: a reorder and a
		// removal both reshape this list, and taking the same row first
		// on both paths is what keeps them queueing rather than
		// deadlocking (lockStageConfig).
		pipelineID, err := lockStageConfig(ctx, tx, id)
		if err != nil {
			return err
		}
		// The row lock makes the read below and the update one race-free unit.
		lock, err := storekit.LockRow(ctx, tx, "stage", id.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		current, err := readStageConfig(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.IfVersion != nil && *in.IfVersion != current.version {
			return apperrors.ErrVersionSkew
		}
		if err := refuseBillingStageRetype(ctx, tx, id, in.Semantic); err != nil {
			return err
		}
		if err := refuseAgentSemanticChange(ctx, current.semantic, in.Semantic); err != nil {
			return err
		}
		if err := refuseLastClosingStageRetype(ctx, tx, id, pipelineID, current.semantic, in.Semantic); err != nil {
			return err
		}
		if err := refuseTerminalWithCriteria(ctx, tx, id, current.semantic, in.Semantic); err != nil {
			return err
		}
		if err := refuseTerminalWithOpenDeals(ctx, tx, id, current.semantic, in.Semantic); err != nil {
			return err
		}
		if err := refuseFlipUnderDecidedDeals(ctx, tx, id, current.semantic, in.Semantic); err != nil {
			return err
		}
		if in.Position != nil && *in.Position != current.position {
			if err := refuseMovingAGatedLadder(ctx, tx, pipelineID); err != nil {
				return err
			}
		}
		// An update naming no field changes nothing, and an audit row for it
		// would record a transition that never happened.
		if patch := stageUpdatePatch(current, in); !patch.Empty() {
			auditID, err := writeStageUpdate(ctx, tx, lock, id, pipelineID, patch, in)
			if err != nil {
				return err
			}
			if err := holdLadderShape(ctx, tx, auditID, pipelineID, current, in); err != nil {
				return err
			}
		}
		if out, err = readStage(ctx, tx, id, storekit.IncludeArchived); err != nil {
			return fmt.Errorf("read updated stage: %w", err)
		}
		return nil
	})
	return out, err
}

// writeStageUpdate commits the patch, its audit row and the events this save
// earned, answering the audit row id later facts of the same write ride. The audit images come from the patch, so `before` holds what each
// touched column really held and neither image mentions a column left alone.
func writeStageUpdate(ctx context.Context, tx pgx.Tx, lock storekit.RowLock,
	id ids.StageID, pipelineID ids.PipelineID, patch *storekit.Patch, in UpdateStageInput,
) (ids.UUID, error) {
	if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
		if refused := stageUniqueRefusal(err, in.Name, in.Position); refused != nil {
			return ids.UUID{}, refused
		}
		return ids.UUID{}, fmt.Errorf("update stage: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "stage", id.UUID, patch.Before(), patch.After())
	if err != nil {
		return ids.UUID{}, fmt.Errorf("audit stage update: %w", err)
	}
	// A reorder is a pipeline-level fact (pipeline.updated with the
	// position delta); a name/semantic/probability edit is a stage-level
	// fact (stage.updated). A single settings save can carry BOTH (the
	// UI sends position alongside the edited fields), so emit each fact
	// the update actually touched — they are NOT mutually exclusive.
	// Treating them as exclusive dropped stage.updated whenever a position
	// rode along, so a name/semantic change silently never reached
	// subscribers.
	if in.Position != nil {
		if err := storekit.EmitEvent(ctx, tx, auditID, pipelineID.UUID, crmcontracts.PublicEventPipelineUpdated{
			ChangedFields: map[string]any{stagePositionsField: map[string]any{id.String(): *in.Position}},
		}); err != nil {
			return ids.UUID{}, fmt.Errorf("emit pipeline reorder: %w", err)
		}
	}
	if in.Name != nil || in.Semantic != nil || in.WinProbability != nil || in.NameTranslations != nil {
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, stageUpdatedPayload(pipelineID, in)); err != nil {
			return ids.UUID{}, fmt.Errorf("emit stage update: %w", err)
		}
	}
	return auditID, nil
}

// stageUpdatedPayload builds the stage.updated wire payload from
// UpdateStage's inputs — the ONE place that maps the local values onto
// the published schema. It carries only the fields this update actually
// touched (BOUNDED, not open — position never appears here: a position
// change publishes a pipeline.updated instead, per the caller's branch),
// so an untouched field stays a nil pointer and is omitted from the wire
// body rather than marshaled as null.
//
// A terminal semantic forces the committed win_probability (won → 100,
// lost → 0), so the payload MUST reflect that committed value, not the
// caller's input — otherwise a subscriber would see a win_probability that
// never hit the row. It reads that value from committedWinProbability, the
// same call the patch binds, rather than deriving it a second time.
func stageUpdatedPayload(pipelineID ids.PipelineID, in UpdateStageInput) crmcontracts.PublicEventStageUpdated {
	return crmcontracts.PublicEventStageUpdated{
		PipelineId:     openapi_types.UUID(pipelineID.UUID),
		Name:           in.Name,
		Semantic:       in.Semantic,
		WinProbability: committedWinProbability(in),
	}
}

// codeTerminalStageHoldsOpenDeals is what a semantic flip answers when the
// stage still holds deals nobody has decided.
const codeTerminalStageHoldsOpenDeals = "terminal_stage_holds_open_deals"

// refuseTerminalWithOpenDeals stops a stage becoming won or lost while deals
// are still sitting in it, undecided.
//
// THE BYPASS. Moving a deal into an OPEN stage is ungated — it is an ordinary
// pipeline step. Closing one as won is not: it passes the evidence gate, which
// is what makes `deal.status = 'won'` a claim somebody stood behind. A caller
// holding pipeline:update could take the first route and then flip the stage's
// semantic, and the deals already in it would sit in a won stage having passed
// nothing. Their own `status` stays `open` with a NULL reason, so the column
// report and the deal_won_without_contract_only_when_won CHECK both stay
// consistent — which is exactly why nothing notices. Any reader deriving "won"
// from the stage rather than from the deal counts wins that never happened.
//
// REFUSE rather than re-run the evidence question. The alternative — closing
// those deals as part of the flip — decides an unbounded number of deals on a
// write that named none of them, each needing its own reason, from an admin
// editing pipeline configuration who is not looking at any deal. A refusal
// leaves every deal where it is and says what to do.
//
// LIVE and OPEN only. An archived deal is out of the pipeline's story, and one
// already won or lost carries its own decided status — the flip cannot make it
// unevidenced, because it was never resting on the stage's semantic. This is
// the sibling of refuseTerminalWithCriteria and takes the same shape: the flip
// is refused while something in the stage still contradicts it, and the way
// forward is stated rather than taken silently.
//
// It runs under the stage's row lock, so a deal arriving between this count and
// the write queues behind it — the same unit the version check relies on.
func refuseTerminalWithOpenDeals(
	ctx context.Context, tx pgx.Tx, stageID ids.StageID, currentSemantic string, wanted *string,
) error {
	if wanted == nil || !StageSemantic(*wanted).Terminal() || StageSemantic(currentSemantic).Terminal() {
		return nil
	}
	var open int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM deal
		 WHERE stage_id = $1 AND archived_at IS NULL AND status = $2`,
		stageID, string(DealOpen)).Scan(&open); err != nil {
		return fmt.Errorf("count the stage's open deals: %w", err)
	}
	if open == 0 {
		return nil
	}
	// NO COUNT in the message. How many deals an admin cannot see the pipeline
	// through is a fact about the estate, and this refusal is read by whoever
	// holds pipeline:update — not necessarily by somebody entitled to every
	// deal in it. The way forward does not need the number.
	return &values.ParseError{
		Field: stageSemanticField, Code: codeTerminalStageHoldsOpenDeals,
		Message: "this stage still holds open deals; decide or move them before closing it as won or lost",
	}
}
