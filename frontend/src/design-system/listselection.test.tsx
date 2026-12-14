/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { viewMenuName } from "../testing/listview.names";
import { useRowSelection } from "./listselection";
import { ListTable } from "./listtable";
import { columns, type Row, render, testRows } from "./listtable.testkit";

afterEach(cleanup);

const selectPage = en["bulk.selectPage"];
const selectAll = en["bulk.selectAll"];
const clearSelection = en["bulk.clearSelection"];
const selectingOf = (count: number, total: number) =>
  en["bulk.selectingOf_other"]
    .replace("{count}", String(count))
    .replace("{total}", String(total));

// A list whose server holds `total` rows and answers `perRead` at a time.
// It hands the table its rows and next-page call as a cursor-paged screen does.
function PagedList({
  total,
  perRead,
  limit,
  selectable,
  body,
  onRowClick,
  counted = false,
  reported,
  inFlight,
  searched = false,
}: Readonly<{
  total: number;
  perRead: number;
  limit?: number;
  selectable?: (row: Row) => boolean;
  body?: ReactNode;
  onRowClick?: (row: Row) => void;
  /** The server says how many rows match, as a record list's first read does. */
  counted?: boolean;
  /** A count the server reported that no longer matches the rows it holds. */
  reported?: number;
  /** Holds each read until the test lets it land, as a network does. */
  inFlight?: (() => void)[];
  /** The list has a search box, which the bulk bar stands in for. */
  searched?: boolean;
}>) {
  const all = testRows(total);
  const [held, setHeld] = useState(perRead);
  const [narrowed, setNarrowed] = useState(false);
  const rows = narrowed ? all.slice(0, 3) : all.slice(0, held);
  const chosen = useRowSelection({ rows, keyOf: (row) => row.id, limit });
  const land = () => setHeld((now) => Math.min(total, now + perRead));
  return (
    <ListTable<Row>
      rows={rows}
      columns={columns}
      rowKey={(row) => row.id}
      unit="rows"
      hasMore={held < total}
      total={reported ?? (counted ? total : undefined)}
      onLoadMore={() => (inFlight ? inFlight.push(land) : land())}
      body={body}
      onRowClick={onRowClick}
      search={
        searched
          ? { value: "", answered: "", onChange: () => undefined }
          : undefined
      }
      action={
        <button type="button" onClick={() => setNarrowed(!narrowed)}>
          Narrow
        </button>
      }
      selection={{
        selected: chosen.selected,
        limit: chosen.limit,
        selectable,
        onChange: chosen.onChange,
        label: (row) => `Select ${row.name}`,
        bar: (
          <>
            <span>{chosen.selected.size} chosen</span>
            <button type="button" onClick={chosen.clear}>
              Archive
            </button>
          </>
        ),
      }}
    />
  );
}

