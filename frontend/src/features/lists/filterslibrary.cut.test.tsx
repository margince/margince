/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { List } from "../../lib/lists.queries";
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
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    await user.type(screen.getByRole("searchbox"), "berlin");
    const one = en["filters.library.viewsCount_one"].replace("{count}", "1");
    await vi.waitFor(() => expect(announced()).toContain(one));
    await user.type(screen.getByRole("searchbox"), "zzz");
    const none = en["filters.library.noHits"].replace("{q}", "berlinzzz");
    await vi.waitFor(() => expect(announced()).toContain(none));
  });

  it("says a pressed type that holds nothing in that type's words", async () => {
    const { wrapper } = mountFilters({ views: [BERLIN] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    await user.click(pill(en["filters.tab.companies"]));
    await vi.waitFor(() =>
      expect(announced()).toContain(en["filters.library.noTypeHits.companies"]),
    );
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
