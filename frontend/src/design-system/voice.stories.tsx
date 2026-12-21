// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { Voice } from "./voice";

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

// A run of one message: the speaker is named on its first bubble only.
export const Run: Story = {
  render: () => (
    <ul
      data-testid="run"
      style={{ display: "grid", gap: "var(--space-2)", padding: 0 }}
    >
      <Voice as="li">The pilot runs in two depots from September.</Voice>
      <Voice as="li" follows>
        Procurement wants the survey before a price.
      </Voice>
      <Voice as="li" follows>
        Bring the CFO to the next call.
      </Voice>
    </ul>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the speaker line sits above the words, on the first bubble only
    const run = await within(canvasElement).findByTestId("run");
    const names = run.querySelectorAll(".voice-name");
    await expect(names).toHaveLength(1);
    const words = run.querySelector(".voice-words");
    if (!(names[0] instanceof HTMLElement) || !(words instanceof HTMLElement))
      throw new Error("the first bubble drew without its speaker or words");
    await expect(names[0].getBoundingClientRect().bottom).toBeLessThanOrEqual(
      words.getBoundingClientRect().top + 0.5,
    );
  },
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

// In a line of other words, the mark leads them and the line keeps its look.
export const Inline: Story = {
  render: () => (
    <p
      data-testid="line"
      style={{ inlineSize: "14rem", color: "var(--textSecondary)" }}
    >
      Listen for <Voice inline>a concrete deliverable and a start window</Voice>{" "}
      before you name a price.
    </p>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the inline voice wears no bubble and takes the line's colour and size
    const line = await within(canvasElement).findByTestId("line");
    const voice = line.querySelector(".voice");
    const said = line.querySelector(".voice-words");
    if (!(voice instanceof HTMLElement) || !(said instanceof HTMLElement))
      throw new Error("no inline voice drawn");
    const mark = getComputedStyle(voice, "::before");
    await expect(getComputedStyle(voice).display).toBe("inline");
    await expect(mark.maskImage).not.toBe("none");
    await expect(mark.paddingInlineStart).toBe("14px");
    await expect(line.querySelector(".voice-bubble, .voice-name")).toBeNull();
    await expect(getComputedStyle(said).color).toBe(
      getComputedStyle(line).color,
    );
    await expect(getComputedStyle(said).fontSize).toBe(
      getComputedStyle(line).fontSize,
    );
    await expect(getComputedStyle(said).fontFamily).toMatch(/Serif/);
    await expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth);
  },
};

// A row title that is a link: the words stay the link's, and the mark never
// ends a line its words start the next.
export const InlineInALink: Story = {
  render: () => (
    <a
      href="#deal"
      data-testid="link"
      style={{ display: "block", inlineSize: "9rem" }}
    >
      <Voice inline>Ask Northwind for the signed scope</Voice>
    </a>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the mark sits on the first line of a title that wraps
    const link = await within(canvasElement).findByTestId("link");
    const voice = link.querySelector(".voice");
    const said = link.querySelector(".voice-words");
    const first = said?.firstChild;
    if (!(voice instanceof HTMLElement) || !(said instanceof HTMLElement))
      throw new Error("no inline voice drawn");
    if (!first) throw new Error("the voice has no words");
    await expect(said.getClientRects().length).toBeGreaterThan(1);
    const firstWord = document.createRange();
    firstWord.setStart(first, 0);
    firstWord.setEnd(first, 1);
    await expect(firstWord.getBoundingClientRect().top).toBeCloseTo(
      voice.getClientRects()[0].top,
      0,
    );
    await expect(getComputedStyle(said).color).toBe(
      getComputedStyle(link).color,
    );
  },
};

// The bubble where its place already says who speaks.
export const Quiet: Story = {
  args: { quiet: true },
  play: async ({ canvasElement }) => {
    // browser: layout, a quiet bubble draws its words with no speaker line
    const voice = canvasElement.querySelector(".voice");
    if (!(voice instanceof HTMLElement)) throw new Error("no voice drawn");
    await expect(voice.querySelector(".voice-name")).toBeNull();
    await expect(voice.getAttribute("role")).toBe("note");
    const bubble = voice.querySelector(".voice-bubble");
    const said = voice.querySelector(".voice-words");
    if (!(bubble instanceof HTMLElement) || !(said instanceof HTMLElement))
      throw new Error("no bubble drawn");
    const box = bubble.getBoundingClientRect();
    const words = said.getBoundingClientRect();
    await expect(words.top - box.top).toBeLessThan(8);
  },
};

export const NarrowColumn: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "12rem" }}>
      <Voice>
        Vertriebsinfrastrukturmodernisierungsprojekt needs a signed scope.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long word wraps inside the bubble
    const column = await within(canvasElement).findByTestId("column");
    const bubble = column.querySelector(".voice-bubble");
    if (!(bubble instanceof HTMLElement)) throw new Error("no bubble drawn");
    await expect(column.scrollWidth).toBeLessThanOrEqual(column.clientWidth);
    await expect(bubble.getBoundingClientRect().right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
    );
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
            <Voice>Moved the close from 30 January to 27 February</Voice>
          </td>
        </tr>
      </tbody>
    </table>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the voice keeps whole words in an auto-width column
    const table = await within(canvasElement).findByTestId("table");
    const bubble = table.querySelector(".voice-bubble");
    const said = table.querySelector(".voice-words");
    if (!(bubble instanceof HTMLElement) || !(said instanceof HTMLElement))
      throw new Error("no bubble drawn");
    const lines = said.getClientRects().length;
    const words = (said.textContent ?? "").trim().split(/\s+/).length;
    await expect(lines).toBeLessThanOrEqual(words);
    await expect(bubble.scrollWidth).toBeLessThanOrEqual(bubble.clientWidth);
  },
};

export const SentenceDark: Story = { globals: { theme: "dark" } };

export const RunDark: Story = { ...Run, globals: { theme: "dark" } };

export const InlineDark: Story = { ...Inline, globals: { theme: "dark" } };

export const QuietDark: Story = { ...Quiet, globals: { theme: "dark" } };

export const SentencePhone: Story = {
  globals: { viewport: { value: "phone" } },
};
