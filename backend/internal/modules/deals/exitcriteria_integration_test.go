// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

// A stage's exit criteria against a real database.
//
// The claims here are about constraints and transactions that only Postgres
// can answer: a partial unique index that frees a key on archive, a refusal
// that must fire before the CHECK does, and a renumbering that has to leave
// the surviving positions contiguous. Every row is seeded through the real
// writers, so a green here says the shipped path behaves, not that the test
// can write SQL.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	pipelinesapi "github.com/margince/margince/backend/internal/contracts/pipelines"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// openStage seeds a pipeline with one open stage and answers the stage id.
func openStage(t *testing.T, e *configEnv, semantic StageSemantic) ids.StageID {
	t.Helper()
	ctx := e.as()
	pipeline, err := e.store.CreatePipeline(ctx, CreatePipelineInput{Name: "Sales " + ids.NewV7().String()})
	if err != nil {
		t.Fatalf("seeding a pipeline: %v", err)
	}
	probability := 0
	if semantic == SemanticWon {
		probability = 100
	}
	stage, err := e.store.CreateStage(ctx, CreateStageInput{
		PipelineID: ids.From[ids.PipelineKind](ids.UUID(pipeline.Id)),
		Name:       "Qualified", Position: 0,
		Semantic:       string(semantic),
		WinProbability: &probability,
	})
	if err != nil {
		t.Fatalf("seeding a %s stage: %v", semantic, err)
	}
	return ids.From[ids.StageKind](ids.UUID(stage.Id))
}

func addCriterion(t *testing.T, e *configEnv, stageID ids.StageID, key string) pipelinesapi.StageExitCriterion {
	t.Helper()
	c, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
		StageID: stageID, Key: key, Label: "Buyer confirmed the problem",
		Kind: string(CriterionBuyerConfirmed),
	})
	if err != nil {
		t.Fatalf("adding criterion %s: %v", key, err)
	}
	return c
}

// A stage's criteria are unique by key, so an extractor citing a key names
// exactly one thing. The index is what holds it; this proves the store answers
// in the caller's vocabulary rather than letting a 23505 surface as a 500.
func TestACriterionKeyIsUniqueWithinItsStage(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	addCriterion(t, e, stageID, "buyer_confirmed")

	_, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
		StageID: stageID, Key: "buyer_confirmed", Label: "A second one",
		Kind: string(CriterionCustom),
	})
	var parse *values.ParseError
	if !errors.As(err, &parse) || parse.Code != codeCriterionKeyTaken {
		t.Fatalf("a duplicate key answered %v, not the %s refusal a client can show", err, codeCriterionKeyTaken)
	}

	// A DIFFERENT stage may hold the same key: the criteria belong to the
	// stage, and two stages asking for the same thing is ordinary.
	other := openStage(t, e, SemanticOpen)
	addCriterion(t, e, other, "buyer_confirmed")
}

// A criterion added without a key gets one made from its label. A clash in the
// same stage adds a number, and a label with no a-z letters gets the fallback.
func TestACriterionWithoutAKeyGetsOneFromItsLabel(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	add := func(label string) pipelinesapi.StageExitCriterion {
		c, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
			StageID: stageID, MintKey: true, Label: label, Kind: string(CriterionCustom),
		})
		if err != nil {
			t.Fatalf("adding %q: %v", label, err)
		}
		return c
	}
	first := add("Budget confirmed")
	second := add("Budget  confirmed!")
	fallback := add("決裁者")
	third := add("Budget confirmed?")
	for got, want := range map[string]string{
		third.Key: "budget_confirmed_3",
		first.Key: "budget_confirmed", second.Key: "budget_confirmed_2", fallback.Key: "criterion",
	} {
		if got != want {
			t.Errorf("minted key %q, want %q", got, want)
		}
	}
}

// A key the caller sent as empty is refused, not minted.
func TestAnEmptyCriterionKeyIsRefusedNotMinted(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	_, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
		StageID: stageID, Key: "", Label: "Budget", Kind: string(CriterionCustom),
	})
	if field, code, _ := fieldFault(t, err); field != criterionKeyField || code != "invalid_criterion_key" {
		t.Fatalf("an empty key answered %v, want invalid_criterion_key on the key field", err)
	}
}

