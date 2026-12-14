// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { AutomationRetry } from "./worklist.row.retry";

// The button on a row whose rule failed. Its answer, a start or a stated
// refusal, shows as a toast after the press.

const meta: Meta<typeof AutomationRetry> = {
  title: "Records/Worklist/Automation retry",
  component: AutomationRetry,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof AutomationRetry>;

export const FailedRule: Story = {
  render: () => (
    <StoryProviders>
      <AutomationRetry id="firing-1" />
    </StoryProviders>
  ),
};
export const FailedRuleDark: Story = {
  ...FailedRule,
  globals: { theme: "dark" },
};
