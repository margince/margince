// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { Wave } from "./standingtimeline.stage";
import "./standingtimeline.css";

const meta = {
  title: "Components/Text and data display/Standing timeline stage",
  component: Wave,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div
        style={{
          position: "relative",
          inlineSize: "40rem",
          blockSize: "132px",
        }}
      >
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof Wave>;
export default meta;

type Story = StoryObj<typeof meta>;

const points = [
  { side: "theirs", px: 120 },
  { side: "theirs", px: 200 },
  { side: "ours", px: 300 },
  { side: "ours", px: 340 },
] as const;

/** Each side draws its own hill behind the marks, and neither takes a pointer. */
export const BothSides: Story = {
  args: { points, canvasPx: 640, endPx: 640 },
  play: async ({ canvasElement }) => {
    // state: one hill per side that has a point
    await expect(canvasElement.querySelectorAll("[data-side]")).toHaveLength(2);
  },
};

export const OneSide: Story = {
  args: {
    points: points.filter((point) => point.side === "ours"),
    canvasPx: 640,
    endPx: 640,
  },
  play: async ({ canvasElement }) => {
    // state: the side with no point draws nothing
    await expect(canvasElement.querySelectorAll("[data-side]")).toHaveLength(1);
  },
};
