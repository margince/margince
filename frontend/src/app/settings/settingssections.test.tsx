/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { composeStories } from "@storybook/react-vite";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { COMPANY_CONTEXT_SECTIONS } from "../../features/settings/companycontextsections";
import {
  COMPANY_CONTEXT_OFF,
  EVERY_GRANT,
} from "../../features/settings/settingspages.fixtures";
import {
  SETTINGS_COLUMNS,
  SUBPAGE_SECTIONS,
  settingsSectionKeys,
} from "../../features/settings/settingssections";
import { settingsTabLabel } from "../../features/settings/settingstabs";
import { healthSourceLabels } from "../../features/settings/systemhealth.copy";
import { healthReport } from "../../features/settings/systemhealth.fixtures";
import { stable } from "../../format/collate";
import { translate } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { companyContextShown } from "../../lib/companycontextreach";
import { navigate } from "../../lib/router";
import {
  SETTINGS_PAGES,
  type SettingsPageId,
  visibleSettingsTabs,
} from "../../lib/settingscatalog";
import { catalogContext } from "../../lib/settingsreach";
import { settingsHref } from "../../lib/settingsrouting";
import { healthSectionForSource } from "../../lib/systemhealthlinks";
import { meFixture } from "../../testing/mefixture";
import { SETTINGS_PAGE_VIEWS } from "./settings";
import * as stories from "./settings.stories";

const t = (key: MessageKey) => translate("en", key);

// Drawn, and not offered to search. Each is an empty state's label, one decided
// by a grant the search cannot see, or a field that filters a record list.
type NotOffered = Readonly<{
  key: MessageKey;
  why: "empty-state" | "grant" | "record-filter";
}>;

// A page with one named action and no heading has no section to read.
// Search offers the action's own label instead. Keyed by page.
const ACTION_NAMED: Partial<Record<SettingsPageId, MessageKey>> = {
  reset: "settings.resetDataButton",
};

// Keyed by page, or by `page/tab` for a name one tab draws.
const DRAWN_NOT_OFFERED: Readonly<Record<string, readonly NotOffered[]>> = {
  members: [{ key: "users.search", why: "record-filter" }],
  "privacy/retention": [
    { key: "archiveReview.before", why: "record-filter" },
    { key: "archiveReview.contact", why: "record-filter" },
    { key: "archiveReview.company", why: "record-filter" },
  ],
  "connections/activity": [
    { key: "captureActivity.scope.label", why: "grant" },
  ],
  "model-calls": [
    { key: "aicalls.filter.search", why: "record-filter" },
    { key: "aicalls.filter.window", why: "record-filter" },
    { key: "aicalls.col.outcome", why: "record-filter" },
    { key: "aicalls.col.model", why: "record-filter" },
    { key: "aicalls.col.feature", why: "record-filter" },
  ],
  audit: [
    { key: "settings.auditActor", why: "record-filter" },
    { key: "settings.auditEntity", why: "record-filter" },
    { key: "settings.auditAction", why: "record-filter" },
    { key: "settings.auditEntityId", why: "record-filter" },
    { key: "settings.auditFrom", why: "record-filter" },
    { key: "settings.auditTo", why: "record-filter" },
  ],
};

// The story that draws each tab's settings table with rows in it.
const COLUMN_STORIES = [
  {
    page: "deals",
    tab: "pipelines",
    Story: composeStories(stories).PipelinesAdmin,
  },
] as const;

const pageStories = Object.values(composeStories(stories)).filter(
  (story) => story.parameters.settingsPage !== undefined,
);

const tabStories = Object.values(composeStories(stories)).filter(
  (story) => story.parameters.settingsTab !== undefined,
);

// Not a table header: it heads a column of records. A section header names
// the panels under it, so search offers it as a page's section too.
const NAMING = [
  ".section-header > .section-header-title",
  ".settingrow-naming > .t-name",
  ".field > label:not(.sr-only)",
  ".field-label-row > label:not(.sr-only)",
  "legend:not(.sr-only)",
  ".disclosure-summary > .disclosure-label",
].join(", ");

function visibleText(element: Element | null): string {
  const copy = element?.cloneNode(true);
  if (!(copy instanceof Element)) {
    return "";
  }
  for (const hidden of copy.querySelectorAll("[aria-hidden], .badge")) {
    hidden.remove();
  }
  return copy.textContent?.trim() ?? "";
}

function namingElements(root: HTMLElement): Element[] {
  const panels = [
    ...root.querySelectorAll(
      "section.panel[aria-labelledby], section.chapter[aria-labelledby]",
    ),
  ];
  const titles = panels.flatMap(
    (panel) =>
      root.ownerDocument.getElementById(
        panel.getAttribute("aria-labelledby") ?? "",
      ) ?? [],
  );
  return [...titles, ...root.querySelectorAll(NAMING)];
}

