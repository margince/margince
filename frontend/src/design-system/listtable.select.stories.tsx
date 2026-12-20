// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { type ListColumn, ListName, ListTable } from "./listtable";
import { SelectionCount } from "./selectionbar";

// A row the verbs cannot act on keeps the box's place, so every name starts on
// one edge. Hovering the empty place says why the row has no box.
const meta: Meta = {
  title: "Components/Text and data display/List table rows without a box",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type DealRow = { id: string; name: string; stage: string; closed: boolean };

const ROWS: readonly DealRow[] = [
  { id: "d1", name: "Fleet retrofit", stage: "Proposal", closed: false },
  { id: "d2", name: "Cobalt Mining renewal", stage: "Won", closed: true },
  { id: "d3", name: "Harbour rollout", stage: "Negotiation", closed: false },
  { id: "d4", name: "Westfalen pilot", stage: "Lost", closed: true },
];

const columns: readonly ListColumn<DealRow>[] = [
  {
    key: "name",
    header: "Name",
    fixed: true,
    cell: (row) => <ListName kind="deal" identity={row.id} name={row.name} />,
  },
  { key: "stage", header: "Stage", cell: (row) => row.stage, phone: "caption" },
];

function Deals() {
  const [selected, setSelected] = useState<ReadonlySet<string>>(
    new Set(["d1"]),
  );
  return (
    <LocaleProvider initial="en">
      <ListTable<DealRow>
        rows={ROWS}
        columns={columns}
        rowKey={(row) => row.id}
        rowHref={(row) => `#/deals/${row.id}`}
        unit="deals"
        selection={{
          selected,
          onChange: (rows, on) =>
            setSelected((before) => {
              const next = new Set(before);
              for (const row of rows) {
                if (on) next.add(row.id);
                else next.delete(row.id);
              }
              return next;
            }),
          label: (row) => `Select ${row.name}`,
          selectable: (row) => !row.closed,
          unselectableReason: () =>
            "Won and lost deals are left out of bulk changes.",
          bar: <SelectionCount count={selected.size} />,
        }}
      />
    </LocaleProvider>
  );
}

async function playNamesOnOneEdge({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>) {
  // browser: layout, a row with no box starts its name where a ticked row does
  const canvas = within(canvasElement);
  const ticked = await canvas.findByText("Fleet retrofit");
  const closed = canvas.getByText("Cobalt Mining renewal");
  await expect(closed.getBoundingClientRect().left).toBeCloseTo(
    ticked.getBoundingClientRect().left,
    0,
  );
}

export const ClosedRowsKeepTheirPlace: Story = {
  render: () => <Deals />,
  play: playNamesOnOneEdge,
};

export const ClosedRowsKeepTheirPlaceOnAPhone: Story = {
  render: () => <Deals />,
  play: playNamesOnOneEdge,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
