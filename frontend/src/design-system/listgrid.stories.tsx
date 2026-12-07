// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Badge } from "./atoms";
import { CellStrip } from "./listgrid";
import { type ListColumn, ListTable } from "./listtable";

// The grid a list table draws, through the one part a column renderer takes
// from it: `CellStrip`, a cell's values on one line.
const meta: Meta = {
  title: "Components/Text and data display/List grid",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Deal = { id: string; name: string; quiet: string };

const deals: Deal[] = [
  { id: "d1", name: "Fleet retrofit", quiet: "three weeks and two days" },
  { id: "d2", name: "Harbour lighting", quiet: "two days" },
  { id: "d3", name: "Depot solar", quiet: "a week" },
];

const columns: ListColumn<Deal>[] = [
  { key: "name", header: "Deal", fixed: true, cell: (deal) => deal.name },
  {
    key: "signal",
    header: "Last signal",
    numeric: true,
    cell: (deal) => (
      <CellStrip>
        <span>{deal.quiet}</span>
        <Badge tone="warning">Stalled</Badge>
      </CellStrip>
    ),
  },
];

/**
 * A strip in a numeric column. A strip ends in an ellipsis by design, so its
 * text is no figure: the column keeps its default width and the strip is cut.
 */
export const StripInANumericColumn: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "480px" }}>
        <ListTable
          rows={deals}
          columns={columns}
          rowKey={(deal) => deal.id}
          unit="deals"
        />
      </div>
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the column keeps its width and the strip is cut
    const cell = await within(canvasElement).findByRole("cell", {
      name: /three weeks and two days/,
    });
    const quiet = within(cell).getByText(/three weeks and two days/);
    await waitFor(() =>
      expect(quiet.scrollWidth).toBeGreaterThan(quiet.clientWidth),
    );
    // No floor widened the column to the text it cuts.
    await expect(cell.getBoundingClientRect().width).toBeLessThan(
      quiet.scrollWidth,
    );
  },
};

/**
 * The focused row from the keyboard. J and K or the arrows move the ring, and
 * it runs whole around the row, the frozen name cell included.
 */
export const RowFocus: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <ListTable
        rows={deals}
        columns={columns}
        rowKey={(deal) => deal.id}
        rowHref={(deal) => `#/deals/${deal.id}`}
        onRowClick={() => undefined}
        unit="deals"
      />
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: keys, J moves the ring and the frozen name cell draws its part
    const canvas = within(canvasElement);
    const first = (await canvas.findByText("Fleet retrofit")).closest("tr");
    first?.focus();
    await userEvent.keyboard("j");
    const second = canvas.getByText("Harbour lighting").closest("tr");
    await expect(second).toHaveFocus();
    const name = second?.querySelector("td");
    await expect(second && getComputedStyle(second).outlineStyle).toBe("solid");
    await expect(name && getComputedStyle(name).outlineStyle).toBe("solid");
  },
};

export const RowFocusDark: Story = { ...RowFocus, globals: { theme: "dark" } };
