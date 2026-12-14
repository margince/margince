/** @vitest-environment happy-dom */

import { focusManager } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import {
  emptyPage,
  ListTableHarness,
  openFilterValues,
  type Row,
  render,
} from "../testing/listquery.testkit";
import { openView, toggleArchived } from "../testing/listview.testkit";
import {
  LIST_PAGE_SIZES,
  type ListPage,
  type ListQuery,
  type SavedViewTab,
} from "./listquery";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

/**
 * One saved-view tab as `useSavedViewTabs` builds it: the whole list state the
 * view restores. The defaults are the ones a view saved off an untouched list
 * carries, so a test names only the part it is about.
 */
function savedTab(
  tab: Readonly<{
    id: string;
    label: string;
    q?: string;
    sort?: string;
    filters?: Readonly<Record<string, string>>;
    includeArchived?: boolean;
    perPage?: number;
  }>,
): SavedViewTab {
  return {
    id: tab.id,
    label: tab.label,
    q: tab.q ?? "",
    sort: tab.sort ?? "",
    filters: tab.filters ?? {},
    includeArchived: tab.includeArchived ?? false,
    perPage: tab.perPage ?? LIST_PAGE_SIZES[0],
    version: 1,
  };
}

/**
 * A view whose stored blob claims no page size. `POST /views` takes `query` as
 * an open JSON object, so any client can write one, and this is the shape
 * `listStateOf` hands the rail for it.
 */
function tabWithoutPageSize(
  tab: Readonly<{ id: string; label: string }>,
): SavedViewTab {
  return {
    id: tab.id,
    label: tab.label,
    q: "",
    sort: "",
    filters: {},
    includeArchived: false,
    version: 1,
  };
}

/**
 * The rail as `/views` hands it over: ordered by name. So a view created or
 * renamed is inserted ahead of the one the reader is looking at.
 */
function InsertableRail({
  fetchPage,
}: Readonly<{
  fetchPage: (
    query: ListQuery,
    cursor: string | null,
  ) => Promise<ListPage<Row>>;
}>) {
  const zulu = savedTab({ id: "v-zulu", label: "Zulu", sort: "full_name" });
  const [tabs, setTabs] = useState<readonly SavedViewTab[]>([zulu]);
  return (
    <>
      <button
        type="button"
        onClick={() =>
          setTabs([
            savedTab({ id: "v-alpha", label: "Alpha", sort: "full_name" }),
            zulu,
          ])
        }
      >
        rename
      </button>
      <ListTableHarness
        fetchPage={fetchPage}
        views={[{ label: "list.viewAll" }]}
        dataViews={tabs}
      />
    </>
  );
}