// The live-key index backs the pre-check. Losing a race on it answers
// criterion_key_taken for a chosen key and takes the next number for a minted one.
func TestALostRaceOnTheLiveKeyIndexIsRecoverable(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	addCriterion(t, e, stageID, "budget")
	insert := func(in CreateCriterionInput, mint func() (string, error)) (string, error) {
		var key string
		err := e.store.Tx(e.as(), func(tx pgx.Tx) error {
			id, err := insertCriterionKeyed(e.as(), tx, in, CriterionCustom, 9, mint)
			if err != nil {
				return err
			}
			return tx.QueryRow(e.as(), `SELECT key FROM stage_exit_criterion WHERE id = $1`, id).Scan(&key)
		})
		return key, err
	}

	_, err := insert(CreateCriterionInput{StageID: stageID, Key: "budget", Label: "Budget"}, nil)
	if _, code, _ := fieldFault(t, err); code != codeCriterionKeyTaken {
		t.Fatalf("a chosen key that lost the race answered %v, not %s", err, codeCriterionKeyTaken)
	}

	candidates := []string{"budget", "budget", "budget_2"}
	next := 0
	key, err := insert(CreateCriterionInput{StageID: stageID, MintKey: true, Label: "Budget"},
		func() (string, error) { next++; return candidates[next-1], nil })
	if err != nil || key != "budget_2" {
		t.Fatalf("a minted key that lost the race got %q, %v; want budget_2", key, err)
	}
}

// Minting has no ceiling: the next number is read from the highest in use.
func TestMintingTakesTheNumberAfterTheHighestInUse(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	addCriterion(t, e, stageID, "budget")
	addCriterion(t, e, stageID, "budget_1500")
	c, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
		StageID: stageID, MintKey: true, Label: "Budget", Kind: string(CriterionCustom),
	})
	if err != nil || c.Key != "budget_1501" {
		t.Fatalf("minted %q, %v; want budget_1501", c.Key, err)
	}
}

// The key is fixed at creation: an edit of label, kind, requiredness or hint
// leaves it alone.
func TestEditingACriterionNeverChangesItsKey(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	criterion := addCriterion(t, e, stageID, "buyer_confirmed")
	label, required := "A completely different label", false
	edited, err := e.store.UpdateStageExitCriterion(e.as(), stageID,
		ids.From[ids.ExitCriterionKind](ids.UUID(criterion.Id)),
		UpdateCriterionInput{Label: &label, Required: &required, IfVersion: criterion.Version})
	if err != nil || edited.Key != "buyer_confirmed" {
		t.Fatalf("after an edit the key is %q (%v), want buyer_confirmed", edited.Key, err)
	}
}

// Won and lost are where a deal stops, so there is nothing it takes to leave
// them. No CHECK can see the stage row from the criterion, so the store owns
// this and this test is what holds it.
func TestATerminalStageCarriesNoExitCriteria(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	for _, semantic := range []StageSemantic{SemanticWon, SemanticLost} {
		stageID := openStage(t, e, semantic)
		_, err := e.store.CreateStageExitCriterion(e.as(), CreateCriterionInput{
			StageID: stageID, Key: "buyer_confirmed", Label: "Buyer confirmed",
			Kind: string(CriterionBuyerConfirmed),
		})
		var parse *values.ParseError
		if !errors.As(err, &parse) || parse.Code != codeTerminalStageNoCriteria {
			t.Errorf("a %s stage accepted a criterion (%v); it describes an exit that never happens", semantic, err)
		}
	}
}

