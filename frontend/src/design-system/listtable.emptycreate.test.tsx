/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ListTable } from "./listtable";
import { columns, render } from "./listtable.testkit";

afterEach(cleanup);

const newRow = <a href="#/rows/new">New row</a>;

describe("the create link on an empty list's line", () => {
  it("offers the first record on a list with nothing in it", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        emptyAction={newRow}
      />,
    );
    expect(screen.getByText(/No rows yet\./)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "New row" })).toBeInTheDocument();
  });

  it("leaves it out while a search narrows the list", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        search={{ value: "zz", answered: "zz", onChange: () => undefined }}
        emptyAction={newRow}
      />,
    );
    expect(screen.getByText("No rows match “zz”.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "New row" })).toBeNull();
  });

  it("leaves it out where a caller's own line stands in", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        emptyLine="You own no rows."
        emptyAction={newRow}
      />,
    );
    expect(screen.getByText("You own no rows.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "New row" })).toBeNull();
  });
});
