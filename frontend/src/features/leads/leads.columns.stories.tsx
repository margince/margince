// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider, translate } from "../../i18n";
import { leadColumns } from "./leads.columns";

const meta: Meta = {
  title: "Records/Leads/Table names",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Lead = components["schemas"]["Lead"];

const leads: Lead[] = [
  { id: "named", full_name: "Vera Lindqvist", email: "vera@example.test" },
  { id: "email", full_name: " ", email: "  buyer@example.test  " },
  { id: "unnamed", full_name: null, email: null },
].map<Lead>((identity) => ({
  ...identity,
  status: "new",
  score: 0,
  source: "manual",
  captured_by: "human:demo",
  version: 1,
  created_at: "2026-10-01T00:00:00Z",
  updated_at: "2026-10-01T00:00:00Z",
}));

export const NameFallbacks: Story = {
  render: () => {
    const name = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      [],
    ).find((column) => column.key === "name");
    return (
      <LocaleProvider initial="en">
        {leads.map((lead) => (
          <div key={lead.id}>{name?.cell(lead)}</div>
        ))}
      </LocaleProvider>
    );
  },
};

// The score alone in its cell; its main reason is the tip on hover.
export const ScoreWithItsReason: Story = {
  render: () => {
    const score = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      [],
    ).find((column) => column.key === "score");
    return (
      <LocaleProvider initial="en">
        {leads
          .slice(0, 2)
          .map<Lead>((lead, index) =>
            index === 0
              ? { ...lead, score: 72, score_reason: "decision_maker_title" }
              : { ...lead, score: 12 },
          )
          .map((lead) => (
            <div key={lead.id}>{score?.cell(lead)}</div>
          ))}
      </LocaleProvider>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the reason's tip opens on hover
    await userEvent.hover(within(canvasElement).getByText("72"));
    await within(document.body).findByRole("tooltip");
  },
};

export const AssessmentSignals: Story = {
  render: () => {
    const row = leads[0];
    if (!row) throw new Error("Missing lead fixture");
    const signal = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      [],
    ).find((column) => column.key === "nextTask");
    return (
      <LocaleProvider initial="en">
        {(
          [
            "prospect",
            "dormant",
            "review",
            "waiting",
            "delivery_failed",
            "automatic_reply",
          ] as const
        ).map((assessment_status) => (
          <div key={assessment_status}>
            {signal?.cell({ ...row, assessment_status })}
          </div>
        ))}
      </LocaleProvider>
    );
  },
};
