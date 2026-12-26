/** @vitest-environment happy-dom */
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterAll, afterEach, describe, expect, it, vi } from "vitest";
import { House } from "../design-system/icons";
import { en } from "../i18n/en";
import { findExtension, unitTitle } from "../lib/extensions";
import {
  navigate,
  parseHash,
  type Route,
  samePage,
  useHash,
} from "../lib/router";
import { useReportShownAddress } from "../lib/screenaddress";
import {
  fixtureSection,
  ignoreSearch,
  newClient,
  render,
  renderWith,
  stubPhoneViewport,
} from "../testing/shellharness";
import { currentAgentEdge } from "./agent-edge-signal";
// Loaded while the file is collected, so no case times the rail's first import.
import "./agentrail";
import { PageTitle, Shell } from "./shell";

// A composed installation, because the vanilla registry is empty by
// construction — the two branches that YIELD to a surface naming itself (a
// record's, a unit's) could otherwise only ever be exercised on one of them.
// The descriptor shape is the generator's, the same one App.extscreen.test.tsx
// hands the same lookup.
vi.mock("@composition/extensions", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@composition/extensions")>()),
  extensions: [
    {
      name: "notes",
      verbs: [
        {
          operationId: "notesList",
          route: "/ext/notes/list",
          method: "POST",
          title: "List demo notes",
          version: "1.0.0",
          rbacObject: "ext_notes_note",
        },
      ],
    },
  ],
}));

// B-EP09.4 acceptance, for what the SHELL composes — the page's own name, and
// the chrome the shell mounts around whatever screen is on.
//
// PageTitle is the third piece of the chrome: a heading inside the scroller
// above the content it names, the one line under it that some screens need,
// whatever the screen itself asked to put beside them, and at phone width the
// switcher that reaches a section's entries (the sidebar shows the destinations
// there instead). It yields whole on a surface that names itself — a record, a
// composed unit's screen — or the document would offer two page titles.
//
// What the SHELL itself owes: body[data-screen], every claim of the page naming
// the one page on screen, the reading-column policy, the top bar mounted above
// the scroller with the page's name inside it, ⌘B reaching the state behind the
// bar's toggle, the agent dock once at the foot of the content column, and no
// chrome at all on the rail-less surfaces. Sign-out, driven through the whole
// shell, is shell.signout.test.tsx's.
//
// The SIDEBAR — the destinations, the badges, the collapsed tooltips, the phone
// bar and a section's entries as a second level — is rail.test.tsx's. The TOP
// BAR's own search affordance is topbar.test.tsx's,
// and the account menu and the agent dock are proved where they live
// (account.test.tsx, agentrail.test.tsx). What is asserted here is that the
// shell MOUNTS them in the places it promises, and feeds them the counts it
// already has.

/** A window this wide, for every `max-width` query the app asks. */
function stubViewportWidth(width: number) {
  vi.stubGlobal("matchMedia", (query: string) => {
    const cap = /max-width:\s*(\d+)px/.exec(query)?.[1];
    return {
      matches: cap !== undefined && width <= Number(cap),
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    };
  });
}

// A screen still on `address` while the bar has moved on.
function StillOn({ address }: Readonly<{ address: string }>) {
  useReportShownAddress(address, !samePage(address, useHash()));
  return null;
}

// A contact id in the form the server reads.
const ANNA_ID = "0a7e5c1d-6b2f-4c8e-9d3a-1f2e3d4c5b6a";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  window.location.hash = "";
  vi.unstubAllGlobals();
  // The sidebar remembers its width in localStorage, which jsdom keeps for the
  // whole file: without this a case that collapses the sidebar hands the next
  // one a collapsed shell, and the next one's failure names a control that is
  // simply in its other state. Cleared after the unstub, so it clears the real
  // storage rather than a stub that is about to be thrown away.
  window.localStorage.clear();
});

// A shell loads the edge's animation behind the case that drew it.
afterAll(() => vi.dynamicImportSettled());

