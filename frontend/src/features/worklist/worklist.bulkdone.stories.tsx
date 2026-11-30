// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import {
  useWorklistPicks,
  WorklistBulkBar,
  WorklistSelect,
} from "./worklist.bulkdone";
import { row } from "./worklist.fixtures";

// Selection mode over the loaded queue. Select opens it, and Select all ticks
// every row that takes a box. Cancel leaves it with focus back on Select.

const queue = [
  row({ id: "t1", title: "Send the revised offer", actions: ["complete"] }),
  row({
    id: "t2",
    title: "Call back about the rollout",
    actions: ["complete"],
  }),
];

function Bar() {
  const selection = useWorklistPicks(queue, "today");
  return (
    <>
      <WorklistSelect selection={selection} />
      <WorklistBulkBar selection={selection} />
    </>
  );
}

const meta: Meta<typeof WorklistBulkBar> = {
  title: "Records/Worklist/Selection",
  component: WorklistBulkBar,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof WorklistBulkBar>;

export const SelectAndCancel: Story = {
  render: () => (
    <StoryProviders>
      <Bar />
    </StoryProviders>
  ),
};
