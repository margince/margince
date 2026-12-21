// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { SparksMark } from "./sparksmark";

const meta: Meta<typeof SparksMark> = {
  title: "Components/AI and provenance/Sparks mark",
  component: SparksMark,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof SparksMark>;

/** At the size the Voice draws it, in the ink of whatever holds it. */
export const Default: Story = {
  render: () => (
    <span data-testid="ink" style={{ color: "var(--accent)" }}>
      <SparksMark />
    </span>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the mark draws at 10px in its holder's ink, hidden from the reader
    const ink = await within(canvasElement).findByTestId("ink");
    const mark = ink.querySelector("svg");
    if (!(mark instanceof SVGElement)) throw new Error("no mark drawn");
    await expect(mark.getBoundingClientRect().width).toBe(10);
    await expect(mark.getAttribute("aria-hidden")).toBe("true");
    await expect(getComputedStyle(mark).fill).toBe(getComputedStyle(ink).color);
  },
};

/** Larger, so the two sparks can be checked as they scale. */
export const Sizes: Story = {
  render: () => (
    <span
      style={{ display: "flex", alignItems: "flex-end", gap: "var(--space-5)" }}
    >
      {[10, 16, 24, 48].map((size) => (
        <SparksMark key={size} size={size} />
      ))}
    </span>
  ),
};

export const DefaultDark: Story = { ...Default, globals: { theme: "dark" } };