// Archiving frees the key and keeps the row. Evidence cites a criterion by
// id, so a reader opening an older deal must still see what the stage asked
// for at the time — deleting it would make that history unreadable.
func TestArchivingACriterionKeepsItReadableAndFreesItsKey(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	first := addCriterion(t, e, stageID, "buyer_confirmed")

	if err := e.store.ArchiveStageExitCriterion(ctx, stageID,
		ids.From[ids.ExitCriterionKind](ids.UUID(first.Id)), nil); err != nil {
		t.Fatalf("archiving the criterion: %v", err)
	}

	// The key is free again, and taking it does not disturb the archived row.
	second := addCriterion(t, e, stageID, "buyer_confirmed")
	if second.Id == first.Id {
		t.Fatal("the re-added criterion reused the archived row rather than being its own fact")
	}

	live, err := e.store.ListStageExitCriteria(ctx, stageID, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("listing live criteria: %v", err)
	}
	if len(live) != 1 || live[0].Id != second.Id {
		t.Fatalf("the live list holds %d criteria; the archived one is still being served", len(live))
	}

	all, err := e.store.ListStageExitCriteria(ctx, stageID, storekit.IncludeArchived)
	if err != nil {
		t.Fatalf("listing every criterion: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("the archived criterion is gone from the full list (%d rows); its evidence is now unreadable", len(all))
	}
}

// An edit or an archive through another stage does not find the criterion,
// archived or not.
func TestAnArchivedCriterionIsNotFoundThroughAnotherStage(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	owner, other := openStage(t, e, SemanticOpen), openStage(t, e, SemanticOpen)
	criterion := ids.From[ids.ExitCriterionKind](ids.UUID(addCriterion(t, e, owner, "buyer_confirmed").Id))
	if err := e.store.ArchiveStageExitCriterion(ctx, owner, criterion, nil); err != nil {
		t.Fatalf("archiving the criterion: %v", err)
	}

	label := "Edited"
	_, err := e.store.UpdateStageExitCriterion(ctx, other, criterion, UpdateCriterionInput{Label: &label})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("editing an archived criterion through another stage → %v, want ErrNotFound", err)
	}
	if err := e.store.ArchiveStageExitCriterion(ctx, other, criterion, nil); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("archiving an archived criterion through another stage → %v, want ErrNotFound", err)
	}
}

// The survivors close the gap, so the editor never draws a hole and a later
// insert cannot collide with a position the archive left behind.
func TestArchivingACriterionClosesTheGapItLeft(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	first := addCriterion(t, e, stageID, "one")
	addCriterion(t, e, stageID, "two")
	addCriterion(t, e, stageID, "three")

	if err := e.store.ArchiveStageExitCriterion(ctx, stageID,
		ids.From[ids.ExitCriterionKind](ids.UUID(first.Id)), nil); err != nil {
		t.Fatalf("archiving the first criterion: %v", err)
	}
	live, err := e.store.ListStageExitCriteria(ctx, stageID, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("listing live criteria: %v", err)
	}
	for want, c := range live {
		if c.Position != want {
			t.Errorf("criterion %s sits at position %d, not %d; the list has a hole in it", c.Key, c.Position, want)
		}
	}
}

// Editing pipeline shape needs pipeline:update, like every other stage edit.
// A reader who may only look is refused, and told so rather than shown a 404
// that hides whether the stage exists.
func TestOnlyAPipelineAdminEditsExitCriteria(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	criterion := addCriterion(t, e, stageID, "buyer_confirmed")

	reader := context.Background()
	reader = principal.WithCorrelationID(reader, ids.NewV7())
	reader = principal.WithActor(reader, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.admin.String(), UserID: e.admin,
		Permissions: principal.Permissions{
			RoleKeys: []string{"member"},
			Objects:  map[string]principal.ObjectGrant{"pipeline": {Read: true}},
		},
	})

	if _, err := e.store.CreateStageExitCriterion(reader, CreateCriterionInput{
		StageID: stageID, Key: "sneaked_in", Label: "Sneaked in",
		Kind: string(CriterionCustom),
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a reader without pipeline:update added a criterion (%v)", err)
	}
	criterionID := ids.From[ids.ExitCriterionKind](ids.UUID(criterion.Id))
	label := "Renamed by a reader"
	if _, err := e.store.UpdateStageExitCriterion(reader, stageID, criterionID,
		UpdateCriterionInput{Label: &label}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a reader without pipeline:update edited a criterion (%v)", err)
	}
	if err := e.store.ArchiveStageExitCriterion(reader, stageID, criterionID, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a reader without pipeline:update archived a criterion (%v)", err)
	}

	// The positive control: the same reader may LIST, so the refusals above
	// are about the write and not about a fixture that denies everyone.
	if _, err := e.store.ListStageExitCriteria(reader, stageID, storekit.LiveOnly); err != nil {
		t.Errorf("a reader with pipeline:read could not list the criteria: %v", err)
	}
}

