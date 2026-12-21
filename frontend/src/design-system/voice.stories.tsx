// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { VOICE_SIZES, Voice } from "./voice";

const meta: Meta<typeof Voice> = {
  title: "Components/AI and provenance/Voice",
  component: Voice,
  parameters: { layout: "padded" },
  args: {
    children:
      "Anna asked for the depot plan twice. Send it before you talk price.",
  },
};
export default meta;

type Story = StoryObj<typeof Voice>;

export const Sentence: Story = {};

export const Sizes: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-4)" }}>
      {VOICE_SIZES.map((size) => (
        <Voice key={size} size={size}>
          {`${size}: Anna asked for the depot plan twice.`}
        </Voice>
      ))}
    </div>
  ),
};

// A run of one message: the mark and the tail sit on its last bubble.
export const Run: Story = {
  render: () => (
    <ul style={{ display: "grid", gap: "var(--space-2)", padding: 0 }}>
      <Voice as="li" continues>
        The pilot runs in two depots from September.
      </Voice>
      <Voice as="li" continues>
        Procurement wants the survey before a price.
      </Voice>
      <Voice as="li">Bring the CFO to the next call.</Voice>
    </ul>
  ),
};

export const InASentence: Story = {
  render: () => (
    <p data-testid="line" style={{ inlineSize: "16rem" }}>
      Listen for{" "}
      <Voice as="span">a concrete deliverable and a start window</Voice>
    </p>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, an inline voice wraps inside its line's column
    const line = await within(canvasElement).findByTestId("line");
    const voice = line.querySelector(".voice");
    if (!(voice instanceof HTMLElement)) throw new Error("no voice drawn");
    await expect(getComputedStyle(voice).display).toBe("inline-flex");
    await expect(voice.getBoundingClientRect().right).toBeLessThanOrEqual(
      line.getBoundingClientRect().right + 0.5,
    );
    await expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth);
  },
};

export const NarrowColumn: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "12rem" }}>
      <Voice size="lead">
        Vertriebsinfrastrukturmodernisierungsprojekt needs a signed scope.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long word wraps in the bubble and the mark keeps its size
    const column = await within(canvasElement).findByTestId("column");
    const bubble = column.querySelector(".voice-bubble");
    const avatar = column.querySelector(".voice-avatar");
    if (!(bubble instanceof HTMLElement) || !(avatar instanceof HTMLElement))
      throw new Error("the voice drew without its bubble or mark");
    await expect(column.scrollWidth).toBeLessThanOrEqual(column.clientWidth);
    await expect(bubble.getBoundingClientRect().right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
    );
    const mark = avatar.getBoundingClientRect();
    await expect(mark.width).toBe(mark.height);
    await expect(mark.bottom).toBeCloseTo(
      bubble.getBoundingClientRect().bottom,
      0,
    );
  },
};

// A run of mixed sizes lines up its bubbles behind one mark.
export const MixedRun: Story = {
  render: () => (
    <div data-testid="run" style={{ display: "grid", gap: "var(--space-2)" }}>
      <Voice size="lead" continues>
        The quarter closes at 82% of target.
      </Voice>
      <Voice>Two late deals carry the gap.</Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, every bubble of a run starts at one edge
    const run = await within(canvasElement).findByTestId("run");
    const starts = [...run.querySelectorAll(".voice-bubble")].map(
      (bubble) => bubble.getBoundingClientRect().left,
    );
    await expect(starts).toHaveLength(2);
    await expect(starts[0]).toBeCloseTo(starts[1] ?? Number.NaN, 0);
  },
};

// An auto-width table column sizes to its widest word, never to one letter.
export const InATableCell: Story = {
  globals: { viewport: { value: "phone" } },
  render: () => (
    <table data-testid="table" style={{ inlineSize: "100%" }}>
      <tbody>
        <tr>
          <td style={{ whiteSpace: "nowrap" }}>21 Dec, 14:00</td>
          <td style={{ whiteSpace: "nowrap" }}>Close date moved</td>
          <td>
            <Voice size="row">
              Moved the close from 30 January to 27 February
            </Voice>
          </td>
        </tr>
      </tbody>
    </table>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the voice keeps whole words in an auto-width column
    const table = await within(canvasElement).findByTestId("table");
    const bubble = table.querySelector(".voice-bubble");
    if (!(bubble instanceof HTMLElement)) throw new Error("no bubble drawn");
    const style = getComputedStyle(bubble);
    const text =
      bubble.clientHeight -
      Number.parseFloat(style.paddingBlockStart) -
      Number.parseFloat(style.paddingBlockEnd);
    const lines = Math.round(text / Number.parseFloat(style.lineHeight));
    const words = (bubble.textContent ?? "").trim().split(/\s+/).length;
    await expect(lines).toBeLessThanOrEqual(words);
    await expect(bubble.scrollWidth).toBeLessThanOrEqual(bubble.clientWidth);
  },
};

export const SentenceDark: Story = { globals: { theme: "dark" } };

export const SizesDark: Story = { ...Sizes, globals: { theme: "dark" } };

export const SentencePhone: Story = {
  globals: { viewport: { value: "phone" } },
};
