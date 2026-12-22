// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { Voice, type VoiceKind } from "./voice";

const meta: Meta<typeof Voice> = {
  title: "Components/AI and provenance/Voice",
  component: Voice,
  parameters: { layout: "padded" },
  args: {
    kind: "suggestion",
    children:
      "Anna asked for the depot plan twice. Send it before you talk price.",
  },
};
export default meta;

type Story = StoryObj<typeof Voice>;

export const Sentence: Story = {};

export const OneLine: Story = {
  args: {
    kind: "insight",
    children: "Call Behamics about the retainer renewal",
  },
  play: async ({ canvasElement }) => {
    // browser: layout, one line of words makes a 54px bubble with a 20px chip
    const bubble = canvasElement.querySelector(".voice-bubble");
    const chip = canvasElement.querySelector(".voice-name");
    const words = canvasElement.querySelector(".voice-words");
    if (!bubble || !chip || !words?.firstChild)
      throw new Error("no bubble drawn");
    const box = bubble.getBoundingClientRect();
    const said = document.createRange();
    said.selectNodeContents(words);
    await expect(box.height).toBeCloseTo(54, 1);
    await expect(chip.getBoundingClientRect().height).toBeCloseTo(20, 1);
    await expect(said.getBoundingClientRect().left - box.left).toBeCloseTo(
      8,
      1,
    );
  },
};

// A run of one message: the speaker is named on its first bubble only.
export const Run: Story = {
  render: () => (
    <ul
      data-testid="run"
      style={{ display: "grid", gap: "var(--space-2)", padding: 0 }}
    >
      <Voice as="li" kind="summary">
        The pilot runs in two depots from September.
      </Voice>
      <Voice as="li" kind="summary" follows>
        Procurement wants the survey before a price.
      </Voice>
      <Voice as="li" kind="summary" follows>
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
      <Voice as="span" kind="suggestion">
        a concrete deliverable and a start window
      </Voice>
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

function boxes(holder: Element) {
  const voice = holder.querySelector(".voice");
  const mark = holder.querySelector(".voice-mark");
  const words = holder.querySelector(".voice-words");
  if (!voice || !mark || !words) throw new Error("no whole voice drawn");
  return {
    voice: voice.getBoundingClientRect(),
    mark: mark.getBoundingClientRect(),
    words: words.getBoundingClientRect(),
  };
}

// In a line of other words, a small bubble of its own: the mark, then the words.
export const Inline: Story = {
  render: () => (
    <p data-testid="line" style={{ color: "var(--textSecondary)" }}>
      Listen for <Voice inline>a start window</Voice> before you name a price.
    </p>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, one line of words is a 29px bubble with its mark centred
    const line = await within(canvasElement).findByTestId("line");
    const { voice, mark, words } = boxes(line);
    await expect(voice.height).toBeCloseTo(29, 1);
    await expect(mark.width).toBeCloseTo(18, 1);
    await expect(mark.top + mark.height / 2).toBeCloseTo(
      words.top + words.height / 2,
      1,
    );
    await expect(line.querySelector(".voice-bubble, .voice-name")).toBeNull();
    await expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth);
  },
};

// A row title that is a link and wraps: the mark stays on the first line.
export const InlineInALink: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "9rem" }}>
      <a href="#deal">
        <Voice inline>Ask Northwind for the signed scope</Voice>
      </a>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the bubble wraps inside its holder, the mark on line one
    const column = await within(canvasElement).findByTestId("column");
    const { voice, mark, words } = boxes(column);
    await expect(words.height).toBeGreaterThan(18);
    await expect(mark.top).toBeCloseTo(words.top, 0);
    await expect(voice.right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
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

// Every kind, as its speaker line names it.
export const Kinds: Story = {
  render: () => (
    <div data-testid="kinds" style={{ display: "grid", gap: "var(--space-2)" }}>
      {(["suggestion", "summary", "insight", "update"] as VoiceKind[]).map(
        (kind) => (
          <Voice key={kind} kind={kind}>
            Anna asked for the depot plan twice.
          </Voice>
        ),
      )}
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, four bubbles, each headed by its own kind
    const kinds = await within(canvasElement).findByTestId("kinds");
    const names = [...kinds.querySelectorAll(".voice-name")].map(
      (name) => name.textContent,
    );
    await expect(names).toEqual(["Suggested", "Summary", "Insights", "Update"]);
  },
};

// A bubble that fills its holder, as on a pipeline card, even for a short line.
export const Wide: Story = {
  render: () => (
    <div data-testid="holder" style={{ inlineSize: "16rem" }}>
      <Voice kind="insight" wide>
        No next step recorded.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the wide bubble spans its holder's whole inline size
    const holder = await within(canvasElement).findByTestId("holder");
    const bubble = holder.querySelector(".voice-bubble");
    if (!(bubble instanceof HTMLElement)) throw new Error("no bubble drawn");
    await expect(bubble.getBoundingClientRect().width).toBeCloseTo(
      holder.getBoundingClientRect().width,
      0,
    );
  },
};

export const NarrowColumn: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "12rem" }}>
      <Voice kind="insight">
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
            <Voice kind="update">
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

export const OneLineDark: Story = { ...OneLine, globals: { theme: "dark" } };

export const RunDark: Story = { ...Run, globals: { theme: "dark" } };

export const InlineDark: Story = { ...Inline, globals: { theme: "dark" } };

export const QuietDark: Story = { ...Quiet, globals: { theme: "dark" } };

export const SentencePhone: Story = {
  globals: { viewport: { value: "phone" } },
};
