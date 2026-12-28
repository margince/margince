/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { SEARCH_DEBOUNCE_MS } from "../../components/listquery";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { showLayout } from "../../testing/listquery.testkit";
import { openView, toggleArchived } from "../../testing/listview.testkit";
import { DealsScreen } from "./deals";

// What narrowed the pipeline has to be readable ON the surface that is
// narrowed.
//
// The board and the table read ONE query — one sort, one set of filters, one
// archived toggle — so the saved-view rail and the applied filter rows describe
// both of them. A board rendered instead of the surface took those controls off
// screen with it, and left the reader looking at fewer deals than the pipeline
// holds with nothing saying what narrowed it or how to widen it again.
//
// Kept out of deals.test.tsx, which is long past its size ceiling.

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];

/** The saved view every case here picks, and the filter it narrows by. */
const VIEW_NAME = "Slipping this quarter";
const STALLED_CHIP = "Stalled";

const stages: Stage[] = [
  {
    id: "s1",
    pipeline_id: "pl",
    name: "Qualify",
    position: 1,
    semantic: "open",
    win_probability: 20,
  },
];

function deal(overrides: Partial<Deal>): Deal {
  return {
    id: "d1",
    name: "Fleet retrofit",
    amount_minor: 4_800_000,
    currency: "EUR",
    pipeline_id: "pl",
    stage_id: "s1",
    status: "open",
    source: "manual",
    captured_by: "human:u1",
    version: 4,
    created_at: "2026-06-01T00:00:00Z",
    updated_at: "2026-06-01T00:00:00Z",
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const render = (ui: ReactNode) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};

/**
 * The backend this screen reads. `dealUrls` collects every deals request, which
 * is how a case tells a filter the surface merely DREW from one it actually
 * sent — a chip that narrows nothing is the defect, not the picture of it.
 *
 * The per-stage report counts more deals than the board holds as cards. The
 * column and the surface's head state that count, not the cards.
 */
function stubBackend(opts: {
  deals: Deal[];
  savedViews?: Record<string, unknown>[];
  stageTotalsRows?: Record<string, unknown>[];
  dealUrls?: string[];
  pipelines?: Record<string, unknown>[];
}) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    const url = String(request ? request.url : input);
    const method = request ? request.method : (init?.method ?? "GET");
    if (url.includes("/pipelines")) {
      return jsonResponse({
        data: opts.pipelines ?? [
          { id: "pl", name: "Sales", is_default: true, position: 0, stages },
        ],
        page: { next_cursor: null },
      });
    }
    // A created view joins the reader's views, so the next read draws its tab.
    if (method === "POST" && url.includes("/views")) {
      const body = request
        ? await request.json()
        : JSON.parse(String(init?.body));
      const created = {
        id: `v${(opts.savedViews?.length ?? 0) + 1}`,
        version: 1,
        created_at: "2026-06-01T00:00:00Z",
        updated_at: "2026-06-01T00:00:00Z",
        ...body,
      };
      opts.savedViews?.push(created);
      return jsonResponse(created, 201);
    }
    if (method === "GET" && url.includes("/views")) {
      return jsonResponse({
        data: opts.savedViews ?? [],
        page: { next_cursor: null },
      });
    }
    if (method === "POST" && url.includes("/reports/deals-by-stage")) {
      return jsonResponse({
        report: "deals-by-stage",
        base_currency: "EUR",
        as_of: "2026-10-01",
        plan: {},
        columns: [],
        rows: opts.stageTotalsRows ?? [],
      });
    }
    if (url.includes("/me")) {
      return jsonResponse({
        user: {
          id: "u-me",
          email: "me@acme.test",
          display_name: "Me",
          timezone: "UTC",
          status: "active",
          is_agent: false,
        },
        roles: ["rep"],
        teams: [],
      });
    }
    if (url.includes("/companies")) {
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }
    if (url.includes("/deals")) {
      opts.dealUrls?.push(url);
      return jsonResponse({
        data: opts.deals,
        page: { next_cursor: null, has_more: false },
      });
    }
    return jsonResponse({ data: [], page: { next_cursor: null } });
  });
}

/** A view stored by the reader, narrowing the list to its stalled deals. */
const stalledView = {
  id: "v1",
  resource: "deals",
  name: VIEW_NAME,
  query: { list: { sort: "", filters: { stalled: "true" } } },
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

/** The rail tab for `name`, whichever view is showing. */
function viewTab(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
  localStorage.clear();
});