describe("selecting every row of a list", () => {
  it("ticks and unticks the rendered page from the header box", async () => {
    const user = userEvent.setup();
    render(<PagedList total={60} perRead={60} />);
    const box = screen.getByRole("checkbox", { name: selectPage });
    expect(box).not.toBeChecked();

    await user.click(box);
    expect(screen.getByText("25 chosen")).toBeInTheDocument();
    expect(box).toBeChecked();

    await user.click(box);
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
  });

  it("shows the header box as mixed while only some of the page is ticked", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 03" }));
    const box = screen.getByRole("checkbox", { name: selectPage });
    expect(box).not.toBeChecked();
    expect(box).toHaveProperty("indeterminate", true);
  });

  it("reads the next pages until it holds every matching row, then ticks them all", async () => {
    const user = userEvent.setup();
    render(<PagedList total={130} perRead={50} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(await screen.findByText("130 chosen")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: selectAll }),
    ).not.toBeInTheDocument();
  });

  it("stops at the limit and says why the rest are not selected", async () => {
    const user = userEvent.setup();
    render(<PagedList total={400} perRead={100} limit={150} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(await screen.findByText("150 chosen")).toBeInTheDocument();
    expect(
      screen.getByText(
        en["bulk.selectionLimit_other"].replaceAll("{count}", "150"),
      ),
    ).toBeInTheDocument();
  });

  it("says how many rows Select all has read, of how many, while it reads", async () => {
    const user = userEvent.setup();
    const inFlight: (() => void)[] = [];
    render(
      <PagedList
        total={1000}
        perRead={50}
        limit={500}
        counted
        inFlight={inFlight}
      />,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(screen.getByText(selectingOf(50, 500))).toBeInTheDocument();
    expect(screen.getByText("1 chosen")).toBeInTheDocument();

    act(() => inFlight.shift()?.());
    expect(await screen.findByText(selectingOf(100, 500))).toBeInTheDocument();
  });

  it("counts toward the server's total when fewer rows match than the limit", async () => {
    const user = userEvent.setup();
    render(
      <PagedList total={130} perRead={50} limit={500} counted inFlight={[]} />,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(screen.getByText(selectingOf(50, 130))).toBeInTheDocument();
  });

  // Rows added since the count was read leave the walk past it.
  it("names no target once the walk holds more rows than the server counted", async () => {
    const user = userEvent.setup();
    const inFlight: (() => void)[] = [];
    render(
      <PagedList
        total={130}
        perRead={50}
        limit={500}
        reported={60}
        inFlight={inFlight}
      />,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(screen.getByText(selectingOf(50, 60))).toBeInTheDocument();

    act(() => inFlight.shift()?.());
    expect(
      await screen.findByText(
        en["bulk.selecting_other"].replace("{count}", "100"),
      ),
    ).toBeInTheDocument();
  });

  // The limit alone is no target: a list of 130 never reaches 500.
  it("names no target while the server sends no total", async () => {
    const user = userEvent.setup();
    render(<PagedList total={130} perRead={50} limit={500} inFlight={[]} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(
      screen.getByText(en["bulk.selecting_other"].replace("{count}", "50")),
    ).toBeInTheDocument();
  });

  // The total counts rows the verbs cannot act on, so it is no end to walk to.
  it("names no target while some matching rows cannot be selected", async () => {
    const user = userEvent.setup();
    render(
      <PagedList
        total={1000}
        perRead={50}
        limit={500}
        counted
        inFlight={[]}
        selectable={(row) => row.value % 2 === 0}
      />,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 02" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(
      screen.getByText(en["bulk.selecting_other"].replace("{count}", "25")),
    ).toBeInTheDocument();
  });

  it("drops the progress line once the rows are ticked", async () => {
    const user = userEvent.setup();
    render(<PagedList total={130} perRead={50} limit={500} counted />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(await screen.findByText("130 chosen")).toBeInTheDocument();
    expect(screen.queryByText(/Selecting/)).not.toBeInTheDocument();
  });

  it("leaves the rows the verbs cannot act on out of Select all", async () => {
    const user = userEvent.setup();
    render(
      <PagedList
        total={30}
        perRead={30}
        selectable={(row) => row.value % 2 === 0}
      />,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 02" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    expect(await screen.findByText("15 chosen")).toBeInTheDocument();
  });

  it("clears every selected row, on this page and the others", async () => {
    const user = userEvent.setup();
    render(<PagedList total={60} perRead={60} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: selectAll }));
    await screen.findByText("60 chosen");
    await user.click(screen.getByRole("button", { name: clearSelection }));
    await waitFor(() =>
      expect(screen.queryByText(/chosen/)).not.toBeInTheDocument(),
    );
  });

  it("stands in the toolbar's row while a row is ticked, and Escape clears it", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} />);
    const view = { name: viewMenuName() };
    expect(screen.getByRole("button", view)).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await screen.findByText("1 chosen");
    expect(screen.queryByRole("button", view)).toBeNull();

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByText(/chosen/)).not.toBeInTheDocument(),
    );
    expect(screen.getByRole("button", view)).toBeInTheDocument();
  });

  it("hands focus to the search when ✕ takes the bar away", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} searched />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: clearSelection }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("searchbox", { name: "Search" }),
      ),
    );
  });

  it("hands focus to the search when a verb empties the selection", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} searched />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: "Archive" }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("searchbox", { name: "Search" }),
      ),
    );
  });

  it("hands focus to View when a list with no search loses its bar", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("button", { name: clearSelection }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: viewMenuName() }),
      ),
    );
  });

  it("keeps the selection when Escape is pressed outside the list", async () => {
    const user = userEvent.setup();
    render(
      <>
        <PagedList total={10} perRead={10} />
        <button type="button">Elsewhere</button>
      </>,
    );
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    screen.getByRole("button", { name: "Elsewhere" }).focus();
    await user.keyboard("{Escape}");
    expect(screen.getByText("1 chosen")).toBeInTheDocument();
  });

  it("adds no row past the limit by hand, and still lets one be unticked", async () => {
    const user = userEvent.setup();
    render(<PagedList total={5} perRead={5} limit={2} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Row 02" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Row 03" }));
    expect(screen.getByText("2 chosen")).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Select Row 03" }),
    ).not.toBeChecked();

    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Row 03" }));
    expect(screen.getByText("2 chosen")).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Select Row 03" }),
    ).toBeChecked();
  });

  it("drops a selection the list stopped holding, and does not bring it back", async () => {
    const user = userEvent.setup();
    render(<PagedList total={10} perRead={10} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 05" }));
    expect(screen.getByText("1 chosen")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Narrow" }));
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Narrow" }));
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Select Row 05" }),
    ).not.toBeChecked();
  });

  it("draws no bulk bar while another body stands in for the grid", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<PagedList total={10} perRead={10} />);
    await user.click(screen.getByRole("checkbox", { name: "Select Row 01" }));
    expect(screen.getByText("1 chosen")).toBeInTheDocument();
    rerender(<PagedList total={10} perRead={10} body={<p>Board</p>} />);
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
  });
});

// On touch the press target around the box is its label (listtable.css), so a
// press there must select the row and never open it.
it("selects the row on a press beside the box, and does not open it", async () => {
  const user = userEvent.setup();
  const onRowClick = vi.fn();
  render(<PagedList total={3} perRead={3} onRowClick={onRowClick} />);
  const box = screen.getByRole("checkbox", { name: "Select Row 02" });
  const target = box.closest("label.lt-select");
  if (target === null) throw new Error("the box sits in no .lt-select label");
  await user.click(target);
  expect(box).toBeChecked();
  expect(screen.getByText("1 chosen")).toBeInTheDocument();
  expect(onRowClick).not.toHaveBeenCalled();
});
