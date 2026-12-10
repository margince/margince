/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { Building2 } from "lucide-react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { ListTable } from "./listtable";
import { columns, render } from "./listtable.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const firstRun = {
  glyph: Building2,
  verb: <button type="button">Add the first row</button>,
};

describe("the verb on an empty list's line", () => {
  it("offers the first record on a list with nothing in it", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        emptyAction={firstRun}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Add the first row" }),
    ).toBeInTheDocument();
  });

  it("leaves it out while a search narrows the list", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        search={{ value: "zz", answered: "zz", onChange: () => undefined }}
        emptyAction={firstRun}
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Add the first row" }),
    ).toBeNull();
  });

  it("leaves it out where a caller's own line stands in", () => {
    render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        emptyLine="You own no rows."
        emptyAction={firstRun}
      />,
    );
    expect(screen.getByText("You own no rows.")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Add the first row" }),
    ).toBeNull();
  });
});

describe("the head's filled verb where the head folds", () => {
  it("stays in the row while the other verbs fold into the menu", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: /max-width:\s*1100px/.test(query),
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }));
    render(
      <ListTable
        title="Companies"
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        action={<button type="button">Import</button>}
        primaryAction={<button type="button">New company</button>}
      />,
    );
    expect(
      await screen.findByRole("button", {
        name: englishCopy["list.headActions"],
      }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Import" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New company" })).toBeVisible();
  });
});
