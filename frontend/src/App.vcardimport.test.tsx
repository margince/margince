// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  memoryStorage,
  renderApp,
  sessionOnlyFetch,
  teardownApp,
} from "./testing/appharness";
import { meFixture, READS_RECORDS } from "./testing/mefixture";
// The screens these cases open, loaded while the file is collected. A screen's
// first import costs seconds; inside a case it races the case's own waiters.
import "./features/contacts/contacts";
import { en as englishCopy } from "./i18n/en";

// The import writes contacts, so the seat holds the two grants it asks.
const IMPORTER = meFixture({
  allow: { ...READS_RECORDS, contact: ["read", "create", "update"] },
});

// `#/contacts/import` is asserted through the real router, shell and trail.
// The screens alone cannot see `import` read as a contact id, nor the drawer
// closing onto the list's own address.

const SETTLE_MS = 10_000;

function requestedUrls(fetchSpy: ReturnType<typeof vi.fn>): string[] {
  return fetchSpy.mock.calls.map(([input]) =>
    String(input instanceof Request ? input.url : input),
  );
}

let fetchSpy: ReturnType<typeof vi.fn>;

// Defined on the instance below, so the browser's own answer is put back after.
const browserLanguages = Object.getOwnPropertyDescriptor(
  globalThis.navigator,
  "languages",
);

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  Object.defineProperty(globalThis.navigator, "languages", {
    value: ["en-US"],
    configurable: true,
  });
  const session = sessionOnlyFetch();
  fetchSpy = vi.fn(async (input: Request | string | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    if (!url.endsWith("/v1/me")) {
      return session(input);
    }
    return new Response(JSON.stringify(IMPORTER), {
      headers: { "Content-Type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(async () => {
  cleanup();
  await teardownApp();
  vi.unstubAllGlobals();
  window.location.hash = "";
  if (browserLanguages) {
    Object.defineProperty(globalThis.navigator, "languages", browserLanguages);
  } else {
    Reflect.deleteProperty(globalThis.navigator, "languages");
  }
});

// The corner X comes last; the foot's Close is the first of the two.
function closeButton(dialog: HTMLElement): HTMLElement {
  const [footClose] = within(dialog).getAllByRole("button", {
    name: englishCopy["common.close"],
  });
  if (!footClose) throw new Error("the drawer drew no Close");
  return footClose;
}

async function drawerOverTheList() {
  const dialog = await screen.findByRole(
    "dialog",
    { name: englishCopy["vcardImport.title"] },
    { timeout: SETTLE_MS },
  );
  await waitFor(
    () =>
      expect(
        screen.getByRole("heading", { level: 1, name: "Contacts" }),
      ).toBeInTheDocument(),
    { timeout: SETTLE_MS },
  );
  return dialog;
}

describe("the vCard import address", () => {
  it(
    "opens the import drawer over the contact list on a deep link",
    async () => {
      window.location.hash = "#/contacts/import";
      renderApp();

      const dialog = await drawerOverTheList();
      expect(within(dialog).getByTestId("vcard-import-file")).toBeVisible();
      expect(
        requestedUrls(fetchSpy).filter((url) =>
          /\/v1\/contacts\/import\b/.test(url),
        ),
      ).toEqual([]);
      // The list is the page, as under its create form: no Back, and the
      // Contacts row is the current page.
      expect(screen.queryByText("Name could not load")).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
      expect(
        screen.getByRole("link", { name: "Contacts", current: "page" }),
      ).toHaveAttribute("href", "/#/contacts");
    },
    SETTLE_MS * 2,
  );

  it(
    "closes a cold link onto the contact list its dials narrow",
    async () => {
      const user = userEvent.setup();
      window.location.hash = "#/contacts/import?q=ada&sort=full_name";
      renderApp();
      const dialog = await drawerOverTheList();

      await user.click(closeButton(dialog));

      await waitFor(
        () => expect(window.location.hash.split("?")[0]).toBe("#/contacts"),
        { timeout: SETTLE_MS },
      );
      const dials = new URLSearchParams(window.location.hash.split("?")[1]);
      expect([dials.get("q"), dials.get("sort")]).toEqual(["ada", "full_name"]);
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull(), {
        timeout: SETTLE_MS,
      });
    },
    SETTLE_MS * 4,
  );

  it(
    "names the company a company dial carries",
    async () => {
      window.location.hash = "#/contacts/import?company=co-acme";
      renderApp();

      const dialog = await drawerOverTheList();
      expect(
        within(dialog).getByTestId("vcard-import-company"),
      ).toHaveTextContent(englishCopy["vcardImport.forCompany"]);
      const lists = requestedUrls(fetchSpy).filter((url) =>
        new URL(url, "http://app.test").pathname.endsWith("/v1/contacts"),
      );
      expect(lists.length).toBeGreaterThan(0);
      for (const url of lists) {
        expect(
          new URL(url, "http://app.test").searchParams.has("company"),
        ).toBe(false);
      }
    },
    SETTLE_MS * 2,
  );

  it(
    "closes a company dial's drawer onto that company's Contacts tab",
    async () => {
      const user = userEvent.setup();
      window.location.hash = "#/contacts/import?company=co-acme";
      renderApp();
      const dialog = await drawerOverTheList();

      await user.click(closeButton(dialog));

      await waitFor(
        () =>
          expect(window.location.hash.split("?")[0]).toBe(
            "#/companies/co-acme/contacts",
          ),
        { timeout: SETTLE_MS },
      );
    },
    SETTLE_MS * 3,
  );

  it(
    "opens over the list as narrowed, and closes back onto that entry",
    async () => {
      const user = userEvent.setup();
      window.location.hash = "#/deals";
      renderApp();
      window.location.hash = "#/contacts?q=ada";
      // Import vCards sits under the head's ⋯ with the list's other ways in,
      // and the head offers ⋯ once the seat's grants have loaded.
      const more = { name: englishCopy["list.headActions"] };
      await waitFor(
        () => {
          expect(
            screen.getByRole("heading", { level: 1, name: "Contacts" }),
          ).toBeInTheDocument();
          expect(screen.getByRole("button", more)).toBeInTheDocument();
        },
        { timeout: SETTLE_MS },
      );

      await user.click(screen.getByRole("button", more));
      await user.click(screen.getByTestId("vcard-import"));
      const dialog = await drawerOverTheList();
      expect(
        new URLSearchParams(window.location.hash.split("?")[1]).get("q"),
      ).toBe("ada");

      await user.click(closeButton(dialog));
      await waitFor(
        () => expect(window.location.hash).toMatch(/^#\/contacts\?(.*&)?q=ada/),
        { timeout: SETTLE_MS },
      );
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull(), {
        timeout: SETTLE_MS,
      });

      // No second entry of the list stands behind it: Back leaves the list.
      globalThis.history.back();
      await waitFor(
        () => expect(window.location.hash.split("?")[0]).toBe("#/deals"),
        { timeout: SETTLE_MS },
      );
    },
    SETTLE_MS * 6,
  );

  it(
    "returns to the contact list on the browser's Back",
    async () => {
      window.location.hash = "#/contacts";
      renderApp();
      await waitFor(
        () =>
          expect(
            screen.getByRole("heading", { level: 1, name: "Contacts" }),
          ).toBeInTheDocument(),
        { timeout: SETTLE_MS },
      );

      window.location.hash = "#/contacts/import";
      await drawerOverTheList();

      globalThis.history.back();
      await waitFor(
        () => expect(window.location.hash.split("?")[0]).toBe("#/contacts"),
        { timeout: SETTLE_MS },
      );
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull(), {
        timeout: SETTLE_MS,
      });
    },
    SETTLE_MS * 5,
  );
});
