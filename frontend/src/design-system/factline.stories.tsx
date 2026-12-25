// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { FactLine } from "./factline";

const meta: Meta<typeof FactLine> = {
  title: "Components/Text and data display/Fact line",
  component: FactLine,
  parameters: { layout: "padded" },
  args: {
    facts: [
      "Assigned to Demo Admin",
      "Task created 21 Dec, 04:16",
      "Your follow-up: 21 Dec",
    ],
  },
};
export default meta;

type Story = StoryObj<typeof FactLine>;

export const OneLine: Story = {};

/** Each line starts and ends on a fact. */
export const Wrapped: Story = {
  render: (args) => (
    <div style={{ inlineSize: 241 }}>
      <FactLine {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the dot of a fact that opens a line lies outside it
    const line = canvasElement.querySelector(".fact-line");
    const edge = line?.getBoundingClientRect().left ?? 0;
    const dots = [...canvasElement.querySelectorAll(".fact-line-dot")];
    await expect(dots).toHaveLength(2);
    for (const dot of dots)
      await expect(dot.getBoundingClientRect().right).toBeLessThanOrEqual(edge);
  },
};

export const WrappedDark: Story = { ...Wrapped, globals: { theme: "dark" } };
