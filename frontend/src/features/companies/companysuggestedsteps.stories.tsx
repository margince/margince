// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import type { Company360 } from "../../lib/company360";
import { company360, emptySection } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { AccountScan } from "./accountscan";
import type { Suggestion } from "./company360.suggestions";
import { CompanySuggestedSteps } from "./companysuggestedsteps";

const meta: Meta<typeof CompanySuggestedSteps> = {
  title: "Records/Company 360/Suggested next steps",
  component: CompanySuggestedSteps,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof CompanySuggestedSteps>;
type DealSuggestion = components["schemas"]["DealSuggestion"];

const task = (subject: string): Suggestion["task"] => ({
  subject,
  source: "manual",
  links: [{ entity_type: "company", entity_id: company360.company.id }],
});

const QUESTION: Suggestion = {
  kind: "question_unanswered",
  fingerprint: "f-question",
  written_by: "model",
  title: "Answer Katrin on the price for 200 seats",
  reason: "Katrin asked what 200 seats would cost. No figure was sent.",
  evidence: [
    {
      entity_type: "activity",
      entity_id: "a-1",
      email_summary: {
        activity_id: "a-1",
        occurred_at: "2026-05-14T09:00:00Z",
        occurred_precision: "instant",
        version: 1,
        subject: "Price for the whole team",
        preview: "What would 200 seats cost us per year?",
        counterparty: "Katrin Berger",
        direction: "inbound",
        display_status: "team",
        move: "needs_reply",
        attachment_count: 0,
      },
    },
  ],
  action: { kind: "draft_reply", activity_id: "a-1" },
  task: task("Answer Katrin on the price for 200 seats"),
};

const RISK: Suggestion = {
  kind: "risk_raised",
  fingerprint: "f-risk",
  written_by: "model",
  title: "Address the data residency concern",
  reason: "Jan wrote that hosting outside the EU would end the evaluation.",
  evidence: [
    {
      entity_type: "activity",
      entity_id: "a-2",
      name: "Hosting",
      quote: "Hosting outside the EU would end this evaluation for us.",
      at: "2026-05-02T09:00:00Z",
      origin: "Email they sent",
    },
  ],
  action: null,
  task: task("Address the data residency concern"),
};

const STALLED: Suggestion = {
  kind: "stalled_deal",
  fingerprint: "f-stalled",
  title: "Move stalled deal “Fleet renewal”",
  reason: "“Fleet renewal” has had no activity for 100 days.",
  evidence: [
    {
      entity_type: "deal",
      entity_id: "d-1",
      name: "Fleet renewal",
      at: "2026-02-20T09:00:00Z",
      origin: "Open deal, last worked",
    },
  ],
  action: { kind: "open_deal", deal_id: "d-1" },
  task: task("Move stalled deal “Fleet renewal”"),
};

const MEETING: Company360["next_meeting"] = {
  activity_id: "a-9",
  starts_at: "2026-06-04T12:00:00Z",
  occurred_precision: "instant",
  subject: "Renewal review",
  participants: [{ contact_id: "p-1", display_name: "Katrin Berger" }],
};

const FOUND_DEAL: DealSuggestion = {
  id: "ds-1",
  kind: "open_deal",
  name_hint: "meeting_held",
  company_id: company360.company.id,
  company_name: company360.company.display_name,
  pipeline_id: "pl-1",
  stage_id: "st-1",
  amount_minor: 4800000,
  currency: "EUR",
  close_date: "2026-09-30",
  confidence: 0.72,
  evidence: [
    {
      kind: "meeting",
      activity_id: "a-3",
      title: "Requirements workshop",
      occurred_at: "2026-05-28T09:00:00Z",
    },
  ],
  state: "open",
  created_at: "2026-05-29T09:00:00Z",
};

const settled: AccountScan = {
  company_id: company360.company.id,
  state: "done",
  generated_at: "2026-06-01T08:00:00Z",
  generated_by: "model",
  read: { exchanges: 14, deals: 1, window_days: 180 },
  findings: [QUESTION, RISK, STALLED],
  findings_dropped: 2,
};

function section(
  scan: Partial<AccountScan>,
  view: Partial<Company360> = {},
  deals: DealSuggestion[] = [],
  seat: "full" | "read" = "full",
): Story {
  return {
    render: () => {
      const id = company360.company.id;
      const answer = () => jsonResponse({ ...settled, ...scan });
      installFetchStub({
        "GET /me": meRoute(
          {
            company: ["read", "update"],
            activity: ["read", "create", "update"],
            deal: ["read", "create", "update"],
          },
          { seat },
        ),
        [`POST /companies/${id}/scan`]: answer,
        [`GET /companies/${id}/scan`]: answer,
        "GET /deal-suggestions": () =>
          jsonResponse({ data: deals, page: emptySection.page }),
      });
      return (
        <StoryProviders>
          <CompanySuggestedSteps
            companyId={id}
            view={{ ...company360, ...view }}
            onPrepareMeeting={() => undefined}
            onOpenRecord={() => undefined}
            onOpenReceipt={() => undefined}
            onOpenEmail={() => undefined}
            onPerform={() => undefined}
            onOpenTask={() => undefined}
          />
        </StoryProviders>
      );
    },
  };
}

export const Read: Story = section({}, { next_meeting: MEETING });

export const ReadDark: Story = { ...Read, globals: { theme: "dark" } };

/** The verbs stand under the words, and the caption under the heading. */
export const Phone: Story = {
  ...Read,
  globals: { viewport: { value: "phone" } },
};

export const FromRulesOnly: Story = section({
  generated_by: "deterministic",
  read: { exchanges: 1, deals: 1, window_days: 180 },
  findings: [STALLED],
  findings_dropped: 0,
});

/** The reason stands under the rows, and says already that rules wrote them. */
export const NoModel: Story = section({
  state: "degraded",
  generated_by: "deterministic",
  degrade_reason:
    "No model is configured here, so only the rule-based advice is shown.",
  stale: true,
  read: { exchanges: 1, deals: 1, window_days: 180 },
  findings: [STALLED],
  findings_dropped: 0,
});

export const NoModelAndNoStep: Story = section({
  state: "degraded",
  generated_by: "deterministic",
  degrade_reason:
    "No model is configured here, so only the rule-based advice is shown.",
  findings: [],
  findings_dropped: 0,
});

/** A read-only seat opens what the rows are about and writes nothing. */
export const ReadOnlySeat: Story = section(
  {},
  { next_meeting: MEETING },
  [],
  "read",
);

export const Reading: Story = section({
  state: "running",
  findings: [STALLED],
  findings_dropped: 0,
});

/** A read put off says when it starts, and nothing moves until then. */
export const Waiting: Story = section({
  state: "queued",
  resumes_at: "2026-06-02T03:59:00Z",
  findings: [],
  findings_dropped: 0,
});

export const Withheld: Story = section(
  { findings: [], findings_dropped: 0 },
  { suggestions: undefined, sections_omitted: ["suggestions"] },
);

/** The role may add no task, so one line says why the row has no such verb. */
export const TaskRefused: Story = section({
  findings: [
    {
      ...STALLED,
      kind: "no_next_step",
      title: "Agree the next step on “Fleet renewal”",
      task: undefined,
      action: { kind: "add_task", blocked_reason: "Not in your role." },
    },
  ],
  findings_dropped: 0,
});

export const WithFoundDeal: Story = section({}, {}, [FOUND_DEAL]);

export const EvidenceWords: Story = {
  ...section({}),
  play: async ({ canvasElement }) => {
    // browser: portal-focus, a key's focus shows the message's own words
    const canvas = within(canvasElement);
    const source = await canvas.findByRole("button", { name: /Katrin Berger/ });
    source.focus();
    await waitFor(() =>
      expect(
        within(document.body).getByText(
          "What would 200 seats cost us per year?",
        ),
      ).toBeVisible(),
    );
  },
};