describe("ListTable: query vocabulary", () => {
  it("debounces search input before sending it to fetchPage", async () => {
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<ListTableHarness fetchPage={fetchPage} />);
    const search = await screen.findByPlaceholderText("Search");

    vi.useFakeTimers();
    try {
      fireEvent.change(search, { target: { value: "acme" } });

      expect(fetchPage.mock.calls.some(([query]) => query.q === "acme")).toBe(
        false,
      );

      await act(async () => {
        vi.advanceTimersByTime(250);
        await Promise.resolve();
      });

      expect(fetchPage.mock.calls.some(([query]) => query.q === "acme")).toBe(
        true,
      );
    } finally {
      vi.useRealTimers();
    }
  });

  it("does not revert a concurrent archived toggle when the debounced search commits", async () => {
    // The debounce commits the query as it stands when the timer fires, so an
    // archived toggle made while the search is still settling survives it.
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<ListTableHarness fetchPage={fetchPage} />);
    const search = await screen.findByPlaceholderText("Search");
    // Opened on real timers: the press below must land inside the debounce.
    const panel = await openView(userEvent.setup());

    vi.useFakeTimers();
    try {
      fireEvent.change(search, { target: { value: "acme" } });

      await act(async () => {
        vi.advanceTimersByTime(100);
      });
      fireEvent.click(
        within(panel).getByRole("button", {
          name: englishCopy["list.showArchived"],
        }),
      );

      await act(async () => {
        vi.advanceTimersByTime(250);
        await Promise.resolve();
      });

      const lastCall = fetchPage.mock.calls.at(-1);
      expect(lastCall?.[0].q).toBe("acme");
      expect(lastCall?.[0].includeArchived).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it("clicking a sortable column header requests that field from the server", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<ListTableHarness fetchPage={fetchPage} />);

    const sortButton = await screen.findByRole("button", {
      name: "Sort by contacts.name",
    });
    await user.click(sortButton);

    expect(
      fetchPage.mock.calls.some(([query]) => query.sort === "full_name"),
    ).toBe(true);
  });

  it("toggling Show archived requests archived rows", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<ListTableHarness fetchPage={fetchPage} />);

    await toggleArchived(user);

    expect(
      fetchPage.mock.calls.some(([query]) => query.includeArchived === true),
    ).toBe(true);
  });

  it("picking a filter chip narrows the query, and clearing it drops the key", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    const { container } = render(
      <ListTableHarness
        fetchPage={fetchPage}
        chips={[
          {
            key: "status",
            label: "lead.filterStatus",
            allLabel: "lead.filterStatusAll",
            options: [
              { value: "new", label: "lead.statusNew" },
              { value: "contacted", label: "lead.statusContacted" },
            ],
          },
        ]}
      />,
    );

    await openFilterValues(user, "Status");
    await user.click(screen.getByRole("radio", { name: "New" }));

    expect(
      fetchPage.mock.calls.some(([query]) => query.filters.status === "new"),
    ).toBe(true);

    // The applied filter now reads as a row (attribute/condition/value). Its
    // value segment reopens the same value list, showing the chosen label.
    // The query is scoped to the trigger itself, since its own (closed) menu
    // carries a same-labelled option.
    const valueTrigger = container.querySelector<HTMLElement>(".lt-frow-value");
    if (!valueTrigger) {
      throw new Error("the applied filter's value trigger did not render");
    }
    await user.click(valueTrigger);
    await user.click(
      screen.getByRole("radio", { name: englishCopy["lead.filterStatusAll"] }),
    );

    const lastCall = fetchPage.mock.calls.at(-1);
    expect(lastCall?.[0].filters).not.toHaveProperty("status");
  });
});

