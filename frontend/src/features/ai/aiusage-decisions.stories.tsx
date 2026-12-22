// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import { StoryProviders } from "../../testing/story-utils";
import { DecisionSummary } from "./aiusage-decisions";

const DECISIONS: components["schemas"]["AiDecisionSummary"][] = [
  {
    task: "site_triage",
    asked: 9,
    decided: 2,
    fallbacks: {
      decision_below_floor: 4,
      decision_error: 2,
      decision_state_too_large: 1,
    },
  },
  { task: "capture_classify", asked: 3, decided: 3, fallbacks: {} },
];

const meta: Meta<typeof DecisionSummary> = {
  title: "Settings/AI/AI usage/Decision model",
  component: DecisionSummary,
  render: (args) => (
    <StoryProviders>
      <Panel title="AI spend">
        <DecisionSummary {...args} />
      </Panel>
    </StoryProviders>
  ),
  args: {
    decisions: DECISIONS,
    taskName: (task: string) => task,
    taskSummary: () => undefined,
  },
};
export default meta;
type Story = StoryObj<typeof DecisionSummary>;

// The fallback rate is the button that explains itself; a task that never fell
// back shows its rate as plain text.
export const Fallbacks: Story = {};
export const FallbacksDark: Story = { globals: { theme: "dark" } };

// Opened: the reasons one per line, largest first.
export const ReasonsOpen: Story = {
  play: async ({ canvasElement }) => {
    // state: the reasons open only on a press of the rate, so no arg reaches them
    const trigger = await within(canvasElement).findByRole("button", {
      name: "Fallbacks by reason for 78%",
    });
    await userEvent.click(trigger);
    await waitFor(() =>
      expect(trigger).toHaveAttribute("aria-expanded", "true"),
    );
  },
};
export const ReasonsOpenDark: Story = {
  ...ReasonsOpen,
  globals: { theme: "dark" },
};
export const NothingAsked: Story = { args: { decisions: [] } };
export const FallbacksPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// One decision of eight failed, so the strip shows 88% answered: the share an
// outage of the decision model would pull down.
const mail = { task: "mail_assessment", tokens_in: 12, tokens_out: 2 };
export const PrivateMail: Story = {
  args: {
    decisions: [
      ...DECISIONS,
      { task: mail.task, asked: 8, decided: 7, fallbacks: {} },
    ],
    taskName: (task) => (task === mail.task ? "Private mail assessment" : task),
    usage: [
      { ...mail, tier: "decide_premium", calls: 7 },
      { ...mail, tier: "frontier", calls: 3, cached_hits: 1 },
    ],
  },
  play: async ({ canvasElement }) => {
    await expect(
      await within(canvasElement).findByText("88%"),
    ).toBeInTheDocument();
  },
};
export const PrivateMailDark: Story = {
  ...PrivateMail,
  globals: { theme: "dark" },
};
