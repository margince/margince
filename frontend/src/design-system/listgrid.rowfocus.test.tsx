// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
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