// A compact image slot prints no name, so its group's accessible one is read.
const slotNames = (root: HTMLElement) =>
  [...root.querySelectorAll("fieldset.image-slot-compact[aria-label]")]
    .map((slot) => slot.getAttribute("aria-label") ?? "")
    .filter((name) => name !== "");

const drawnNames = (root: HTMLElement) =>
  new Set([...namingElements(root).map(visibleText), ...slotNames(root)]);

// A provider row names a network or an account someone set up. Only the page
// knows which, so a row's name counts where search offers it.
const providerNames = (root: HTMLElement, offered: readonly string[]) =>
  [...root.querySelectorAll(".provider-row-head > :first-child")]
    .map(visibleText)
    .filter((name) => offered.includes(name));

async function healthNames(Story: (typeof pageStories)[number]) {
  navigate(settingsHref("system-health"));
  const user = userEvent.setup();
  const view = render(<Story />);
  const names = new Set<string>();
  await user.click(
    await screen.findByRole("button", { name: t("health.diagnostics") }),
  );
  // The tab strip routes, so each tab below is a fresh render of the page.
  for (const source of healthReport.sources) {
    const key = healthSectionForSource(source.id);
    if (!key) throw new Error(`Missing health section for ${source.id}`);
    await user.click(
      await screen.findByRole("button", {
        name: t(healthSourceLabels[source.id]),
      }),
    );
    await waitFor(() => {
      expect(drawnNames(view.container).has(t(key))).toBe(true);
      expect(view.container.querySelector("[aria-busy=true]")).toBeNull();
    });
    for (const name of drawnNames(view.container)) names.add(name);
  }
  await user.click(
    screen.getByRole("button", { name: t("health.configuration") }),
  );
  await waitFor(() => {
    expect(
      drawnNames(view.container).has(t("operations.schedules.title")),
    ).toBe(true);
    expect(view.container.querySelector("[aria-busy=true]")).toBeNull();
  });
  for (const name of drawnNames(view.container)) names.add(name);
  return names;
}

// Every tab the stories' admin may open, or the page itself when it has none.
// A tab offering composed units opens only in a build that composed some. This
// build's context decides it as the strip does.
function tabsOf(page: SettingsPageId): readonly (string | undefined)[] {
  const row = SETTINGS_PAGES.find((each) => each.id === page);
  if (row === undefined || !("tabs" in row)) return [undefined];
  const admin = meFixture({ roles: ["admin"], allow: EVERY_GRANT });
  const context = { ...catalogContext(), companyContextShown: true };
  return visibleSettingsTabs(row, admin, context).map((tab) => tab.id);
}

// The names search offers for one tab, less the tab's own name: the strip
// draws that, not a panel. Less its column settings too: a page story answers
// every list empty, so the table that heads them is not drawn there.
function drawnSections(page: SettingsPageId, tab: string | undefined) {
  const keys = settingsSectionKeys(
    page,
    (each) => tab === undefined || each === tab,
  );
  const columns = SETTINGS_COLUMNS[page]?.[tab ?? ""] ?? [];
  return [
    ...keys.filter((key) => !TAB_NAMES.has(key) && !columns.includes(key)),
    ...(page === "company" && (tab === undefined || tab === "profile")
      ? COMPANY_CONTEXT_SECTIONS
      : []),
  ].map(t);
}

// A sub-address leads with its own name too, drawn by the switch that opens it.
const TAB_NAMES = new Set<string>([
  ...SETTINGS_PAGES.flatMap((page) =>
    "tabs" in page
      ? page.tabs.flatMap((tab) => settingsTabLabel(page.id, tab.id) ?? [])
      : [],
  ),
  ...Object.values(SUBPAGE_SECTIONS).flatMap((parts) =>
    Object.values(parts ?? {}).flatMap((keys) => keys[0] ?? []),
  ),
]);

function tabStory(page: SettingsPageId, tab: string | undefined) {
  const Story = tabStories.find(
    (story) => story.parameters.settingsTab === `${page}/${tab}`,
  );
  if (Story === undefined) {
    throw new Error(`no story in settings.stories.tsx renders ${page}/${tab}`);
  }
  return Story;
}

