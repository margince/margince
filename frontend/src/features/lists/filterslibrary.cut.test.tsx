/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SEARCH_DEBOUNCE_MS } from "../../design-system/debouncedsearch";
import { en } from "../../i18n/en";
import type { List } from "../../lib/lists.queries";
import type { SavedView } from "../../lib/savedviews.queries";
import {
  liveList,
  OTHER_OWNER_ID,
  READER_ID,
  shortlist,
} from "../../testing/lists.fixtures";
import { FiltersScreen } from "./filters";
import { filterView, mountFilters } from "./filters.testkit";

// What the library says about the cut and the reads under it. That is the pill
// counts, the result a screen reader hears, where a read stopped, and why.

afterEach(() => {
  vi.useRealTimers();
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const BERLIN = filterView("v1", "Berlin contacts", "contacts", {
  and: [{ field: "city", op: "eq", value: "Berlin" }],
});
const FLEET = filterView("v2", "Fleet companies", "companies", {
  and: [{ field: "industry", op: "eq", value: "automotive" }],
});
const UNOPENABLE: SavedView = {
  id: "v-bare",
  owner_id: READER_ID,
  resource: "contacts",
  name: "Saved with no filter",
  query: {},
  version: 1,
};
const DINNER: List = {
  ...shortlist,
  id: "L-dinner",
  name: "Dinner guests",
  sharing: "private",
  owner_id: READER_ID,
};
const THEIRS: List = {
  ...liveList,
  id: "L-theirs",
  name: "Partner referrals",
  owner_id: OTHER_OWNER_ID,
};

const pill = (name: string) =>
  screen.getByRole("button", { name: new RegExp(`^${name}`) });

const announced = () =>
  screen.getAllByRole("status").map((node) => node.textContent);

/** The pause the result line waits for before it speaks, on a fake clock.
 * Not userEvent: Testing Library drains each event on a timer the fake clock holds. */
function settlePause() {
  act(() => vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS));
}

const search = (text: string) =>
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: text } });

describe("the type pills", () => {
  it("count what the search leaves, so a pill says 0 before it is pressed", async () => {
    const { wrapper } = mountFilters({ views: [BERLIN, FLEET] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    expect(
      within(pill(en["filters.tab.companies"])).getByText("1"),
    ).toBeTruthy();
    await user.type(screen.getByRole("searchbox"), "berlin");
    expect(
      within(pill(en["filters.tab.companies"])).getByText("0"),
    ).toBeTruthy();
    expect(
      within(pill(en["filters.tab.contacts"])).getByText("1"),
    ).toBeTruthy();
    expect(within(pill(en["filters.library.all"])).getByText("1")).toBeTruthy();
  });
});

describe("the result a screen reader hears", () => {
  it("is nothing on arrival, even under a cut the address holds", async () => {
    window.location.hash = "#/filters?q=berlin";
    const { wrapper } = mountFilters({ views: [BERLIN, FLEET] });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    expect(announced().every((said) => said === "")).toBe(true);
  });

  it("says how many rows a search leaves, then that nothing matched", async () => {
    const { wrapper } = mountFilters({ views: [BERLIN, FLEET] });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    vi.useFakeTimers();
    search("berlin");
    settlePause();
    const one = en["filters.library.viewsCount_one"].replace("{count}", "1");
    expect(announced()).toContain(one);
    search("berlinzzz");
    settlePause();
    const none = en["filters.library.noHits"].replace("{q}", "berlinzzz");
    expect(announced()).toContain(none);
  });

  it("says a pressed type that holds nothing in that type's words", async () => {
    const { wrapper } = mountFilters({ views: [BERLIN] });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    vi.useFakeTimers();
    fireEvent.click(pill(en["filters.tab.companies"]));
    settlePause();
    expect(announced()).toContain(en["filters.library.noTypeHits.companies"]);
  });
});

describe("a read the server cut short", () => {
  it("is said once per read: the saved views under the first group, the lists under the last", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN, FLEET],
      lists: [DINNER, THEIRS],
      truncated: true,
    });
    render(<FiltersScreen />, { wrapper });
    const views = en["filters.library.truncatedViews_other"].replace(
      "{count}",
      "2",
    );
    const lists = en["filters.library.truncatedLists_other"].replace(
      "{count}",
      "2",
    );
    const mine = await screen.findByRole("region", {
      name: en["filters.library.mine"],
    });
    const shared = screen.getByRole("region", {
      name: en["filters.library.shared"],
    });
    expect(await within(mine).findByText(views)).toBeInTheDocument();
    expect(within(mine).queryByText(lists)).toBeNull();
    expect(within(shared).getByText(lists)).toBeInTheDocument();
    expect(within(shared).queryByText(views)).toBeNull();
  });

  it("is said under the no-hits line when the cut leaves no group, since the match may be past the cap", async () => {
    window.location.hash = "#/filters?type=deals";
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN, FLEET],
      lists: [DINNER, THEIRS],
      truncated: true,
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.noTypeHits.deals"]),
    ).toBeInTheDocument();
    expect(screen.queryByRole("region")).toBeNull();
    for (const note of [
      en["filters.library.truncatedViews_other"],
      en["filters.library.truncatedLists_other"],
    ]) {
      expect(
        screen.getByText(note.replace("{count}", "2")),
      ).toBeInTheDocument();
    }
  });
});

