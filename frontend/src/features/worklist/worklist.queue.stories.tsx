// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { WorklistRows } from "./worklist.queue";
import "./worklist.embedded.css";

const rows = {
  owner: "",
  onOpenEmail: fn(),
  onView: fn(),
  picks: { offered: false, picked: new Set<string>(), toggle: fn() },
};

// Decisions and System draw their rows as one list, which the tab names.
const meta: Meta<typeof WorklistRows> = {
  title: "Records/Worklist/Rows of a view",
  component: WorklistRows,
  decorators: [
    (Story, context) => {
      stubWithSession({}, {});
      return (
        <StoryProviders
          locale={
            context.parameters.locale === "de"
              ? "de"
              : context.parameters.locale === "vi"
                ? "vi"
                : "en"
          }
        >
          <div className="worklist">
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
  args: {
    items: [
      row({
        source: "dedupe_candidate",
        category: "decisions",
        destination: "review",
      }),
    ],
    ...rows,
  },
};
export default meta;
type Story = StoryObj<typeof WorklistRows>;
export const Decisions: Story = {};
export const DecisionsDark: Story = {
  ...Decisions,
  globals: { theme: "dark" },
};
export const System: Story = {
  args: {
    items: [row({ source: "capture_health", category: "system" })],
  },
};
export const SystemDark: Story = { ...System, globals: { theme: "dark" } };
export const DecisionsGerman: Story = {
  ...Decisions,
  parameters: { locale: "de" },
};
export const DecisionsVietnamese: Story = {
  ...Decisions,
  parameters: { locale: "vi" },
};

// Selection mode: the checkbox stands above the row's own way into the details.
export const Selecting: Story = {
  args: {
    items: [
      row({
        title: "Send the price list",
        actions: ["complete"],
        email_summary: {
          activity_id: "01a05500-0000-7000-8000-0000000000e1",
          subject: "Price list for the pumps",
          preview: "Could you let me know by Friday?",
          occurred_at: "2026-09-01T07:42:00Z",
          occurred_precision: "instant",
          direction: "inbound",
          attachment_count: 0,
          move: "needs_reply",
          display_status: "workspace",
          version: 2,
        },
      }),
    ],
    heading: "Now",
    picks: { ...rows.picks, offered: true },
  },
};
export const SelectingDark: Story = {
  ...Selecting,
  globals: { theme: "dark" },
};
