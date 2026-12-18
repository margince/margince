/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render as renderNode, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { isValidElement } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { AbsentCell } from "../design-system/listtable";
import { LocaleProvider, type Translator, translate, useT } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { emptyPage, type Row, render } from "../testing/listquery.testkit";
import { meFixture } from "../testing/mefixture";
import {
  type ListQuery,
  type ListState,
  ListTable,
  useListQuery,
} from "./listquery";
import {
  createdColumn,
  EmptyCreateLink,
  lastActivityCell,
  mineEmptyLine,
  ownerColumn,
  ownerColumnUnlessOneOwner,
  sharedEmptyLine,
  sharedWithMeView,
  signalColumn,
  standardViews,
} from "./recordlist";

const here = dirname(fileURLToPath(import.meta.url));
const t: Translator = (key, params) => translate("en", key, params);

// The record lists that share the Owner/Created columns and the standard
// views. A fourth owner-scoped list joins this array, not the copy-paste.
const RECORD_LISTS = [
  "features/contacts/contacts.tsx",
  "features/companies/companies.list.tsx",
  "features/leads/leads.list.tsx",
];

describe("one record list, three record types", () => {
  it("every record list takes Owner and Created from recordlist.tsx, never its own copy", () => {
    // Three lists carried three copies of the Owner column, and a fix on two
    // of them missed the third. A screen that spells its own
    // `key: "owner"` reintroduces exactly that.
    for (const file of RECORD_LISTS) {
      const source = readFileSync(join(here, "..", file), "utf8");
      expect(source, `${file} imports the shared columns`).toMatch(
        /from "[./a-z]*\/recordlist"/,
      );
      expect(source, `${file} defines its own owner column`).not.toMatch(
        /key:\s*"owner"/,
      );
      expect(source, `${file} defines its own created column`).not.toMatch(
        /key:\s*"created"/,
      );
      expect(source, `${file} spells its own Mine view`).not.toMatch(
        /label:\s*"list\.viewMine"/,
      );
    }
  });

  it("the standard views are All, and Mine only for a signed-in reader", () => {
    expect(ownerColumn(t).sort).toBe("owner_id");
    // The zone is what the column RENDERS its dates in; this line asserts what
    // it SORTS on, which the zone cannot change. Any zone the column would
    // accept states the same claim.
    expect(createdColumn(t, "en", "Europe/Berlin").sort).toBe("created_at");
    expect(standardViews(undefined).map((v) => v.label)).toEqual([
      "list.viewAll",
    ]);
    expect(standardViews("u-1").map((v) => v.label)).toEqual([
      "list.viewAll",
      "list.viewMine",
    ]);
    expect(standardViews("u-1")[1]?.filters).toEqual({ owner_id: "u-1" });
    expect(
      standardViews("u-1", { sort: "", mineFirst: true }).map((view) => ({
        label: view.label,
        sort: view.sort,
      })),
    ).toEqual([
      { label: "list.viewMine", sort: "" },
      { label: "list.viewAll", sort: "" },
    ]);
  });
});

describe("an empty date cell", () => {
  // Nothing of its own, so the table draws the one mark every empty cell
  // takes and a phone row leaves it out.
  it("leaves a row with no last activity and no created date to the table", () => {
    const row = { last_activity_at: null };
    const created = createdColumn<typeof row>(t, "en", "UTC");
    expect(lastActivityCell<typeof row>("en", "UTC")(row)).toBeNull();
    expect(created.cell(row)).toBeNull();
  });
});

describe("the Shared with me view", () => {
  it("narrows by the reader's grants and names no owner", () => {
    expect(sharedWithMeView().filters).toEqual({ shared_with_me: "true" });
  });
});

const listOn = (query: Partial<ListQuery>): ListState<{ id: string }> => ({
  rows: [],
  query: {
    q: "",
    sort: "",
    includeArchived: false,
    perPage: 25,
    filters: {},
    ...query,
  },
  setQuery: () => {},
  isPending: false,
  isError: false,
  error: null,
  refetch: () => {},
  hasMore: false,
  loadMore: () => {},
  loadingMore: false,
});

describe("the Mine empty note", () => {
  const note = (query: Partial<ListQuery>) =>
    mineEmptyLine({
      t,
      state: listOn(query),
      viewerId: "u-1",
      unit: "unit.deals",
    });

  it("names ownership when Mine is the only narrowing", () => {
    expect(note({ filters: { owner_id: "u-1" } })).toBeDefined();
  });

  it("leaves a search or another filter to the table's own line", () => {
    expect(note({ q: "acme", filters: { owner_id: "u-1" } })).toBeUndefined();
    expect(
      note({ filters: { owner_id: "u-1", stage_id: "s-1" } }),
    ).toBeUndefined();
  });
});

describe("the Owner column", () => {
  const keys = (query: Partial<ListQuery>, viewer: string | undefined) =>
    ownerColumnUnlessOneOwner(t, listOn(query), viewer).map(
      (column) => column.key,
    );

  it("is left out while the list holds only the reader's own rows", () => {
    expect(keys({ filters: { owner_id: "u-1" } }, "u-1")).toEqual([]);
  });

  it("is left out on the unassigned queue, where no row has an owner", () => {
    expect(keys({ filters: { unassigned: "true" } }, "u-1")).toEqual([]);
  });

  it("stays on every other list, and before the reader is known", () => {
    expect(keys({}, "u-1")).toEqual(["owner"]);
    expect(keys({ filters: { owner_id: "u-2" } }, "u-1")).toEqual(["owner"]);
    expect(keys({ filters: { owner_id: "u-1" } }, undefined)).toEqual([
      "owner",
    ]);
  });
});

