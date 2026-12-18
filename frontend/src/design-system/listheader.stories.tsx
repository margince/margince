// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { ListColumn } from "./listcolumn";
import { HeaderCell, MIN_COLUMN_WIDTH } from "./listheader";
import { sortState } from "./listtable.query";
import "./listtable.css";

type Deal = Readonly<{ id: string }>;

const none = () => null;

// Sortable and plain columns, and the row menu, whose header is only read.
// The long label sits at the narrowest width a drag allows.
const COLUMNS: readonly (ListColumn<Deal> & { width: number })[] = [
  { key: "name", header: "Name", sort: "name", cell: none, width: 220 },
  {
    key: "amount",
    header: "Value",
    sort: "amount",
    numeric: true,
    cell: none,
    width: 120,
  },
  { key: "stage", header: "Stage", cell: none, width: 140 },
  {
    key: "close",
    header: "Expected close of the renewal",
    sort: "close_date",
    cell: none,
    width: MIN_COLUMN_WIDTH,
  },
  { key: "menu", header: "Actions", verbs: "menu", cell: none, width: 48 },
];

function cellClass(column: ListColumn<Deal>): string | undefined {
  if (column.numeric) return "lt-num";
  return column.verbs === "menu" ? "lt-rowmenu" : undefined;
}

// The table is as wide as its columns, so each one keeps the width it names.
const TABLE_WIDTH = COLUMNS.reduce((sum, column) => sum + column.width, 0);

function HeaderRow({ initial }: Readonly<{ initial: string }>) {
  const [value, setValue] = useState(initial);
  const sort = { value, onChange: setValue };
  return (
    <table className="lt-table" style={{ width: TABLE_WIDTH }}>
      <colgroup>
        {COLUMNS.map((column) => (
          <col key={column.key} style={{ width: column.width }} />
        ))}
      </colgroup>
      <thead>
        <tr>
          {COLUMNS.map((column, index) => (
            <HeaderCell
              key={column.key}
              column={column}
              sort={sort}
              state={sortState(column, value)}
              className={cellClass(column)}
              resizable={index < COLUMNS.length - 1}
              onResizeStart={() => undefined}
              onResize={() => undefined}
              onResizeEnd={() => undefined}
            />
          ))}
        </tr>
      </thead>
    </table>
  );
}

// The header row of a list table. Only a column with a server sort field is a
// button, and the sorted one shows its arrow. Another header that sorts shows
// it faintly under a pointer and on keyboard focus, pointing the way a press
// sorts. A label wider than its column ends in "…".
const meta = {
  title: "Components/Text and data display/List table header",
  component: HeaderRow,
  parameters: { layout: "padded" },
  args: { initial: "" },
} satisfies Meta<typeof HeaderRow>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Unsorted: Story = {};

export const SortedByValueDescending: Story = { args: { initial: "-amount" } };

export const SortedByNameAscending: Story = { args: { initial: "name" } };

export const SortedDark: Story = {
  args: { initial: "-amount" },
  globals: { theme: "dark" },
};

/** The arrow of a header that sorts, which every such header draws. */
function arrowOf(canvas: HTMLElement, column: string): Element {
  const arrow = within(canvas)
    .getByRole("button", { name: `Sort by ${column}` })
    .querySelector(".lt-arrow");
  if (arrow === null) {
    throw new Error(`the ${column} header drew no arrow`);
  }
  return arrow;
}

const shows = (arrow: Element) =>
  getComputedStyle(arrow).visibility === "visible";

// Value is sorted. Tab lands on Name, whose faint arrow says it sorts too;
// Stage sorts nothing and draws no arrow at all.
export const SortHintOnFocus: Story = {
  args: { initial: "-amount" },
  play: async ({ canvasElement }) => {
    // browser: css-visibility, keyboard focus shows a faint arrow on a header that sorts
    const canvas = within(canvasElement);
    await expect(shows(arrowOf(canvasElement, "Name"))).toBe(false);
    await userEvent.tab();
    await expect(
      canvas.getByRole("button", { name: "Sort by Name" }),
    ).toHaveFocus();
    await waitFor(() =>
      expect(shows(arrowOf(canvasElement, "Name"))).toBe(true),
    );
    await expect(
      Number(getComputedStyle(arrowOf(canvasElement, "Name")).opacity),
    ).toBeLessThan(1);
    await expect(
      getComputedStyle(arrowOf(canvasElement, "Value")).opacity,
    ).toBe("1");
    await expect(
      canvas
        .getByRole("columnheader", { name: "Stage" })
        .querySelector(".lt-arrow"),
    ).toBeNull();
    await userEvent.keyboard("{ArrowRight}");
    await waitFor(() =>
      expect(shows(arrowOf(canvasElement, "Name"))).toBe(false),
    );
  },
};
