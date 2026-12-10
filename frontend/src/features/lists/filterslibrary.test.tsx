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
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SEARCH_DEBOUNCE_MS } from "../../design-system/debouncedsearch";
import { en } from "../../i18n/en";
import type { List } from "../../lib/lists.queries";
import {
  liveList,
  liveVocabulary,
  OTHER_OWNER_ID,
  READER_ID,
  shortlist,
  TEAM_ID,
} from "../../testing/lists.fixtures";
import { meFixture } from "../../testing/mefixture";
import { FiltersScreen } from "./filters";
import { filterView, mountFilters, type Sent } from "./filters.testkit";

// The page `#/filters` opens on: one library of every saved view and list,
// fed by one read of each, cut by what the address holds, and never a builder.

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
const BUILDS: List = {
  ...liveList,
  id: "L-builds",
  name: "Open builds",
  entity_type: "project",
  purpose: "Projects still being delivered",
};

const reads = (seen: readonly Sent[], path: string) =>
  seen
    .filter((sent) => sent.method === "GET")
    .map((sent) => new URL(sent.url, "https://x.local"))
    .filter((url) => url.pathname.endsWith(path));

const region = (name: string) => screen.getByRole("region", { name });

/** Types a search and lets the pause pass that sends it to the server. */
const searchPaused = (value: string) => {
  vi.useFakeTimers();
  fireEvent.change(screen.getByRole("searchbox"), { target: { value } });
  act(() => {
    vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
  });
  vi.useRealTimers();
};

/** Holds every read `held` picks until `answer` is called. */
const holdRead = (held: (url: URL) => boolean) => {
  let answer = () => {};
  const answered = new Promise<void>((resolve) => {
    answer = resolve;
  });
  let asked = false;
  const served = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = input instanceof Request ? input.url : String(input);
      if (held(new URL(url, "https://x.local"))) {
        asked = true;
        await answered;
      }
      return served(input, init);
    },
  );
  return { answer, asked: () => asked };
};

/** Holds the server's answer to a search for `word` until `answer` is called. */
const holdSearch = (word: string) =>
  holdRead((url) => url.searchParams.get("q") === word);

const NOTHING_ZZZ = en["filters.library.noHits"].replace("{q}", "zzz");

const SHOW_ARCHIVED = { name: en["list.showArchived"] };

/** A group's count as a screen reader hears it, noun included. */
const counted = (count: number) =>
  en["filters.library.itemsCount_other"].replace("{count}", String(count));
const countedOne = en["filters.library.itemsCount_one"].replace("{count}", "1");

