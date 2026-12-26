// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { TASK_TYPES, type TaskType } from "../lib/tasktype";
import { StoryProviders } from "../testing/story-utils";
import { TaskTypeChip, TaskTypeField } from "./tasktype";

const meta: Meta = {
  title: "Patterns/Task type",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

/** Every type as its chip, in the order the picker lists them. */
export const EveryType: Story = {
  render: () => (
    <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--space-2)" }}>
      {TASK_TYPES.map((type) => (
        <TaskTypeChip key={type} type={type} />
      ))}
    </div>
  ),
};

function Picker() {
  const [type, setType] = useState<TaskType>("review");
  return (
    <div style={{ maxInlineSize: "20rem" }}>
      <TaskTypeField active value={type} onChange={setType} />
    </div>
  );
}

export const InTheTaskForm: Story = { render: () => <Picker /> };
