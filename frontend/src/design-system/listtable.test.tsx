/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { openView, openViewStep } from "../testing/listview.testkit";
import { type ListChip, ListTable } from "./listtable";
import { columns, render, testRows } from "./listtable.testkit";

// The list surface (design-system/listtable.tsx) on its own props: the query
// dials it exposes (sort, chips, views, paging) and the presentation state it
// owns itself (column visibility, density). listquery.test.tsx covers the
// server-query binding on top of this — this file proves the surface alone.

afterEach(cleanup);

describe("sorting", () => {
  it("clicking a sortable header requests that field, ascending first", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange }}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Sort by Name" }));
    expect(onChange).toHaveBeenCalledWith("name");
  });

  it("clicking the already-sorted header again sends the descending field", async () => {
    const user = userEvent.setup();
    function Harness() {
      const [value, setValue] = useState("name");
      return (
        <ListTable
          rows={testRows(1)}
          columns={columns}
          rowKey={(row) => row.id}
          unit="rows"
          sort={{ value, onChange: setValue }}
        />
      );
    }
    render(<Harness />);
    await user.click(screen.getByRole("button", { name: "Sort by Name" }));
    expect(
      screen
        .getByRole("columnheader", { name: /Name/ })
        .getAttribute("aria-sort"),
    ).toBe("descending");
  });

  it("a numeric column's first click sorts descending", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange }}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Sort by Value" }));
    expect(onChange).toHaveBeenCalledWith("-value");
  });

  // The arrow is faint until the column sorts; it shows on hover and focus.
  it("an unsorted header's arrow points the way its first press sorts", () => {
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    const arrow = (name: string) =>
      screen
        .getByRole("button", { name: `Sort by ${name}` })
        .querySelector(".lt-arrow");
    expect(arrow("Name")).toHaveClass("up");
    expect(arrow("Value")).not.toHaveClass("up");
  });

  it("a column with no sort field renders an inert header", () => {
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    const header = screen.getByRole("columnheader", { name: "Note" });
    expect(within(header).queryByRole("button")).toBeNull();
  });

  it("omitting the sort control makes every header inert", () => {
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    expect(screen.queryByRole("button", { name: /Sort by/ })).toBeNull();
  });
});

