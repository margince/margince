// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { WeekStepButtons } from "./brief.weekly.stepper";

// The two steps between weeks. The newest week has no later one to step to.
const meta = {
  title: "Shell/Home/Week steps",
  component: WeekStepButtons,
  beforeEach: () => {
    installFetchStub({});
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: { earlier: () => {}, later: undefined },
} satisfies Meta<typeof WeekStepButtons>;
export default meta;

type Story = StoryObj<typeof meta>;

export const NewestWeek: Story = {
  play: async ({ canvasElement }) => {
    // state: the newest week steps back and has no later week
    const steps = within(canvasElement);
    await expect(
      steps.getByRole("button", { name: en["brief.report.earlier"] }),
    ).toBeEnabled();
    await expect(
      steps.getByRole("button", { name: en["brief.report.later"] }),
    ).toBeDisabled();
  },
};
