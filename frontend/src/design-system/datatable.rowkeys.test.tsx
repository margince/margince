// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { DataTable } from "./datatable";

afterEach(cleanup);

type Invoice = Readonly<{ id: string; name: string }>;

const INVOICES: Invoice[] = [
  { id: "i1", name: "First" },
  { id: "i2", name: "Second" },
  { id: "i3", name: "Third" },
];

const COLUMNS = [
  { key: "name", header: "Name", render: (row: Invoice) => row.name },
];

const rowOf = (name: string) => {
  const row = screen.getByText(name).closest("tr");
  if (!row) {
    throw new Error(`no row holds ${name}`);
  }
  return row;
};

it("opens a row from the keyboard where a click opens it", async () => {
  const user = userEvent.setup();
  const opened = vi.fn();
  render(
    <DataTable
      label="Invoices"
      columns={COLUMNS}
      rows={INVOICES}
      rowKey={(row) => row.id}
      onRowClick={opened}
    />,
  );
  expect(rowOf("First")).toHaveAttribute("tabindex", "0");
  expect(rowOf("Second")).toHaveAttribute("tabindex", "-1");

  act(() => rowOf("First").focus());
  await user.keyboard("{ArrowDown}j{Enter}");

  expect(rowOf("Third")).toHaveFocus();
  expect(opened).toHaveBeenCalledExactlyOnceWith(INVOICES[2]);
});

it("keeps a row it was told does not open out of the keyboard's rows", async () => {
  const user = userEvent.setup();
  const opened = vi.fn();
  render(
    <DataTable
      label="Invoices"
      columns={COLUMNS}
      rows={INVOICES}
      rowKey={(row) => row.id}
      onRowClick={opened}
      rowOpens={(row) => row.id !== "i1"}
    />,
  );
  expect(rowOf("First")).not.toHaveAttribute("tabindex");
  expect(rowOf("Second")).toHaveAttribute("tabindex", "0");

  act(() => rowOf("Second").focus());
  await user.keyboard("{ArrowUp}{Enter}");

  expect(opened).toHaveBeenCalledExactlyOnceWith(INVOICES[1]);
});

it("gives a table whose rows do not open no row focus", () => {
  render(
    <DataTable
      label="Invoices"
      columns={COLUMNS}
      rows={INVOICES}
      rowKey={(row) => row.id}
    />,
  );

  expect(rowOf("First")).not.toHaveAttribute("tabindex");
});
