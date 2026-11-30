/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import {
  openView,
  openViewStep,
  viewButton,
} from "../testing/listview.testkit";
import type { ListColumn } from "./listcolumn";
import { useDisplayRows } from "./listdisplaymenu";
import { ListViewMenu } from "./listviewmenu";

afterEach(cleanup);

type Deal = { name: string };

const COLUMNS: readonly ListColumn<Deal>[] = [
  { key: "stage", header: "Stage", cell: () => null },
  { key: "owner", header: "Owner", cell: () => null, initiallyHidden: true },
  { key: "amount", header: "Amount", cell: () => null },
];

function DisplayPanel({ columns }: Readonly<{ columns: readonly string[] }>) {
  const [open, setOpen] = useState(false);
  const [hidden, setHidden] = useState<ReadonlySet<string>>(new Set(["owner"]));
  const [dense, setDense] = useState(false);
  const { rows, toggles } = useDisplayRows({
    optional: COLUMNS.filter((column) => columns.includes(column.key)),
    declared: columns,
    hidden,
    onToggleColumn: (key) =>
      setHidden((prev) => {
        const next = new Set(prev);
        if (!next.delete(key)) next.add(key);
        return next;
      }),
    onReorder: () => undefined,
    dense,
    onDense: () => setDense((prev) => !prev),
  });
  return (
    <LocaleProvider initial="en">
      <ListViewMenu
        open={open}
        onOpenChange={setOpen}
        filterCount={0}
        changed={false}
        rows={rows}
        toggles={toggles}
      />
    </LocaleProvider>
  );
}

const ALL = ["stage", "owner", "amount"];

it("ticks the columns that stand and shows a hidden one once it is ticked", async () => {
  const user = userEvent.setup();
  render(<DisplayPanel columns={ALL} />);
  const step = within(await openViewStep(user, "Columns"));
  expect(step.getByRole("checkbox", { name: "Stage" })).toBeChecked();
  const owner = step.getByRole("checkbox", { name: "Owner" });
  expect(owner).not.toBeChecked();

  await user.click(owner);

  await waitFor(() => expect(owner).toBeChecked());
});

it("reads Compact as a pressed row that turns on", async () => {
  const user = userEvent.setup();
  render(<DisplayPanel columns={ALL} />);
  const compact = within(await openView(user)).getByRole("button", {
    name: "Compact",
  });
  expect(compact).toHaveAttribute("aria-pressed", "false");

  await user.click(compact);

  await waitFor(() => expect(compact).toHaveAttribute("aria-pressed", "true"));
});

it("says Columns has changed once a column leaves its default", async () => {
  const user = userEvent.setup();
  render(<DisplayPanel columns={ALL} />);
  const columns = within(await openViewStep(user, "Columns"));

  await user.click(columns.getByRole("checkbox", { name: "Owner" }));
  await user.click(columns.getByRole("button", { name: /^Columns/ }));

  expect(
    await screen.findByRole("button", { name: "Columns, 3 of 3, changed" }),
  ).toBeVisible();
});

it("offers the Compact toggle alone when no column is optional", async () => {
  const user = userEvent.setup();
  render(<DisplayPanel columns={[]} />);
  const panel = within(await openView(user));

  expect(panel.getByRole("button", { name: "Compact" })).toBeVisible();
  expect(panel.queryByRole("button", { name: /^Columns/ })).toBeNull();
  expect(await viewButton()).toHaveAttribute("aria-expanded", "true");
});
