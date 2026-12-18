// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { formatMoney, formatNumber } from "../format/format";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { type ListColumn, type ListSelection, ListTable } from "./listtable";

// A list while its page loads. The placeholder rows fill the page and keep
// the box of a list that ticks. They stand in the widths the rows gave the
// last time, so nothing moves when the rows land.
const meta: Meta = {
  title: "Components/Text and data display/List table loading",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Company = Readonly<{
  id: string;
  name: string;
  next: string;
  pipelineMinor: number;
}>;

const COMPANIES: readonly Company[] = Array.from({ length: 8 }, (_, index) => ({
  id: `c${index + 1}`,
  name: `Brandt Logistik ${index + 1}`,
  next: index % 2 === 0 ? "12 Dec · Send the pricing sheet" : "Touched 3d ago",
  pipelineMinor: (index + 1) * 125_000_000,
}));

const COLUMNS: readonly ListColumn<Company>[] = [
  {
    key: "name",
    header: "Company",
    fixed: true,
    sort: "display_name",
    cell: (row) => row.name,
  },
  {
    key: "next",
    header: "Signal",
    holds: "signal",
    cell: (row) => row.next,
  },
  {
    key: "pipeline",
    header: "Pipeline",
    numeric: true,
    sort: "pipeline",
    cell: (row) => formatMoney(row.pipelineMinor, "EUR", "en"),
  },
  { key: "region", header: "Region", cell: () => "DACH" },
];

function useTicks(): ListSelection<Company> {
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  return {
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
      <span className="t-caption">
        {formatNumber(selected.size, "en")} selected
      </span>
    ),
  };
}

function Loading() {
  const selection = useTicks();
  return (
    <LocaleProvider initial="en">
      <ListTable<Company>
        rows={[]}
        pending
        columns={COLUMNS}
        rowKey={(row) => row.id}
        unit="companies"
        selection={selection}
      />
    </LocaleProvider>
  );
}

/** The first page in flight: a page of placeholder rows, each with the box's place. */
export const PageLoading: Story = {
  render: () => <Loading />,
};

export const PageLoadingDark: Story = {
  globals: { theme: "dark" },
  render: () => <Loading />,
};

export const PageLoadingPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Loading />,
};

const WIDTHS_KEY = "story-list-table-loading";

// The list as a screen shows it: opened, left, and opened again. Each visit
// mounts a new table, as a route does.
function Revisited() {
  const selection = useTicks();
  const [visit, setVisit] = useState(1);
  const [pending, setPending] = useState(false);
  return (
    <LocaleProvider initial="en">
      <div style={{ display: "flex", gap: "var(--space-2)" }}>
        <Button
          onClick={() => {
            setVisit((count) => count + 1);
            setPending(true);
          }}
        >
          Open the list again
        </Button>
        <Button onClick={() => setPending(false)}>Rows arrive</Button>
      </div>
      <ListTable<Company>
        key={visit}
        rows={pending ? [] : COMPANIES}
        pending={pending}
        columns={COLUMNS}
        rowKey={(row) => row.id}
        unit="companies"
        widthsKey={WIDTHS_KEY}
        selection={selection}
      />
    </LocaleProvider>
  );
}

/** Each header's place and width, and where the name's label starts. */
function headerPlaces(canvas: HTMLElement): number[][] {
  const label = canvas.querySelector("thead th.lt-identity .lt-head-label");
  const cells = Array.from(canvas.querySelectorAll("thead th"), (cell) => {
    const box = cell.getBoundingClientRect();
    return [Math.round(box.left), Math.round(box.width)];
  });
  return [[Math.round(label?.getBoundingClientRect().left ?? -1)], ...cells];
}

export const OpenedAgain: Story = {
  render: () => <Revisited />,
  play: async ({ canvasElement }) => {
    // browser: layout, a list opened again loads and lands in the widths its rows gave
    const canvas = within(canvasElement);
    await canvas.findByText("Brandt Logistik 1");
    // A face that lands late re-measures the headers, so it lands first.
    await document.fonts.ready;
    const loaded = headerPlaces(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: "Open the list again" }),
    );
    await waitFor(() =>
      expect(canvasElement.querySelector("tr.lt-loading")).not.toBeNull(),
    );
    await expect(headerPlaces(canvasElement)).toEqual(loaded);
    await userEvent.click(canvas.getByRole("button", { name: "Rows arrive" }));
    await canvas.findByText("Brandt Logistik 1");
    await expect(headerPlaces(canvasElement)).toEqual(loaded);
  },
};
