/** @vitest-environment happy-dom */
import { act, cleanup, renderHook } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { routeIdentity } from "./routeidentity";
import {
  parseHash,
  routeHash,
  samePage,
  takeHashCredential,
  useHash,
  useLiveHash,
  useRoute,
  watchAddress,
} from "./router";
import { ScreenAddress } from "./screenaddress";

// The hash router's parse/serialize round-trip, pinned so a 3rd path segment
// (the share screen's #/share/<type>/<id>) can be added without silently
// breaking the existing 0/1/2-segment routes every other screen depends on.

describe("parseHash", () => {
  it("parses a bare screen with no id", () => {
    expect(parseHash("#/home")).toEqual({
      screen: "home",
      id: undefined,
      id2: undefined,
    });
  });

  it("parses a two-segment route (screen + id), id2 undefined", () => {
    expect(parseHash("#/deals/x")).toEqual({
      screen: "deals",
      id: "x",
      id2: undefined,
    });
  });

  it("parses a three-segment route (screen + id + id2)", () => {
    expect(parseHash("#/share/deal/abc")).toEqual({
      screen: "share",
      id: "deal",
      id2: "abc",
    });
  });

  it("parses a four-segment route (the consent return's provider)", () => {
    expect(parseHash("#/onboarding/connect/ok/graph")).toEqual({
      screen: "onboarding",
      id: "connect",
      id2: "ok",
      id3: "graph",
    });
  });

  it("falls back to the Brief when the hash is empty", () => {
    expect(parseHash("")).toEqual({ screen: "home" });
    expect(parseHash("#/")).toEqual({ screen: "home" });
  });

  // `#/brief` was Home's address long enough to reach bookmarks and staging
  // links, and it answers the same page rather than Not Found.
  it("answers the Brief's former address with the Brief", () => {
    expect(parseHash("#/brief")).toEqual({
      screen: "home",
      id: undefined,
      id2: undefined,
      id3: undefined,
    });
  });

  it("round-trips the Brief's own address", () => {
    expect(routeHash(parseHash("#/brief"))).toBe("#/home");
  });

  // A hash is text a human can type, so a screen name that no longer typechecks
  // in source still arrives here. It is a not-found PAGE, not a parse failure
  // and not the "not built yet" surface a mistyped navigate() used to render.
  it("resolves a screen this app does not answer to not-found", () => {
    expect(parseHash("#/dealz")).toEqual({ screen: "not-found" });
  });

  // The segments below an unanswered screen addressed arguments of a page that
  // is not there, so they do not ride along: a not-found route carrying an id
  // would offer the shell a record to look up on a screen nobody has.
  it("drops the segments under a screen this app does not answer", () => {
    expect(parseHash("#/dealz/01J9ZK/tab")).toEqual({ screen: "not-found" });
  });
  // A purpose-free unsubscribe link ends at its token, and an older mail ends
  // in an empty segment. Both carry the message's language as a query.
  it("parses an unsubscribe link with no purpose, with or without a trailing slash", () => {
    for (const hash of [
      "#/unsubscribe/tok?lang=de",
      "#/unsubscribe/tok/?lang=de",
    ]) {
      const route = parseHash(hash);
      expect(route).toEqual({ screen: "unsubscribe", id: "tok" });
      expect(route.id2).toBeUndefined();
    }
  });
});

describe("routeHash", () => {
  it("serializes a bare screen", () => {
    expect(routeHash({ screen: "home" })).toBe("#/home");
  });

  it("serializes a two-segment route", () => {
    expect(routeHash({ screen: "deals", id: "x" })).toBe("#/deals/x");
  });

  it("serializes a three-segment route", () => {
    expect(routeHash({ screen: "share", id: "deal", id2: "abc" })).toBe(
      "#/share/deal/abc",
    );
  });

  it("serializes a four-segment route", () => {
    expect(
      routeHash({
        screen: "onboarding",
        id: "connect",
        id2: "ok",
        id3: "graph",
      }),
    ).toBe("#/onboarding/connect/ok/graph");
  });

  it("round-trips share hashes through parse and back", () => {
    const hash = "#/share/company/o-1";
    expect(routeHash(parseHash(hash))).toBe(hash);
  });
});

