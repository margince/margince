// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The exit criteria a new installation's default pipeline starts with, so
// automatic stage moves have something to check from the first day.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The seeded stages the starting criteria sit on, by their English names.
const (
	seededStageQualified = "Qualified"
	seededStageDiscovery = "Discovery"
	seededStageProposal  = "Proposal"
)

type seededCriterion struct {
	stage, key string
	kind       CriterionKind
	en, de, vi string
}

// The last open stage asks for nothing: no open stage follows it.
var seededCriteria = []seededCriterion{
	{
		stage: seededStageQualified, key: SuggestBuyerNeed, kind: CriterionBuyerConfirmed,
		en: "Buyer confirmed the need", de: "Kunde hat den Bedarf bestätigt", vi: "Khách hàng đã xác nhận nhu cầu",
	},
	{
		stage: seededStageQualified, key: SuggestNextStep, kind: CriterionCustom,
		en: "Next step agreed", de: "Nächster Schritt vereinbart", vi: "Đã thống nhất bước tiếp theo",
	},
	{
		stage: seededStageDiscovery, key: "discovery_meeting", kind: CriterionEventHeld,
		en: "Discovery meeting held", de: "Gespräch zur Bedarfsanalyse hat stattgefunden", vi: "Buổi khám phá đã diễn ra",
	},
	{
		stage: seededStageProposal, key: "proposal_confirmed", kind: CriterionBuyerConfirmed,
		en: "Buyer confirmed the proposal", de: "Kunde hat das Angebot bestätigt", vi: "Khách hàng đã xác nhận đề xuất",
	},
}

func (c seededCriterion) label(language string) string {
	switch language {
	case "de":
		return c.de
	case "vi":
		return c.vi
	}
	return c.en
}

// seedExitCriteria adds the starting criteria to a just-created default pipeline.
func seedExitCriteria(ctx context.Context, tx pgx.Tx, pipeline commonapi.Pipeline, language string) error {
	byName := map[string]ids.StageID{}
	for _, stage := range *pipeline.Stages {
		byName[stage.Name] = ids.From[ids.StageKind](ids.UUID(stage.Id))
	}
	for _, c := range seededCriteria {
		stageID, ok := byName[c.stage]
		if !ok {
			return fmt.Errorf("deals: the default pipeline has no %s stage to seed criteria on", c.stage)
		}
		if _, err := appendCriterion(ctx, tx, CreateCriterionInput{StageID: stageID, Key: c.key, Label: c.label(language)}, c.kind); err != nil {
			return err
		}
	}
	return nil
}
