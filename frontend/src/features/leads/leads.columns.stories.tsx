// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { cellShows } from "../../design-system/listgrid.marks";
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

// The score alone in its cell; its dimension and main reason are the tip on
// hover. A score no signal stands behind is a dash; a 0 its factors net to stays.
export const ScoreWithItsReason: Story = {
  render: () => {
    const score = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      [],
    ).find((column) => column.key === "score");
    const row = leads[0];
    if (!score || !row) throw new Error("Missing score column or lead");
    const rows: Lead[] = [
      { ...row, id: "fit", score: 72, score_reason: "decision_maker_title" },
      { ...row, id: "bare", score: 12 },
      { ...row, id: "unscored", score: 0 },
      { ...row, id: "netted", score: 0, score_reason: "low_intent_source" },
    ];
    return (
      <LocaleProvider initial="en">
        {rows.map((lead) => (
          <div key={lead.id}>{cellShows(score, lead, "table")}</div>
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

// Each assessment in its own cell beside the Signal, one line per row. The
// reason stands in where the row has no fact, and a task keeps its place.
export const AssessmentSignals: Story = {
  render: () => {
    const row = leads[0];
    if (!row) throw new Error("Missing lead fixture");
    const columns = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      [],
    ).filter((column) => ["assessment", "nextTask"].includes(column.key));
    const assessed = (
      [
        "prospect",
        "dormant",
        "review",
        "waiting",
        "delivery_failed",
        "automatic_reply",
      ] as const
    ).map<Lead>((assessment_status, index) => ({
      ...row,
      id: assessment_status,
      assessment_status,
      next_task_subject:
        index % 2 === 0 ? "Follow up with the new lead" : undefined,
    }));
    return (
      <LocaleProvider initial="en">
        {assessed.map((lead) => (
          <div key={lead.id}>
            {columns.map((column) => (
              <span key={column.key}>{cellShows(column, lead, "table")} </span>
            ))}
          </div>
        ))}
      </LocaleProvider>
    );
  },
};
