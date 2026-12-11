// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Plus } from "lucide-react";
import { useState } from "react";
import { formatNumber } from "../format/format";
import { Button } from "./atoms";
import type { QuickFilter } from "./filterpills";
import type { ListView } from "./listsurface";
import { type ListColumn, ListTable } from "./listtable";

// The list head and the row under it. The head holds the one primary verb, the
// rest behind ⋯, the tally, and saved views past four under Views. Under it
// stand quick filters, and the bulk bar takes the toolbar's row while rows are
// ticked.

const meta: Meta = {
  title: "Components/Text and data display/List table head",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Deal = Readonly<{ id: string; name: string; stage: string }>;

const DEALS: readonly Deal[] = Array.from({ length: 8 }, (_, index) => ({
  id: `d${index + 1}`,
  name: `Fleet retrofit ${index + 1}`,
  stage: index % 2 === 0 ? "Proposal" : "Discovery",
}));

const COLUMNS: ListColumn<Deal>[] = [
  {
    key: "name",
    header: "Deal",
    fixed: true,
    sort: "name",
    cell: (row) => <strong>{row.name}</strong>,
  },
  { key: "stage", header: "Stage", cell: (row) => row.stage },
];

const SAVED: readonly ListView[] = [
  "Renewals",
  "DACH",
  "Big tickets",
  "Partner-led",
  "Q3 push",
  "Lost to price",
].map((label) => ({ id: label, label, saved: true }));

function useQuick(): readonly QuickFilter[] {
  const [pressed, setPressed] = useState<ReadonlySet<string>>(
    new Set(["overdue"]),
  );
  return [
    { id: "closing", label: "Closing this month" },
    { id: "overdue", label: "Overdue" },
    { id: "stalled", label: "Stalled" },
  ].map(({ id, label }) => ({
    id,
    label,
    pressed: pressed.has(id),
    onToggle: () =>
      setPressed((now) => {
        const next = new Set(now);
        if (!next.delete(id)) next.add(id);
        return next;
      }),
  }));
}

function DealsHead({
  ticked = [],
  readSeat = false,
}: Readonly<{ ticked?: readonly string[]; readSeat?: boolean }>) {
  const [search, setSearch] = useState("");
  const [view, setView] = useState(0);
  const [selected, setSelected] = useState<ReadonlySet<string>>(
    new Set(ticked),
  );
  const quick = useQuick();
  const refusalId = "deals-head-refusal";
  return (
    <ListTable<Deal>
      title="Deals"
      rows={DEALS}
      columns={COLUMNS}
      rowKey={(row) => row.id}
      unit="deals"
      action={
        <Button
          variant="primary"
          reasonId={readSeat ? refusalId : undefined}
          disabled={readSeat}
        >
          <Plus aria-hidden="true" />
          New deal
        </Button>
      }
      more={readSeat ? undefined : <Button action="open">Legal reviews</Button>}
      refusal={
        readSeat
          ? {
              id: refusalId,
              text: "You have a read seat. Ask an admin for a full seat.",
            }
          : undefined
      }
      search={{
        value: search,
        answered: search,
        onChange: setSearch,
        placeholder: "Search name or description",
      }}
      views={[{ label: "All" }, { label: "Mine" }, ...SAVED]}
      activeView={view}
      onViewChange={setView}
      quick={quick}
      selection={
        readSeat
          ? undefined
          : {
              selected,
              onChange: (rows, on) =>
                setSelected((now) => {
                  const next = new Set(now);
                  for (const row of rows) {
                    if (on) next.add(row.id);
                    else next.delete(row.id);
                  }
                  return next;
                }),
              label: (row) => `Select ${row.name}`,
              bar: (
                <>
                  <span className="t-caption">
                    {formatNumber(selected.size, "en")} selected
                  </span>
                  <Button variant="primary">Assign owner</Button>
                  <Button>More</Button>
                </>
              ),
            }
      }
    />
  );
}

// Nothing ticked: tabs with the saved views past four under Views, the tally,
// ⋯ before the one primary verb, and the quick filters with Overdue pressed.
export const Head: Story = {
  render: () => <DealsHead />,
};

export const HeadDark: Story = {
  globals: { theme: "dark" },
  render: () => <DealsHead />,
};

// Two rows ticked: the bulk bar stands in the toolbar's row at its height,
// and ✕ or Escape clears it.
export const BulkBarActive: Story = {
  render: () => <DealsHead ticked={["d2", "d5"]} />,
};

export const BulkBarActiveDark: Story = {
  globals: { theme: "dark" },
  render: () => <DealsHead ticked={["d2", "d5"]} />,
};

// A read seat: one locked verb with the reason under the head, and no boxes
// to tick, since no bulk verb would take them.
export const ReadSeat: Story = {
  render: () => <DealsHead readSeat />,
};

// Below 720px the primary verb joins ⋯, and the quick filters scroll sideways.
export const HeadPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <DealsHead />,
};

export const BulkBarPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <DealsHead ticked={["d1"]} />,
};
