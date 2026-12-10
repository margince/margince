// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { deliveringProject360 } from "./projectstanding.fixtures";
import { ProjectHistoryTimeline } from "./projecttimeline";

// The project's dated line at the head of its history drawer.

const meta: Meta = {
  title: "Records/Project 360/History timeline",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** Mid-delivery: opened, the phase move, the tasks due and the target end. */
export const Delivering: Story = {
  render: () => (
    <StoryProviders>
      <ProjectHistoryTimeline view={deliveringProject360()} />
    </StoryProviders>
  ),
};