describe("ListTable: pending, error and empty states", () => {
  it("keeps the header, toolbar and primary action on screen while the first page loads, and shows placeholder rows in the body", () => {
    const fetchPage = vi.fn(() => new Promise<ListPage<Row>>(() => {}));
    const { container } = render(
      <ListTableHarness
        fetchPage={fetchPage}
        action={<button type="button">New contact</button>}
      />,
    );
    expect(screen.getByRole("button", { name: "New contact" })).toBeTruthy();
    expect(container.querySelectorAll(".lt-loading").length).toBeGreaterThan(0);
    expect(container.querySelector(".lt-bone")).toBeTruthy();
  });

  it("names what did not load, keeps the server's own words off it, and retries on demand", async () => {
    const user = userEvent.setup();
    const fetchPage = vi
      .fn<(query: ListQuery, cursor: string | null) => Promise<ListPage<Row>>>()
      .mockRejectedValueOnce(
        new ProblemError({ status: 500, detail: "pq: relation missing" }),
      )
      // The list's one quick retry.
      .mockRejectedValueOnce(
        new ProblemError({ status: 500, detail: "pq: relation missing" }),
      )
      .mockResolvedValue(emptyPage());
    render(<ListTableHarness fetchPage={fetchPage} />);

    await screen.findByText("Contacts did not load.");
    expect(screen.queryByText(/relation missing/)).toBeNull();

    await user.click(screen.getByRole("button", { name: "Retry" }));

    await screen.findByRole("cell", { name: "No Contacts yet." });
  });

  it("offers Clear filters instead of Retry when the server refuses the list's dials", async () => {
    window.location.hash = "#/contacts?sort=bogus&stage=bogus";
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (query: ListQuery) => {
      if (query.sort === "bogus" || query.filters.stage) {
        throw new ProblemError({ status: 422, detail: "expected one of: a" });
      }
      return emptyPage();
    });
    try {
      render(<ListTableHarness fetchPage={fetchPage} />);

      await screen.findByText(englishCopy["table.dialsRefused"]);
      expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();

      await user.click(
        screen.getByRole("button", { name: englishCopy["table.clearFilters"] }),
      );

      await screen.findByRole("cell", { name: "No Contacts yet." });
      expect(fetchPage).toHaveBeenLastCalledWith(
        expect.objectContaining({ sort: "-created_at", filters: {} }),
        null,
        expect.anything(),
      );
    } finally {
      window.location.hash = "";
    }
  });

  it("withholds the whole list from a role that cannot read it", async () => {
    const fetchPage = vi.fn(async () => {
      throw new ProblemError({ status: 403, code: "permission_denied" });
    });
    render(<ListTableHarness fetchPage={fetchPage} />);

    await screen.findByText(
      "Your role cannot read Contacts. An administrator can grant access.",
    );
    expect(screen.queryByPlaceholderText("Search")).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it("keeps the rows in hand and offers no verb when a re-read is withheld", async () => {
    const fetchPage = vi
      .fn<(query: ListQuery, cursor: string | null) => Promise<ListPage<Row>>>()
      .mockResolvedValueOnce({
        data: [{ id: "r-1", name: "Anna Weber" }],
        page: { next_cursor: null, has_more: false },
      })
      .mockRejectedValue(
        new ProblemError({ status: 403, code: "permission_denied" }),
      );
    render(<ListTableHarness fetchPage={fetchPage} />);
    expect(await screen.findByText("Anna Weber")).toBeTruthy();

    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });

    expect(
      await screen.findByText(
        "Your role cannot read Contacts. An administrator can grant access.",
      ),
    ).toBeTruthy();
    expect(screen.getByText("Anna Weber")).toBeTruthy();
    expect(screen.queryByText(englishCopy["table.dialsRefused"])).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["table.clearFilters"] }),
    ).toBeNull();
  });

  it("reads a refusal under a filter as a refused dial, not a withheld list", async () => {
    window.location.hash = "#/contacts?stage=lead";
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (query: ListQuery) => {
      if (query.filters.stage) {
        throw new ProblemError({ status: 403, code: "permission_denied" });
      }
      return emptyPage();
    });
    try {
      render(<ListTableHarness fetchPage={fetchPage} />);

      await screen.findByText(englishCopy["table.dialsRefused"]);
      expect(screen.queryByText(/Your role cannot read/)).toBeNull();
      await user.click(
        screen.getByRole("button", { name: englishCopy["table.clearFilters"] }),
      );
      await screen.findByRole("cell", { name: "No Contacts yet." });
    } finally {
      window.location.hash = "";
    }
  });

  it("names no role refusal under refused dials, only the reference", async () => {
    window.location.hash = "#/contacts?stage=lead";
    const fetchPage = vi.fn(async () => {
      throw new ProblemError({
        status: 403,
        code: "permission_denied",
        request_id: "r-1",
      });
    });
    try {
      render(<ListTableHarness fetchPage={fetchPage} />);

      await screen.findByText(englishCopy["table.dialsRefused"]);
      expect(screen.getByText("Reference: r-1")).toBeTruthy();
      expect(
        screen.queryByText(englishCopy["common.permissionDenied"]),
      ).toBeNull();
    } finally {
      window.location.hash = "";
    }
  });

  it("says a filter no chip names narrows the list, and Clear filters takes it off", async () => {
    window.location.hash = "#/contacts?min_score=80";
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery) => emptyPage());
    try {
      render(<ListTableHarness fetchPage={fetchPage} />);

      await screen.findByText("No Contacts match these filters.");
      await user.click(
        screen.getByRole("button", { name: englishCopy["table.clearFilters"] }),
      );
      await screen.findByRole("cell", { name: "No Contacts yet." });
      expect(fetchPage).toHaveBeenLastCalledWith(
        expect.objectContaining({ filters: {} }),
        null,
        expect.anything(),
      );
    } finally {
      window.location.hash = "";
    }
  });

  it("reads the filters a list opens on as no narrowing", async () => {
    const fetchPage = vi.fn(async (_query: ListQuery) => emptyPage());
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        initialFilters={{ status: "open" }}
      />,
    );

    await screen.findByRole("cell", { name: "No Contacts yet." });
    expect(
      screen.queryByRole("button", { name: englishCopy["table.clearFilters"] }),
    ).toBeNull();
  });

  it("renders the table's own empty state once the list loads with no rows", async () => {
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<ListTableHarness fetchPage={fetchPage} />);

    await screen.findByRole("cell", { name: "No Contacts yet." });
  });
});

