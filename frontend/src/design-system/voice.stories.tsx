// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, userEvent, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { Panel, PanelBody } from "./panel";
import { Voice, type VoiceKind, VoicePaper } from "./voice";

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

function bubbleParts(holder: Element) {
  const bubble = holder.querySelector(".voice-bubble");
  const chip = holder.querySelector(".voice-name");
  const words = holder.querySelector(".voice-words");
  if (!bubble || !chip || !words) throw new Error("no whole bubble drawn");
  return { bubble, chip, words };
}

export const Sentence: Story = {};

export const OneLine: Story = {
  args: {
    kind: "insight",
    children: "Call Behamics about the retainer renewal",
  },
  play: async ({ canvasElement }) => {
    // browser: layout, one line of words is a 29px bubble, its chip 5px from the corner
    const { bubble, chip, words } = bubbleParts(canvasElement);
    const box = bubble.getBoundingClientRect();
    const name = chip.getBoundingClientRect();
    await expect(box.height).toBeCloseTo(29, 1);
    await expect(name.height).toBeCloseTo(20, 1);
    await expect(name.top - box.top).toBeCloseTo(5, 1);
    await expect(name.left - box.left).toBeCloseTo(5, 1);
    await expect(words.getClientRects()[0]?.left).toBeGreaterThan(name.right);
  },
};

// Words that wrap go on under the chip, as in any running text.
export const Wrapped: Story = {
  render: () => (
    <div style={{ inlineSize: "18rem" }}>
      <Voice kind="insight">
        Mareike has not answered the proposal you sent last week. Check with
        Tomas before you follow up with Ines.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the second line starts under the chip and every line is 18px
    const { bubble, chip, words } = bubbleParts(canvasElement);
    const lines = words.getClientRects();
    await expect(lines.length).toBeGreaterThan(1);
    await expect(lines[1]?.left).toBeLessThan(
      chip.getBoundingClientRect().right,
    );
    await expect(bubble.getBoundingClientRect().height).toBeCloseTo(
      11 + 18 * lines.length,
      1,
    );
  },
};

// A run of one message: the chip stands on its first bubble only.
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
    // browser: layout, one chip, and every bubble of the run is one line high
    const run = await within(canvasElement).findByTestId("run");
    await expect(run.querySelectorAll(".voice-name")).toHaveLength(1);
    const heights = [...run.querySelectorAll(".voice-bubble")].map(
      (bubble) => bubble.getBoundingClientRect().height,
    );
    await expect(heights).toHaveLength(3);
    for (const height of heights) await expect(height).toBeCloseTo(29, 1);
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
    lines: [...words.getClientRects()],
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
    await expect(mark.width).toBeCloseTo(10, 1);
    await expect(mark.left - voice.left).toBeCloseTo(10, 1);
    await expect(words.left - voice.left).toBeCloseTo(25, 1);
    await expect(mark.top + mark.height / 2).toBeCloseTo(
      words.top + words.height / 2,
      1,
    );
    await expect(line.querySelector(".voice-name")).toBeNull();
    await expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth);
  },
};

// Words that wrap run on under the mark, on the edge a bubble with a chip keeps.
export const InlineWrapped: Story = {
  render: () => (
    <div
      data-testid="column"
      style={{ display: "grid", gap: "var(--space-2)", inlineSize: "18rem" }}
    >
      <Voice kind="insight">
        Mareike has not answered the proposal you sent last week.
      </Voice>
      <p>
        <Voice inline>
          Ask Tomas whether Ines has answered the proposal you sent last week.
        </Voice>
      </p>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, both bubbles start their second line 10px from their edge
    const column = await within(canvasElement).findByTestId("column");
    const [chipped, inline] = [...column.querySelectorAll(".voice")].map(
      (voice) => {
        const { left } = voice.getBoundingClientRect();
        const lines = voice.querySelector(".voice-words")?.getClientRects();
        return [...(lines ?? [])].map((line) => line.left - left);
      },
    );
    await expect(chipped?.[1]).toBeCloseTo(10, 1);
    await expect(inline?.[0]).toBeCloseTo(25, 1);
    await expect(inline?.[1]).toBeCloseTo(10, 1);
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
    const { voice, mark, lines } = boxes(column);
    const [first, second] = lines;
    if (!first || !second) throw new Error("the words did not wrap");
    await expect(mark.top + mark.height / 2).toBeCloseTo(
      first.top + first.height / 2,
      1,
    );
    await expect(second.left).toBeCloseTo(mark.left, 1);
    await expect(voice.right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
    );
  },
};