describe("a saved view over the deals board", () => {
  // The board opens first, so every case here starts by going to the table,
  // picking the view there, and coming back — which is the path the reader took
  // to a narrowed board with no rail on it.
  const pickOnTable = async (dealUrls?: string[]) => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ stalled: true })],
        savedViews: [stalledView],
        dealUrls,
      }),
    );
    render(<DealsScreen />);
    await showLayout(user, "Table");
    await user.click(await screen.findByRole("button", { name: VIEW_NAME }));
    await waitFor(() =>
      expect(viewTab(VIEW_NAME).getAttribute("aria-pressed")).toBe("true"),
    );
    return user;
  };

  it("keeps the view's tab on the rail, and lit, on the board and back", async () => {
    const user = await pickOnTable();

    await showLayout(user, "Board");
    expect(viewTab(VIEW_NAME).getAttribute("aria-pressed")).toBe("true");
    // The rail is the whole rail: the screen's own preset stands beside the
    // reader's view, unlit, so switching between them is one press either way.
    expect(viewTab("All").getAttribute("aria-pressed")).toBe("false");

    await showLayout(user, "Table");
    expect(viewTab(VIEW_NAME).getAttribute("aria-pressed")).toBe("true");
  });

  it("states the filter that narrowed the board as a pressed chip in the drawer, and clears it there", async () => {
    const dealUrls: string[] = [];
    const user = await pickOnTable(dealUrls);
    await showLayout(user, "Board");

    // The pressed chip in the Filters drawer already says what narrowed the
    // board, so no applied row says it a second time.
    await user.click(screen.getByRole("button", { name: /^Filters/ }));
    const drawer = await screen.findByRole("dialog", { name: "Filters" });
    const chip = within(drawer).getByRole("button", { name: STALLED_CHIP });
    expect(chip.getAttribute("aria-pressed")).toBe("true");
    expect(
      screen.queryByRole("group", { name: `${STALLED_CHIP}: ${STALLED_CHIP}` }),
    ).toBeNull();
    await user.click(chip);

    // Cleared means WIDENED, not un-drawn: the next read of the list asks the
    // server for the deals the filter was keeping off the board.
    await waitFor(() =>
      expect(dealUrls.at(-1)?.includes("stalled=true")).toBe(false),
    );
    expect(chip.getAttribute("aria-pressed")).toBe("false");
    // And the tab stops claiming a list it no longer describes.
    expect(viewTab(VIEW_NAME).getAttribute("aria-pressed")).toBe("false");
  });

  it("keeps the board's own count, its stage totals and its archived toggle", async () => {
    // Stage totals are asked for only while the owner filter names the viewer:
    // `GET /deals` returns every deal the reader may see while the report
    // measures the caller's own population, so any other selection would put a
    // number over cards it did not count.
    window.location.hash = "#/deals?owner_id=u-me";
    const dealUrls: string[] = [];
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({}), deal({ id: "d2", name: "Depot rollout" })],
        dealUrls,
        // Seven matching deals in the stage, two of them loaded as cards: the
        // column and the head report the server's aggregate, not the cards.
        stageTotalsRows: [
          {
            stage_id: "s1",
            currency: "EUR",
            deals: 7,
            base_minor: 700_000,
            weighted_base_minor: 140_000,
          },
        ],
      }),
    );
    render(<DealsScreen />);

    // The head sums the column counts, and the report measures every column.
    expect(await screen.findByText("7 deals in Sales")).toBeInTheDocument();
    expect(screen.getByText("7 deals")).toBeInTheDocument();
    expect(screen.getByText("€7,000")).toBeTruthy();

    // Archived deals are reachable from the board, not only from the table: a
    // deal archived by mistake could otherwise only be restored by leaving.
    await toggleArchived(user);
    await waitFor(() =>
      expect(dealUrls.at(-1)?.includes("include_archived=true")).toBe(true),
    );
    expect(screen.queryByText("€7,000")).toBeNull();
    expect(screen.queryByText(/^7 deals/)).toBeNull();
    expect(await screen.findByText("2 deals in Sales")).toBeInTheDocument();
    expect(screen.getByText("2 deals")).toBeInTheDocument();
    expect(
      screen.getByText(englishCopy["deals.totalsNoArchived"]),
    ).toBeTruthy();
  });

  // A filter narrowed to one deal is when the count is read most closely. The
  // head and the column both say "deal".
  it("counts a single deal in the singular", async () => {
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})] }));
    render(<DealsScreen />);

    expect(await screen.findByText("1 deal in Sales")).toBeInTheDocument();
    expect(screen.getByText("1 deal")).toBeInTheDocument();
    expect(screen.queryByText(/1 deals/)).toBeNull();
  });

  // Columns and Compact change only the grid, so on the board they would do nothing.
  it("offers no display dial on the board, and one on the table", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})] }));
    render(<DealsScreen />);
    await screen.findByText("Fleet retrofit");
    const board = await openView(user);
    expect(within(board).queryByRole("button", { name: "Compact" })).toBeNull();
    await user.keyboard("{Escape}");

    await showLayout(user, "Table");
    const table = await openView(user);
    expect(
      await within(table).findByRole("button", { name: "Compact" }),
    ).toBeInTheDocument();
  });
});

