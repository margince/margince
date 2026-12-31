// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { StepNeeds } from "./installation-setup.platform";

// What a setup step still needs, said beside its Continue button.
const meta: Meta<typeof StepNeeds> = {
  title: "Onboarding/First run/Step needs",
  component: StepNeeds,
  render: (args) => (
    <StoryProviders>
      <StepNeeds {...args} />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof StepNeeds>;

export const Missing: Story = {
  args: { attempted: true, missing: ["Client ID", "Client secret"] },
};