describe("before the session answers", () => {
  it("shows one pending body, and neither layout", async () => {
    const { wrapper } = mountFilters({
      meAnswered: new Promise(() => {}),
      views: [BERLIN],
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.loading"]),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(screen.queryByText(en["filters.library.firstRunTitle"])).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["filters.addClause"] }),
    ).toBeNull();
  });

  it("heads an opened list as the list page it is about to be", async () => {
    const { wrapper } = mountFilters({ meAnswered: new Promise(() => {}) });
    render(<FiltersScreen list={liveList.id} />, { wrapper });
    expect(
      await screen.findByRole("heading", { level: 1, name: en["lists.page"] }),
    ).toBeInTheDocument();
    expect(screen.getByText(en["lists.loading"])).toBeInTheDocument();
  });
});

describe("with lists on", () => {
  it("reads every view and every list once, and groups them by who owns them", async () => {
    const { seen, wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN, FLEET],
      lists: [DINNER, liveList, shortlist, THEIRS],
    });
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(liveList.name)).toBeInTheDocument();
    const lists = reads(seen, "/lists");
    expect(lists).toHaveLength(1);
    expect(lists[0].searchParams.has("sharing")).toBe(false);
    const views = reads(seen, "/views");
    expect(views).toHaveLength(1);
    expect(views[0].searchParams.has("resource")).toBe(false);
    const mine = region(en["filters.library.mine"]);
    expect(within(mine).getByText(BERLIN.name)).toBeInTheDocument();
    expect(within(mine).getByText(DINNER.name)).toBeInTheDocument();
    expect(within(mine).getByText(liveList.name)).toBeInTheDocument();
    expect(within(mine).getByText(counted(4))).toBeInTheDocument();
    const shared = region(en["filters.library.shared"]);
    expect(within(shared).getByText(shortlist.name)).toBeInTheDocument();
    expect(within(shared).getByText(THEIRS.name)).toBeInTheDocument();
    expect(within(shared).getByText(counted(2))).toBeInTheDocument();
  });

  it("files a team list the reader made under their own group, saying who can find it", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [liveList, THEIRS],
      teams: { [TEAM_ID]: "Team Germany" },
    });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(liveList.name);
    const mine = region(en["filters.library.mine"]);
    const shared = region(en["filters.library.shared"]);
    const own = within(mine).getByRole("row", {
      name: (name) => name.includes(liveList.name),
    });
    expect(
      within(own).getByText(en["lists.audience.yourTeams"]),
    ).toBeInTheDocument();
    expect(
      within(mine).getByRole("columnheader", {
        name: en["lists.sharingLabel"],
      }),
    ).toBeInTheDocument();
    expect(within(shared).queryByText(liveList.name)).toBeNull();
    expect(within(shared).getByText(THEIRS.name)).toBeInTheDocument();
    expect(within(mine).queryByText(THEIRS.name)).toBeNull();
    expect(within(mine).getByText(countedOne)).toBeInTheDocument();
    expect(within(shared).getByText(countedOne)).toBeInTheDocument();
  });

  it("says each group is empty in its own words when the reader owns every list", async () => {
    const { wrapper } = mountFilters({ listsOn: true, lists: [liveList] });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(liveList.name);
    const shared = region(en["filters.library.shared"]);
    expect(
      within(shared).getByText(en["filters.library.sharedEmpty"]),
    ).toBeInTheDocument();
    expect(within(shared).getByText(counted(0))).toBeInTheDocument();
    expect(
      within(region(en["filters.library.mine"])).queryByText(
        en["filters.library.mineEmpty"],
      ),
    ).toBeNull();
  });

  it("opens on one note naming the three kinds, with nothing to search, when nothing is saved", async () => {
    const { wrapper } = mountFilters({ listsOn: true });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.firstRunTitle"]),
    ).toBeInTheDocument();
    expect(screen.getByText(en["filters.library.firstRunBody"])).toBeVisible();
    const kinds = within(screen.getByRole("list")).getAllByRole("listitem");
    expect(kinds.map((kind) => kind.textContent)).toEqual([
      `${en["filters.library.kindView"]} ${en["filters.library.explainView"]}`,
      `${en["lists.kind.live"]} ${en["filters.library.explainLive"]}`,
      `${en["lists.kind.shortlist"]} ${en["filters.library.explainShortlist"]}`,
    ]);
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(
      screen.queryByRole("group", { name: en["filters.objectLabel"] }),
    ).toBeNull();
    expect(screen.queryByRole("button", SHOW_ARCHIVED)).toBeNull();
    expect(
      screen.getByRole("button", {
        name: en["filters.library.showArchivedLists"],
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["lists.newShortlist"] }),
    ).toBeInTheDocument();
  });

  it("starts the first filter in one press on the record type it is over", async () => {
    const { wrapper } = mountFilters({ listsOn: true });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(en["filters.library.firstRunTitle"]);
    expect(screen.getByText(en["filters.library.whichRecords"])).toBeVisible();
    await user.click(
      screen.getByRole("button", { name: en["filters.tab.companies"] }),
    );
    expect(window.location.hash).toBe("#/filters/companies");
  });
});

