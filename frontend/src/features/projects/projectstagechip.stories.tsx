// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { ProjectStageChip } from "./projectstagechip";
import { deliveringProject360 } from "./projectstanding.fixtures";

// The project's phase in its head, opening the phase ladder with the days in
// each phase.

const meta: Meta = {
  title: "Records/Project 360/Phase chip",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const Opened: Story = {
  render: () => (
    <StoryProviders>
      <ProjectStageChip
        view={deliveringProject360()}
        onMove={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the chip opens the ladder with each phase's days
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: /Delivering/ }),
    );
    const panel = within(canvasElement.ownerDocument.body).getByRole("dialog");
    await expect(panel).toHaveTextContent("134 days · now");
  },
};
