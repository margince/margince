/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { TallyLine } from "./listhead";
import { ListTable } from "./listtable";
import { columns, render, testRows } from "./listtable.testkit";

afterEach(cleanup);

describe("the head's tally", () => {
  it("counts the set in its noun and names the order", () => {
    render(<TallyLine total={1530} unit="contacts" sortedBy="Name" />);
    expect(
      screen.getByText("1,530 contacts · sorted by Name"),
    ).toBeInTheDocument();
  });

  it("says one result rather than a plural noun for one row", () => {
    render(<TallyLine total={1} unit="contacts" />);
    expect(screen.getByText("1 result")).toBeInTheDocument();
  });

  it("calls a client's own count loaded, and names the part of the set", () => {
    render(<TallyLine total={25} unit="deals" more scope="Sales" />);
    expect(screen.getByText("25 loaded in Sales")).toBeInTheDocument();
  });

  it("states only the order over an empty list", () => {
    render(<TallyLine total={0} unit="deals" sortedBy="Value" />);
    expect(screen.getByText("Sorted by Value")).toBeInTheDocument();
  });
});

describe("the sort headers as one tab stop", () => {
  function table(sort = "value") {
    return (
      <ListTable
        rows={testRows(3)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        sort={{ value: sort, onChange: () => undefined }}
      />
    );
  }
  const header = (name: string) =>
    screen.getByRole("button", { name: `Sort by ${name}` });

  it("puts only the sorted column's header in the tab order", () => {
    render(table());
    expect(header("Value")).toHaveAttribute("tabindex", "0");
    expect(header("Name")).toHaveAttribute("tabindex", "-1");
  });

  it("moves between the headers with the arrow keys, Home and End", async () => {
    const user = userEvent.setup();
    render(table());
    header("Value").focus();
    await user.keyboard("{ArrowLeft}");
    expect(header("Name")).toHaveFocus();
    await user.keyboard("{End}");
    expect(header("Value")).toHaveFocus();
    await user.keyboard("{Home}");
    expect(header("Name")).toHaveFocus();
    expect(header("Name")).toHaveAttribute("tabindex", "0");
  });
});
