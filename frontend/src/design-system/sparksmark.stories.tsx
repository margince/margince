// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Bot, Mail } from "lucide-react";
import { expect, within } from "storybook/test";
import { Button } from "./atoms";
import { SparksGlyph, SparksMark } from "./sparksmark";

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

/** In a slot between two line icons: the slots match, so the words line up, and
 *  the mark weighs what its neighbours do. */
export const InASlot: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      {[
        { Icon: Bot, words: "Agents" },
        { Icon: SparksGlyph, words: "AI models" },
        { Icon: Mail, words: "Capture" },
      ].map(({ Icon, words }) => (
        <span
          key={words}
          style={{
            display: "flex",
            alignItems: "center",
            gap: "var(--space-2)",
          }}
        >
          <Icon size={16} aria-hidden="true" />
          {words}
        </span>
      ))}
    </div>
  ),
};

export const InASlotDark: Story = { ...InASlot, globals: { theme: "dark" } };

/** On the two AI verbs, filled and quiet, where the button sizes it. */
export const OnAButton: Story = {
  render: () => (
    <span style={{ display: "flex", gap: "var(--space-2)" }}>
      <Button variant="ai">Draft reply</Button>
      <Button variant="aiQuiet">Shorter</Button>
    </span>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the mark is 12px in every button and centred on its label
    for (const button of within(canvasElement).getAllByRole("button")) {
      const mark = button.querySelector(".sparks-mark");
      if (!(mark instanceof SVGElement)) throw new Error("no mark drawn");
      const box = button.getBoundingClientRect();
      const drawn = mark.getBoundingClientRect();
      await expect([drawn.width, drawn.height]).toEqual([12, 12]);
      await expect(drawn.top + drawn.height / 2).toBe(box.top + box.height / 2);
    }
  },
};

export const OnAButtonDark: Story = {
  ...OnAButton,
  globals: { theme: "dark" },
};

export const DefaultDark: Story = { ...Default, globals: { theme: "dark" } };
