// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { GrowthFitChapter } from "./companygrowthfit";

// The growth-fit chapter in each state it can be in. Each state has one
// heading, at most one sentence, and at most one verb.

const meta: Meta = {
  title: "Records/Company 360/Growth fit",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];
type Company = components["schemas"]["Company"];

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
function states(missing: readonly GrowthFitInput[]) {
  return INPUTS.map((input) => ({ input, present: !missing.includes(input) }));
}

const company: Company = {
  id: "o-1",
  writable: true,
  display_name: "Brandt Automotive GmbH",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const profileFields = {
  data: [
    {
      field: "offer_summary",
      value: "Electric delivery vans and fleet charging",
      source: "human",
      version: 1,
      updated_at: "2026-07-01T09:00:00Z",
    },
    {
      field: "icp",
      value: "Regional logistics firms with 50+ vans",
      source: "human",
      version: 1,
      updated_at: "2026-07-01T09:00:00Z",
    },
  ],
};
const facts = {
  data: [
    {
      id: "f-1",
      category: "signal",
      field: "technology",
      value: "SAP S/4HANA",
      source: "extracted",
      version: 1,
      updated_at: "2026-02-01T09:00:00Z",
    },
  ],
};

const assessmentSentence = (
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

const strong: GrowthFit = {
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

const weak: GrowthFit = {
  company_id: "o-1",
  band: "weak",
  band_capped_reason: null,
  data_completeness: {
    present: 6,
    expected: 7,
    needed: 4,
    inputs: states(["buying_center"]),
    missing: ["buying_center"],
  },
  next_step: undefined,
  sub_scores: [
    {
      dimension: "industry_fit",
      score: 22,
      reason: "Their sector is adjacent to ours at best, not a direct match.",
    },
    {
      dimension: "company_size",
      score: 35,
      reason: "Below the headcount band where our offering has proven ROI.",
    },
    {
      dimension: "transformation_need",
      score: 18,
      reason: "Nothing on record names a gap our platform would close.",
    },
    {
      dimension: "access",
      score: 40,
      reason: "No confirmed route to a decision-maker yet.",
    },
  ],
  negative_factors: [
    assessmentSentence("No named decision-maker has engaged with us."),
  ],
  objections: [
    assessmentSentence(
      "They flagged budget as frozen for the rest of the year.",
    ),
  ],
  generated_at: "2026-07-10T09:00:00Z",
  generated_by: "model",
};

const capped: GrowthFit = {
  company_id: "o-1",
  band: "moderate",
  band_capped_reason:
    "our own offering context for this segment is not yet confirmed",
  data_completeness: {
    present: 5,
    expected: 7,
    needed: 4,
    inputs: states(["icp", "buying_intents"]),
    missing: ["icp", "buying_intents"],
  },
  next_step: "confirm_offering",
  sub_scores: [
    {
      dimension: "industry_fit",
      score: 60,
      reason: "Plausible fit, but the segment mapping is still provisional.",
    },
    {
      dimension: "access",
      score: 55,
      reason: "One contact has responded, no confirmed decision path yet.",
    },
  ],
  positive_factors: [
    assessmentSentence("They have engaged with two outreach attempts already."),
  ],
  generated_at: "2026-07-10T09:00:00Z",
  generated_by: "model",
};

// Too few inputs to judge, so the server sends no scores rather than zeros.
const unknown: GrowthFit = {
  company_id: "o-1",
  band: "unknown",
  band_capped_reason: null,
  data_completeness: {
    present: 2,
    expected: 7,
    needed: 4,
    inputs: states([
      "industry",
      "buying_center",
      "buying_intents",
      "employee_range",
      "technology",
    ]),
    missing: [
      "industry",
      "buying_center",
      "buying_intents",
      "employee_range",
      "technology",
    ],
  },
  next_step: "gather_inputs",
  generated_at: "2026-07-10T09:00:00Z",
  generated_by: "deterministic",
};

// Enough inputs, and the assessment was not written.
const unwritten: GrowthFit = {
  ...unknown,
  data_completeness: weak.data_completeness,
  next_step: "retry_later",
};

function ChapterStory({
  route,
  record = company,
  aiConnected = true,
}: Readonly<{
  route: (body: unknown) => Response | Promise<Response>;
  record?: Company;
  aiConnected?: boolean;
}>) {
  installFetchStub({
    "GET /companies/o-1/growth-fit": route,
    "GET /companies/o-1/profile-fields": () => jsonResponse(profileFields),
    "GET /companies/o-1/facts": () => jsonResponse(facts),
    "GET /installation/setup": () =>
      jsonResponse({
        steps: [
          { step: "ai_models", configured: aiConnected, blocking: false },
        ],
      }),
    "GET /me": meRoute({ company: ["read", "update"] }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 760, containerType: "inline-size" }}>
        <GrowthFitChapter company={record} onOpenReceipt={() => undefined} />
      </div>
    </StoryProviders>
  );
}

const showing = (fit: GrowthFit): Story => ({
  render: () => <ChapterStory route={() => jsonResponse(fit)} />,
});

export const Strong = showing(strong);

export const StrongDark: Story = { ...Strong, globals: { theme: "dark" } };

export const Weak = showing(weak);

export const Capped = showing(capped);

export const CappedPhone: Story = { ...Capped, tags: ["uat-phone"] };

/** Too few inputs. The missing ones open their editors; the technology read has aged out. */
export const TooFewInputs = showing(unknown);

export const TooFewInputsPhone: Story = {
  ...TooFewInputs,
  tags: ["uat-phone"],
};

export const TooFewInputsReadOnly: Story = {
  render: () => (
    <ChapterStory
      route={() => jsonResponse(unknown)}
      record={{ ...company, writable: false, owner_id: "u-2" }}
    />
  ),
};

/** Enough inputs and no AI connected: the settings link replaces the verb. */
export const NoAiConnected: Story = {
  render: () => (
    <ChapterStory route={() => jsonResponse(unwritten)} aiConnected={false} />
  ),
};

export const NotWritten = showing(unwritten);

export const Loading: Story = {
  render: () => (
    <ChapterStory route={() => new Promise<Response>(() => undefined)} />
  ),
};

/** A payload this build cannot read shows the same line as a failed read. */
export const Unavailable: Story = {
  render: () => (
    <ChapterStory
      route={() => jsonResponse({ company_id: "o-1", band: "strong" })}
    />
  ),
};