// A row that keeps one line: the words end in an ellipsis inside the bubble.
export const InlineClipped: Story = {
  render: () => (
    <div
      data-testid="row"
      style={{ inlineSize: "14rem", whiteSpace: "nowrap" }}
    >
      <Voice inline>Ask Northwind for the signed scope before Friday</Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, one 29px line that is cut inside the row
    const row = await within(canvasElement).findByTestId("row");
    const bubble = row.querySelector(".voice-bubble");
    if (!bubble) throw new Error("no bubble drawn");
    await expect(bubble.getBoundingClientRect().height).toBeCloseTo(29, 1);
    await expect(bubble.scrollWidth).toBeGreaterThan(bubble.clientWidth);
    await expect(getComputedStyle(bubble).textOverflow).toBe("ellipsis");
    await expect(row.scrollWidth).toBeLessThanOrEqual(row.clientWidth);
  },
};

// A button sizes the icons in it, and the mark keeps its own size.
export const InlineInAButton: Story = {
  render: () => (
    <Button variant="link">
      <Voice inline>Ask for the signed scope</Voice>
    </Button>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the same 29px bubble and 10px mark as in a line
    const { voice, mark, words } = boxes(canvasElement);
    await expect(voice.height).toBeCloseTo(29, 1);
    await expect(mark.width).toBeCloseTo(10, 1);
    await expect(words.left - voice.left).toBeCloseTo(25, 1);
  },
};

// The mark keeps the first line to itself when the first word has no room there.
export const InlineNarrow: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "160px" }}>
      <Voice inline>
        Vertriebsinfrastrukturmodernisierungsprojekt needs a signed scope.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long first word starts under the mark and stays inside
    const column = await within(canvasElement).findByTestId("column");
    const { voice, mark, words } = boxes(column);
    await expect(words.top).toBeGreaterThan(mark.bottom);
    await expect(words.left - voice.left).toBeCloseTo(10, 1);
    await expect(words.right).toBeLessThanOrEqual(voice.right - 10 + 0.5);
    await expect(column.scrollWidth).toBeLessThanOrEqual(column.clientWidth);
    await expect(voice.right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
    );
  },
};

// The bubble where its place already says who speaks.
export const Quiet: Story = {
  args: { quiet: true },
  play: async ({ canvasElement }) => {
    // browser: layout, a quiet bubble is one line high, with even ends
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
    await expect(box.height).toBeCloseTo(29, 1);
    await expect(words.left - box.left).toBeCloseTo(box.right - words.right, 0);
  },
};

// Every kind, as its chip names it.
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
    // browser: layout, four bubbles, each led by its own kind
    const kinds = await within(canvasElement).findByTestId("kinds");
    const names = [...kinds.querySelectorAll(".voice-name")].map(
      (name) => name.textContent,
    );
    await expect(names).toEqual(["Suggested", "Summary", "Insights", "Update"]);
  },
};

// The chip keeps the first line to itself when the first word has no room there.
export const NarrowColumn: Story = {
  render: () => (
    <div data-testid="column" style={{ inlineSize: "10rem" }}>
      <Voice kind="insight">
        Vertriebsinfrastrukturmodernisierungsprojekt needs a signed scope.
      </Voice>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long first word starts under the chip and stays inside
    const column = await within(canvasElement).findByTestId("column");
    const { bubble, chip, words } = bubbleParts(column);
    await expect(chip.getBoundingClientRect().height).toBeCloseTo(20, 1);
    await expect(words.getClientRects()[0]?.left).toBeLessThan(
      chip.getBoundingClientRect().right,
    );
    await expect(column.scrollWidth).toBeLessThanOrEqual(column.clientWidth);
    await expect(bubble.getBoundingClientRect().right).toBeLessThanOrEqual(
      column.getBoundingClientRect().right + 0.5,
    );
  },
};

