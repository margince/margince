// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];

const INPUTS: GrowthFitInput[] = [
  "offer_summary",
  "icp",
  "industry",
  "buying_center",
  "buying_intents",
  "employee_range",
  "technology",
];

// Every input in the server's order, the named ones not counting.
export function states(missing: readonly GrowthFitInput[]) {
  return INPUTS.map((input) => ({ input, present: !missing.includes(input) }));
}

export const assessmentSentence = (
  text: string,
): components["schemas"]["CompanyBriefSentence"] => ({
  text,
  nature: "assessment",
  evidence: [
    {
      entity_type: "company",
      entity_id: "o-1",
      name: "Brandt Automotive GmbH",
    },
  ],
});

export const strong: GrowthFit = {
  company_id: "o-1",
  band: "strong",
  band_capped_reason: null,
  data_completeness: {
    present: 7,
    expected: 7,
    needed: 4,
    inputs: states([]),
    missing: [],
  },
  next_step: undefined,
  sub_scores: [
    {
      dimension: "industry_fit",
      score: 88,
      reason:
        "Fleet electrification is squarely inside the industries we sell into.",
    },
    {
      dimension: "company_size",
      score: 74,
      reason:
        "51-200 employees sits where our mid-market motion converts best.",
    },
    {
      dimension: "transformation_need",
      score: 91,
      reason: "Their own roadmap names the gap our platform closes.",
    },
    {
      dimension: "access",
      score: 65,
      reason: "One warm route in, through the Head of Fleet.",
    },
  ],
  positive_factors: [
    assessmentSentence(
      "Their fleet electrification pilot matches our core offering directly.",
    ),
  ],
  negative_factors: [
    assessmentSentence("Procurement has not yet been looped in."),
  ],
  whitespace: [
    assessmentSentence(
      "They have not adopted the analytics add-on we sell alongside this.",
    ),
  ],
  objections: [
    assessmentSentence(
      "Budget for this quarter is already committed elsewhere.",
    ),
  ],
  recommended_angle: assessmentSentence(
    "Lead with the electrification pilot renewal, then introduce the " +
      "add-on once that lands.",
  ),
  generated_at: "2026-07-10T09:00:00Z",
  generated_by: "model",
};
