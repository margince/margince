// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ListQuery } from "../../components/listquery";
import { LocaleProvider } from "../../i18n";
import {
  emptyPage,
  ListTableHarness,
  render as renderList,
} from "../../testing/listquery.testkit";
import { meFixture } from "../../testing/mefixture";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "./savedviews";
import { listStateOf } from "./savedviews.state";

afterEach(cleanup);

function wrap(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

const narrowed: ListQuery = {
  q: "",
  sort: "display_name",
  includeArchived: false,
  filters: { status: "customer" },
  perPage: 25,
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function Tabs() {
  const tabs = useSavedViewTabs("companies");
  return (
    <ul>
      {tabs.map((tab) => (
        <li key={tab.id}>
          {[
            tab.label,
            tab.q,
            tab.sort,
            JSON.stringify(tab.filters),
            String(tab.includeArchived),
            String(tab.perPage),
          ].join("|")}
        </li>
      ))}
    </ul>
  );
}

/**
 * A /views read that fails ONCE, with /me answered normally throughout.
 *
 * Routed by URL rather than counted: the action reads /me to learn whether a
 * saved-view rail is drawn at all, so a stub that failed "the first request"
 * would fail whichever of the two happened to go out first.
 */
function viewsFailingOnce(me = meFixture({})) {
  let reads = 0;
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    if (url.includes("/v1/me")) {
      return jsonResponse(me);
    }
    reads += 1;
    return reads === 1
      ? jsonResponse({ title: "Server error" }, 500)
      : jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
  });
}

describe("saved views", () => {
  it("restores the sort and filters a view was saved with", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              id: "v-1",
              owner_id: "u-1",
              resource: "companies",
              name: "German customers",
              version: 1,
              query: {
                list: {
                  q: "",
                  sort: "display_name",
                  includeArchived: false,
                  filters: { status: "customer" },
                  perPage: 25,
                },
              },
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    wrap(<Tabs />);
    await waitFor(() =>
      expect(
        screen.getByText(
          'German customers||display_name|{"status":"customer"}|false|25',
        ),
      ).toBeTruthy(),
    );
  });

  it("carries the archived toggle and the page size the view was saved with", async () => {
    // The rail used to convert a view into a tab carrying only the sort and the
    // filters, so a view saved with "Show archived" on restored with it off —
    // and then matched as equal to the default list.
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              id: "v-4",
              owner_id: "u-1",
              resource: "companies",
              name: "Closed too",
              version: 1,
              query: {
                list: {
                  q: "",
                  sort: "",
                  includeArchived: true,
                  filters: {},
                  perPage: 100,
                },
              },
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    wrap(<Tabs />);
    await waitFor(() =>
      expect(screen.getByText("Closed too|||{}|true|100")).toBeTruthy(),
    );
  });

  it("drops a view whose stored state cannot be read", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              id: "v-1",
              owner_id: "u-1",
              resource: "companies",
              name: "Readable",
              version: 1,
              query: { list: { q: "", sort: "", filters: {} } },
            },
            // A row from an older build, or one written by hand: required by
            // the contract, absent here. A tab that restores nothing is worse
            // than no tab. Reading it must not take the list screen down.
            {
              id: "v-2",
              owner_id: "u-1",
              resource: "companies",
              name: "No query at all",
              version: 1,
            },
            {
              id: "v-3",
              owner_id: "u-1",
              resource: "companies",
              name: "A query with no list state",
              version: 1,
              query: {},
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    wrap(<Tabs />);
    // The readable row comes from the same response, so once it draws the
    // malformed rows have been read as well.
    await screen.findByText(/^Readable\|/);
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
  });

  it("reads an unreadable row as absent rather than throwing", () => {
    // React retries a failed render, so a component test cannot tell a skipped
    // row from a crashed-and-recovered one. The reader is checked directly:
    // `query` is required by the contract and still arrives missing from a
    // stub, an older build, or a hand-written row, and a list screen that
    // throws while drawing its own tab rail takes the whole screen with it.
    const shapes = [
      { id: "v-a", name: "No query at all", version: 1 },
      { id: "v-b", name: "A query with no list state", version: 1, query: {} },
      {
        id: "v-c",
        name: "List state that is not an object",
        version: 1,
        query: { list: 7 },
      },
    ];
    for (const shape of shapes) {
      expect(() =>
        listStateOf(shape as Parameters<typeof listStateOf>[0]),
      ).not.toThrow();
      expect(
        listStateOf(shape as Parameters<typeof listStateOf>[0]),
      ).toBeNull();
    }
  });

  it("offers to save a narrowed list, and sends the state it is showing", async () => {
    const user = userEvent.setup();
    let posted: Record<string, unknown> | null = null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        if (request.method === "POST") {
          posted = JSON.parse(await request.text());
          return jsonResponse({ id: "v-3" }, 201);
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    wrap(<SaveViewAction resource="companies" state={{ query: narrowed }} />);

    await user.click(await screen.findByRole("button", { name: "Save view" }));
    await user.type(screen.getByRole("textbox", { name: "Name" }), "Customers");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(posted).not.toBeNull());
    expect(posted).toMatchObject({
      resource: "companies",
      name: "Customers",
      query: {
        list: { sort: "display_name", filters: { status: "customer" } },
      },
    });
  });

  it("says the saved views failed to load rather than showing an empty rail", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", viewsFailingOnce());
    wrap(<SavedViewsFailure resource="companies" />);

    // An empty rail claims the reader has saved nothing. A failed read knows
    // no such thing, and the retry is what makes it a failure rather than an
    // absence.
    // It names what failed, since on the toolbar it stands beside other dials,
    // and it is one line with no heading of its own.
    const failed = await screen.findByRole("alert");
    expect(failed.textContent).toBe("Saved views did not load.Retry");
    expect(screen.queryByRole("heading")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  });

  it("carries the search a view was saved with", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              id: "v-5",
              owner_id: "u-1",
              resource: "companies",
              name: "Acme",
              version: 1,
              query: {
                list: {
                  q: "acme",
                  sort: "",
                  includeArchived: false,
                  filters: {},
                  perPage: 25,
                },
              },
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    wrap(<Tabs />);
    // The search was stored and read back all along, and then dropped on the
    // way to the tab — so a tab named after a search claimed a list that was
    // not searched.
    await waitFor(() =>
      expect(screen.getByText("Acme|acme||{}|false|25")).toBeTruthy(),
    );
  });

  it("claims no page size for a stored blob that carries none", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            {
              id: "v-6",
              owner_id: "u-1",
              resource: "companies",
              name: "No page size",
              version: 1,
              // `query` is an open JSON object on the wire, so a view written
              // through the API or MCP can carry list state with no page size
              // in it at all.
              query: { list: { q: "", sort: "display_name", filters: {} } },
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    wrap(<Tabs />);
    // Absent, not 25: substituting the default made "asked for the default"
    // and "asked for nothing" the same tab, and the rail acts on the
    // difference by leaving the reader's own choice alone.
    await waitFor(() =>
      expect(
        screen.getByText("No page size||display_name|{}|false|undefined"),
      ).toBeTruthy(),
    );
  });

  it("does not offer to save a list nobody has narrowed", () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ data: [] })),
    );
    // Saving the default would add a tab that does what All already does.
    wrap(
      <SaveViewAction
        resource="companies"
        state={{
          query: {
            q: "",
            sort: "",
            includeArchived: false,
            filters: {},
            perPage: 25,
          },
        }}
      />,
    );
    expect(screen.queryByRole("button", { name: "Save view" })).toBeNull();
  });

  it("does not offer to save the order and filters the list opened with", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ data: [] })),
    );
    const opening = {
      initialSort: narrowed.sort,
      initialFilters: narrowed.filters,
    };
    // Side by side, so the changed list's Save says the views have been read.
    wrap(
      <>
        <section aria-label="as opened">
          <SaveViewAction
            resource="companies"
            state={{ ...opening, query: narrowed }}
          />
        </section>
        <section aria-label="changed">
          <SaveViewAction
            resource="companies"
            state={{ ...opening, query: { ...narrowed, sort: "-created_at" } }}
          />
        </section>
      </>,
    );
    const changed = screen.getByRole("region", { name: "changed" });
    expect(
      await within(changed).findByRole("button", { name: "Save view" }),
    ).toBeTruthy();
    expect(
      within(screen.getByRole("region", { name: "as opened" })).queryByRole(
        "button",
        { name: "Save view" },
      ),
    ).toBeNull();
  });
});

