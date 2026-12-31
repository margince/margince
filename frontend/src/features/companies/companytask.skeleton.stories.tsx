// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { CompanyTaskSkeleton } from "./companytask.skeleton";

const meta: Meta<typeof CompanyTaskSkeleton> = {
  title: "Records/Company 360/Task skeleton",
  component: CompanyTaskSkeleton,
  parameters: { layout: "padded" },
};
export default meta;

export const Loading: StoryObj<typeof CompanyTaskSkeleton> = {
  render: () => (
    <StoryProviders>
      <CompanyTaskSkeleton />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the wait is announced and its bars are not read out
    const status = within(canvasElement).getByRole("status");
    await expect(status).toHaveAttribute("aria-busy", "true");
    await expect(within(status).queryByRole("list")).toBeNull();
  },
};