// The page's own name, standing INSIDE the scroller above the content it names.
// A heading, the one line under it that some screens need, and whatever the
// screen itself asked to put beside them.
describe("PageTitle", () => {
  // A screen the SHELL still names. The record lists name themselves in the
  // header of the table that is the page (SELF_HEADED_SCREENS), so a list route
  // would exercise the yield below rather than the heading this asserts.
  it("names the screen in a level-1 heading", () => {
    render(<PageTitle route={{ screen: "analytics" }} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Analytics" }),
    ).toBeTruthy();
    // The name, not a way anywhere.
    expect(screen.queryByRole("link", { name: "Analytics" })).toBeNull();
  });

  // Whose state the page changes, beside its heading. Only a settings entry
  // carries a scope, and every settings page declares one in the catalog — the
  // field had no reader at all until this, so a contact could not tell a toggle
  // that changes their own signature from one that changes everybody's mail
  // routing.
  it("names whose state a settings page changes, beside its heading", () => {
    const scoped = fixtureSection("account");
    const you = scoped.groups[0]?.items[0];
    if (!you) {
      throw new Error("the fixture published no account entry");
    }
    render(
      <PageTitle
        route={parseHash("#/settings/account")}
        section={{
          ...scoped,
          groups: [
            {
              ...scoped.groups[0],
              items: [{ ...you, scopeKey: "settings.scope.self" }],
            },
            ...scoped.groups.slice(1),
          ],
        }}
      />,
    );
    expect(screen.getByText(en["settings.scope.self"])).toBeTruthy();
    // Beside the heading, never inside it: a heading carrying the scope would
    // read "Account Only you" in every document outline and screen reader.
    expect(screen.getByRole("heading", { level: 1 }).textContent).not.toContain(
      en["settings.scope.self"],
    );
  });

  // The mixed page says something DIFFERENT to a screen reader: not who it
  // affects, but that it has no single answer. "Who this page affects: Mixed"
  // would be a non-sentence, and a reader relying on that line would be told
  // less than a sighted one.
  it("explains a mixed page rather than naming a non-answer", () => {
    const scoped = fixtureSection("account");
    const you = scoped.groups[0]?.items[0];
    if (!you) {
      throw new Error("the fixture published no account entry");
    }
    render(
      <PageTitle
        route={parseHash("#/settings/connections")}
        section={{
          ...scoped,
          groups: [
            {
              ...scoped.groups[0],
              items: [{ ...you, scopeKey: "settings.scope.mixed" }],
            },
            ...scoped.groups.slice(1),
          ],
        }}
      />,
    );
    expect(screen.getByText(en["settings.scope.mixed"])).toBeTruthy();
    expect(screen.getByText(en["settings.scopeAriaMixed"])).toBeTruthy();
    // And NOT the who-sentence, which is the one this replaces.
    expect(document.body.textContent).not.toContain("Who this page affects");
  });

  // An entry with no scope draws no badge, which is every screen outside
  // settings: there the answer is the record in front of you.
  it("draws no scope where the entry declares none", () => {
    render(
      <PageTitle
        route={parseHash("#/settings/account")}
        section={fixtureSection("account")}
      />,
    );
    // No BADGE, not "none of the two labels I happened to list": enumerating
    // them would pass against a mutation that defaulted an absent scope to a
    // third label.
    expect(document.querySelector(".badge")).toBeNull();
  });

  // AC-shell-1k: every authenticated route resolves to real copy. This bites on
  // a new off-rail route landing in the router without a title key — the old
  // fallback rendered the raw screen slug.
  it("resolves a title for off-rail routes instead of the raw slug", () => {
    render(<PageTitle route={{ screen: "share" }} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Sharing" }),
    ).toBeTruthy();
  });

  // The same rule where there is no route at all. A hash nobody answers used to
  // put whatever the reader typed in the page's heading, which reads as a page
  // by that name existing.
  it("names an unknown route rather than echoing the hash", () => {
    render(<PageTitle route={parseHash("#/nope")} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Not found" }),
    ).toBeTruthy();
    expect(document.body.textContent).not.toContain("nope");
  });

  // An extension route the installation does NOT answer keeps the unknown-page
  // heading, and that is the deliberate half of the yield to a unit below: the
  // yield is conditioned on the DESCRIPTOR resolving, so a hand-typed
  // `#/ext/<anything>` is an unknown page here exactly as it is on the screen
  // under it, which says so in words. A surface that will not name itself must
  // not be left with no name at all.
  it("names an extension route this installation did not compose", () => {
    render(<PageTitle route={{ screen: "ext", id: "ghost" }} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Not found" }),
    ).toBeTruthy();
    expect(document.body.textContent).not.toContain("ghost");
  });

  // A page whose name does not say what it is for carries one line under the
  // shell's heading. No screen then prints a title to hang its own line on.
  it("prints the page's subtitle under the heading", () => {
    const { container } = render(<PageTitle route={{ screen: "scheduled" }} />);
    const heading = screen.getByRole("heading", {
      level: 1,
      name: en["nav.scheduled"],
    });
    const sub = container.querySelector(".pagesub");
    expect(sub?.textContent).toBe(en["sched.sub"]);
    // Under the row the heading shares with the scope badge, inside the title's
    // text column rather than beside the actions.
    expect(heading.closest(".pagetitle-head")?.nextElementSibling).toBe(sub);
    expect(container.querySelector(".pagetitle-text")?.contains(sub)).toBe(
      true,
    );
  });

  // Only the screens PAGE_SUB_KEYS names. Most headings say what the page is for
  // on their own, and a subtitle there is a line of copy nobody needed to read.
  it("prints no subtitle on the filters library, whose heading says what it is", () => {
    const { container } = render(<PageTitle route={{ screen: "filters" }} />);
    expect(
      screen.getByRole("heading", { level: 1, name: en["filters.title"] }),
    ).toBeTruthy();
    expect(container.querySelector(".pagesub")).toBeNull();
  });

  it("prints no subtitle on a screen the map does not name", () => {
    const { container } = render(<PageTitle route={{ screen: "analytics" }} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Analytics" }),
    ).toBeTruthy();
    expect(container.querySelector(".pagesub")).toBeNull();
  });

  // Brief greets the reader by name in its own h1, and a focused filter page
  // names what it holds, so the shell adds none: two top-level headings is no
  // document outline at all. Same yield-whole rule as a record route below.
  it.each([
    "#/home",
    "#/filters/contacts",
    "#/filters/contacts/v1",
    "#/filters/list/L1",
  ])("renders nothing at all on %s, which heads itself", (hash) => {
    const { container } = render(<PageTitle route={parseHash(hash)} />);
    expect(container.querySelector(".pagetitle")).toBeNull();
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
  });

  // A record names itself: its surface prints the identity block, and that is
  // the page's one h1. This yields whole — no heading, no subtitle, no element
  // at all — or the document would offer two page titles for the same record.
  //
  // No record screen carries a subtitle key today, so the subtitle half
  // pins the structure. Give a record screen one and this case says where
  // it may not appear.
  it("renders nothing at all on a record route", () => {
    const client = newClient();
    client.setQueryData(["contact", "ref", "p-anna"], "Anna Weber");
    const { container } = renderWith(
      client,
      <PageTitle route={{ screen: "contacts", id: "p-anna" }} />,
    );
    expect(container.querySelector(".pagetitle")).toBeNull();
    expect(screen.queryAllByRole("heading", { level: 1 })).toHaveLength(0);
    expect(container.querySelector(".pagesub")).toBeNull();
  });

  // The other surface that names itself: a composed unit's screen. It yields on
  // the DESCRIPTOR resolving, which is what separates this from the uncomposed
  // route above — the two cases have to be asserted together, or a yield that
  // fires on the screen slug alone passes one of them.
  it("renders nothing at all on a composed unit's route", () => {
    const { container } = render(
      <PageTitle route={{ screen: "ext", id: "notes" }} />,
    );
    expect(container.querySelector(".pagetitle")).toBeNull();
    expect(screen.queryAllByRole("heading", { level: 1 })).toHaveLength(0);
  });

  // An id segment that names no record is the screen's own state, not a record:
  // #/settings/privacy is still the Settings page. Treating the segment as a
  // record gave Settings a heading that read "privacy" — a raw slug, shown to a
  // reader as the name of the page they are on.
  it("keeps a screen's own id segment out of the page's name", () => {
    const { container } = render(
      <PageTitle route={{ screen: "settings", id: "deep" }} />,
    );
    expect(
      screen.getByRole("heading", { level: 1, name: "Settings" }),
    ).toBeTruthy();
    expect(container.textContent).not.toContain("deep");
  });

  // The title is a NAME and nothing else. Every control the old page head minted
  // for itself — the search, the collapse toggle, the agent's trigger — belongs
  // to the top bar or to the dock now, and a button appearing here without a
  // caller asking for it is chrome creeping back into the content column.
  // The heading block is a NAME, not a toolbar. A screen's own verbs stand in
  // the header row of the list they act on; the shell used to thread a
  // `pageActions` slot down to here and no screen ever filled it.
  it("carries no control at all", () => {
    render(<PageTitle route={{ screen: "deals" }} />);
    expect(screen.queryAllByRole("button")).toHaveLength(0);
    expect(screen.queryAllByRole("link")).toHaveLength(0);
  });
});

