/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { TallyLine } from "./listhead";
import { ListTable } from "./listtable";
import { orderOf } from "./listtable.query";
import { columns, render, testRows } from "./listtable.testkit";

afterEach(cleanup);

describe("the head's tally", () => {
  it("counts the set in its noun and names the order", () => {
    render(
      <TallyLine total={1530} unit="contacts" order={{ column: "Name" }} />,
    );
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

  it("names an order in words where no column names it", () => {
    render(<TallyLine total={18} unit="leads" order={{ words: "by queue" }} />);
    expect(screen.getByText("18 leads · by queue")).toBeInTheDocument();
  });

  it("states only the order over an empty list", () => {
    render(<TallyLine total={0} unit="deals" order={{ column: "Value" }} />);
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

type OrderRow = Readonly<{ name: string; touched: string | null }>;

// Fixture words, so the order is read from the columns and dials given here.
const BY_AGE = { asc: "made first", desc: "made last" };
const QUEUE = "by queue";
const TIES = "by arrival";
const TOUCHED = "Touched";

const orderColumns = [
  { header: "Name", sort: "name", cell: (row: OrderRow) => row.name },
  {
    header: TOUCHED,
    sort: "last_activity_at",
    cell: (row: OrderRow) => row.touched,
  },
  {
    header: "Made",
    sort: "created_at",
    cell: () => "1 Mar",
    sortWords: BY_AGE,
  },
];
const sort = (
  value: string,
  words: { unsorted?: string; ties?: string } = {},
) => ({
  value,
  onChange: () => undefined,
  ...words,
});
const touched: OrderRow = { name: "Acme", touched: "2 Mar" };
const untouched: OrderRow = { name: "Acme", touched: null };

describe("the order a count line names", () => {
  it("names the sorted column", () => {
    expect(orderOf(orderColumns, sort("-name"), touched)).toEqual({
      column: "Name",
    });
  });

  it("says a column's order in its own words, each way", () => {
    expect(orderOf(orderColumns, sort("-created_at"), touched)).toEqual({
      words: BY_AGE.desc,
    });
    expect(orderOf(orderColumns, sort("created_at"), touched)).toEqual({
      words: BY_AGE.asc,
    });
  });

  it("names the server's own order while no sort is chosen", () => {
    expect(
      orderOf(orderColumns, sort("", { unsorted: QUEUE }), touched),
    ).toEqual({ words: QUEUE });
    expect(orderOf(orderColumns, sort(""), touched)).toBeUndefined();
  });

  it("names nothing for a sort no column declares", () => {
    expect(
      orderOf(orderColumns, sort("-score", { unsorted: QUEUE }), touched),
    ).toBeUndefined();
  });

  it("names the order among ties once the first row has no sorted value", () => {
    const ties = sort("-last_activity_at", { ties: TIES });
    expect(orderOf(orderColumns, ties, untouched)).toEqual({
      words: TIES,
    });
    expect(orderOf(orderColumns, ties, touched)).toEqual({
      column: TOUCHED,
    });
    expect(orderOf(orderColumns, sort("-last_activity_at"), untouched)).toEqual(
      {
        column: TOUCHED,
      },
    );
  });

  it("names the column when the first row's cell is blank but its value sorts", () => {
    type Scored = Readonly<{ score: number }>;
    const scored = [
      {
        header: "Score",
        sort: "score",
        numeric: true,
        cell: (row: Scored) => (row.score === 0 ? null : row.score),
        sortValue: (row: Scored) => row.score,
      },
    ];
    const ties = sort("score", { ties: TIES });
    expect(orderOf(scored, ties, { score: 0 })).toEqual({ column: "Score" });
  });

  it("names the column over a list with no rows yet", () => {
    const ties = sort("-last_activity_at", { ties: TIES });
    expect(orderOf(orderColumns, ties, undefined)).toEqual({
      column: TOUCHED,
    });
  });
});
