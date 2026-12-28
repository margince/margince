/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { type ListSelection, ListTable } from "./listtable";
import type { ListTableProps } from "./listtable.props";
import { columns, type Row, render, testRows } from "./listtable.testkit";

// The rows that stand in while a page loads take the page's place. They are
// as many as it holds, with the box of a list that can be ticked.

afterEach(cleanup);

const ticks: ListSelection<Row> = {
  selected: new Set(),
  onChange: () => undefined,
  label: (row) => `Select ${row.name}`,
  bar: null,
};

function list(rows: Row[], extra: Partial<ListTableProps<Row>>) {
  return (
    <ListTable<Row>
      rows={rows}
      pending={rows.length === 0}
      columns={columns}
      rowKey={(row) => row.id}
      unit="rows"
      {...extra}
    />
  );
}

const placeholders = () => document.querySelectorAll("tr.lt-loading");
const slots = (scope: string) =>
  document.querySelectorAll(`${scope} .lt-select-slot`);

describe("the placeholder rows", () => {
  it("fill the page the rows will", () => {
    render(list([], {}));
    expect(placeholders()).toHaveLength(25);
  });

  it("follow the page size the reader chose", () => {
    render(list([], { perPage: 50, onPerPage: () => undefined }));
    expect(placeholders()).toHaveLength(50);
  });

  it("hold the box's place in the header and on every row of a list that ticks", () => {
    render(list([], { selection: ticks }));
    expect(slots("thead th.lt-identity")).toHaveLength(1);
    expect(slots("tr.lt-loading")).toHaveLength(placeholders().length);
  });

  it("give the place to the boxes once the rows land", () => {
    const { rerender } = render(list([], { selection: ticks }));
    rerender(list(testRows(3), { selection: ticks }));
    expect(slots("table")).toHaveLength(0);
    expect(
      screen.getByRole("checkbox", { name: englishCopy["bulk.selectPage"] }),
    ).toBeInTheDocument();
  });

  it("hold no box's place in a list that cannot be ticked", () => {
    render(list([], {}));
    expect(slots("table")).toHaveLength(0);
  });
});