async function expectTabDraws(
  Story: (typeof pageStories)[number],
  page: SettingsPageId,
  tab: string | undefined,
) {
  const address = tab === undefined ? page : `${page}/${tab}`;
  const notOffered = [
    ...(DRAWN_NOT_OFFERED[page] ?? []),
    ...(tab === undefined ? [] : (DRAWN_NOT_OFFERED[address] ?? [])),
  ];
  await SETTINGS_PAGE_VIEWS[page].drawn({ tab: tab ?? "" });
  const view = render(<Story />);
  await waitFor(() => {
    // A tab that drew no panel at all crashed or never loaded.
    expect(view.container.querySelector(".panel"), address).not.toBeNull();
    expect(view.container.querySelector("[aria-busy=true]")).toBeNull();
    const action = ACTION_NAMED[page];
    const drawn = drawnNames(view.container);
    if (action !== undefined) {
      expect(
        screen.queryByRole("button", { name: t(action) }),
        address,
      ).not.toBeNull();
      drawn.add(t(action));
    }
    const offered = drawnSections(page, tab);
    for (const name of providerNames(view.container, offered)) drawn.add(name);
    // Sorted lists rather than sets, so a failure names the odd one out.
    expect([...drawn].sort(stable), address).toEqual(
      [...new Set([...offered, ...notOffered.map(({ key }) => t(key))])].sort(
        stable,
      ),
    );
  });
  const filters = notOffered
    .filter(({ why }) => why === "record-filter")
    .map(({ key }) => t(key));
  for (const element of namingElements(view.container)) {
    if (filters.includes(visibleText(element))) {
      expect(element.closest(".filter-bar")).not.toBeNull();
    }
  }
  view.unmount();
}

describe("each settings page's sections are the names it draws", () => {
  it("has one page story for every catalog page", () => {
    const covered = pageStories.map((story) => story.parameters.settingsPage);
    expect(covered.sort(stable)).toEqual(
      SETTINGS_PAGES.map((page) => page.id).sort(stable),
    );
  });

  it("has one tab story for every tab past a page's first", () => {
    const covered = tabStories.map((story) => story.parameters.settingsTab);
    expect(covered.sort(stable)).toEqual(
      SETTINGS_PAGES.flatMap((page) =>
        tabsOf(page.id)
          .slice(1)
          .map((tab) => `${page.id}/${tab}`),
      ).sort(stable),
    );
  });

  it.each(SETTINGS_PAGES.map((page) => page.id))(
    "%s lists every panel and setting it draws, and nothing else",
    async (page) => {
      const Story = pageStories.find(
        (story) => story.parameters.settingsPage === page,
      );
      if (Story === undefined) {
        throw new Error(`no story in settings.stories.tsx renders ${page}`);
      }
      if (page === "system-health") {
        expect(await healthNames(Story)).toEqual(
          new Set(drawnSections(page, undefined)),
        );
        return;
      }
      for (const [index, tab] of tabsOf(page).entries()) {
        await expectTabDraws(
          index === 0 ? Story : tabStory(page, tab),
          page,
          tab,
        );
      }
    },
  );

  it("draws every column setting search offers as a column head", async () => {
    const offered = Object.entries(SETTINGS_COLUMNS).flatMap(([page, tabs]) =>
      Object.keys(tabs).map((tab) => `${page}/${tab}`),
    );
    expect(COLUMN_STORIES.map(({ page, tab }) => `${page}/${tab}`)).toEqual(
      offered,
    );
    for (const { page, tab, Story } of COLUMN_STORIES) {
      const view = render(<Story />);
      for (const key of SETTINGS_COLUMNS[page]?.[tab] ?? []) {
        expect(
          await within(view.container).findByRole("columnheader", {
            name: t(key),
          }),
        ).toBeTruthy();
      }
      view.unmount();
    }
  });

  it("opens Company profile on its next tab while the rollout hides the card", async () => {
    const seesCompanyContext = companyContextShown(true, COMPANY_CONTEXT_OFF);
    expect(seesCompanyContext).toBe(false);
    const { CompanyPageContextOff } = composeStories(stories);
    render(<CompanyPageContextOff />);
    // The profile tab draws only that card, so it leaves the strip and the
    // page's bare address opens the legal entities instead.
    expect(
      await screen.findByRole("button", {
        name: t("settings.part.company.entities"),
        pressed: true,
      }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", {
        name: t("settings.part.company.profile"),
      }),
    ).toBeNull();
    for (const key of COMPANY_CONTEXT_SECTIONS) {
      expect(screen.queryByText(t(key))).toBeNull();
    }
  });

  // An empty state or a grant cannot be checked from one render. Each entry
  // hides a name from search, so a new one takes an edit here.
  it("pins the unchecked exceptions to one", () => {
    const unchecked = Object.values(DRAWN_NOT_OFFERED)
      .flatMap((entries) => entries ?? [])
      .filter(({ why }) => why !== "record-filter");
    expect(unchecked).toHaveLength(1);
  });
});
