// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { DecisionTierField } from "./ai-task-decision-tier";

// The task sheet's choice of decision model: Default or Premium, refused with
// its reason when the configuration file sets the routing.
const meta: Meta = {
  title: "Settings/AI/AI models/Task decision tier",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const Default: Story = {
  render: () => (
    <StoryProviders>
      <DecisionTierField
        tier="default"
        refusedBy={undefined}
        busy={false}
        onChange={() => undefined}
      />
    </StoryProviders>
  ),
};

export const Premium: Story = {
  render: () => (
    <StoryProviders>
      <DecisionTierField
        tier="premium"
        refusedBy={undefined}
        busy={false}
        onChange={() => undefined}
      />
    </StoryProviders>
  ),
};

export const SetByConfigurationFile: Story = {
  render: () => (
    <StoryProviders>
      <p id="tier-lock" className="t-caption">
        Set in /etc/margince/margince.yaml. Change it there.
      </p>
      <DecisionTierField
        tier="default"
        refusedBy="tier-lock"
        busy={false}
        onChange={() => undefined}
      />
    </StoryProviders>
  ),
};

export const PremiumDark: Story = { ...Premium, globals: { theme: "dark" } };