describe("with lists off", () => {
  it("draws the saved views alone, and asks nothing of /lists", async () => {
    const { seen, wrapper } = mountFilters({ views: [BERLIN] });
    render(<FiltersScreen />, { wrapper });
    const views = await screen.findByRole("region", {
      name: en["filters.library.views"],
    });
    expect(await within(views).findByText(BERLIN.name)).toBeInTheDocument();
    expect(reads(seen, "/lists")).toHaveLength(0);
    expect(
      within(views).queryByRole("columnheader", { name: en["lists.col.kind"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["lists.newShortlist"] }),
    ).toBeNull();
    expect(screen.queryByRole("button", SHOW_ARCHIVED)).toBeNull();
    expect(
      screen.queryByRole("region", { name: en["filters.library.mine"] }),
    ).toBeNull();
  });

  it("says how a first view comes to exist when there is none", async () => {
    const { wrapper } = mountFilters({});
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.viewsEmptyTitle"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(en["filters.library.viewsEmptyBody"]),
    ).toBeVisible();
    expect(
      within(screen.getByRole("list")).getAllByRole("listitem"),
    ).toHaveLength(1);
    expect(screen.queryByText(en["filters.library.explainLive"])).toBeNull();
  });

  it("is what an address it does not recognise opens", async () => {
    const { seen, wrapper } = mountFilters({});
    render(<FiltersScreen id="widgets" />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.viewsEmptyTitle"]),
    ).toBeInTheDocument();
    expect(seen.some((sent) => sent.url.includes("/filters/vocabulary"))).toBe(
      false,
    );
  });
});

describe("the cut", () => {
  it("narrows to a record type in the address, and the verb follows it", async () => {
    window.location.hash = "#/filters?ask=1";
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN, FLEET],
      lists: [liveList],
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    await user.click(screen.getByRole("button", { name: /^Companies/ }));
    expect(window.location.hash).toBe("#/filters?ask=1&type=companies");
    expect(screen.queryByText(BERLIN.name)).toBeNull();
    expect(screen.getByText(FLEET.name)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: en["filters.new.companies"] }),
    );
    expect(window.location.hash).toBe("#/filters/companies");
  });

  it("asks which records a new filter is for, and Escape asks nothing", async () => {
    const { wrapper } = mountFilters({ listsOn: true, views: [BERLIN] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    await user.click(
      screen.getByRole("button", { name: en["filters.library.newFilter"] }),
    );
    const picker = screen.getByRole("region", {
      name: en["filters.library.newFilter"],
    });
    expect(
      within(picker).getByText(en["filters.library.whichRecords"]),
    ).toBeVisible();
    await user.keyboard("{Escape}");
    expect(screen.queryByText(en["filters.library.whichRecords"])).toBeNull();
    expect(window.location.hash).toBe("");
    await user.click(
      screen.getByRole("button", { name: en["filters.library.newFilter"] }),
    );
    await user.click(
      within(
        screen.getByRole("region", { name: en["filters.library.newFilter"] }),
      ).getByRole("button", { name: en["filters.tab.deals"] }),
    );
    expect(window.location.hash).toBe("#/filters/deals");
  });

  it("keeps asking which records under Projects, where no filter is built", async () => {
    window.location.hash = "#/filters?type=projects";
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [BUILDS, liveList],
    });
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(BUILDS.name)).toBeInTheDocument();
    expect(screen.queryByText(liveList.name)).toBeNull();
    expect(
      screen.getByRole("button", { name: en["filters.library.newFilter"] }),
    ).toHaveAttribute("aria-expanded", "false");
  });

  it("says a search found nothing, and clearing it brings the rows back", async () => {
    const { wrapper } = mountFilters({ views: [BERLIN] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(BERLIN.name);
    await user.type(screen.getByRole("searchbox"), "zzz");
    expect(screen.getByText(NOTHING_ZZZ)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: en["filters.library.clearSearch"] }),
    );
    expect(screen.getByText(BERLIN.name)).toBeInTheDocument();
    expect(window.location.hash).not.toContain("q=");
    expect(screen.getByRole("searchbox")).toHaveFocus();
  });

  it("says a pill holds nothing, and Show all brings the rows back", async () => {
    window.location.hash = "#/filters?type=leads";
    const { wrapper } = mountFilters({ views: [BERLIN] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.noTypeHits.leads"]),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: en["list.showAll"] }));
    expect(screen.getByText(BERLIN.name)).toBeInTheDocument();
    expect(screen.getByRole("searchbox")).toHaveFocus();
  });

  it("says a search under a pill found nothing, and one verb clears both", async () => {
    window.location.hash = "#/filters?q=zzz&type=contacts";
    const { wrapper } = mountFilters({ views: [BERLIN] });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(NOTHING_ZZZ)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["filters.library.clearSearch"] }),
    ).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: en["filters.library.clearSearchAndType"],
      }),
    );
    expect(screen.getByText(BERLIN.name)).toBeInTheDocument();
    expect(window.location.hash).not.toMatch(/q=|type=/);
    expect(screen.getByRole("searchbox")).toHaveFocus();
  });

  it("draws the search, types and archived toggle at once, before the lists answer", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      lists: [liveList],
    });
    const lists = holdRead((url) => url.pathname.endsWith("/lists"));
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(BERLIN.name)).toBeInTheDocument();
    expect(screen.getByRole("searchbox")).toBeInTheDocument();
    expect(
      screen.getByRole("group", { name: en["filters.objectLabel"] }),
    ).toBeInTheDocument();
    const toggle = screen.getByRole("button", SHOW_ARCHIVED);
    expect(toggle).toHaveAttribute("aria-pressed", "false");
    lists.answer();
    expect(await screen.findByText(liveList.name)).toBeInTheDocument();
    expect(screen.getByRole("button", SHOW_ARCHIVED)).toBe(toggle);
  });

  it("is restored from the address, so Back returns to it", async () => {
    window.location.hash = "#/filters?q=berlin&type=contacts";
    const { wrapper } = mountFilters({
      views: [
        BERLIN,
        FLEET,
        filterView("v3", "Hamburg contacts", "contacts", {
          and: [{ field: "city", op: "eq", value: "Hamburg" }],
        }),
      ],
    });
    render(<FiltersScreen />, { wrapper });
    expect(await screen.findByText(BERLIN.name)).toBeInTheDocument();
    expect(screen.queryByText(FLEET.name)).toBeNull();
    expect(screen.queryByText("Hamburg contacts")).toBeNull();
    expect(screen.getByRole("searchbox")).toHaveValue("berlin");
  });
});

