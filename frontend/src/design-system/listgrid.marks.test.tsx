/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { FOLD_MAX_WIDTH } from "../lib/viewport";
import { stubWindowWidth } from "../testing/phonerow.testkit";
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
  vi.unstubAllGlobals();
});

type Contact = { id: string; name: string; value: ReactNode };

function contacts(
  values: readonly ReactNode[],
  extra: Partial<Pick<ListColumn<Contact>, "cell" | "verbs">> = {},
  onRowClick?: (row: Contact) => void,
) {
  const rows = values.map((value, index) => ({
    id: `p${index}`,
    name: `Contact ${index}`,
    value,
  }));
  const columns: ListColumn<Contact>[] = [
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
      unit="contacts"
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
    contacts([null, undefined, "", " ", false]);
    for (const index of [0, 1, 2, 3, 4]) {
      const cell = valueCell(`Contact ${index}`);
      expect(cell.querySelector(".lt-mark")).not.toBeNull();
      expect(cell.querySelector('[aria-hidden="true"]')).toHaveTextContent("—");
      expect(within(cell).getByText(englishCopy["field.unset"])).toHaveClass(
        "sr-only",
      );
    }
  });

  it("keeps a value that reads as the dash as a value", () => {
    contacts(["—"]);
    const cell = valueCell("Contact 0");
    expect(cell).toHaveTextContent(/^—$/);
    expect(cell.querySelector(".lt-mark")).toBeNull();
  });

  it("leaves a verb column with nothing to offer empty", () => {
    contacts([null], { verbs: true });
    expect(valueCell("Contact 0")).toBeEmptyDOMElement();
  });
});

describe("a withheld value", () => {
  it("is a glyph named for the reader's role, told apart from the dash", () => {
    contacts([<WithheldCell key="withheld" />]);
    const cell = valueCell("Contact 0");
    expect(cell.querySelector("svg")).not.toBeNull();
    expect(within(cell).getByText(englishCopy["state.withheld"])).toHaveClass(
      "sr-only",
    );
    expect(cell).not.toHaveTextContent("—");
    expect(cell.querySelector("[tabindex]")).toBeNull();
  });

  it("opens the row on a press, as the rest of its cell does", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    contacts([<WithheldCell key="withheld" />], {}, open);
    const mark = valueCell("Contact 0").querySelector(".withheld-mark");
    if (!(mark instanceof HTMLElement)) {
      throw new Error("no withheld mark");
    }
    await user.click(mark);
    expect(open).toHaveBeenCalledTimes(1);
  });
});

describe("a value still loading", () => {
  it("is a busy sliver a screen reader hears as Loading", () => {
    contacts([<PendingCell key="pending" />]);
    const busy = valueCell("Contact 0").querySelector(
      ".lt-pending [aria-busy='true']",
    );
    expect(busy?.querySelector(".skeleton")).not.toBeNull();
    expect(
      within(valueCell("Contact 0")).getByText(
        englishCopy["list.cell.pending"],
      ),
    ).toHaveClass("sr-only");
  });
});

describe("cellShows", () => {
  const column = (
    cell: () => ReactNode,
    folded?: () => ReactNode,
  ): ListColumn<null> => ({ key: "value", header: "Value", cell, folded });

  it("leaves every empty value out of a card and a phone row", () => {
    for (const content of [null, undefined, "", false]) {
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

// A column's own component, such as one that asks the reader's grants: the
// grid sees only this element, never the mark it draws.
function Filed({ mark }: Readonly<{ mark: ReactNode }>) {
  return mark;
}

const MARKS = [
  <AbsentCell key="a" />,
  <WithheldCell key="w" />,
  <PendingCell key="p" />,
];

describe("a mark off a table row", () => {
  it("is drawn in a table row, from inside a column's own component too", () => {
    contacts(MARKS.map((mark) => <Filed key={mark.key} mark={mark} />));
    for (const index of [0, 1, 2]) {
      expect(
        valueCell(`Contact ${index}`).querySelector(".lt-mark"),
      ).not.toBeNull();
    }
  });

  it("leaves a folded card's cell empty, however deep it is drawn", () => {
    stubWindowWidth(FOLD_MAX_WIDTH);
    contacts([
      ...MARKS,
      ...MARKS.map((mark) => <Filed key={mark.key} mark={mark} />),
    ]);
    for (const index of [0, 1, 2, 3, 4, 5]) {
      expect(valueCell(`Contact ${index}`)).toBeEmptyDOMElement();
    }
  });

  it("leaves a phone row's caption without the fact", () => {
    stubWindowWidth(FOLD_MAX_WIDTH);
    const { container } = render(
      <ListTable
        rows={MARKS.map((mark, index) => ({ id: `p${index}`, mark }))}
        columns={[
          { key: "name", header: "Name", fixed: true, cell: (row) => row.id },
          {
            key: "mark",
            header: "Tags",
            phone: "caption",
            cell: (row) => <Filed mark={row.mark} />,
          },
        ]}
        rowKey={(row) => row.id}
        unit="contacts"
      />,
    );
    const facts = container.querySelectorAll(".lt-fact");
    expect(facts).toHaveLength(3);
    for (const fact of facts) {
      expect(fact).toBeEmptyDOMElement();
    }
  });
});

describe("a blank a column draws itself", () => {
  const wrapsNothing: Partial<Pick<ListColumn<Contact>, "cell" | "verbs">> = {
    cell: () => <span title="nothing">{null}</span>,
  };

  it("is named by its column", () => {
    // The blank is this case's subject, so its report is not a failure here.
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { container } = contacts(["x"], wrapsNothing);
    const table = container.querySelector("table");
    if (!table) {
      throw new Error("no table");
    }
    expect(
      blankColumns(table, [{ key: "name", fixed: true }, { key: "value" }]),
    ).toEqual(["value"]);
  });

  it("passes over the name, a verb column and a cell that draws a glyph", () => {
    const { container } = render(
      <ListTable
        rows={[{ id: "p0", name: "Contact 0" }]}
        columns={[
          { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
          { key: "value", header: "Value", cell: () => <WithheldCell /> },
          {
            key: "verbs",
            header: "Actions",
            verbs: true,
            cell: () => <span />,
          },
        ]}
        rowKey={(row) => row.id}
        unit="contacts"
      />,
    );
    const table = container.querySelector("table");
    if (!table) {
      throw new Error("no table");
    }
    // The verb column's cell is the blank the scan must pass over.
    expect(table.querySelectorAll("tbody td")[2]?.textContent).toBe("");
    expect(
      blankColumns(table, [
        { key: "name", fixed: true },
        { key: "value" },
        { key: "verbs", verbs: true },
      ]),
    ).toEqual([]);
  });

  it("is reported once in development, under the list's noun", () => {
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    contacts(["x", "y"], wrapsNothing);
    expect(report).toHaveBeenCalledTimes(1);
    expect(report.mock.calls[0]?.[0]).toContain(
      'ListTable "contacts": column "value" drew a blank cell',
    );
  });
});