describe("removing an applied filter", () => {
  it("drops the key from the query when the row's Delete filter is used", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        chips={[
          {
            key: "status",
            label: "lead.filterStatus",
            allLabel: "lead.filterStatusAll",
            options: [{ value: "contacted", label: "lead.statusContacted" }],
          },
        ]}
      />,
    );

    await openFilterValues(user, "Status");
    await user.click(screen.getByRole("radio", { name: "Contacted" }));
    await waitFor(() =>
      expect(fetchPage.mock.calls.some(([query]) => query.filters.status)).toBe(
        true,
      ),
    );

    await user.click(
      screen.getByRole("button", {
        name: "More actions for the Status filter",
      }),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["table.deleteFilter"] }),
    );

    await waitFor(() =>
      expect(fetchPage.mock.calls.at(-1)?.[0].filters).not.toHaveProperty(
        "status",
      ),
    );
  });
});

describe("view tabs — two views can ask for the same thing", () => {
  it("highlights the tab the reader pressed, not the first one that matches", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(
      async (_query: ListQuery, _cursor: string | null) => ({
        data: [] as Row[],
        page: { next_cursor: null, has_more: false },
      }),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        views={[
          { label: "list.viewAll" },
          { label: "list.viewMine", sort: "full_name" },
        ]}
        dataViews={[
          savedTab({ id: "v-1", label: "My A-Z", sort: "full_name" }),
        ]}
      />,
    );
    await waitFor(() => expect(fetchPage).toHaveBeenCalled());

    // The saved view narrows the same way the built-in preset does. Derived
    // from the query alone, the highlight lands on the first match, and the
    // reader's own view never lights up when they pick it.
    await user.click(screen.getByRole("button", { name: "My A-Z" }));
    await waitFor(() =>
      expect(
        screen
          .getByRole("button", { name: "My A-Z" })
          .getAttribute("aria-pressed"),
      ).toBe("true"),
    );
    expect(
      screen.getByRole("button", { name: "Mine" }).getAttribute("aria-pressed"),
    ).toBe("false");
  });
});

describe("a link tab", () => {
  it("never lights, even over a list its dials would describe", async () => {
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        dataViews={[
          {
            ...savedTab({ id: "v-vip", label: "VIP", sort: "-created_at" }),
            link: { href: "#/filters/contacts/v-vip", name: "VIP, elsewhere" },
          },
          savedTab({ id: "v-new", label: "Newest", sort: "-created_at" }),
        ]}
      />,
    );
    await waitFor(() => expect(fetchPage).toHaveBeenCalled());

    expect(
      screen
        .getByRole("button", { name: "Newest" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(
      screen.getByRole("link", { name: "VIP, elsewhere" }).classList,
    ).not.toContain("on");
  });
});

describe("saved view tabs restore the whole list state", () => {
  it("restores the archived toggle and the page size the view was saved with", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        views={[{ label: "list.viewAll" }]}
        dataViews={[
          savedTab({
            id: "v-1",
            label: "Closed too",
            includeArchived: true,
            perPage: 50,
          }),
        ]}
      />,
    );
    await waitFor(() => expect(fetchPage).toHaveBeenCalled());

    await user.click(screen.getByRole("button", { name: "Closed too" }));

    // The toggle and the page size are part of the ListQuery the fetchers read.
    // So restoring them is a new read. A tab that dropped them showed the
    // reader a different list than the one they named.
    await waitFor(() =>
      expect(fetchPage.mock.calls.at(-1)?.[0].includeArchived).toBe(true),
    );
    expect(fetchPage.mock.calls.at(-1)?.[0].perPage).toBe(50);
    // And the tab stays lit: the archived toggle counts as part of what the
    // view claims. A highlight that ignored it went dark the instant the view
    // it had just restored was applied.
    expect(
      screen
        .getByRole("button", { name: "Closed too" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(
      screen.getByRole("button", { name: "All" }).getAttribute("aria-pressed"),
    ).toBe("false");
  });

  it("keeps the reader's page size for a view that claims none", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        views={[{ label: "list.viewAll" }]}
        dataViews={[
          savedTab({ id: "v-1", label: "Hundred", perPage: 100 }),
          tabWithoutPageSize({ id: "v-2", label: "No claim" }),
        ]}
      />,
    );
    await waitFor(() => expect(fetchPage).toHaveBeenCalled());

    await user.click(screen.getByRole("button", { name: "Hundred" }));
    await waitFor(() =>
      expect(fetchPage.mock.calls.at(-1)?.[0].perPage).toBe(100),
    );

    await user.click(screen.getByRole("button", { name: "No claim" }));

    // 100 rows, not the default: a view whose stored blob carries no page size
    // is making no claim about one. Substituting the default there dropped the
    // reader from a hundred rows to twenty-five with no dial moving.
    await waitFor(() =>
      expect(
        screen
          .getByRole("button", { name: "No claim" })
          .getAttribute("aria-pressed"),
      ).toBe("true"),
    );
    expect(fetchPage.mock.calls.at(-1)?.[0].perPage).toBe(100);
  });
});

describe("the rail re-orders under the reader", () => {
  it("keeps the same view selected when another is inserted ahead of it", async () => {
    const user = userEvent.setup();
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      emptyPage(),
    );
    render(<InsertableRail fetchPage={fetchPage} />);
    await waitFor(() => expect(fetchPage).toHaveBeenCalled());

    await user.click(screen.getByRole("button", { name: "Zulu" }));
    await waitFor(() =>
      expect(
        screen
          .getByRole("button", { name: "Zulu" })
          .getAttribute("aria-pressed"),
      ).toBe("true"),
    );

    // Both views narrow identically, so the position is the only thing that
    // tells them apart. Tracked by index, the highlight follows the slot and
    // lands on whichever view moved into it.
    await user.click(screen.getByRole("button", { name: "rename" }));

    expect(
      screen.getByRole("button", { name: "Zulu" }).getAttribute("aria-pressed"),
    ).toBe("true");
    expect(
      screen
        .getByRole("button", { name: "Alpha" })
        .getAttribute("aria-pressed"),
    ).toBe("false");
  });

  it("renders both of two views that share a name", async () => {
    // Two saved views may carry the same name, so a rail keyed on the label
    // hands React two children with one key. React warns about that, because
    // what it does with them from then on is not defined.
    const warnings: string[] = [];
    const console_error = vi
      .spyOn(console, "error")
      .mockImplementation((...args: readonly unknown[]) => {
        warnings.push(args.map(String).join(" "));
      });
    try {
      const fetchPage = vi.fn(
        async (_query: ListQuery, _cursor: string | null) => emptyPage(),
      );
      render(
        <ListTableHarness
          fetchPage={fetchPage}
          views={[{ label: "list.viewAll" }]}
          dataViews={[
            savedTab({ id: "v-1", label: "Customers", sort: "full_name" }),
            savedTab({ id: "v-2", label: "Customers", sort: "-created_at" }),
          ]}
        />,
      );
      await waitFor(() => expect(fetchPage).toHaveBeenCalled());

      expect(screen.getAllByRole("button", { name: "Customers" })).toHaveLength(
        2,
      );
      expect(warnings.filter((line) => line.includes("same key"))).toEqual([]);
    } finally {
      console_error.mockRestore();
    }
  });
});