// Every criterion write is a fact the trail carries and the bus announces, so
// a subscriber watching stage shape sees the criteria change like any other.
func TestCreatingACriterionAuditsAndAnnouncesTheStage(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stageID := openStage(t, e, SemanticOpen)
	criterion := addCriterion(t, e, stageID, "buyer_confirmed")

	var auditRows int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM audit_log
		 WHERE entity_type = 'stage_exit_criterion' AND entity_id = $1 AND action = 'create'`,
		ids.UUID(criterion.Id)).Scan(&auditRows); err != nil {
		t.Fatalf("reading the audit trail: %v", err)
	}
	if auditRows != 1 {
		t.Errorf("the criterion wrote %d create audit rows; the trail cannot say who added it", auditRows)
	}

	var events int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM event_outbox
		 WHERE envelope->>'type' = 'stage.updated'
		   AND envelope->'entity'->>'id' = $1::text`,
		stageID.String()).Scan(&events); err != nil {
		t.Fatalf("reading the outbox: %v", err)
	}
	if events != 1 {
		t.Errorf("adding a criterion published %d stage.updated events; a subscriber cannot see the shape change", events)
	}
}

// The version an If-Match compares against has to MOVE, or the precondition
// is decorative: two editors both send If-Match: 1 and the second silently
// overwrites the first. stage and pipeline carry the same trigger.
func TestEditingACriterionAdvancesTheVersionItIsPinnedOn(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	criterion := addCriterion(t, e, stageID, "buyer_confirmed")
	criterionID := ids.From[ids.ExitCriterionKind](ids.UUID(criterion.Id))

	first := "Buyer said yes in writing"
	edited, err := e.store.UpdateStageExitCriterion(ctx, stageID, criterionID,
		UpdateCriterionInput{Label: &first, IfVersion: criterion.Version})
	if err != nil {
		t.Fatalf("the first edit was refused: %v", err)
	}
	if criterionVersion(edited) == criterionVersion(criterion) {
		t.Fatalf("the version stayed at %d through an edit; every If-Match would pass forever",
			criterionVersion(edited))
	}

	// The second editor still holds the ORIGINAL version, and must be refused.
	second := "Something else entirely"
	_, err = e.store.UpdateStageExitCriterion(ctx, stageID, criterionID,
		UpdateCriterionInput{Label: &second, IfVersion: criterion.Version})
	if !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Fatalf("a stale If-Match was accepted (%v); the first editor's save is gone", err)
	}
}

// The terminal rule holds from both sides. refuseCriterionOnTerminalStage
// stops a criterion reaching a closed stage; this stops the stage closing
// while it still carries criteria, which is the same invariant and the one
// that made the contract's empty-list promise false.
func TestAStageCannotCloseWhileItStillAsksForCriteria(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	criterion := addCriterion(t, e, stageID, "buyer_confirmed")

	won := string(SemanticWon)
	_, err := e.store.UpdateStage(ctx, stageID, UpdateStageInput{Semantic: &won})
	var parse *values.ParseError
	if !errors.As(err, &parse) || parse.Code != codeTerminalStageNoCriteria {
		t.Fatalf("an open stage carrying criteria closed as won (%v); the list now answers what the contract says is empty", err)
	}

	// Archiving the criteria is the way forward, and it works.
	if err := e.store.ArchiveStageExitCriterion(ctx, stageID,
		ids.From[ids.ExitCriterionKind](ids.UUID(criterion.Id)), nil); err != nil {
		t.Fatalf("archiving the criterion: %v", err)
	}
	if _, err := e.store.UpdateStage(ctx, stageID, UpdateStageInput{Semantic: &won}); err != nil {
		t.Fatalf("the stage still refused to close after its criteria were archived: %v", err)
	}
}