// The longest labels the catalogs hold: the chip stays whole on its line.
export const LongLabels: Story = {
  render: () => (
    <div
      style={{ display: "grid", gap: "var(--space-2)", inlineSize: "14rem" }}
    >
      <LocaleProvider initial="de">
        <Voice kind="summary">
          Der Pilot läuft ab September in zwei Depots.
        </Voice>
        <Voice kind="insight">Tomas leitet den Einkauf.</Voice>
      </LocaleProvider>
      <LocaleProvider initial="vi">
        <Voice kind="insight">Khách hàng đã mở đề xuất hai lần.</Voice>
        <Voice kind="suggestion">Gọi lại cho khách trong tuần này.</Voice>
      </LocaleProvider>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, no chip wraps inside itself or leaves its bubble
    const chips = canvasElement.querySelectorAll(".voice-name");
    await expect(chips).toHaveLength(4);
    for (const chip of chips) {
      const name = chip.getBoundingClientRect();
      const bubble = chip.parentElement?.getBoundingClientRect();
      await expect(name.height).toBeCloseTo(20, 1);
      await expect(name.right).toBeLessThanOrEqual(bubble?.right ?? 0);
    }
  },
};

// The three looks side by side: with its chip, inline, and quiet.
export const SideBySide: Story = {
  render: () => (
    <div
      style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}
    >
      <Voice kind="insight">Call Behamics about the retainer renewal</Voice>
      <Voice inline>Call Behamics about the retainer renewal</Voice>
      <Voice kind="insight" quiet>
        Call Behamics about the retainer renewal
      </Voice>
    </div>
  ),
};

export const SideBySideDark: Story = {
  ...SideBySide,
  globals: { theme: "dark" },
};

// An auto-width table column sizes to its widest word, never to one letter.
export const InATableCell: Story = {
  globals: { viewport: { value: "phone" } },
  render: () => (
    <table data-testid="table" style={{ inlineSize: "100%" }}>
      <thead>
        <tr>
          <th>When</th>
          <th>Deal</th>
          <th>Note</th>
        </tr>
      </thead>
      <tbody>
        <tr>
          <td style={{ whiteSpace: "nowrap" }}>21 Dec, 14:00</td>
          <td style={{ whiteSpace: "nowrap" }}>Depot rollout</td>
          <td>
            <Voice kind="insight">
              Tomas expects the board to decide in late February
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

const LONG_LINE =
  "Mareike has not answered the proposal you sent last week, so check with Tomas before you follow up with Ines about the depot.";

// On a wide page a line stays short enough to read. An inline mark starts where
// the wrapped lines do, and a chip's mark 3px further in.
export const LongLine: Story = {
  render: () => (
    <div
      data-testid="column"
      style={{ display: "grid", gap: "var(--space-2)", inlineSize: "60rem" }}
    >
      <Voice kind="insight">{LONG_LINE}</Voice>
      <span>
        <Voice inline>{LONG_LINE}</Voice>
      </span>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, 544px at most, the marks 13px and 10px in
    const column = await within(canvasElement).findByTestId("column");
    const [chipped, inline] = [...column.querySelectorAll(".voice-bubble")].map(
      (bubble) => {
        const box = bubble.getBoundingClientRect();
        const mark = bubble.querySelector("svg")?.getBoundingClientRect();
        return { width: box.width, mark: (mark?.left ?? 0) - box.left };
      },
    );
    await expect(chipped?.width).toBeLessThanOrEqual(544);
    await expect(inline?.width).toBeLessThanOrEqual(544);
    await expect(chipped?.mark).toBeCloseTo(13, 1);
    await expect(inline?.mark).toBeCloseTo(10, 1);
  },
};

// The bubble stays a pane of its own on a hovered, a selected, a warned and a refused row.
export const OnTintedGrounds: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      {[
        "var(--bgElevated)",
        "var(--groundHover)",
        "var(--accentLight)",
        "var(--warningBg)",
        "var(--dangerBg)",
      ].map((background) => (
        <div
          key={background}
          style={{
            display: "grid",
            gap: "var(--space-2)",
            padding: "var(--space-4)",
            background,
          }}
        >
          <Voice kind="insight">Tomas leads procurement.</Voice>
          <span>
            <Voice inline>Ask for the signed scope</Voice>
          </span>
        </div>
      ))}
    </div>
  ),
};

