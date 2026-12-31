// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { WorkGroup, WorkRow } from "../design-system/workrow";
import { useT } from "../i18n";
import { TASK_TYPES, type TaskType, taskTypeLabel } from "../lib/tasktype";
import { StoryProviders } from "../testing/story-utils";
import { TaskTypeChip, TaskTypeField, taskTypeMark } from "./tasktype";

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

function Rows() {
  const t = useT();
  return (
    <WorkGroup>
      {TASK_TYPES.map((type, at) => (
        <WorkRow
          key={type}
          mark={taskTypeMark(type, t, at === 0 ? "danger" : undefined)}
          title={t(taskTypeLabel(type))}
        />
      ))}
    </WorkGroup>
  );
}

/** Every type as the mark of its row; the first is late. */
export const AsTheMarkOfARow: Story = { render: () => <Rows /> };

function Picker() {
  const [type, setType] = useState<TaskType>("review");
  return (
    <div style={{ maxInlineSize: "20rem" }}>
      <TaskTypeField active value={type} onChange={setType} />
    </div>
  );
}

export const InTheTaskForm: Story = { render: () => <Picker /> };