// Archiving a stage keeps its criteria READABLE — that is the whole reason
// they are archived rather than deleted, because evidence cites them.
func TestAnArchivedStagesCriteriaAreStillReadable(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	addCriterion(t, e, stageID, "buyer_confirmed")

	// Removing a stage is pipeline:delete, a different verb from the config
	// grant the rest of these cases use.
	remover := context.Background()
	remover = principal.WithCorrelationID(remover, ids.NewV7())
	remover = principal.WithActor(remover, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.admin.String(), UserID: e.admin,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects: map[string]principal.ObjectGrant{
				"pipeline": {Create: true, Read: true, Update: true, Delete: true},
			},
		},
	})
	if err := e.store.ArchiveStage(remover, stageID, nil); err != nil {
		t.Fatalf("archiving the stage: %v", err)
	}
	criteria, err := e.store.ListStageExitCriteria(ctx, stageID, storekit.IncludeArchived)
	if err != nil {
		t.Fatalf("an archived stage's criteria became unreadable: %v", err)
	}
	if len(criteria) != 1 {
		t.Fatalf("the archived stage answered %d criteria; the evidence citing them cannot be read back", len(criteria))
	}
}

// A stage cannot become terminal while deals are still sitting in it.
//
// THE BYPASS THIS CLOSES. Moving a deal into an OPEN stage is ungated — an
// ordinary pipeline step. Closing one as won is not: it passes the evidence
// gate, which is what makes a won deal a claim somebody stood behind. Without
// this, a caller holding pipeline:update takes the first route and then flips
// the stage's semantic, and every deal already in it sits in a won stage having
// passed nothing.
//
// The deals' own status stays `open` with a NULL reason, so the column report
// and the deal_won_without_contract_only_when_won CHECK both stay consistent —
// which is precisely why nothing else notices, and why this is a refusal at the
// flip rather than an assertion somewhere downstream.
func TestAStageCannotCloseWhileOpenDealsAreStillInIt(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	dealID := seedDealInStage(t, e, stageID)

	won := string(SemanticWon)
	_, err := e.store.UpdateStage(ctx, stageID, UpdateStageInput{Semantic: &won})

	var parse *values.ParseError
	if !errors.As(err, &parse) || parse.Code != codeTerminalStageHoldsOpenDeals {
		t.Fatalf("an open stage holding an undecided deal closed as won (%v) — every deal in it now "+
			"reads as won to any reader taking the stage's semantic, having passed no evidence gate", err)
	}
	// No count on the wire: the refusal is read by whoever holds
	// pipeline:update, who is not necessarily entitled to every deal in it.
	if strings.ContainsAny(parse.Message, "0123456789") {
		t.Errorf("the refusal names a number (%q) — how many deals an admin cannot see through is a "+
			"fact about the estate, and the way forward does not need it", parse.Message)
	}
	// And it refused BEFORE writing: the stage is still open.
	if got := storedStageSemantic(t, e, stageID); got != SemanticOpen {
		t.Errorf("the stage reads %q after a refused flip, want it left open", got)
	}

	// MOVING the deal is the way forward the refusal names, and it works with
	// the grants an admin already holds — no wider authority is needed to get
	// past this guard than to have caused it.
	moveDealToAnotherOpenStage(t, e, stageID, dealID)
	if _, err := e.store.UpdateStage(ctx, stageID, UpdateStageInput{Semantic: &won}); err != nil {
		t.Fatalf("the stage still refused to close after its only deal left it: %v", err)
	}
}