describe("the archived switch's note", () => {
  it("says no list is archived when the whole lists read holds none", async () => {
    window.location.hash = "#/filters?archived=1";
    const { wrapper } = mountFilters({ listsOn: true, lists: [DINNER] });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.noneArchived"]),
    ).toBeInTheDocument();
  });

  it("says nothing when the server stopped at its cap on lists no screen here draws", async () => {
    window.location.hash = "#/filters?archived=1";
    const { wrapper } = mountFilters({ listsOn: true, views: [BERLIN] });
    const served = globalThis.fetch;
    vi.stubGlobal(
      "fetch",
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = input instanceof Request ? input.url : String(input);
        if (new URL(url, "https://x.local").pathname.endsWith("/lists")) {
          const vessels = { ...DINNER, entity_type: "ext:fleet:vessel" };
          return new Response(
            JSON.stringify({
              data: [vessels],
              page: { next_cursor: "more", has_more: true },
            }),
            { headers: { "Content-Type": "application/json" } },
          );
        }
        return served(input, init);
      },
    );
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(
        en["filters.library.truncatedLists_one"].replace("{count}", "1"),
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(en["filters.library.noneArchived"])).toBeNull();
  });

  it("says nothing when the lists read stopped at its cap, since one may be past it", async () => {
    window.location.hash = "#/filters?archived=1";
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [DINNER],
      truncated: true,
    });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(DINNER.name);
    expect(screen.queryByText(en["filters.library.noneArchived"])).toBeNull();
  });
});

describe("a read the server cut short, where no group is drawn", () => {
  it("is still said when a failed read hides every group", async () => {
    window.location.hash = "#/filters?type=deals";
    const { wrapper } = mountFilters({
      listsOn: true,
      listsFail: true,
      views: [BERLIN, FLEET],
      truncated: true,
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.listsFailed"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        en["filters.library.truncatedViews_other"].replace("{count}", "2"),
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(en["filters.library.noTypeHits.deals"]),
    ).toBeNull();
  });

  it("is said in place of the first-run note when every view the server sent is one the library cannot open", async () => {
    const { wrapper } = mountFilters({
      views: [UNOPENABLE],
      truncated: true,
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(
        en["filters.library.truncatedViews_one"].replace("{count}", "1"),
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(en["filters.library.viewsEmptyTitle"]),
    ).toBeNull();
  });

  it("is not said on a first run the server answered in full", async () => {
    const { wrapper } = mountFilters({ views: [UNOPENABLE] });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.viewsEmptyTitle"]),
    ).toBeInTheDocument();
    for (const note of [
      en["filters.library.truncatedViews_one"],
      en["filters.library.truncatedViews_other"],
    ]) {
      const [head, tail] = note.split("{count}");
      expect(
        screen.queryByText(
          (text) => text.startsWith(head) && text.endsWith(tail),
        ),
      ).toBeNull();
    }
  });
});

describe("a failed read's cause", () => {
  it("is the catalog's own line when the server sent only its status phrase", async () => {
    const { wrapper } = mountFilters({ listsOn: true, listsFail: true });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.listsFailed"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(en["filters.library.readFailedCause"]),
    ).toBeInTheDocument();
  });

  it("is the server's own words when it wrote some for a reader", async () => {
    const { wrapper } = mountFilters({ listsOn: true, views: [BERLIN] });
    const detail = "Lists are being moved. They are back in a minute.";
    const served = globalThis.fetch;
    vi.stubGlobal(
      "fetch",
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = input instanceof Request ? input.url : String(input);
        if (new URL(url, "https://x.local").pathname.endsWith("/lists")) {
          return new Response(
            JSON.stringify({
              title: "Service Unavailable",
              status: 503,
              detail,
            }),
            {
              status: 503,
              headers: { "Content-Type": "application/problem+json" },
            },
          );
        }
        return served(input, init);
      },
    );
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(detail)).toBeInTheDocument();
    expect(
      screen.queryByText(en["filters.library.readFailedCause"]),
    ).toBeNull();
  });
});