describe("a read that fails", () => {
  it("says so once above the groups, and leaves the saved views standing", async () => {
    const { seen, wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      listsFail: true,
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    const mine = await screen.findByRole("region", {
      name: en["filters.library.mine"],
    });
    expect(await within(mine).findByText(BERLIN.name)).toBeInTheDocument();
    expect(screen.getAllByText(en["filters.library.listsFailed"])).toHaveLength(
      1,
    );
    expect(
      within(mine).queryByText(en["filters.library.listsFailed"]),
    ).toBeNull();
    expect(
      screen.queryByRole("region", { name: en["filters.library.shared"] }),
    ).toBeNull();
    const before = reads(seen, "/lists").length;
    await user.click(screen.getByRole("button", { name: en["common.retry"] }));
    await vi.waitFor(() =>
      expect(reads(seen, "/lists").length).toBeGreaterThan(before),
    );
  });

  it("says the saved views did not load, and keeps the lists that did", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [DINNER],
      viewsFail: true,
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.viewsFailed"]),
    ).toBeInTheDocument();
    expect(
      await within(region(en["filters.library.mine"])).findByText(DINNER.name),
    ).toBeInTheDocument();
  });

  it("says both failed reads in one notice whose Retry asks both again, and draws no empty group", async () => {
    const { seen, wrapper } = mountFilters({
      listsOn: true,
      listsFail: true,
      viewsFail: true,
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.readsFailed"]),
    ).toBeInTheDocument();
    expect(screen.queryByText(en["filters.library.viewsFailed"])).toBeNull();
    expect(screen.queryByText(en["filters.library.listsFailed"])).toBeNull();
    expect(
      screen.getByText(en["filters.library.readFailedCause"]),
    ).toBeInTheDocument();
    expect(screen.queryByRole("region")).toBeNull();
    const views = reads(seen, "/views").length;
    const lists = reads(seen, "/lists").length;
    await user.click(screen.getByRole("button", { name: en["common.retry"] }));
    await vi.waitFor(() => {
      expect(reads(seen, "/views").length).toBeGreaterThan(views);
      expect(reads(seen, "/lists").length).toBeGreaterThan(lists);
    });
    expect(screen.queryByText(en["filters.library.firstRunTitle"])).toBeNull();
  });

  it("claims no empty pill, and offers no archived toggle, while a read is refused", async () => {
    window.location.hash = "#/filters?type=companies";
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      listsFail: true,
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.listsFailed"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(en["filters.library.noTypeHits.companies"]),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: en["filters.library.all"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["filters.tab.companies"] }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", SHOW_ARCHIVED)).toBeNull();
  });
});