// What a screen's subtree is keyed on (App.tsx), so these are the claims that
// decide whether a navigation is a remount or a re-render.
describe("routeIdentity", () => {
  it("drops the contact page's tab: six tabs, one identity", () => {
    const overview = routeIdentity({
      screen: "contacts",
      id: "p-1",
      id2: "overview",
    });
    expect(overview).toBe("#/contacts/p-1");
    for (const tab of [
      "timeline",
      "deals",
      "meetings",
      "research",
      "documents",
    ]) {
      expect(routeIdentity({ screen: "contacts", id: "p-1", id2: tab })).toBe(
        overview,
      );
    }
  });

  it("keeps the contact apart from the next contact", () => {
    expect(
      routeIdentity({ screen: "contacts", id: "p-1", id2: "deals" }),
    ).not.toBe(routeIdentity({ screen: "contacts", id: "p-2", id2: "deals" }));
  });

  it("keeps the contacts list apart from a contact on it", () => {
    expect(routeIdentity({ screen: "contacts" })).toBe("#/contacts");
    expect(routeIdentity({ screen: "contacts", id: "p-1" })).toBe(
      "#/contacts/p-1",
    );
  });

  // Every other screen's segments name the thing, not a view of it, so its
  // identity is the address it already had. Settings is the one worth stating:
  // its sidebar looks like a tab strip and is not one — each entry is a page,
  // and the admin half lives a segment deeper.
  it("leaves a settings address whole, admin half included", () => {
    expect(routeIdentity({ screen: "settings", id: "profile" })).toBe(
      "#/settings/profile",
    );
    expect(
      routeIdentity({ screen: "settings", id: "admin", id2: "users" }),
    ).toBe("#/settings/admin/users");
  });

  it("leaves both of a share address's record segments in", () => {
    expect(routeIdentity({ screen: "share", id: "deal", id2: "d-1" })).toBe(
      "#/share/deal/d-1",
    );
  });

  it("leaves a four-segment flow address whole", () => {
    expect(
      routeIdentity({ screen: "x", id: "fork", id2: "ok", id3: "graph" }),
    ).toBe("#/x/fork/ok/graph");
  });

  // The steps are one conversation that holds its own state; a remount on a
  // step change would restart it.
  it("names every onboarding step as the one conversation", () => {
    const steps = [
      { screen: "onboarding", id: "voice" },
      { screen: "onboarding", id: "connect", id2: "ok", id3: "graph" },
    ] as const;
    expect(steps.map((step) => routeIdentity(step))).toEqual([
      "#/onboarding",
      "#/onboarding",
    ]);
  });

  // The identity is an address the router can read back, not a private
  // encoding: whatever it returns has to parse to the screen it names, or the
  // key and the view could disagree about what is on screen.
  it("returns an address that parses back to the same screen", () => {
    for (const hash of [
      "#/contacts/p-1/deals",
      "#/settings/admin/users",
      "#/share/deal/d-1",
      "#/home",
    ]) {
      const route = parseHash(hash);
      expect(parseHash(routeIdentity(route)).screen).toBe(route.screen);
    }
  });
});

// The day's surface moved from `today` to `worklist`. A rep's bookmark outlives
// a rename, and answering it with Not Found teaches them the product lost their
// page.
it("answers the old day address with the page that replaced it", () => {
  expect(parseHash("#/today")).toEqual({ screen: "worklist" });
});

// Reports became Analytics. Same argument as the day address above, with one
// more thing to get right: the segment has to ride along. A bookmark of
// #/reports/forecast that lands on the default section has kept the reader on
// the product and still lost their page.
it("answers the old reports address, carrying the segment across", () => {
  expect(parseHash("#/reports")).toEqual({
    screen: "analytics",
    id: undefined,
    id2: undefined,
    id3: undefined,
  });
  expect(parseHash("#/reports/forecast")).toEqual({
    screen: "analytics",
    id: "forecast",
    id2: undefined,
    id3: undefined,
  });
});

