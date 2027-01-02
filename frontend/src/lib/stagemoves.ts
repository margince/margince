// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The words for a stage's standing with automatic moves, shared by pipeline
// setup and the deal page.

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";

type Move = components["schemas"]["StageAutomaticMove"];

export const BLOCKED_REASON_LABEL: Record<
  NonNullable<Move["blocked_reason"]>,
  MessageKey
> = {
  no_criteria: "stage.moves.reason.noCriteria",
  optional_only: "stage.moves.reason.optionalOnly",
  manual_only: "stage.moves.reason.manualOnly",
};

export const SUGGESTION_LABEL: Record<
  components["schemas"]["SuggestedExitCriterion"]["code"],
  MessageKey
> = {
  buyer_need: "stage.moves.suggest.buyerNeed",
  next_step: "stage.moves.suggest.nextStep",
};
