// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import {
  forgetListAddresses,
  neighbourRecord,
  rememberListAddress,
} from "../lib/listreturn";
import {
  setSingleKeyShortcutsOn,
  useShortcutDispatcher,
} from "../lib/shortcuts";
import { useRowFocus } from "./listgrid.rowfocus";
import { useRowSelection } from "./listselection";
import { ListTable } from "./listtable";
import { columns, type Row, render, testRows } from "./listtable.testkit";

afterEach(() => {
  cleanup();
  forgetListAddresses();
  act(() => setSingleKeyShortcutsOn(true));
});

function Listening() {
  useShortcutDispatcher();
  return <input aria-label="Search" />;
}

// Rows that open unless a test says otherwise: a row no key acts on takes no focus.
function Rows({
  rows = testRows(4),
  onRowClick = () => undefined,
  opens = true,
  selecting = false,
}: Readonly<{
  rows?: Row[];
  onRowClick?: (row: Row) => void;
  opens?: boolean;
  selecting?: boolean;
}>) {
  const chosen = useRowSelection({ rows, keyOf: (row) => row.id });
  return (
    <>
      <Listening />
      <ListTable<Row>
        rows={rows}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        onRowClick={opens ? onRowClick : undefined}
        rowHref={(row) => `#/deals/${row.id}`}
        selection={
          selecting
            ? {
                selected: chosen.selected,
                onChange: chosen.onChange,
                label: (row) => `Select ${row.name}`,
                bar: <span>{chosen.selected.size} chosen</span>,
              }
            : undefined
        }
      />
    </>
  );
}

const rowOf = (name: string) => {
  const row = screen.getByText(name).closest("tr");
  if (!row) {
    throw new Error(`no row holds ${name}`);
  }
  return row;
};

describe("a list's rows from the keyboard", () => {
  it("puts one row in the tab order, the first until another takes focus", async () => {
    const user = userEvent.setup();
    render(<Rows />);
    expect(rowOf("Row 01")).toHaveAttribute("tabindex", "0");
    expect(rowOf("Row 02")).toHaveAttribute("tabindex", "-1");

    act(() => rowOf("Row 03").focus());
    await user.keyboard("{ArrowDown}");

    expect(rowOf("Row 04")).toHaveFocus();
    expect(rowOf("Row 04")).toHaveAttribute("tabindex", "0");
    expect(rowOf("Row 01")).toHaveAttribute("tabindex", "-1");
  });

  it("moves with J and K, and stays put past either end", async () => {
    const user = userEvent.setup();
    render(<Rows />);
    act(() => rowOf("Row 01").focus());

    await user.keyboard("jj");
    expect(rowOf("Row 03")).toHaveFocus();
    await user.keyboard("kkk");
    expect(rowOf("Row 01")).toHaveFocus();
    await user.keyboard("{ArrowUp}");
    expect(rowOf("Row 01")).toHaveFocus();
  });

  it("brings focus to the list's row from anywhere on the page with J, never from a field", async () => {
    const user = userEvent.setup();
    render(<Rows />);

    await user.click(screen.getByRole("textbox", { name: "Search" }));
    await user.keyboard("j");
    expect(rowOf("Row 01")).not.toHaveFocus();

    const field = document.activeElement;
    act(() => {
      if (field instanceof HTMLElement) field.blur();
    });
    await user.keyboard("j");
    expect(rowOf("Row 01")).toHaveFocus();
  });

  it("opens the focused row with Enter", async () => {
    const user = userEvent.setup();
    const opened = vi.fn();
    render(<Rows onRowClick={opened} />);
    act(() => rowOf("Row 02").focus());

    await user.keyboard("{Enter}");

    expect(opened).toHaveBeenCalledExactlyOnceWith(testRows(4)[1]);
  });

  it("selects and clears the focused row with X where the list selects", async () => {
    const user = userEvent.setup();
    render(<Rows selecting />);
    act(() => rowOf("Row 02").focus());

    await user.keyboard("x");
    expect(
      screen.getByRole("checkbox", { name: "Select Row 02" }),
    ).toBeChecked();
    expect(screen.getByText("1 chosen")).toBeInTheDocument();

    await user.keyboard("x");
    expect(
      screen.getByRole("checkbox", { name: "Select Row 02" }),
    ).not.toBeChecked();
  });

  it("gives a list that only selects a tab stop, and ticks the focused row with X", async () => {
    const user = userEvent.setup();
    render(<Rows opens={false} selecting />);
    expect(rowOf("Row 01")).toHaveAttribute("tabindex", "0");
    act(() => rowOf("Row 01").focus());

    await user.keyboard("x");

    expect(
      screen.getByRole("checkbox", { name: "Select Row 01" }),
    ).toBeChecked();
  });

  it("does nothing with X where the list does not select", async () => {
    const user = userEvent.setup();
    render(<Rows />);
    act(() => rowOf("Row 02").focus());

    await user.keyboard("x");

    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
    expect(rowOf("Row 02")).toHaveFocus();
  });

  it("gives a list whose rows neither open nor tick no tab stop and no J target", async () => {
    const user = userEvent.setup();
    render(
      <>
        <Listening />
        <ListTable<Row>
          rows={testRows(2)}
          columns={columns}
          rowKey={(row) => row.id}
          unit="rows"
        />
      </>,
    );

    expect(rowOf("Row 01")).not.toHaveAttribute("tabindex");
    expect(rowOf("Row 02")).not.toHaveAttribute("tabindex");
    await user.keyboard("j");
    expect(document.body).toHaveFocus();
  });

  it("leaves J, K and X alone while single-key shortcuts are off, and keeps the arrows", async () => {
    const user = userEvent.setup();
    act(() => setSingleKeyShortcutsOn(false));
    render(<Rows selecting />);
    act(() => rowOf("Row 01").focus());

    await user.keyboard("jx");
    expect(rowOf("Row 01")).toHaveFocus();
    expect(screen.queryByText("1 chosen")).not.toBeInTheDocument();

    await user.keyboard("{ArrowDown}");
    expect(rowOf("Row 02")).toHaveFocus();
  });

  it("leaves a control inside the row its own keys", async () => {
    const user = userEvent.setup();
    render(<Rows selecting />);
    const box = screen.getByRole("checkbox", { name: "Select Row 01" });
    act(() => box.focus());

    await user.keyboard("{ArrowDown}");

    expect(box).toHaveFocus();
  });

  it("keeps the focused row's place while the rows refresh, and falls back to the first once it leaves", async () => {
    const user = userEvent.setup();
    const all = testRows(4);
    const picked = (...places: number[]) =>
      places.flatMap((at) => all.slice(at, at + 1));
    const view = rtlRender(<Rows rows={all} />, {
      wrapper: ({ children }: { children: ReactNode }) => (
        <LocaleProvider initial="en">{children}</LocaleProvider>
      ),
    });
    act(() => rowOf("Row 03").focus());
    await user.keyboard("{ArrowUp}");

    view.rerender(<Rows rows={picked(3, 1, 0)} />);
    expect(rowOf("Row 02")).toHaveAttribute("tabindex", "0");

    view.rerender(<Rows rows={picked(0, 3)} />);
    expect(rowOf("Row 01")).toHaveAttribute("tabindex", "0");
  });

  it("notes the order it drew, for a record opened from it", () => {
    globalThis.location.hash = "#/deals";
    rememberListAddress(globalThis.location.hash);
    render(<Rows />);
    rememberListAddress("#/deals/r2");

    expect(neighbourRecord({ screen: "deals", id: "r2" }, 1)).toEqual({
      screen: "deals",
      id: "r3",
    });
  });
});