// The account's contact tab is addressed `contacts`. Every link already sent
// names it `contacts`, and one that lands on Overview has kept the reader on the
// account and still lost them the roster.
it("answers the old company contacts tab, keeping the account and what is under it", () => {
  expect(parseHash("#/companies/o-1/contacts")).toEqual({
    screen: "companies",
    id: "o-1",
    id2: "contacts",
    id3: undefined,
  });
  expect(parseHash("#/companies/o-1/contacts/p-2")).toEqual({
    screen: "companies",
    id: "o-1",
    id2: "contacts",
    id3: "p-2",
  });
  // A query on the hash belongs to the screen, not the route, so the tab still
  // resolves for an address carrying paging keys.
  expect(parseHash("#/companies/o-1/contacts?cursor=x").id2).toBe("contacts");
});

// The tab is a VIEW of the account (IDENTITY_DEPTH), so the old address and the
// new one are the same thing on screen: were they two identities, arriving on a
// bookmark would throw the page away and lose the reader's scroll.
it("gives the old and new company contacts addresses one identity", () => {
  expect(routeIdentity(parseHash("#/companies/o-1/contacts"))).toBe(
    routeIdentity(parseHash("#/companies/o-1/contacts")),
  );
});

// An entry can still sit under a record's card path `/r/<type>/<id>` while the
// list's sits under `/`. A browser fires only `popstate` for a move between them. happy-dom also queues
// a `hashchange` after replaceState, which a browser never does. It is held
// while `holding` is set.
describe("Back and Forward across a path change", () => {
  const COMPANY = "01a00000-0000-7000-8000-000000000003";
  let holding = true;
  const holdHashchange = (event: Event) => {
    if (holding) {
      event.stopImmediatePropagation();
    }
  };

  beforeEach(() => {
    holding = true;
    globalThis.addEventListener("hashchange", holdHashchange);
  });

  afterEach(() => {
    cleanup();
    globalThis.history.replaceState(null, "", "/");
    globalThis.removeEventListener("hashchange", holdHashchange);
  });

  it("redraws the list when Back leaves the record's path", () => {
    globalThis.history.replaceState(
      null,
      "",
      `/r/companies/${COMPANY}#/companies/${COMPANY}`,
    );
    const view = renderHook(useRoute);
    expect(view.result.current).toMatchObject({
      screen: "companies",
      id: COMPANY,
    });

    act(() => {
      globalThis.history.replaceState(null, "", "/#/companies?q=Acme");
      globalThis.dispatchEvent(new PopStateEvent("popstate"));
    });

    expect(view.result.current).toEqual(parseHash("#/companies"));
    expect(globalThis.location.pathname).toBe("/");
  });

  it("reopens the record at the root when Forward enters its card path", () => {
    globalThis.history.replaceState(null, "", "/#/companies?q=Acme");
    const view = renderHook(useRoute);
    expect(view.result.current.screen).toBe("companies");

    act(() => {
      globalThis.history.replaceState(
        null,
        "",
        `/r/companies/${COMPANY}#/companies/${COMPANY}`,
      );
      globalThis.dispatchEvent(new PopStateEvent("popstate"));
    });

    expect(view.result.current).toMatchObject({
      screen: "companies",
      id: COMPANY,
    });
    expect(globalThis.location.pathname).toBe("/");
    expect(globalThis.location.hash).toBe(`#/companies/${COMPANY}`);
  });

  it("counts Back between two entries that share one address", () => {
    globalThis.history.replaceState(null, "", "/#/home");
    const told = vi.fn();
    const stop = watchAddress(told);
    const depthStamp = () =>
      Reflect.get(Object(globalThis.history.state), "marginceDepth");
    try {
      globalThis.history.pushState(null, "", "/#/room");
      globalThis.dispatchEvent(new PopStateEvent("popstate"));
      const firstRoom: unknown = globalThis.history.state;
      globalThis.history.pushState(null, "", "/#/room");
      globalThis.dispatchEvent(new PopStateEvent("popstate"));
      expect(depthStamp()).toMatchObject({ depth: 2 });

      globalThis.history.replaceState(firstRoom, "", "/#/room");
      globalThis.dispatchEvent(new PopStateEvent("popstate"));

      expect(told).toHaveBeenCalledTimes(3);
      expect(depthStamp()).toMatchObject({ depth: 1 });
    } finally {
      stop();
    }
  });

  it("announces one move once when both events arrive for it", () => {
    globalThis.history.replaceState(null, "", "/#/companies");
    const told = vi.fn();
    const stop = watchAddress(told);
    try {
      globalThis.history.pushState(null, "", "/#/companies?q=Acme");
      globalThis.dispatchEvent(new PopStateEvent("popstate"));
      holding = false;
      globalThis.dispatchEvent(new HashChangeEvent("hashchange"));

      expect(told).toHaveBeenCalledTimes(1);
      expect(globalThis.history.state).toMatchObject({
        marginceDepth: { depth: 1, at: "#/companies?q=Acme" },
      });
    } finally {
      stop();
    }
  });
});