describe("the Sort step", () => {
  /** The step's own entries, so the Columns step's "Value" is never one of them. */
  function sortMenu() {
    return within(screen.getByRole("group", { name: "Sort" }));
  }

  it("offers every orderable column and nothing else", async () => {
    const user = userEvent.setup();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    await openViewStep(user, "Sort");
    const menu = sortMenu();
    expect(menu.getByRole("radio", { name: "Name" })).toBeTruthy();
    expect(menu.getByRole("radio", { name: "Value" })).toBeTruthy();
    // Note and Region name no server sort field, so ordering by them is
    // something the API cannot do and the menu must not offer.
    expect(menu.queryByRole("radio", { name: "Note" })).toBeNull();
    expect(menu.queryByRole("radio", { name: "Region" })).toBeNull();
  });

  it("names an order the header does not say, beside the header's own name", async () => {
    const user = userEvent.setup();
    const labelled = columns.map((column) =>
      column.key === "value" ? { ...column, sortLabel: "Due day" } : column,
    );
    render(
      <ListTable
        rows={testRows(1)}
        columns={labelled}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Sort by Value" }),
    ).toHaveAccessibleDescription("Due day");
    await openViewStep(user, "Sort");
    expect(sortMenu().getByRole("radio", { name: "Due day" })).toBeTruthy();
  });

  it("still offers a column the reader has hidden", async () => {
    const user = userEvent.setup();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    const shown = await openViewStep(user, "Columns");
    await user.click(within(shown).getByRole("checkbox", { name: "Value" }));
    expect(screen.queryByRole("columnheader", { name: "Value" })).toBeNull();

    await openViewStep(user, "Sort");
    expect(sortMenu().getByRole("radio", { name: "Value" })).toBeTruthy();
  });

  it("presses the same direction a header press would", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange }}
      />,
    );
    await openViewStep(user, "Sort");
    await user.click(sortMenu().getByRole("radio", { name: "Name" }));
    expect(onChange).toHaveBeenCalledWith("name");

    await user.click(sortMenu().getByRole("radio", { name: "Value" }));
    expect(onChange).toHaveBeenLastCalledWith("-value");
  });

  it("flips the direction of the attribute already sorted, and says which way", async () => {
    const user = userEvent.setup();
    function Harness() {
      const [value, setValue] = useState("name");
      return (
        <ListTable
          rows={testRows(1)}
          columns={columns}
          rowKey={(row) => row.id}
          unit="rows"
          sort={{ value, onChange: setValue }}
        />
      );
    }
    render(<Harness />);
    await openViewStep(user, "Sort");
    const entry = sortMenu().getByRole("radio", { name: /^Name/ });
    expect(entry).toBeChecked();
    expect(entry.closest("label")?.textContent).toContain("ascending");

    await user.click(entry);
    expect(
      sortMenu().getByRole("radio", { name: /^Name/ }).closest("label")
        ?.textContent,
    ).toContain("descending");
  });

  // A sort also arrives from a saved view, a header or an address, so the row
  // names it without being opened.
  it("names the order in force on its row", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    const panel = within(await openView(user));
    expect(
      panel.getByRole("button", { name: "Sort, Default order" }),
    ).toBeInTheDocument();

    rerender(
      <LocaleProvider initial="en">
        <ListTable
          rows={testRows(1)}
          columns={columns}
          rowKey={(row) => row.id}
          unit="rows"
          sort={{ value: "-value", onChange: () => {} }}
        />
      </LocaleProvider>,
    );
    expect(
      panel.getByRole("button", {
        name: "Sort, Value, descending, changed",
      }),
    ).toBeInTheDocument();
  });

  // ONE order at a time, so the entries are RADIOS: a box is the shape of a set
  // a reader adds to, and five of them over five orderings promised a
  // combination this list cannot be in.
  it("marks the order in force without offering a set to build", async () => {
    const user = userEvent.setup();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "name", onChange: () => {} }}
      />,
    );
    await openViewStep(user, "Sort");
    const menu = sortMenu();

    expect(menu.getByRole("radio", { name: /^Name/ })).toBeChecked();
    expect(menu.getByRole("radio", { name: "Value" })).not.toBeChecked();
    expect(menu.queryAllByRole("checkbox")).toHaveLength(0);
  });

  it("offers the server's own order, which is a state a saved view can ask for", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "name", onChange }}
      />,
    );
    await openViewStep(user, "Sort");
    const fallback = sortMenu().getByRole("radio", {
      name: englishCopy["table.sortDefault"],
    });
    expect(fallback).not.toBeChecked();
    await user.click(fallback);
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("is not drawn for a list the server cannot order", async () => {
    const user = userEvent.setup();
    render(
      <ListTable
        rows={testRows(1)}
        columns={[{ key: "note", header: "Note", cell: () => "-" }]}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: "", onChange: () => {} }}
      />,
    );
    const panel = within(await openView(user));
    expect(panel.queryByRole("button", { name: /^Sort,/ })).toBeNull();
  });

  it("is not drawn without a sort control at all", async () => {
    const user = userEvent.setup();
    render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    const panel = within(await openView(user));
    expect(panel.queryByRole("button", { name: /^Sort,/ })).toBeNull();
  });
});

describe("filter chips", () => {
  const chips: readonly ListChip[] = [
    {
      key: "status",
      label: "Status",
      allLabel: "All statuses",
      options: [
        { value: "new", label: "New" },
        { value: "won", label: "Won" },
      ],
    },
  ];

  it("picking a chip option calls onChipChange with the value, and Delete filter clears it", async () => {
    const user = userEvent.setup();
    const onChipChange = vi.fn();
    const { rerender } = render(
      <ListTable
        rows={[]}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        chips={chips}
        onChipChange={onChipChange}
      />,
    );

    await openViewStep(user, "Filters");
    await user.click(screen.getByRole("button", { name: "Status" }));
    await user.click(screen.getByRole("radio", { name: "New" }));
    expect(onChipChange).toHaveBeenCalledWith("status", "new");

    rerender(
      <LocaleProvider initial="en">
        <ListTable
          rows={[]}
          columns={columns}
          rowKey={(row) => row.id}
          unit="rows"
          chips={chips}
          chosen={{ status: "new" }}
          onChipChange={onChipChange}
        />
      </LocaleProvider>,
    );
    await user.click(
      screen.getByRole("button", {
        name: "More actions for the Status filter",
      }),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["table.deleteFilter"] }),
    );
    expect(onChipChange).toHaveBeenCalledWith("status", "");
  });
});

