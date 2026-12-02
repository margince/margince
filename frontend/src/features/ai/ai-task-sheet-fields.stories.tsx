// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ProblemError } from "../../lib/problem";
import { StoryProviders } from "../../testing/story-utils";
import { ReadProblem, SaveProblem, TimeoutField } from "./ai-task-sheet-fields";

// The task sheet's timeout control and the two ways reading or saving a task's settings can fail.
const meta: Meta = {
  title: "Settings/AI/AI models/Task sheet fields",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const Timeout: Story = {
  render: () => (
    <StoryProviders>
      <TimeoutField
        label="Timeout"
        hint="How long a call may run before it is cut off."
        bounds={[5, 300]}
        value={30}
        fallback={30}
        disabled={false}
        onChange={() => undefined}
      />
    </StoryProviders>
  ),
};

export const ReadFailed: Story = {
  render: () => (
    <StoryProviders>
      <ReadProblem
        error={
          new ProblemError({
            title: "Service Unavailable",
            status: 503,
            detail: "The task settings could not be read just now.",
          })
        }
        onRetry={() => undefined}
      />
    </StoryProviders>
  ),
};

export const SaveRefused: Story = {
  render: () => (
    <StoryProviders>
      <SaveProblem
        error={
          new ProblemError({
            title: "Unprocessable Entity",
            status: 422,
            detail: "A timeout must be between 5 and 300 seconds.",
          })
        }
      />
    </StoryProviders>
  ),
};

export const SaveConflict: Story = {
  render: () => (
    <StoryProviders>
      <SaveProblem
        error={
          new ProblemError({
            title: "Conflict",
            status: 409,
            code: "version_skew",
          })
        }
      />
    </StoryProviders>
  ),
};

export const TimeoutDark: Story = { ...Timeout, globals: { theme: "dark" } };

export const SaveRefusedDark: Story = {
  ...SaveRefused,
  globals: { theme: "dark" },
};