export const OnTintedGroundsDark: Story = {
  ...OnTintedGrounds,
  globals: { theme: "dark" },
};

function Level({
  name,
  children,
}: Readonly<{ name: string; children?: ReactNode }>) {
  return (
    <Panel title={name}>
      <PanelBody>
        <div style={{ display: "grid", gap: "var(--space-3)" }}>
          <Voice kind="insight">Tomas leads procurement.</Voice>
          <span>
            <Voice inline>Ask for the signed scope</Voice>
          </span>
          {children}
        </div>
      </PanelBody>
    </Panel>
  );
}

// A bubble is a pane one level deeper than its host, from level 3 to level 4, so
// it looks the same on the page, in a dialog and in the panels near them.
export const OnEachLevel: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-4)" }}>
      <div data-testid="page">
        <Voice kind="insight">Tomas leads procurement.</Voice>
      </div>
      <Level name="Level 1">
        <Level name="Level 2">
          <Level name="Level 3">
            <Level name="Level 4" />
          </Level>
        </Level>
      </Level>
      <div
        className="modal"
        data-testid="dialog"
        style={{ padding: "var(--space-4)" }}
      >
        <Voice kind="insight">Tomas leads procurement.</Voice>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: resolved-value, a bubble takes the ground, edge and corner of a level 3 or 4 pane
    const look = (element: Element | null) => {
      if (!element) throw new Error("no bubble drawn");
      const style = getComputedStyle(element);
      return [
        style.backgroundColor,
        style.borderTopColor,
        style.borderTopWidth,
        style.borderTopLeftRadius,
      ];
    };
    const panes = [...canvasElement.querySelectorAll("section.panel")];
    await expect(panes).toHaveLength(4);
    const level = (at: number) => panes[at - 1] ?? null;
    const canvas = within(canvasElement);
    for (const [host, drawnAs] of [
      [canvas.getByTestId("page"), 3],
      [canvas.getByTestId("dialog"), 3],
      [level(1), 3],
      [level(2), 3],
      [level(3), 4],
      [level(4), 4],
    ] as const) {
      const bubble = host?.querySelector(".voice-bubble") ?? null;
      await expect(look(bubble)).toEqual(look(level(drawnAs)));
    }
  },
};

export const OnEachLevelDark: Story = {
  ...OnEachLevel,
  globals: { theme: "dark" },
};

// A link or a button underlines the words of any bubble in it, chip or not.
export const FocusedInALink: Story = {
  render: () => (
    <a href="#deal">
      <Voice as="span" kind="suggestion">
        Ask Northwind for the signed scope
      </Voice>
    </a>
  ),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, keyboard focus on the link underlines the words
    await userEvent.tab();
    const link = await within(canvasElement).findByRole("link");
    await expect(link).toHaveFocus();
    const words = link.querySelector(".voice-words");
    if (!words) throw new Error("no bubble drawn");
    await expect(getComputedStyle(words).textDecorationLine).toBe("underline");
  },
};

export const SentenceDark: Story = { globals: { theme: "dark" } };

export const OneLineDark: Story = { ...OneLine, globals: { theme: "dark" } };

export const RunDark: Story = { ...Run, globals: { theme: "dark" } };

export const InlineDark: Story = { ...Inline, globals: { theme: "dark" } };

export const InlineWrappedDark: Story = {
  ...InlineWrapped,
  globals: { theme: "dark" },
};

export const QuietDark: Story = { ...Quiet, globals: { theme: "dark" } };

export const SentencePhone: Story = {
  globals: { viewport: { value: "phone" } },
};

// Home's paper: the same words as print, in the page's own ink.
export const OnPaper: Story = {
  render: () => (
    <VoicePaper>
      <div style={{ display: "grid", gap: "var(--space-3)" }}>
        <Voice kind="suggestion">Ask Northwind for the signed scope.</Voice>
        <span>
          <Voice inline>Waiting for the first reply.</Voice>
        </span>
      </div>
    </VoicePaper>
  ),
};

export const OnPaperDark: Story = { ...OnPaper, globals: { theme: "dark" } };