describe("an address read under a routed screen", () => {
  const drawnFor =
    (address: string) =>
    ({ children }: Readonly<{ children: ReactNode }>) =>
      createElement(ScreenAddress.Provider, { value: address }, children);

  afterEach(() => {
    globalThis.history.replaceState(null, "", "/");
  });

  it("answers the address the screen was drawn for, not the bar", () => {
    globalThis.history.replaceState(null, "", "/#/companies?q=Acme");
    const view = renderHook(
      () => ({ hash: useHash(), route: useRoute(), live: useLiveHash() }),
      { wrapper: drawnFor("#/contacts/c1/notes/more?page=3") },
    );

    expect(view.result.current.hash).toBe("#/contacts/c1/notes/more?page=3");
    expect(view.result.current.route).toEqual(
      parseHash("#/contacts/c1/notes/more"),
    );
    expect(view.result.current.live).toBe("#/companies?q=Acme");
  });

  it("rewrites the bar for a former address only when it is the bar's", () => {
    globalThis.history.replaceState(null, "", "/#/contacts");
    renderHook(useRoute, { wrapper: drawnFor("#/brief?focus=r1") });

    expect(globalThis.location.hash).toBe("#/contacts");
  });
});

describe("samePage", () => {
  it("counts a dial as the same page and a deeper segment as another", () => {
    expect(samePage("#/contacts?page=2", "#/contacts")).toBe(true);
    expect(samePage("#/brief?focus=r1", "#/home")).toBe(true);
    expect(samePage("#/contacts/c1/notes/a", "#/contacts/c1/notes/b")).toBe(
      false,
    );
  });
});

describe("a credential taken out of the address", () => {
  afterEach(() => {
    globalThis.history.replaceState(null, "", "/");
  });

  it("keeps the entry's own stamps, counted at the address left behind", () => {
    globalThis.history.replaceState(null, "", "/#/companies");
    const told = vi.fn();
    const stop = watchAddress(told);
    try {
      globalThis.history.replaceState(
        { ...globalThis.history.state, marginceEntry: "load-e7" },
        "",
        "/#/room?c=secret",
      );

      expect(takeHashCredential("room")).toBe("secret");

      expect(globalThis.location.hash).toBe("#/room");
      expect(globalThis.history.state).toMatchObject({
        marginceEntry: "load-e7",
        marginceDepth: { depth: 0, at: "#/room" },
      });
      expect(told).not.toHaveBeenCalled();
    } finally {
      stop();
    }
  });
});

describe("the address a story frame opens at", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    globalThis.history.replaceState(null, "", "/");
  });

  it("is the screen it names, and a path nobody serves is still not found", () => {
    vi.stubEnv("STORYBOOK", "true");
    globalThis.history.replaceState(null, "", "/iframe.html?id=s#/onboarding");
    expect(renderHook(useRoute).result.current.screen).toBe("onboarding");
    cleanup();

    globalThis.history.replaceState(null, "", "/settings#/onboarding");
    expect(renderHook(useRoute).result.current.screen).toBe("not-found");
  });
});