describe("a read the server cut short", () => {
  it("says so, drops the counts, and takes a paused search to the server", async () => {
    const { seen, wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      lists: [shortlist, liveList],
      listsCap: 1,
    });
    render(<FiltersScreen />, { wrapper });
    const caption = en["filters.library.truncatedLists_one"].replace(
      "{count}",
      "1",
    );
    expect(await screen.findByText(caption)).toBeInTheDocument();
    const uncounted = () =>
      screen.getByRole("button", { name: en["filters.library.all"] });
    expect(uncounted()).toBeInTheDocument();
    expect(
      region(en["filters.library.mine"]).querySelector(".t-num"),
    ).toBeNull();
    const searched = () =>
      reads(seen, "/lists").flatMap((url) => url.searchParams.getAll("q"));
    // Typed faster than the pause, so only the word the reader stopped on goes.
    vi.useFakeTimers();
    const box = screen.getByRole("searchbox");
    fireEvent.change(box, { target: { value: "qui" } });
    fireEvent.change(box, { target: { value: "quiet" } });
    act(() => {
      vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
    });
    vi.useRealTimers();
    expect(await screen.findByText(liveList.name)).toBeInTheDocument();
    expect(searched()).toEqual(["quiet"]);
    // Found in full, yet the library itself is still past its cap.
    expect(screen.getByText(caption)).toBeInTheDocument();
    expect(uncounted()).toBeInTheDocument();
  });

  it("keeps a held row its caption matches, beside what the server found", async () => {
    // No purpose, so the row's caption is its filter, which the server never searches.
    const accounts: List = {
      ...liveList,
      id: "L-accounts",
      name: "Key accounts",
      purpose: "",
      definition: {
        and: [{ field: "industry", op: "eq", value: "Manufacturing" }],
      },
    };
    const partners: List = {
      ...shortlist,
      id: "L-partners",
      name: "Manufacturing partners",
    };
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [accounts, partners],
      listsCap: 1,
      vocabularies: { company: liveVocabulary },
    });
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText("Industry is Manufacturing"),
    ).toBeInTheDocument();
    searchPaused("manufacturing");
    expect(await screen.findByText(partners.name)).toBeInTheDocument();
    expect(screen.getByText(accounts.name)).toBeInTheDocument();
  });

  it("says nothing matched only once the server has answered the search", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [shortlist, liveList],
      listsCap: 1,
    });
    const search = holdSearch("zzz");
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(shortlist.name);
    vi.useFakeTimers();
    fireEvent.change(screen.getByRole("searchbox"), {
      target: { value: "zzz" },
    });
    // Inside the pause, and then while the search is out.
    expect(screen.getByText(en["filters.searching"])).toBeInTheDocument();
    expect(screen.queryByText(NOTHING_ZZZ)).toBeNull();
    act(() => {
      vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
    });
    vi.useRealTimers();
    await vi.waitFor(() => expect(search.asked()).toBe(true));
    expect(screen.getByText(en["filters.searching"])).toBeInTheDocument();
    expect(screen.queryByText(NOTHING_ZZZ)).toBeNull();
    search.answer();
    expect(await screen.findByText(NOTHING_ZZZ)).toBeInTheDocument();
    expect(screen.queryByText(en["filters.searching"])).toBeNull();
  });

  it("does not take the previous search's answer as this one's", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [shortlist, liveList],
      listsCap: 1,
    });
    const search = holdSearch("zzz");
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(shortlist.name);
    searchPaused("quiet");
    expect(await screen.findByText(liveList.name)).toBeInTheDocument();
    searchPaused("zzz");
    await vi.waitFor(() => expect(search.asked()).toBe(true));
    expect(screen.getByText(en["filters.searching"])).toBeInTheDocument();
    expect(screen.queryByText(NOTHING_ZZZ)).toBeNull();
    search.answer();
    expect(await screen.findByText(NOTHING_ZZZ)).toBeInTheDocument();
  });

  it("keeps the search and its way back when the server finds nothing", async () => {
    const { client, wrapper } = mountFilters({
      listsOn: true,
      lists: [shortlist, liveList],
      listsCap: 1,
    });
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(shortlist.name);
    searchPaused("zzz");
    await waitFor(() =>
      expect(
        client.getQueryState([
          "lists",
          "all",
          { q: "zzz", includeArchived: false },
        ])?.status,
      ).toBe("success"),
    );
    expect(screen.queryByText(en["filters.library.firstRunTitle"])).toBeNull();
    expect(screen.getByRole("searchbox")).toHaveValue("zzz");
    expect(
      screen.getByRole("button", { name: en["filters.library.clearSearch"] }),
    ).toBeInTheDocument();
  });
});