// The page title's half of the phone model: the sidebar shows the destinations
// there, so a section's own entries are reached from here — a control under the
// page's name, never a second name for it.
describe("Section switcher (the page title at phone width)", () => {
  const deepRoute: Route = { screen: "settings", id: "deep" };
  // The row a section publishes in the group that carries the section's own
  // name: settings puts its Overview there (features/settings/settingsnav.tsx).
  const OVERVIEW = {
    id: "home",
    labelKey: "settings.home",
    icon: House,
    level: true,
  } as const;

  // Above the breakpoint the sidebar's level carries the section, so the title
  // names the ENTRY and mints no control at all — a switcher there would be a
  // second copy of the navigation already on screen beside it.
  it("renders no switcher above the phone breakpoint", () => {
    render(<PageTitle route={deepRoute} section={fixtureSection("deep")} />);
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: en["settings.tab.privacy"],
      }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /change section/ })).toBeNull();
  });

  // At phone width the switcher is the heading: it names the page and opens the
  // others. The page is still named once at heading level.
  it("stands as the page's heading at phone width", () => {
    stubPhoneViewport();
    render(<PageTitle route={deepRoute} section={fixtureSection("deep")} />);
    const heading = screen.getByRole("heading", { level: 1 });
    const switcher = screen.getByRole("button", {
      name: "Privacy and retention: change section",
    });
    expect(heading.contains(switcher)).toBe(true);
    // The visible word is the entry, and it is part of the name (WCAG 2.5.3), so
    // a reader driving the app by voice says what they can see.
    expect(switcher.textContent).toContain(en["settings.tab.privacy"]);
    expect(switcher.getAttribute("aria-expanded")).toBe("false");
    // One heading, and the entry's name is in it once — not once in a heading
    // and again in a control under it.
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    // Closed, it claims nothing: it is a control that opens a list, not a page.
    expect(document.querySelectorAll('[aria-current="page"]')).toHaveLength(0);
  });

  it("opens the section's entries with the current one marked", async () => {
    const user = userEvent.setup();
    stubPhoneViewport();
    render(<PageTitle route={deepRoute} section={fixtureSection("deep")} />);
    await user.click(
      screen.getByRole("button", {
        name: "Privacy and retention: change section",
      }),
    );
    const dialog = screen.getByRole("dialog");
    // Named by the section, with its groups and every entry it publishes.
    expect(
      within(dialog).getByRole("heading", { level: 2, name: "Settings" }),
    ).toBeTruthy();
    expect(
      within(dialog)
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual(["You", "Governance"]);
    expect(
      within(dialog)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["/#/settings/account", "/#/settings/deep"]);
    // The current entry is claimed inside the LIST — the switcher that opened it
    // still claims nothing, so the document offers exactly one current page.
    const current = document.querySelectorAll('[aria-current="page"]');
    expect(current).toHaveLength(1);
    expect(current[0].getAttribute("href")).toBe("/#/settings/deep");
  });

  // The sidebar names its level with the heading over the level's first group,
  // so the section publishes a group carrying its own name. This sheet already
  // says that name at heading level 2, so the group arrives unheaded here —
  // otherwise the same word stands twice in one view, once as the sheet's title
  // and once as a label over the first row.
  it("does not repeat the section's name over the group that carries it", async () => {
    const user = userEvent.setup();
    stubPhoneViewport();
    const section = fixtureSection("deep");
    const named = {
      ...section,
      groups: [
        { headingKey: section.titleKey, items: [OVERVIEW] },
        ...section.groups,
      ],
    };
    render(<PageTitle route={deepRoute} section={named} />);
    await user.click(
      screen.getByRole("button", {
        name: "Privacy and retention: change section",
      }),
    );
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog)
        .getAllByRole("heading")
        .map((heading) => `${heading.tagName}:${heading.textContent}`),
    ).toEqual(["H2:Settings", "H3:You", "H3:Governance"]);
    // The row itself is still in the list — it is the group's HEADING that is
    // redundant here, not the entry under it.
    expect(within(dialog).getByRole("link", { name: "Overview" })).toBeTruthy();
  });

  it("navigates and closes itself when an entry is picked", async () => {
    const user = userEvent.setup();
    stubPhoneViewport();
    render(<PageTitle route={deepRoute} section={fixtureSection("deep")} />);
    await user.click(
      screen.getByRole("button", {
        name: "Privacy and retention: change section",
      }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("link", { name: "Account" }),
    );
    // The sheet covers the page it just navigated to, so it goes with the tap.
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(window.location.hash).toBe("#/settings/account");
  });

  // A full-screen sheet has no backdrop left to click, and a touch reader has no
  // Escape: the way out has to be a control inside it.
  it("closes from a control in the sheet", async () => {
    const user = userEvent.setup();
    stubPhoneViewport();
    render(<PageTitle route={deepRoute} section={fixtureSection("deep")} />);
    await user.click(
      screen.getByRole("button", {
        name: "Privacy and retention: change section",
      }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Close" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // A section that belongs to another screen contributes nothing — the same rule
  // the sidebar's level follows, or the switcher would offer Settings' tabs from
  // the middle of the pipeline.
  it("ignores a section that belongs to another screen", () => {
    stubPhoneViewport();
    render(
      <PageTitle
        route={{ screen: "analytics" }}
        section={fixtureSection("deep")}
      />,
    );
    expect(
      screen.getByRole("heading", { level: 1, name: "Analytics" }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /change section/ })).toBeNull();
  });
});

describe("Shell", () => {
  it("stamps body[data-screen] from the route", () => {
    window.location.hash = "#/analytics";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    expect(document.body.dataset.screen).toBe("analytics");
  });

  // On a record the sidebar's row marks the list the record was opened from.
  // A list is not the page, so the row claims "true" and nothing claims page.
  it("claims no page on a record, with the sidebar's row yielding", () => {
    window.location.hash = `#/contacts/${ANNA_ID}`;
    const client = newClient();
    client.setQueryData(["contact", "ref", ANNA_ID], "Anna Weber");
    const { container } = renderWith(
      client,
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    expect(container.querySelectorAll('[aria-current="page"]')).toHaveLength(0);
    const row = container.querySelector("nav.rail a.navitem.active");
    expect(row?.textContent).toBe("Contacts");
    expect(row?.getAttribute("aria-current")).toBe("true");
  });

  // Where the row is the page it keeps the stronger claim. Below the Filters
  // and views library the row only leads to the page, so it yields. More's
  // claim is phone-only, so it is rail.test.tsx's.
  it.each([
    ["#/contacts", "Contacts", "page", ["Contacts"]],
    ["#/filters", "Filters and views", "page", ["Filters and views"]],
    ["#/filters/companies", "Filters and views", "true", []],
    ["#/filters/contacts/v1", "Filters and views", "true", []],
    ["#/filters/list/L1", "Filters and views", "true", []],
    ["#/lists/L1", "Filters and views", "true", []],
  ])(
    "on %s the %s row claims %s and the page is claimed by %j",
    (hash, row, rowClaim, claims) => {
      window.location.hash = hash;
      const { container } = render(
        <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
      );
      const active = container.querySelector("nav.rail a.navitem.active");
      expect(active?.textContent).toBe(row);
      expect(active?.getAttribute("aria-current")).toBe(rowClaim);
      const claimed = container.querySelectorAll(
        '[aria-current="page"]:not(.railmore)',
      );
      expect([...claimed].map((claim) => claim.textContent)).toEqual(claims);
    },
  );

  // The a11y hole this restructure closes: the page's name used to be a span in
  // the top bar, so a railed route had no level-1 heading to jump to at all.
  // One h1 per railed page, and exactly one — on a list, a report, a settings
  // surface, the shell mints it, so a screen that also prints its own title at
  // heading level is printing a duplicate rather than filling a gap.
  // Settings alone keeps the capped reading column; every other page, a record
  // included, takes the card's full width. The stylesheet keys the cap on the
  // marker, so a route in the wrong family is a layout regression.
  it.each([
    ["#/settings/account", true],
    ["#/companies/o-1", false],
    ["#/contacts/p-1", false],
    ["#/deals/d-1/room", false],
    ["#/", false],
    ["#/worklist", false],
    ["#/lists/L1", false],
    ["#/analytics", false],
    ["#/companies", false],
    ["#/share/contact/c-1", false],
    ["#/offers/of-1", false],
    ["#/deals/new", false],
    ["#/ext/notes", false],
  ])("reads the column policy off the route: %s", (hash, capped) => {
    window.location.hash = String(hash);
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    const main = container.querySelector("main");
    expect(main?.className.includes("main-gridded")).toBe(capped);
  });

  // A record page carries `main-record`. The class adds no width; it names the
  // column as a container, so the record's tab strip can measure the column it
  // spans.
  //
  // The name comes off the route, not off whether a strip is drawn. So a page
  // inside a record keeps it: `#/deals/<id>/room` is still that deal's column.
  // A page that is not a record names none: a list with its create form open,
  // settings, the worklist.
  it.each([
    ["#/companies/o-1", true],
    ["#/contacts/p-1", true],
    ["#/leads/l-1", true],
    ["#/deals/d-1", true],
    ["#/projects/pr-1", true],
    ["#/deals/d-1/room", true],
    // Off the contacts screen the import segment is an ordinary record id.
    ["#/leads/import", true],
    ["#/deals/new", false],
    ["#/leads/new", false],
    ["#/settings/account", false],
    ["#/worklist", false],
    // Not records: the container the tab strip measures is the record
    // page's, and neither of these draws one.
    ["#/share/contact/c-1", false],
    ["#/offers/of-1", false],
  ])("names the record column as a container: %s", (hash, record) => {
    window.location.hash = String(hash);
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    const main = container.querySelector("main");
    expect(main?.className.includes("main-record")).toBe(record);
  });

  // A unit's page is REACHED from settings, so the sidebar keeps the settings
  // level on it.
  //
  // Asserted on what the rail SHOWS rather than on a class name, because the
  // class is a rendering detail and the level is the claim.
  it("keeps the settings level in the sidebar on a composed unit's page", async () => {
    window.location.hash = "#/ext/notes";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);

    const rail = await screen.findByRole("navigation", {
      name: en["shell.railAria"],
    });
    expect(
      await within(rail).findByRole("link", { name: "Account" }),
    ).toBeTruthy();
    // And no settings tab claims the page: the reader is on the unit, which has
    // no row of its own (app/nav.ts, activeRowFor).
    expect(
      within(rail)
        .getAllByRole("link")
        .some((link) => link.getAttribute("aria-current") === "page"),
    ).toBe(false);
  });

  it("names a composed unit's page on its way by the unit's title", async () => {
    vi.useFakeTimers();
    window.location.hash = "#/analytics";
    render(
      <Shell onOpenSearch={ignoreSearch}>
        <StillOn address="#/analytics" />
      </Shell>,
    );
    await act(async () => {
      window.history.pushState(null, "", "#/ext/notes");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });

    await act(() => vi.advanceTimersByTimeAsync(200));
    const label = document.querySelector(".pagewait")?.textContent;
    const unit = findExtension("notes");
    if (!unit) throw new Error("the composed registry lost its unit");
    expect(label).toBe(
      en["shell.pageLoading"].replace("{page}", unitTitle(unit, "en")),
    );
  });

  it("mints the page-level heading on a route that names no record", () => {
    window.location.hash = "#/analytics";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    const headings = screen.getAllByRole("heading", { level: 1 });
    expect(headings).toHaveLength(1);
    expect(headings[0].textContent).toBe("Analytics");
  });

  // The same rule for the line under that heading: the screens whose subtitle
  // was lost when they stopped printing their own title get it from the shell,
  // and it arrives with exactly one h1 above it rather than a second title to
  // hang it on. Asserted through the real shell because the head is what mounts
  // it — the subtitle is only as reachable as the route that carries it.
  it("mints the page's subtitle beneath that one heading", () => {
    window.location.hash = "#/scheduled";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    const headings = screen.getAllByRole("heading", { level: 1 });
    expect(headings).toHaveLength(1);
    expect(headings[0].textContent).toBe(en["nav.scheduled"]);
    expect(container.querySelector(".pagesub")?.textContent).toBe(
      en["sched.sub"],
    );
  });

  // The other half of the same rule: a record surface prints the identity block
  // that names the page, so the shell contributes NO heading there. The two
  // halves have to be asserted together — either one alone is satisfied by a
  // shell that mints a heading everywhere, or by one that mints it nowhere.
  it("contributes no heading on a record route, leaving the page's name to the record", () => {
    window.location.hash = "#/contacts/p-anna";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    expect(screen.queryAllByRole("heading", { level: 1 })).toHaveLength(0);
    expect(container.querySelector(".pagetitle")).toBeNull();
  });

  // The bar is the first row of <main> and stays put. The page's name is inside
  // the scroller and goes with the page.
  it("mounts the top bar above the scroller and the page's name inside it", () => {
    window.location.hash = "#/analytics";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    const main = container.querySelector("main");
    const bar = container.querySelector<HTMLElement>(".topbar");
    const scroller = container.querySelector(".scroll");
    expect(main?.firstElementChild).toBe(bar);
    expect(scroller?.contains(bar)).toBe(false);
    const title = container.querySelector(".pagetitle");
    expect(scroller?.contains(title ?? null)).toBe(true);
    // And the bar's own passengers are mounted, which is all the shell owes
    // them: their behaviour is account.test.tsx's.
    expect(
      within(bar ?? container).getByRole("button", { name: /account$/i }),
    ).toBeTruthy();
  });

  // ⌘B / Ctrl B, the chord the toggle's tooltip has advertised since the sidebar
  // had a toggle. It moves the SAME state the toggle reports, which is why the
  // assertion is on the control's own name rather than on a class: a shortcut
  // wired to a second copy of the state would flip the panel and leave the
  // control lying about it.
  it("toggles the sidebar from the keyboard", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/contacts";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    expect(
      screen.getByRole("button", { name: en["shell.collapse"] }),
    ).toBeTruthy();

    await user.keyboard("{Meta>}b{/Meta}");
    expect(
      await screen.findByRole("button", { name: en["shell.expand"] }),
    ).toBeTruthy();
  });

  // The same chord is bold in every editor on the platform, and a composer is
  // exactly where a reader reaches for it. Typed into a field, it belongs to the
  // field — the sidebar must not move under someone writing a sentence.
  it("leaves the sidebar alone while a text field has focus", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/contacts";
    render(
      <Shell onOpenSearch={ignoreSearch}>
        <input aria-label="Note" />
      </Shell>,
    );

    await user.click(screen.getByRole("textbox", { name: "Note" }));
    await user.keyboard("{Meta>}b{/Meta}");
    expect(
      screen.getByRole("button", { name: en["shell.collapse"] }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["shell.expand"] }),
    ).toBeNull();
  });

  // With no stored choice, a tablet starts folded and nothing is stored.
  // A stored choice wins both ways.
  it.each([
    ["a tablet", 1024, null, "Expand sidebar"],
    ["a laptop", 1280, null, "Collapse sidebar"],
    ["a phone", 390, null, "Collapse sidebar"],
    ["a tablet that chose it open", 1024, "0", "Collapse sidebar"],
    ["a laptop that chose it folded", 1280, "1", "Expand sidebar"],
  ])(
    "starts the sidebar on %s as its toggle names",
    (_case, width, stored, toggleName) => {
      stubViewportWidth(width);
      if (stored !== null) {
        window.localStorage.setItem("margince.sidebarCollapsed", stored);
      }
      window.location.hash = "#/contacts";
      const { container } = render(
        <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
      );
      const app = container.querySelector(".app");
      expect(app?.classList.contains("railexpanded")).toBe(
        toggleName === en["shell.collapse"],
      );
      if (width > 700) {
        expect(screen.getByRole("button", { name: toggleName })).toBeTruthy();
      }
      expect(window.localStorage.getItem("margince.sidebarCollapsed")).toBe(
        stored,
      );
    },
  );

  it("leaves the stored fold alone when the sidebar key is pressed on a phone", async () => {
    stubViewportWidth(390);
    const user = userEvent.setup();
    window.location.hash = "#/contacts";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );

    await user.keyboard("{Meta>}b{/Meta}");

    expect(window.localStorage.getItem("margince.sidebarCollapsed")).toBeNull();
    expect(
      container.querySelector(".app")?.classList.contains("railexpanded"),
    ).toBe(true);
  });

  // The agent lives in the CHROME, at the foot of the rail, on a screen the rail
  // reaches from its top level. Once, and inside the nav rather than the content
  // column: a second one anywhere is two things claiming to be the same agent.
  // Its own claims are agentrail.test.tsx's; that it is mounted here, once, and
  // where, is the shell's.
  it("mounts the agent once, at the foot of the rail", () => {
    window.location.hash = "#/contacts";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    const agents = container.querySelectorAll(".arblock");
    expect(agents).toHaveLength(1);
    expect(
      container.querySelector(".rail .railagent")?.contains(agents[0]),
    ).toBe(true);
    expect(
      container.querySelector("main")?.querySelector(".arblock"),
    ).toBeNull();
  });

  // The same one agent, in the one place a bottom bar has for a thing that is
  // not a destination. A foot needs a column to be at the foot OF, so at this
  // width the block moves into the bar's row of cells instead — and it MOVES: a
  // second one rendered in the bar beside the one in the foot would be two Cores
  // reporting the same session at two sizes.
  it("mounts the agent once, in the bar's centre at phone width", () => {
    stubPhoneViewport();
    window.location.hash = "#/contacts";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    expect(container.querySelectorAll(".arblock")).toHaveLength(1);
    expect(container.querySelector(".railagent")).toBeNull();
    expect(container.querySelector(".rail .navlevel .arblock")).not.toBeNull();
  });

  // A sidebar showing a section's entries is navigation inside one destination.
  // The agent belongs to the whole SESSION, so that column shows no agent foot.
  it("shows no agent at the foot while the rail shows a section's own entries", async () => {
    window.location.hash = "#/settings/account";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );

    // Waited on the LEVEL arriving, which is what the rule keys on: the settings
    // entries come from a capability read, so a rail asserted before it answers
    // is still the top-level one and would pass whatever the rule did.
    const rail = await screen.findByRole("navigation", {
      name: en["shell.railAria"],
    });
    expect(
      await within(rail).findByRole("link", { name: "Account" }),
    ).toBeTruthy();
    expect(rail.className).toContain("leveled");
    expect(container.querySelector<HTMLElement>(".railagent")?.hidden).toBe(
      true,
    );
    expect(
      screen.queryByRole("region", { name: en["agent.rail.region"] }),
    ).toBeNull();
  });

  // Hidden there, not unmounted: the rail is what publishes the window's edge.
  it("keeps a run's edge lit after the rail drills into a section", async () => {
    const client = newClient();
    client.setQueryData(["me", "ai-activity"], {
      running: [
        {
          id: "run-brief",
          kind: "morning_brief",
          state: "running",
          started_at: new Date().toISOString(),
        },
      ],
      recent: [],
      faults: [],
    });
    window.location.hash = "#/contacts";
    renderWith(client, <Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    await waitFor(() => expect(currentAgentEdge().reading).toBe(true));

    act(() => navigate({ screen: "settings", id: "account" }));

    // The section's rail replaces the destinations' one, so it is found anew.
    await waitFor(() =>
      expect(
        screen.getByRole("navigation", { name: en["shell.railAria"] })
          .className,
      ).toContain("leveled"),
    );
    expect(currentAgentEdge().reading).toBe(true);
  });

  it("renders rail-less for the documented exceptions (AC-shell layout exception)", () => {
    window.location.hash = "#/book";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  // A rail-less surface carries its own chrome, so the shell contributes none of
  // its own there: no bar, no heading, and no agent either — the agent on the
  // consent screen would be the app reaching into a page a human is reading
  // apart from the app.
  it("contributes no chrome at all to a rail-less surface", () => {
    window.location.hash = "#/book";
    const { container } = render(
      <Shell onOpenSearch={ignoreSearch}>{null}</Shell>,
    );
    expect(container.querySelector(".topbar")).toBeNull();
    expect(container.querySelector(".pagetitle")).toBeNull();
    expect(container.querySelector(".arblock")).toBeNull();
  });

  // The consent screen is where a human hands an agent their own authority —
  // it must never be framed inside the app's own nav, which is what
  // RAIL_LESS_SCREENS carrying "oauth-consent" is for.
  it("renders rail-less for the OAuth consent screen", () => {
    window.location.hash = "#/oauth-consent";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  // The agent reads its OWN counts and takes none from the shell. That is what
  // lets it be absent rather than zero while a read has not answered
  // (agentrail.test.tsx), and a prop handed down from here would take that back:
  // the shell's number is always present, so the section would print one before
  // anybody had counted. Counts handed to the shell must therefore put no number
  // in the agent at all, whatever the rail does with them.
  it("hands the agent no counts, so it reports only what it read itself", () => {
    window.location.hash = "#/contacts";
    const { container } = render(
      <Shell counts={{ today: 9, contacts: 7 }} onOpenSearch={ignoreSearch}>
        {null}
      </Shell>,
    );
    const agent = container.querySelector(".arblock");
    expect(agent).toBeTruthy();
    expect(agent?.textContent).not.toContain("7");
    expect(agent?.textContent).not.toContain("9");
  });

  it("renders the rail on core screens", () => {
    window.location.hash = "#/contacts";
    render(<Shell onOpenSearch={ignoreSearch}>{null}</Shell>);
    expect(
      screen.getByRole("navigation", { name: en["shell.railAria"] }),
    ).toBeTruthy();
  });
});