/** The contacts rail as a list screen draws it, from the reader's views. */
function ContactsRail() {
  const tabs = useSavedViewTabs("contacts");
  return (
    <ListTableHarness
      fetchPage={async () => emptyPage()}
      views={[{ label: "list.viewAll" }]}
      dataViews={tabs}
    />
  );
}

describe("a view built in Filters and views, on its list's rail", () => {
  const berlin = { and: [{ field: "city", op: "eq", value: "Berlin" }] };
  const views = [
    {
      id: "v-both",
      owner_id: "u-1",
      resource: "contacts",
      name: "Both",
      version: 1,
      query: { filter: berlin, list: { sort: "full_name" } },
    },
    {
      id: "v-vip",
      owner_id: "u-1",
      resource: "contacts",
      name: "VIP in Berlin",
      version: 2,
      query: { filter: berlin },
    },
  ];

  it("is a tab that opens the view there, and a view holding list state too opens wherever it is pressed: in the builder", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: views,
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    renderList(<ContactsRail />);

    const link = await screen.findByRole("link", {
      name: "VIP in Berlin, opens in Filters and views",
    });
    expect(
      link.getAttribute("href")?.endsWith("#/filters/contacts/v-vip"),
    ).toBe(true);
    expect(link.hasAttribute("aria-pressed")).toBe(false);
    const both = screen.getByRole("link", {
      name: "Both, opens in Filters and views",
    });
    expect(
      both.getAttribute("href")?.endsWith("#/filters/contacts/v-both"),
    ).toBe(true);
    expect(screen.queryByRole("button", { name: "Both" })).toBeNull();
  });

  it("leaves a view out of the rail when its filter holds an operator this build does not know", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          data: [
            ...views,
            {
              id: "v-old",
              owner_id: "u-1",
              resource: "contacts",
              name: "Saved by an older build",
              version: 1,
              query: {
                filter: { and: [{ field: "city", op: "like", value: "Ber" }] },
              },
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      ),
    );
    renderList(<ContactsRail />);

    await screen.findByRole("link", {
      name: "VIP in Berlin, opens in Filters and views",
    });
    expect(screen.queryByText("Saved by an older build")).toBeNull();
  });
});
