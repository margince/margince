import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type RenderResult,
  render as rtlRender,
  within,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { components } from "../api/schema";
import { Database, ShieldCheck, UserRound } from "../design-system/icons";
import { LocaleProvider } from "../i18n";
import type { NavSection } from "../lib/navsection";
import { PHONE_MAX_WIDTH, widthMedia } from "../lib/viewport";

// The doubles the shell's chrome suites share, in one place.
//
// shell.test.tsx and rail.test.tsx are two halves of one surface, so they need
// the same mount (a fresh query client under the locale provider), the same
// phone-width stub and the same section fixture. These are test doubles rather
// than production — a duplicated copy would be legitimate for a pair of ten-line
// helpers — but `fixtureSection` is a fixture of the NavSection CONTRACT, with a
// synthetic third level nothing in production publishes, and two copies of that
// drift the moment the shape changes. So it lives here, and the render harness
// and viewport stub come with it rather than being split across two homes.
//
// It is NOT a *.test.* file, on purpose, for the same reason
// src/testing/appharness.tsx is not: the design-system and lint gates skip test
// files, and a helper the real chrome is mounted through answers to the app's
// rules.

/**
 * A query client with retries off, fresh per mount.
 *
 * Never a shared one: react-query caches by key, so a client carried between
 * tests would serve one case's record to the next.
 */
export const newClient = () =>
  new QueryClient({ defaultOptions: { queries: { retry: false } } });

/** Mount under a caller's own client — for a case that seeds the cache first. */
export const renderWith = (client: QueryClient, ui: ReactNode): RenderResult =>
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );

/**
 * The `/me` snapshot of a rep — a seat that may not read the company profile —
 * carrying the installation's brand, which `/me` hands every seat.
 */
export const repSeeing = (
  brand?: components["schemas"]["InstallationBrand"],
) => ({ roles: ["rep"], teams: [], installation_brand: brand });

/**
 * A company with both marks. The panel has two widths, and the square mark is
 * the one drawn at 56px; the wide one stands there when no icon was uploaded.
 */
export const TWO_MARKS = {
  display_name: "Demo GmbH",
  logo_url: "/v1/companies/55555555-5555-4555-8555-555555555555/logo",
  logo_icon_url: "/v1/companies/55555555-5555-4555-8555-555555555555/logo/icon",
};

/** Mount under a client of its own — what a case that reads no cache wants. */
export const render = (ui: ReactNode): RenderResult =>
  renderWith(newClient(), ui);

/**
 * The shell cannot render without a way to open the palette; the handler belongs
 * to the top bar's search button and is proved there, so cases here pass one
 * that records nothing.
 */
export const ignoreSearch = () => undefined;

/**
 * Phone width, for the chrome that has to know it, not only be laid out by it
 * (lib/viewport.ts). jsdom's own window answers every media query with false.
 * So every other case renders the wide arrangement, which the desktop
 * assertions rely on.
 *
 * Only the QUERY the app asks for matches: a stub that answered true to
 * everything would also tell the theme the reader prefers a dark one.
 */
export function stubPhoneViewport({ wide: startsWide = false } = {}): {
  widen: () => void;
  narrow: () => void;
} {
  const phone = widthMedia(PHONE_MAX_WIDTH);
  const listeners = new Set<() => void>();
  let wide = startsWide;
  vi.stubGlobal("matchMedia", (query: string) => ({
    get matches() {
      return query === phone && !wide;
    },
    media: query,
    addEventListener: (_: string, listener: () => void) => {
      if (query === phone) {
        listeners.add(listener);
      }
    },
    removeEventListener: (_: string, listener: () => void) =>
      listeners.delete(listener),
  }));
  const resize = (toWide: boolean) => {
    wide = toWide;
    for (const listener of listeners) {
      listener();
    }
  };
  return {
    /** The window widens past the phone width, as a rotate or a resize does. */
    widen: () => resize(true),
    /** The window narrows to the phone width. */
    narrow: () => resize(false),
  };
}

/**
 * A section with a THIRD level under one of its entries.
 *
 * Settings — the only real section the app ships — is two levels deep, so
 * nothing in production would prove the renderer takes its depth from the data
 * rather than from a hard-coded pair of levels.
 */
export function fixtureSection(activeId?: string): NavSection {
  return {
    screen: "settings",
    titleKey: "nav.settings",
    activeId,
    groups: [
      {
        headingKey: "settings.group.me",
        items: [
          { id: "account", labelKey: "settings.tab.account", icon: UserRound },
        ],
      },
      {
        headingKey: "settings.group.governance",
        items: [
          {
            // The child level is SYNTHETIC: no settings entry publishes children,
            // so nothing in production proves the renderer takes its depth from the
            // data. The parent and child deliberately borrow labels rather than
            // entry IDS — `#/settings/privacy/data-model` would name two real
            // sibling entries as parent and child, which the settings level does
            // not publish and a reader would take for the real shape.
            id: "deep",
            labelKey: "settings.tab.privacy",
            icon: ShieldCheck,
            children: [
              {
                id: "deeper",
                labelKey: "settings.tab.records",
                icon: Database,
              },
            ],
          },
        ],
      },
    ],
  };
}

/**
 * The names the rail publishes over its groups, in the order it draws them.
 *
 * Read as GROUPS, not as headings: a rail group is a `role="group"` named
 * through `aria-labelledby`, because words over a set of navigation links name
 * that set rather than a place in the document outline. The name is taken the
 * way the accessibility tree takes it — from the element the group points at —
 * so a group that lost its wiring comes back `undefined` and fails the
 * comparison, where reading the class would have returned the words anyway.
 *
 * Shared because three chrome suites ask the same question of the same panel:
 * the rail's own, and the two that walk the settings level through it.
 */
export function navGroupNames(
  scope: HTMLElement = document.body,
): (string | undefined)[] {
  return within(scope)
    .getAllByRole("group")
    .map((group) => {
      const labelId = group.getAttribute("aria-labelledby");
      const label = labelId ? document.getElementById(labelId) : null;
      return label?.textContent ?? undefined;
    });
}