describe("archived lists", () => {
  it("are asked for on request, marked, and put away again", async () => {
    const old: List = {
      ...shortlist,
      id: "L-old",
      name: "Old campaign",
      archived_at: "2026-09-01T00:00:00Z",
    };
    let answer = () => {};
    const { seen, wrapper } = mountFilters({
      listsOn: true,
      lists: [liveList, old],
      archivedAnswered: new Promise((resolve) => {
        answer = resolve;
      }),
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(liveList.name);
    expect(screen.queryByText(old.name)).toBeNull();
    await user.click(screen.getByRole("button", SHOW_ARCHIVED));
    // The rows held stay up while the archived ones are asked for.
    expect(screen.getByText(liveList.name)).toBeInTheDocument();
    expect(screen.queryByText(en["filters.library.loading"])).toBeNull();
    answer();
    const row = (await screen.findByText(old.name)).closest(
      "tr",
    ) as HTMLElement;
    expect(within(row).getByText(en["record.archived"])).toBeInTheDocument();
    expect(
      reads(seen, "/lists").some(
        (url) => url.searchParams.get("include_archived") === "true",
      ),
    ).toBe(true);
    expect(screen.getByRole("button", SHOW_ARCHIVED)).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  });

  it("are waited for, not called nothing, when the live library is empty", async () => {
    const old: List = {
      ...shortlist,
      id: "L-old",
      name: "Old campaign",
      archived_at: "2026-09-01T00:00:00Z",
    };
    let answer = () => {};
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [old],
      archivedAnswered: new Promise((resolve) => {
        answer = resolve;
      }),
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    expect(
      await screen.findByText(en["filters.library.firstRunTitle"]),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", SHOW_ARCHIVED)).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: en["filters.library.showArchivedLists"],
      }),
    );
    expect(
      await screen.findByRole("button", { name: en["list.showArchived"] }),
    ).toHaveFocus();
    expect(
      await screen.findAllByText(en["filters.library.loading"]),
    ).not.toHaveLength(0);
    expect(screen.queryByText(en["filters.library.firstRunTitle"])).toBeNull();
    answer();
    expect(await screen.findByText(old.name)).toBeInTheDocument();
  });
});

