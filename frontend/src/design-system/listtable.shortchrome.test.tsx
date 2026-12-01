/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { type ListColumn, ListTable } from "./listtable";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function render(ui: ReactNode) {
  return rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);
}

type Row = { id: string; name: string };

function testRows(count: number): Row[] {
  return Array.from({ length: count }, (_, index) => ({
    id: `r${index + 1}`,
    name: `Row ${index + 1}`,
  }));
}

const columns: readonly ListColumn<Row>[] = [
  { key: "name", header: "Name", cell: (row) => row.name, fixed: true },
];

function Short({
  rows,
  search = "",
  archivable = true,
  showingArchived = false,
  pending = false,
  problem,
}: Readonly<{
  rows: Row[];
  search?: string;
  archivable?: boolean;
  showingArchived?: boolean;
  pending?: boolean;
  problem?: string;
}>) {
  return (
    <ListTable
      rows={rows}
      columns={columns}
      rowKey={(row) => row.id}
      unit="rows"
      hideShortChrome
      pending={pending}
      problem={problem}
      search={{ value: search, answered: search, onChange: () => undefined }}
      archived={
        archivable
          ? { checked: showingArchived, onChange: () => undefined }
          : undefined
      }
    />
  );
}

describe("a short list that hides its chrome", () => {
  it("draws its rows without a count, dials or pager", () => {
    render(<Short rows={testRows(3)} />);
    expect(screen.getByText("Row 3")).toBeTruthy();
    expect(screen.queryByText(/1-3 of 3/)).toBeNull();
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Pages" })).toBeNull();
    expect(
      screen.queryByRole("combobox", {
        name: englishCopy["table.rowsPerPage"],
      }),
    ).toBeNull();
    expect(screen.queryByText(/sorted by/)).toBeNull();
  });

  // The rows in hand never include archived ones, so a list of only archived
  // records would read as empty with no way in.
  it("keeps the archived switch while it hides the other dials", () => {
    render(<Short rows={[]} />);
    expect(
      screen
        .getByRole("button", { name: englishCopy["list.showArchived"] })
        .getAttribute("aria-pressed"),
    ).toBe("false");
    expect(screen.queryByRole("searchbox")).toBeNull();
  });

  it("draws no switch for a list that offers no archiving", () => {
    render(<Short rows={testRows(3)} archivable={false} />);
    expect(
      screen.queryByRole("button", { name: englishCopy["list.showArchived"] }),
    ).toBeNull();
  });

  it("says it is empty in one line, with no table of headings", () => {
    render(<Short rows={[]} />);
    expect(screen.getByText("No rows yet.")).toBeTruthy();
    expect(screen.queryByRole("columnheader")).toBeNull();
  });

  // Hiding the search box a reader typed into would strand them in the result.
  it("keeps every dial once something narrows it", () => {
    render(<Short rows={[]} search="acme" />);
    expect(screen.getByRole("searchbox")).toBeTruthy();
    expect(screen.getByText(/No rows match these filters/)).toBeTruthy();
  });

  it("keeps every dial while it shows archived rows too", () => {
    render(<Short rows={testRows(3)} showingArchived />);
    expect(screen.getByRole("searchbox")).toBeTruthy();
    expect(document.querySelector(".lt-count")).toHaveTextContent("1-3 of 3");
  });

  // Not yet known to be short: the rows that arrive may run past one page.
  it("draws no empty line while its rows load", () => {
    render(<Short rows={[]} pending />);
    expect(screen.queryByText("No rows yet.")).toBeNull();
    expect(screen.getByRole("searchbox")).toBeTruthy();
  });

  it("states a failed read instead of an empty line", () => {
    render(<Short rows={[]} problem="The rows could not be read." />);
    expect(screen.getByText("The rows could not be read.")).toBeTruthy();
    expect(screen.queryByText("No rows yet.")).toBeNull();
  });

  // The grid mounts only once rows replace the empty line. Its frozen column
  // must still cast a shadow its own width.
  it("measures the frozen edge of a grid that mounts after its empty line", () => {
    const box = Element.prototype.getBoundingClientRect;
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
      function (this: Element) {
        return this.matches("thead .lt-identity")
          ? new DOMRect(0, 0, 180, 40)
          : box.call(this);
      },
    );
    const { container, rerender } = render(<Short rows={[]} />);
    expect(container.querySelector(".lt-freeze")).toBeNull();

    rerender(
      <LocaleProvider initial="en">
        <Short rows={testRows(3)} />
      </LocaleProvider>,
    );

    const edge = container.querySelector<HTMLElement>(".lt-freeze");
    expect(edge?.style.getPropertyValue("--lt-freeze")).toBe("180px");
  });

  it("keeps every dial past the smallest page size", () => {
    render(<Short rows={testRows(40)} />);
    expect(screen.getByRole("searchbox")).toBeTruthy();
    expect(screen.getByRole("navigation", { name: "Pages" })).toBeTruthy();
    expect(
      screen.getByRole("combobox", { name: englishCopy["table.rowsPerPage"] }),
    ).toBeTruthy();
    expect(document.querySelector(".lt-count")).toHaveTextContent("1-25 of 40");
  });

  it("keeps the header verb reachable under the narrow width, with no sort line", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: /max-width:\s*1100px/.test(query),
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }));
    render(
      <ListTable
        title="Companies"
        rows={testRows(3)}
        columns={columns}
        rowKey={(row) => row.id}
        unit="rows"
        hideShortChrome
        action={<button type="button">New company</button>}
      />,
    );

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["list.headActions"],
      }),
    );

    expect(
      await screen.findByRole("button", { name: "New company" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/sorted by/)).toBeNull();
  });
});