type Message = Readonly<{ id: string; subject: string }>;

const days: readonly (readonly Message[])[] = [
  [
    { id: "m1", subject: "Monday call" },
    { id: "m2", subject: "Monday recap" },
  ],
  [{ id: "m3", subject: "Tuesday offer" }],
];

// One list per day, each closed by a sizer that is no row, as a grouped page draws them.
function GroupedRows() {
  const focus = useRowFocus<Message, HTMLLIElement>({
    rows: days.flat(),
    rowKey: (message) => message.id,
    onOpen: () => undefined,
    fromPage: true,
  });
  return (
    <>
      <Listening />
      <ol>
        {days.map((day) => (
          <li key={day[0].id}>
            <ul>
              {day.map((message) => (
                <li key={message.id} {...focus(message)}>
                  {message.subject}
                </li>
              ))}
              <li aria-hidden inert data-testid="sizer">
                sizer
              </li>
            </ul>
          </li>
        ))}
      </ol>
    </>
  );
}

const itemOf = (subject: string) => {
  const item = screen.getByText(subject);
  if (item.tagName !== "LI") {
    throw new Error(`${subject} is not a row`);
  }
  return item;
};

describe("rows grouped in lists, from the keyboard", () => {
  it("steps from the last row of one group to the first of the next and back", async () => {
    const user = userEvent.setup();
    render(<GroupedRows />);
    const sizers = screen.getAllByTestId("sizer");
    const sizerFocused = vi.fn();
    for (const sizer of sizers) sizer.addEventListener("focus", sizerFocused);
    act(() => itemOf("Monday recap").focus());

    await user.keyboard("j");
    expect(itemOf("Tuesday offer")).toHaveFocus();
    expect(itemOf("Tuesday offer")).toHaveAttribute("tabindex", "0");

    await user.keyboard("k");
    expect(itemOf("Monday recap")).toHaveFocus();
    await user.keyboard("{ArrowDown}{ArrowUp}{ArrowUp}");
    expect(itemOf("Monday call")).toHaveFocus();
    expect(sizerFocused).not.toHaveBeenCalled();
    for (const sizer of sizers) expect(sizer).not.toHaveAttribute("tabindex");
  });

  it("spends the arrows at either end and stays put", async () => {
    const user = userEvent.setup();
    render(<GroupedRows />);
    act(() => itemOf("Monday call").focus());

    expect(fireEvent.keyDown(itemOf("Monday call"), { key: "ArrowUp" })).toBe(
      false,
    );
    expect(itemOf("Monday call")).toHaveFocus();

    act(() => itemOf("Tuesday offer").focus());
    expect(
      fireEvent.keyDown(itemOf("Tuesday offer"), { key: "ArrowDown" }),
    ).toBe(false);
    await user.keyboard("j");
    expect(itemOf("Tuesday offer")).toHaveFocus();
  });

  it("leaves J and K to a field on the page", async () => {
    const user = userEvent.setup();
    render(<GroupedRows />);
    const field = screen.getByRole("textbox", { name: "Search" });

    await user.click(field);
    await user.keyboard("jk");

    expect(field).toHaveFocus();
    expect(field).toHaveValue("jk");
  });

  it("brings focus to the first row with J from the page", async () => {
    const user = userEvent.setup();
    render(<GroupedRows />);

    await user.keyboard("j");

    expect(itemOf("Monday call")).toHaveFocus();
  });
});