describe("a group while the archived toggle's read is out", () => {
  it("says it holds nothing only once the fresh read answers with nothing", async () => {
    let answer = () => {};
    const { wrapper } = mountFilters({
      listsOn: true,
      lists: [liveList],
      archivedAnswered: new Promise((resolve) => {
        answer = resolve;
      }),
    });
    const user = userEvent.setup();
    render(<FiltersScreen />, { wrapper });
    await screen.findByText(liveList.name);
    expect(
      screen.getByText(en["filters.library.sharedEmpty"]),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", SHOW_ARCHIVED));
    expect(screen.getByText(liveList.name)).toBeInTheDocument();
    expect(screen.queryByText(en["filters.library.sharedEmpty"])).toBeNull();
    answer();
    expect(
      await screen.findByText(en["filters.library.sharedEmpty"]),
    ).toBeInTheDocument();
  });
});

describe("a group's own address", () => {
  it("lands on the reader's own group for #/filters/lists when it holds one of their lists", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      lists: [liveList, THEIRS],
    });
    render(<FiltersScreen id="lists" />, { wrapper });
    await screen.findByText(liveList.name);
    await vi.waitFor(() =>
      expect(region(en["filters.library.mine"]).parentElement).toHaveFocus(),
    );
  });

  it("lands on the shared group for #/filters/lists when the reader owns no list", async () => {
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      lists: [THEIRS],
    });
    render(<FiltersScreen id="lists" />, { wrapper });
    await screen.findByText(THEIRS.name);
    await vi.waitFor(() =>
      expect(region(en["filters.library.shared"]).parentElement).toHaveFocus(),
    );
  });

  it("lands on the first-run plate for #/filters/lists when nothing is saved", async () => {
    const { wrapper } = mountFilters({ listsOn: true });
    render(<FiltersScreen id="lists" />, { wrapper });
    const plate = await screen.findByText(en["filters.library.firstRunTitle"]);
    await vi.waitFor(() =>
      expect(plate.closest('[data-testid="library-anchor"]')).toHaveFocus(),
    );
  });

  it("lands on the reader's own group for #/filters/lists when the cut leaves the shared one out", async () => {
    window.location.hash = "#/filters/lists?type=contacts";
    const { wrapper } = mountFilters({
      listsOn: true,
      views: [BERLIN],
      lists: [THEIRS],
    });
    render(<FiltersScreen id="lists" />, { wrapper });
    await screen.findByText(BERLIN.name);
    expect(
      screen.queryByRole("region", { name: en["filters.library.shared"] }),
    ).toBeNull();
    await vi.waitFor(() =>
      expect(region(en["filters.library.mine"]).parentElement).toHaveFocus(),
    );
  });

  it("lands on the reader's own group for #/filters/views, when both reads were already held", async () => {
    const { client, wrapper } = mountFilters({ listsOn: true });
    client.setQueryData(
      ["me"],
      meFixture({ settingsAvailability: { lists: true } }),
    );
    client.setQueryData(["views", "all"], {
      views: [BERLIN],
      truncated: false,
    });
    client.setQueryData(["lists", "all", { includeArchived: false }], {
      data: [THEIRS],
      page: { has_more: false },
    });
    render(<FiltersScreen id="views" />, { wrapper });
    await vi.waitFor(() =>
      expect(region(en["filters.library.mine"]).parentElement).toHaveFocus(),
    );
  });

  it("sends #/lists, which names no list, to the library's lists without a history entry", async () => {
    window.location.hash = "#/lists";
    const length = window.history.length;
    const { wrapper } = mountFilters({ listsOn: true });
    render(<FiltersScreen list="" />, { wrapper });
    await vi.waitFor(() =>
      expect(window.location.hash).toBe("#/filters/lists"),
    );
    expect(window.history.length).toBe(length);
  });
});