describe("a view saved on a pipeline", () => {
  // The view stores the pipeline among its filters, and the screen holds the
  // pipeline as a dial of its own. The tab has to read the two as one list.
  it("lights its tab once the reader presses it", async () => {
    const savedViews: Record<string, unknown>[] = [];
    const user = userEvent.setup();
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})], savedViews }));
    render(<DealsScreen />);
    await showLayout(user, "Table");
    await user.click(
      screen.getByRole("button", {
        name: "Sort by Contract total",
      }),
    );
    await user.click(
      within(await openView(user)).getByRole("button", { name: "Save view" }),
    );
    await user.type(
      await screen.findByRole("textbox", { name: "Name" }),
      "Biggest first",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(savedViews).toHaveLength(1));
    expect(savedViews[0]).toMatchObject({
      query: { list: { filters: { pipeline_id: "pl" } } },
    });

    await user.click(viewTab("All"));
    await user.click(
      await screen.findByRole("button", { name: "Biggest first" }),
    );

    await waitFor(() =>
      expect(viewTab("Biggest first").getAttribute("aria-pressed")).toBe(
        "true",
      ),
    );
    expect(viewTab("All").getAttribute("aria-pressed")).toBe("false");
  });

  // On another pipeline the view names a different list, so it stays unlit
  // until pressing it brings its own pipeline back.
  it("lights only on its own pipeline, and pressing it switches there", async () => {
    window.location.hash = "#/deals?view=table&pipeline_id=pl2";
    const dealUrls: string[] = [];
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ stalled: true })],
        dealUrls,
        pipelines: [
          { id: "pl", name: "Sales", is_default: true, position: 0, stages },
          {
            id: "pl2",
            name: "Renewals",
            is_default: false,
            position: 1,
            stages: [{ ...stages[0], id: "s2", pipeline_id: "pl2" }],
          },
        ],
        savedViews: [
          {
            ...stalledView,
            query: {
              list: {
                sort: "",
                filters: { stalled: "true", pipeline_id: "pl" },
              },
            },
          },
        ],
      }),
    );
    render(<DealsScreen />);
    const tab = await screen.findByRole("button", { name: VIEW_NAME });
    expect(tab.getAttribute("aria-pressed")).toBe("false");

    await user.click(tab);

    await waitFor(() =>
      expect(viewTab(VIEW_NAME).getAttribute("aria-pressed")).toBe("true"),
    );
    const asked = new URL(dealUrls.at(-1) ?? "", "https://test.local");
    expect(asked.searchParams.get("pipeline_id")).toBe("pl");
  });
});

describe("the deals list narrows like every other record list", () => {
  it("sends the search to the server and withholds the stage totals it cannot count", async () => {
    const dealUrls: string[] = [];
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})], dealUrls }));
    render(<DealsScreen />);
    await screen.findByText("Fleet retrofit");

    vi.useFakeTimers();
    try {
      fireEvent.change(screen.getByLabelText("Search"), {
        target: { value: "retrofit" },
      });
      act(() => {
        vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
      });
    } finally {
      vi.useRealTimers();
    }

    await waitFor(() =>
      expect(dealUrls.some((url) => url.includes("q=retrofit"))).toBe(true),
    );
    // The per-stage report takes no search, so a total over the column would
    // count deals the search is keeping off the board.
    // One stage, so one column states it.
    expect(
      await screen.findAllByText(englishCopy["deals.totalsNoSearch"]),
    ).toHaveLength(1);
  });

  it("offers Mine beside All, and Mine asks for the viewer's own deals", async () => {
    const dealUrls: string[] = [];
    const user = userEvent.setup();
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})], dealUrls }));
    render(<DealsScreen />);
    // The list opens unnarrowed, which is what All names, so All is lit.
    await waitFor(() =>
      expect(viewTab("All").getAttribute("aria-pressed")).toBe("true"),
    );

    await user.click(await screen.findByRole("button", { name: "Mine" }));

    await waitFor(() =>
      expect(dealUrls.at(-1)?.includes("owner_id=u-me")).toBe(true),
    );
    expect(viewTab("Mine").getAttribute("aria-pressed")).toBe("true");
    expect(viewTab("All").getAttribute("aria-pressed")).toBe("false");
  });
});