// A stage holding a DECIDED deal closes normally.
//
// The complement, and the assertion that keeps the guard from being "refuse
// whenever any deal is here": a deal already won or lost carries its own
// decided status and was never resting on the stage's semantic, so the flip
// cannot make it unevidenced. Without this case the guard could tighten to
// refuse every flip and still pass the test above.
func TestAStageHoldingOnlyDecidedDealsStillCloses(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stageID := openStage(t, e, SemanticOpen)
	dealID := seedDealInStage(t, e, stageID)

	// Archived through the real writer, so the row is shaped as production
	// shapes it rather than by an UPDATE this test invented. Archiving takes
	// deal:delete, which asDealWriter deliberately lacks — widening that shared
	// context would weaken every other test standing on it, so this one act
	// gets its own authority.
	if _, err := e.store.ArchiveDeal(e.asDealArchiver(), dealID, nil); err != nil {
		t.Fatalf("taking the deal out of the open set: %v", err)
	}

	won := string(SemanticWon)
	if _, err := e.store.UpdateStage(ctx, stageID, UpdateStageInput{Semantic: &won}); err != nil {
		t.Fatalf("a stage holding no open deal refused to close (%v) — the guard is refusing on the "+
			"presence of a deal rather than on an undecided one", err)
	}
}

// seedDealInStage puts one live, open deal in a stage through the real writer.
func seedDealInStage(t *testing.T, e *configEnv, stageID ids.StageID) ids.DealID {
	t.Helper()
	var pipelineID ids.PipelineID
	if err := e.store.Tx(e.as(), func(tx pgx.Tx) error {
		return tx.QueryRow(e.as(), `SELECT pipeline_id FROM stage WHERE id = $1`, stageID).Scan(&pipelineID)
	}); err != nil {
		t.Fatalf("reading the stage's pipeline: %v", err)
	}
	owner := ids.From[ids.UserKind](e.admin)
	deal, err := e.store.CreateDeal(e.asDealWriter(), CreateDealInput{
		Source: "manual",
		Name:   "Warehouse rollout", PipelineID: pipelineID, StageID: stageID,
		OwnerID: &owner, OwnerExact: true,
	})
	if err != nil {
		t.Fatalf("seeding a deal: %v", err)
	}
	return ids.From[ids.DealKind](ids.UUID(deal.Id))
}

// storedStageSemantic reads the stage's stored semantic through the module's
// own reader, which is what a refusal must have left alone.
func storedStageSemantic(t *testing.T, e *configEnv, stageID ids.StageID) StageSemantic {
	t.Helper()
	var semantic StageSemantic
	if err := e.store.Tx(e.as(), func(tx pgx.Tx) error {
		var err error
		semantic, err = stageSemanticOf(e.as(), tx, stageID)
		return err
	}); err != nil {
		t.Fatalf("reading the stage's semantic: %v", err)
	}
	return semantic
}

// moveDealToAnotherOpenStage is the remedy the refusal names: a second open
// stage in the same pipeline, and the deal moved into it.
func moveDealToAnotherOpenStage(t *testing.T, e *configEnv, from ids.StageID, dealID ids.DealID) {
	t.Helper()
	var pipelineID ids.PipelineID
	if err := e.store.Tx(e.as(), func(tx pgx.Tx) error {
		return tx.QueryRow(e.as(), `SELECT pipeline_id FROM stage WHERE id = $1`, from).Scan(&pipelineID)
	}); err != nil {
		t.Fatalf("reading the stage's pipeline: %v", err)
	}
	probability := 0
	next, err := e.store.CreateStage(e.as(), CreateStageInput{
		PipelineID: pipelineID, Name: "Negotiating", Position: 1,
		Semantic: string(SemanticOpen), WinProbability: &probability,
	})
	if err != nil {
		t.Fatalf("seeding the stage to move to: %v", err)
	}
	target := ids.From[ids.StageKind](ids.UUID(next.Id))
	if _, err := e.store.AdvanceDeal(e.asDealWriter(), dealID, AdvanceDealInput{ToStageID: target}); err != nil {
		t.Fatalf("moving the deal out of the closing stage: %v", err)
	}
}

// asDealArchiver is asDealWriter plus the one grant an archive needs.
//
// Separate rather than widened, for the reason archiveRepPerms is separate one
// module over: a shared fixture handed a grant it does not need makes every
// refusal proven through it weaker, and deal:delete is exactly the authority
// several of those refusals are about.
func (e *configEnv) asDealArchiver() context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.admin.String(), UserID: e.admin,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{
				"deal":     {Create: true, Read: true, Update: true, Delete: true},
				"pipeline": {Create: true, Read: true, Update: true},
			},
		},
	})
}

