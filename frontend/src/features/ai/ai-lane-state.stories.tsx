// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { TaskState } from "./ai-lane-state";

// How the lane a task starts on is answering: green, red, or grey for a lane
// that took no calls in the window. Absent for a reader with no health read.

const health = {
  window_hours: 1,
  rungs: [
    {
      tier: "cheap_cloud",
      healthy: true,
      calls: 12,
      failures: 0,
      median_latency_ms: 800,
    },
    {
      tier: "decide",
      healthy: false,
      calls: 6,
      failures: 6,
      median_latency_ms: 430,
      last_sentinel: "decision_error",
    },
  ],
};

function States() {
  return (
    <StoryProviders>
      <div style={{ display: "flex", gap: "var(--space-2)" }}>
        <TaskState health={health} startRung="cheap_cloud" />
        <TaskState health={health} startRung="decide" />
        <TaskState health={health} startRung="premium" />
        <TaskState health={undefined} startRung="premium" />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof States> = {
  title: "Settings/AI/AI models/Task state",
  component: States,
};
export default meta;
type Story = StoryObj<typeof States>;

export const Default: Story = {};
export const Dark: Story = { globals: { theme: "dark" } };