describe("column widths", () => {
  /** The `<col>` width the table hands column `key`, as the caller reads it. */
  function widthOf(container: HTMLElement, index: number): string {
    const col = container.querySelectorAll(".lt-table col")[index];
    if (!(col instanceof HTMLTableColElement)) {
      throw new Error(`no col at index ${index}`);
    }
    return col.style.width;
  }

  // The defect this pins: the minimums used to be summed into the table's own
  // min-width and never applied to a column, so a column whose share came out
  // under its minimum took the share and cut its content off. jsdom reports a
  // zero-width body, which is the narrowest case there is — every column is
  // then at its floor, and its floor is what has to be on the element.
  it("never hands a column less than the minimum its kind declares", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    // identity, numeric, standard, standard — COLUMN_SIZES' own floors.
    expect(widthOf(container, 0)).toBe("180px");
    expect(widthOf(container, 1)).toBe("110px");
    expect(widthOf(container, 2)).toBe("120px");
    expect(widthOf(container, 3)).toBe("120px");
  });

  // A verbs column is sized by its buttons, so it takes its width outright
  // instead of a share: a fraction of a 654px settings column is not a width
  // "Produkt archivieren" fits in, and a half-drawn verb is an unusable one.
  it("gives a verbs column its own width, whatever the table's is", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={[
          ...columns,
          { key: "actions", header: "Actions", cell: () => "-", verbs: true },
        ]}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    expect(widthOf(container, 4)).toBe("320px");
    // And the columns beside it keep their own floors rather than being
    // squeezed to pay for it.
    expect(widthOf(container, 0)).toBe("180px");
    expect(widthOf(container, 1)).toBe("110px");
  });

  // The trailing column's divider is cleared by the stylesheet — there is no
  // edge there to grab, and a grip drawn against nothing is the fault this
  // pins. Every column BEFORE it keeps one.
  it("puts a grip on every column edge except the trailing one", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    const headers = container.querySelectorAll(".lt-table thead th");
    expect(headers).toHaveLength(columns.length);
    for (const [index, header] of headers.entries()) {
      expect(Boolean(header.querySelector(".lt-grip"))).toBe(
        index < columns.length - 1,
      );
    }
  });

  it("stops a dragged column at the minimum that keeps a cell's badge whole", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    const grip = container.querySelector(".lt-grip");
    if (!(grip instanceof HTMLElement)) {
      throw new Error("no resizable header rendered");
    }
    grip.setPointerCapture = () => undefined;
    grip.releasePointerCapture = () => undefined;
    fireEvent.pointerDown(grip, { clientX: 500, pointerId: 1 });
    fireEvent.pointerMove(grip, { clientX: 0, pointerId: 1 });
    const first = container.querySelector(".lt-table col");
    expect(first).toHaveStyle({ width: "96px" });
  });

  // A drag that highlighted the rows it passed over answered "did I grab the
  // right thing" with "no". The whole grid wears the gesture until it ends,
  // and a cancelled pointer ends it as surely as a released one — otherwise
  // the table stays dressed for a drag nothing is driving.
  it("dresses the grid for the drag and undresses it when the drag ends", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    const table = container.querySelector(".lt-table");
    const grip = container.querySelector(".lt-grip");
    if (!(table instanceof HTMLElement) || !(grip instanceof HTMLElement)) {
      throw new Error("no resizable header rendered");
    }
    // jsdom has no pointer capture, so the grip's own calls need a stand-in.
    grip.setPointerCapture = () => undefined;
    grip.releasePointerCapture = () => undefined;

    expect(table.className).not.toContain("is-resizing");
    fireEvent.pointerDown(grip, { clientX: 100, pointerId: 1 });
    expect(table.className).toContain("is-resizing");
    expect(grip.className).toContain("is-dragging");

    fireEvent.pointerCancel(grip, { pointerId: 1 });
    expect(table.className).not.toContain("is-resizing");
    expect(grip.className).not.toContain("is-dragging");
  });
});

describe("the frozen column's edge", () => {
  it("only casts a shadow once columns have scrolled under it", () => {
    const { container } = render(
      <ListTable
        rows={testRows(1)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
      />,
    );
    const scroller = container.querySelector(".lt-scroll");
    if (!(scroller instanceof HTMLElement)) {
      throw new Error("the table has no scrolling body");
    }
    expect(scroller.className).not.toContain("shifted");

    scroller.scrollLeft = 120;
    fireEvent.scroll(scroller);
    expect(scroller.className).toContain("shifted");

    scroller.scrollLeft = 0;
    fireEvent.scroll(scroller);
    expect(scroller.className).not.toContain("shifted");
  });
});