describe("paging a filtered list", () => {
  it("keeps going forward instead of snapping back to page 1", async () => {
    const user = userEvent.setup();
    const page = (from: number) => ({
      data: Array.from({ length: 25 }, (_, i) => ({
        id: `r-${from + i}`,
        name: `Row ${from + i}`,
      })),
      page: { next_cursor: `c-${from + 25}`, has_more: true },
    });
    let served = 0;
    const fetchPage = vi.fn(async (_query: ListQuery, _cursor: string | null) =>
      page(25 * served++),
    );
    render(
      <ListTableHarness
        fetchPage={fetchPage}
        chips={[
          {
            key: "owner",
            label: "list.owner",
            allLabel: "list.filterOwnerAll",
            options: [{ value: "owner_id:u-1", label: "list.filterOwnerMe" }],
          },
        ]}
      />,
    );
    await waitFor(() => expect(screen.getByText("Row 0")).toBeTruthy());

    // Next twice, each press waiting for its page to render rather than for a
    // timer to fire. A zero-duration sleep races React Query's commit. A test
    // that sometimes clicks Next on a page that has not arrived sometimes
    // passes for the wrong reason.
    //
    // The table resets to page 1 whenever `chosen` changes identity. So a
    // chosen object rebuilt on every render reset on every render, and the
    // list flipped between the first two pages forever. One press hides that:
    // the reset lands on a page whose content happens to match. It takes two.
    await user.click(screen.getByRole("button", { name: /Next/ }));
    await waitFor(() => expect(screen.getByText("Row 25")).toBeTruthy());

    await user.click(screen.getByRole("button", { name: /Next/ }));
    await waitFor(() => expect(screen.getByText("Row 50")).toBeTruthy());
    expect(screen.queryByText("Row 0")).toBeNull();
  });
});
