// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect, useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Button } from "./atoms";
import { DataTable } from "./datatable";
import { Panel } from "./panel";

// A generic component takes no `component` here: Storybook would have to infer
// `Row` from nothing to derive the args table.
const meta: Meta = {
  title: "Components/Text and data display/Data table row detail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type DemoRun = { id: string; rule: string; when: string; result: string };
const RUNS: DemoRun[] = [
  {
    id: "r1",
    rule: "Welcome new leads",
    when: "Today, 09:12",
    result: "Sent 3 emails",
  },
  {
    id: "r2",
    rule: "Nudge a quiet deal",
    when: "Yesterday, 17:40",
    result: "Skipped: deal was won",
  },
  {
    id: "r3",
    rule: "Tag inbound replies",
    when: "Yesterday, 08:05",
    result: "Tagged 12 messages",
  },
];

// A caller that holds the open rows shows a row open with no press.
function RunsPanel({
  single,
  expanded,
}: Readonly<{ single?: boolean; expanded?: ReadonlySet<string> }>) {
  const holding = expanded
    ? { expanded, onToggle: () => undefined }
    : { single };
  return (
    <Panel title="Rule runs">
      <DataTable<DemoRun>
        bleed
        fold
        label="Rule runs"
        rows={RUNS}
        rowKey={(run) => run.id}
        columns={[
          { key: "rule", header: "Rule", render: (run) => run.rule },
          { key: "when", header: "When", render: (run) => run.when },
        ]}
        detail={{
          header: "Detail",
          toggleLabel: (run) => `Show the run of ${run.rule}`,
          render: (run) => <p>{run.result}</p>,
          ...holding,
        }}
      />
    </Panel>
  );
}

export const RowDetail: Story = {
  render: () => <RunsPanel expanded={new Set(["r1"])} />,
};
// `single`: opening a row closes the open one, both folds moving at once.
export const RowDetailSingle: Story = {
  render: () => <RunsPanel single />,
  play: async ({ canvasElement }) => {
    // state: the second row is open and the first shut only after two presses.
    const canvas = within(canvasElement);
    const first = await canvas.findByRole("button", {
      name: "Show the run of Welcome new leads",
    });
    const second = canvas.getByRole("button", {
      name: "Show the run of Nudge a quiet deal",
    });
    await userEvent.click(first);
    await userEvent.click(second);
    await waitFor(() =>
      expect(second).toHaveAttribute("aria-expanded", "true"),
    );
  },
};
// A detail whose read lands late: while the row opens (the first row), or once
// it has opened (the second). The fold follows the content and never jumps.
const LANDS_AFTER: Readonly<Record<string, number>> = { r1: 60, r2: 400 };

function LateCriteria({ run }: Readonly<{ run: DemoRun }>) {
  const [loaded, setLoaded] = useState(false);
  useEffect(() => {
    const landing = setTimeout(() => setLoaded(true), LANDS_AFTER[run.id] ?? 0);
    return () => clearTimeout(landing);
  }, [run.id]);
  if (!loaded) {
    return <p className="t-caption">Loading the run…</p>;
  }
  return (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      <p className="t-caption">What {run.rule} did</p>
      <p>{run.result}</p>
      <div>
        <Button>Run again</Button>
      </div>
    </div>
  );
}

// A table in a detail stands on the row's own edges: its text starts where the
// row's does and its verb ends where the row's chevron does.
export const RowDetailTable: Story = {
  render: () => (
    <Panel title="Rule runs">
      <DataTable<DemoRun>
        bleed
        fold
        label="Rule runs"
        rows={RUNS}
        rowKey={(run) => run.id}
        columns={[
          { key: "rule", header: "Rule", render: (run) => run.rule },
          { key: "when", header: "When", render: (run) => run.when },
        ]}
        detail={{
          header: "Detail",
          toggleLabel: (run) => `Show the run of ${run.rule}`,
          render: (run) => (
            <DataTable<DemoRun>
              fold
              label={`Run of ${run.rule}`}
              rows={[run]}
              rowKey={(each) => each.id}
              columns={[
                {
                  key: "result",
                  header: "Result",
                  render: (each) => each.result,
                },
                {
                  key: "verb",
                  header: "Actions",
                  headerHidden: true,
                  fold: "end",
                  render: () => <Button>Run again</Button>,
                },
              ]}
            />
          ),
          expanded: new Set(["r1"]),
          onToggle: () => undefined,
        }}
      />
    </Panel>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a detail's table keeps the edges of the row above it
    const canvas = within(canvasElement);
    const chevron = await canvas.findByRole("button", {
      name: "Show the run of Welcome new leads",
    });
    const verb = canvas.getByRole("button", { name: "Run again" });
    const startOf = (text: string) => {
      const range = document.createRange();
      range.selectNodeContents(canvas.getByText(text));
      return range.getBoundingClientRect().left;
    };
    const apart = (a: number, b: number) => Math.abs(a - b);
    await expect(
      apart(
        chevron.getBoundingClientRect().right,
        verb.getBoundingClientRect().right,
      ),
    ).toBeLessThan(1);
    await expect(
      apart(startOf("Welcome new leads"), startOf("Sent 3 emails")),
    ).toBeLessThan(1);
  },
};
export const RowDetailTablePhone: Story = {
  ...RowDetailTable,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

type FoldFrame = Readonly<{ height: number; folding: boolean }>;

// Each painted frame of one row's fold. Read after the frame, so a height the
// fold restores before paint is not counted as drawn.
function sampleFold(cell: HTMLElement) {
  const frames: FoldFrame[] = [];
  let frame = 0;
  let after: ReturnType<typeof setTimeout> | undefined;
  const sample = () => {
    after = setTimeout(() => {
      const fold = cell.querySelector<HTMLElement>(".datatable-detail-fold");
      if (fold !== null && !cell.closest("tr")?.hidden) {
        frames.push({
          height: fold.getBoundingClientRect().height,
          folding: fold.hasAttribute("data-folding"),
        });
      }
      frame = requestAnimationFrame(sample);
    }, 0);
  };
  frame = requestAnimationFrame(sample);
  const stop = () => {
    cancelAnimationFrame(frame);
    clearTimeout(after);
  };
  return { frames, stop };
}

// A height that changes between two frames with no fold moving is a jump.
function jumps(frames: readonly FoldFrame[]): string[] {
  return frames.slice(1).flatMap((frame, index) => {
    const before = frames[index] ?? frame;
    const moved = Math.abs(frame.height - before.height) >= 1;
    return moved && !frame.folding && !before.folding
      ? [`${before.height} to ${frame.height}`]
      : [];
  });
}

export const RowDetailLateContent: Story = {
  render: () => (
    <Panel title="Rule runs">
      <DataTable<DemoRun>
        bleed
        label="Rule runs"
        rows={RUNS}
        rowKey={(run) => run.id}
        columns={[{ key: "rule", header: "Rule", render: (run) => run.rule }]}
        detail={{
          header: "Detail",
          toggleLabel: (run) => `Show the run of ${run.rule}`,
          render: (run) => <LateCriteria run={run} />,
        }}
      />
    </Panel>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the fold follows a late detail without a jump
    const canvas = within(canvasElement);
    for (const rule of ["Welcome new leads", "Nudge a quiet deal"]) {
      const toggle = await canvas.findByRole("button", {
        name: `Show the run of ${rule}`,
      });
      const cell = canvasElement.ownerDocument.getElementById(
        toggle.getAttribute("aria-controls") ?? "",
      );
      if (cell === null) throw new Error(`${rule} controls no detail`);
      const { frames, stop } = sampleFold(cell);
      try {
        await userEvent.click(toggle);
        await canvas.findByText(`What ${rule} did`, {}, { timeout: 2000 });
        const landed = frames.length;
        await waitFor(() => {
          expect(frames.length).toBeGreaterThan(landed + 2);
          expect(frames.at(-1)?.folding).toBe(false);
        });
      } finally {
        stop();
      }
      await expect(jumps(frames)).toEqual([]);
      await expect(frames.slice(1).some((frame) => frame.folding)).toBe(true);
    }
  },
};
// A tweened ground and a still one can name one colour in two notations.
// So colours are compared as the pixel a canvas paints from them.
function painted(color: string): string {
  const pixel = document.createElement("canvas").getContext("2d");
  if (pixel === null) {
    throw new Error("this browser draws no 2D canvas");
  }
  pixel.fillStyle = color;
  pixel.fillRect(0, 0, 1, 1);
  return pixel.getImageData(0, 0, 1, 1).data.join(",");
}

// The open row takes the hover ground while the pointer is on its detail, so
// the two read as one record. It loses it on leave and on close.
export const RowDetailHover: Story = {
  render: () => <RunsPanel />,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, the open row takes the hover ground while the pointer is on its detail
    const canvas = within(canvasElement);
    const toggle = await canvas.findByRole("button", {
      name: "Show the run of Welcome new leads",
    });
    await userEvent.click(toggle);
    const opener = toggle.closest("tr");
    const detail = (await canvas.findByText("Sent 3 emails")).closest("tr");
    if (opener === null || detail === null) {
      throw new Error("the table drew no open row with its detail");
    }
    const probe = document.createElement("span");
    probe.style.background = "var(--groundHover)";
    canvasElement.append(probe);
    const hoverGround = painted(getComputedStyle(probe).backgroundColor);
    probe.remove();
    const grounded = () =>
      [opener, ...Array.from(opener.cells)].some(
        (part) =>
          painted(getComputedStyle(part).backgroundColor) === hoverGround,
      );

    // The cells tween their ground, so each state is waited for.
    await expect(grounded()).toBe(false);
    await userEvent.hover(detail);
    await waitFor(() => expect(grounded()).toBe(true));
    await userEvent.unhover(detail);
    await waitFor(() => expect(grounded()).toBe(false));
    await userEvent.hover(detail);
    await waitFor(() => expect(grounded()).toBe(true));
    await userEvent.click(toggle);
    await waitFor(() => expect(grounded()).toBe(false));
  },
};
export const RowDetailHoverDark: Story = {
  ...RowDetailHover,
  globals: { theme: "dark" },
};
export const RowDetailDark: Story = {
  ...RowDetail,
  globals: { theme: "dark" },
};
export const RowDetailPhone: Story = {
  ...RowDetail,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
