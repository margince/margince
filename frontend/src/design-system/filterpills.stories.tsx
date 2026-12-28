// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { FilterPills, QuickFilters } from "./filterpills";

// FilterPills: cuts THROUGH a list, each pill its own outlined object rather
// than one joined control, because each is a separate question about the list
// rather than a setting with one answer. The case worth seeing beside the
// ordinary counted row is the one the type makes possible on purpose: a pill
// whose count is absent, which is not a zero — it is a cut nobody has finished
// counting yet.
const meta: Meta<typeof FilterPills> = {
  title: "Components/Forms and input/Filter pills",
  component: FilterPills,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof FilterPills>;

type Cut = "all" | "conversations" | "changes";

// Live, so the pressed pill can be judged as the reader's own choice rather
// than a fixed prop — `onChange` is the point of the row.
function Live(
  props: Readonly<{
    initial: Cut;
    layout?: "row" | "list";
    disabled?: boolean;
  }>,
) {
  const [value, setValue] = useState<Cut>(props.initial);
  return (
    <FilterPills
      label="Timeline"
      value={value}
      onChange={setValue}
      layout={props.layout}
      disabled={props.disabled}
      pills={[
        { value: "all", label: "All", count: 42 },
        { value: "conversations", label: "Threads", count: 18 },
        // A paged read that hit `has_more`: the server knows the cut holds AT
        // LEAST this many, not exactly this many, so no figure is drawn.
        { value: "changes", label: "Changes" },
      ]}
    />
  );
}

// Every pill counted, the first cut pressed — the ordinary row.
export const Counted: Story = {
  render: () => <Live initial="all" />,
};

// The pressed pill is the one whose count is absent: the row still reads —
// nothing about being current depends on carrying a figure.
export const PressedPillHasNoCount: Story = {
  render: () => <Live initial="changes" />,
};

// The same cuts as a column: the lanes beside a queue, each a full-width row
// with its count at the far end.
export const AsList: Story = {
  render: () => (
    <div style={{ maxInlineSize: "14rem" }}>
      <Live initial="all" layout="list" />
    </div>
  ),
};

// Held while the work the row chose is still running.
export const Disabled: Story = {
  render: () => <Live initial="conversations" disabled />,
};

// Quick filters over a deals list, Overdue pressed. Each pill stands for filters
// that can apply together. The pressed one carries a tick beside its fill, so
// the state is not told by colour alone.
function LiveQuick() {
  const [pressed, setPressed] = useState<ReadonlySet<string>>(
    new Set(["overdue"]),
  );
  const toggle = (id: string) =>
    setPressed((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  return (
    <QuickFilters
      label="Quick filters"
      filters={[
        { id: "closing", label: "Closing this month" },
        { id: "overdue", label: "Overdue" },
        { id: "stalled", label: "Stalled" },
      ].map(({ id, label }) => ({
        id,
        label,
        pressed: pressed.has(id),
        onToggle: () => toggle(id),
      }))}
    />
  );
}

export const QuickFiltersOnePressed: Story = {
  render: () => <LiveQuick />,
};

// The pressed pill of all three layouts beside pills that are not pressed.
export const PressedInEveryLayout: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "1.5rem", maxInlineSize: "24rem" }}>
      <section aria-label="Row">
        <Live initial="all" />
      </section>
      <section aria-label="List">
        <Live initial="all" layout="list" />
      </section>
      <section aria-label="Quick">
        <LiveQuick />
      </section>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: resolved-value, a pressed pill draws one edge, ground, ink and weight in every layout
    const look = (layout: string, pressed: boolean) => {
      const [pill] = within(
        within(canvasElement).getByRole("region", { name: layout }),
      ).getAllByRole("button", { pressed });
      if (!pill) {
        throw new Error(`no pill with pressed ${pressed} in ${layout}`);
      }
      const drawn = getComputedStyle(pill);
      return {
        edge: drawn.borderTopColor,
        ground: drawn.backgroundColor,
        ink: drawn.color,
        weight: drawn.fontWeight,
      };
    };
    const row = look("Row", true);
    await expect(look("List", true)).toEqual(row);
    await expect(look("Quick", true)).toEqual(row);
    for (const layout of ["Row", "List", "Quick"]) {
      const rest = look(layout, false);
      await expect(rest.edge).not.toBe(row.edge);
      await expect(rest.ground).not.toBe(row.ground);
    }
  },
};

export const PressedInEveryLayoutDark: Story = {
  ...PressedInEveryLayout,
  globals: { theme: "dark" },
};