// A stage cannot stop meaning what its deals were decided under.
//
// The sibling case was refused already: an open stage with undecided deals
// cannot become terminal. This is the direction that was not. A won stage could become
// lost or open while the deals in it stayed won, so the same deal read won from
// its own status and lost from the stage it sits in.
func TestAStageHoldingDecidedDealsCannotChangeWhatItMeans(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		decided, wanted StageSemantic
	}{
		{"a won stage cannot become lost", SemanticWon, SemanticLost},
		{"a won stage cannot reopen", SemanticWon, SemanticOpen},
		{"a lost stage cannot become won", SemanticLost, SemanticWon},
		{"a lost stage cannot reopen", SemanticLost, SemanticOpen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupConfigEnv(t)
			ctx := e.as()
			stage := e.seedStage(ctx, t, "Negotiation "+tc.name, 60)
			deal := seedDealInStage(t, e, stage)

			// The deal is decided first, which is the only order the two guards
			// allow together: the sibling refuses closing a stage that still
			// holds an open deal, so the stage can only follow the deal into a
			// terminal state. That is also how the estate reaches this shape in
			// practice.
			decideDeal(t, e, deal, tc.decided)
			decided := string(tc.decided)
			if _, err := e.store.UpdateStage(ctx, stage, UpdateStageInput{Semantic: &decided}); err != nil {
				t.Fatalf("closing the stage as %s: %v", tc.decided, err)
			}

			wanted := string(tc.wanted)
			_, err := e.store.UpdateStage(ctx, stage, UpdateStageInput{Semantic: &wanted})
			if err == nil {
				t.Fatalf("the stage became %s while it still held a %s deal", tc.wanted, tc.decided)
			}
			var parse *values.ParseError
			if !errors.As(err, &parse) || parse.Code != codeStageHoldsDecidedDeals {
				t.Fatalf("the refusal is %v, which does not name the decided deals it is about", err)
			}
			if got := storedStageSemantic(t, e, stage); got != tc.decided {
				t.Errorf("the stage now reads %s, so the refusal did not leave it alone", got)
			}
		})
	}
}

// An empty stage is free to change: the guard is about the deals in it, not
// about the stage having once been terminal.
func TestAnEmptyTerminalStageCanChangeWhatItMeans(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	stage := e.seedStage(ctx, t, "Negotiation empty", 60)
	won := string(SemanticWon)
	if _, err := e.store.UpdateStage(ctx, stage, UpdateStageInput{Semantic: &won}); err != nil {
		t.Fatalf("closing the stage as won: %v", err)
	}
	lost := string(SemanticLost)
	if _, err := e.store.UpdateStage(ctx, stage, UpdateStageInput{Semantic: &lost}); err != nil {
		t.Fatalf("an empty won stage refused to become lost: %v", err)
	}
}

// decideDeal sets the deal's own status, which is what the stage's semantic is
// being flipped out from under. Written directly rather than through the close
// path: that path runs the evidence gate, and what this guard counts is the
// status column the gate eventually writes.
func decideDeal(t *testing.T, e *configEnv, deal ids.DealID, semantic StageSemantic) {
	t.Helper()
	status := string(DealWon)
	// A lost deal carries its reason, which deal_lost_reason requires and
	// deal_lost_reason_only_when_lost refuses on anything else. The fixture
	// obeys the same pair production does.
	var reason *string
	if semantic == SemanticLost {
		status = string(DealLost)
		lost := "undercut on price"
		reason = &lost
	}
	if err := e.store.Tx(e.as(), func(tx pgx.Tx) error {
		_, err := tx.Exec(e.as(),
			`UPDATE deal SET status = $2, lost_reason = $3, closed_at = now() WHERE id = $1`,
			deal, status, reason)
		return err
	}); err != nil {
		t.Fatalf("deciding the deal as %s: %v", status, err)
	}
}
