/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { blankColumns, cellShows } from "./listgrid.marks";
import {
  AbsentCell,
  type ListColumn,
  ListTable,
  PendingCell,
  WithheldCell,
} from "./listtable";
import { render } from "./listtable.testkit";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

type Person = { id: string; name: string; value: ReactNode };

function people(
  values: readonly ReactNode[],
  extra: Partial<Pick<ListColumn<Person>, "cell" | "verbs">> = {},
  onRowClick?: (row: Person) => void,
) {
  const rows = values.map((value, index) => ({
    id: `p${index}`,
    name: `Person ${index}`,
    value,
  }));
  const columns: ListColumn<Person>[] = [
    { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
    {
      key: "value",
      header: "Value",
      cell: (row) => row.value,
      ...extra,
    },
  ];
  return render(
    <ListTable
      rows={rows}
      columns={columns}
      rowKey={(row) => row.id}
      unit="people"
      onRowClick={onRowClick}
    />,
  );
}

function valueCell(name: string): HTMLElement {
  const row = screen.getByText(name).closest("tr");
  const cell = row?.querySelectorAll("td")[1];
  if (!(cell instanceof HTMLElement)) {
    throw new Error(`${name} has no value cell`);
  }
  return cell;
}

describe("a table cell with no value", () => {
  it("draws the quiet dash, which a screen reader hears as Not set", () => {
    people([null, undefined, "", " ", false]);
    for (const index of [0, 1, 2, 3, 4]) {
      const cell = valueCell(`Person ${index}`);
      expect(cell.querySelector(".lt-mark")).not.toBeNull();
      expect(cell.querySelector('[aria-hidden="true"]')).toHaveTextContent("—");
      expect(within(cell).getByText(englishCopy["field.unset"])).toHaveClass(
        "sr-only",
      );
    }
  });

  it("keeps a value that reads as the dash as a value", () => {
    people(["—"]);
    const cell = valueCell("Person 0");
    expect(cell).toHaveTextContent(/^—$/);
    expect(cell.querySelector(".lt-mark")).toBeNull();
  });

  it("leaves a verb column with nothing to offer empty", () => {
    people([null], { verbs: true });
    expect(valueCell("Person 0")).toBeEmptyDOMElement();
  });
});

describe("a withheld value", () => {
  it("is a glyph named for the reader's role, told apart from the dash", () => {
    people([<WithheldCell key="withheld" />]);
    const cell = valueCell("Person 0");
    expect(cell.querySelector("svg")).not.toBeNull();
    expect(within(cell).getByText(englishCopy["state.withheld"])).toHaveClass(
      "sr-only",
    );
    expect(cell).not.toHaveTextContent("—");
    expect(cell.querySelector("[tabindex]")).toBeNull();
  });

  it("keeps a press for its tip, and the rest of the row still opens", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    people([<WithheldCell key="withheld" />], {}, open);
    const mark = valueCell("Person 0").querySelector(".lt-withheld");
    if (!(mark instanceof HTMLElement)) {
      throw new Error("no withheld mark");
    }
    await user.click(mark);
    expect(open).not.toHaveBeenCalled();
    await user.click(screen.getByText("Person 0").closest("td") ?? mark);
    expect(open).toHaveBeenCalledTimes(1);
  });
});

describe("a value still loading", () => {
  it("is a busy sliver a screen reader hears as Loading", () => {
    people([<PendingCell key="pending" />]);
    const busy = valueCell("Person 0").querySelector(
      ".lt-pending [aria-busy='true']",
    );
    expect(busy?.querySelector(".skeleton")).not.toBeNull();
    expect(
      within(valueCell("Person 0")).getByText(englishCopy["list.cell.pending"]),
    ).toHaveClass("sr-only");
  });
});

describe("cellShows", () => {
  const column = (
    cell: () => ReactNode,
    folded?: () => ReactNode,
  ): ListColumn<null> => ({ key: "value", header: "Value", cell, folded });

  it("leaves every mark and every empty value out of a card and a phone row", () => {
    for (const content of [
      <AbsentCell key="a" />,
      <WithheldCell key="w" />,
      <PendingCell key="p" />,
      null,
      "",
    ]) {
      expect(
        cellShows(
          column(() => content),
          null,
          "card",
        ),
      ).toBeNull();
      expect(
        cellShows(
          column(() => content),
          null,
          "phone",
        ),
      ).toBeNull();
    }
  });

  it("says what `folded` gives on a phone, and the cell anywhere else", () => {
    const said = column(
      () => "Stage: Negotiation",
      () => "Neg",
    );
    expect(cellShows(said, null, "phone")).toBe("Neg");
    expect(cellShows(said, null, "card")).toBe("Stage: Negotiation");
    expect(cellShows(said, null, "table")).toBe("Stage: Negotiation");
  });
});

describe("a blank a column draws itself", () => {
  const wrapsNothing: Partial<Pick<ListColumn<Person>, "cell" | "verbs">> = {
    cell: () => <span title="nothing">{null}</span>,
  };

  it("is named by its column", () => {
    const { container } = people(["x"], wrapsNothing);
    const table = container.querySelector("table");
    if (!table) {
      throw new Error("no table");
    }
    expect(
      blankColumns(table, [{ key: "name", fixed: true }, { key: "value" }]),
    ).toEqual(["value"]);
  });

  it("passes over the name, a verb column and a cell that draws a glyph", () => {
    const { container } = people([<WithheldCell key="w" />]);
    const table = container.querySelector("table");
    if (!table) {
      throw new Error("no table");
    }
    expect(
      blankColumns(table, [{ key: "name", fixed: true }, { key: "value" }]),
    ).toEqual([]);
  });

  it("is reported once in development, under the list's noun", () => {
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    people(["x", "y"], wrapsNothing);
    expect(report).toHaveBeenCalledTimes(1);
    expect(report.mock.calls[0]?.[0]).toContain(
      'ListTable "people": column "value" drew a blank cell',
    );
  });
});
