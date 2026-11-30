// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { StoryProviders } from "../../../testing/story-utils";
import { WayOnward } from "./way-onward";

// The button always presses; what still blocks the step is said beside it only
// once it was pressed, so the blocked story has to press it.

const meta: Meta<typeof WayOnward> = {
  title: "Onboarding/Conversation/Way onward",
  component: WayOnward,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: {
    label: "Continue",
    stillNeeded: (blockers) => `Still needed: ${blockers.join(", ")}.`,
    onGo: () => undefined,
  },
};
export default meta;

type Story = StoryObj<typeof WayOnward>;

export const Clear: Story = {};

export const BlockedAndPressed: Story = {
  args: { blockers: ["a company name", "a website"] },
  play: async ({ canvasElement }) => {
    // state: the blockers read only after Continue is pressed, so no arg reaches them
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Continue" }),
    );
    await canvas.findByRole("alert");
  },
};