describe("the Signal column", () => {
  type Facts = { id: string; quiet: boolean; last_activity_at?: string | null };
  const column = signalColumn<Facts>(
    t,
    "Europe/Berlin",
    (row) => (row.quiet ? { kind: "neverTouched" } : null),
    { key: "lastActivity" },
  );

  it("keeps the key and sort of the column it replaced, under its own header", () => {
    expect(column).toMatchObject({
      key: "lastActivity",
      sort: "last_activity_at",
      header: "Signal",
      holds: "signal",
    });
  });

  it("orders by the last touch, whatever signal the row shows", () => {
    expect(
      column.sortValue?.({ id: "r1", quiet: false, last_activity_at: null }),
    ).toBeNull();
    expect(
      column.sortValue?.({
        id: "r1",
        quiet: true,
        last_activity_at: "2026-03-02",
      }),
    ).toBe("2026-03-02");
  });

  it("draws what the row's decider says", () => {
    renderNode(
      <LocaleProvider initial="en">
        {column.cell({ id: "r-1", quiet: true })}
      </LocaleProvider>,
    );
    expect(
      screen.getByText(englishCopy["list.signal.neverTouched"]),
    ).toBeTruthy();
  });

  it("returns the dash bare when there is nothing to say, so a phone row can drop it", () => {
    const cell = column.cell({ id: "r-1", quiet: false });
    expect(isValidElement(cell) && cell.type === AbsentCell).toBe(true);
  });
});

// Wired the way the contacts screen wires its tabs.
function ContactsList() {
  const t = useT();
  const state = useListQuery<Row>({
    key: "recordlist-empty-views",
    initialSort: "-created_at",
    fetchPage: async () => emptyPage(),
  });
  return (
    <ListTable
      title="Contacts"
      state={state}
      unit="unit.contacts"
      columns={[{ key: "name", header: "Name", cell: (row: Row) => row.name }]}
      rowKey={(row) => row.id}
      views={[...standardViews("u-1"), sharedWithMeView()]}
      emptyLine={
        mineEmptyLine({ t, state, viewerId: "u-1", unit: "unit.contacts" }) ??
        sharedEmptyLine({ t, state, unit: "unit.contacts" })
      }
    />
  );
}

describe("an empty list narrowed by its view alone", () => {
  afterEach(() => {
    cleanup();
    window.location.hash = "";
  });

  it("says only the Shared with me sentence, with Show all as its one way out", async () => {
    window.location.hash = "#/contacts?shared_with_me=true";
    render(<ContactsList />);
    expect(
      await screen.findByText("No contacts shared with you."),
    ).toBeVisible();
    expect(screen.queryByText(/match these filters/)).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["table.clearFilters"] }),
    ).toBeNull();
    expect(screen.getAllByRole("button", { name: "Show all" })).toHaveLength(1);
  });

  it("says only the Mine sentence, with Show all as its one way out", async () => {
    window.location.hash = "#/contacts?owner_id=u-1";
    render(<ContactsList />);
    expect(await screen.findByText("No contacts owned by you.")).toBeVisible();
    expect(screen.queryByText(/match these filters/)).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["table.clearFilters"] }),
    ).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Show all" }));
    expect(screen.getByRole("heading", { name: "Contacts" })).toHaveFocus();
  });

  it("gives a search typed over the view the filters sentence and Clear filters", async () => {
    window.location.hash = "#/contacts?shared_with_me=true&q=zzz";
    render(<ContactsList />);
    expect(
      await screen.findByRole("button", {
        name: englishCopy["table.clearFilters"],
      }),
    ).toBeVisible();
    expect(screen.getByText("No contacts match these filters.")).toBeVisible();
    expect(screen.queryByText("No contacts shared with you.")).toBeNull();
    expect(screen.queryByRole("button", { name: "Show all" })).toBeNull();
  });

  it("reaches Show all by Tab", async () => {
    window.location.hash = "#/contacts?shared_with_me=true";
    render(<ContactsList />);
    const showAll = await screen.findByRole("button", { name: "Show all" });
    const user = userEvent.setup();
    for (
      let press = 0;
      press < 30 && document.activeElement !== showAll;
      press++
    ) {
      await user.tab();
    }
    expect(showAll).toHaveFocus();
  });
});

describe("the empty list's create link", () => {
  function renderLink(grants: readonly ("read" | "create")[]) {
    const client = new QueryClient();
    client.setQueryData(
      ["me"],
      meFixture({ rowScope: "all", allow: { deal: grants } }),
    );
    renderNode(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <EmptyCreateLink
            screen="deals"
            requires={{ object: "deal", action: "create" }}
            label="New deal"
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }

  afterEach(() => {
    window.location.hash = "";
  });

  it("opens the form over the list's own dials, the pipeline on screen included", () => {
    window.location.hash = "#/deals?pipeline_id=pl-2&view=board&ask=1";
    renderLink(["read", "create"]);
    expect(
      screen.getByRole("link", { name: "New deal" }).getAttribute("href"),
    ).toBe("/#/deals/new?pipeline_id=pl-2&view=board");
  });

  it("draws nothing for a role that may not create one", () => {
    window.location.hash = "#/deals?pipeline_id=pl-2";
    renderLink(["read"]);
    expect(screen.queryByRole("link", { name: "New deal" })).toBeNull();
  });
});
