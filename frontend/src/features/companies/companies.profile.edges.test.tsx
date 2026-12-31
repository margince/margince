// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The page states why a company takes no changes, for a colleague's company and
// for an archived one alike. Only the archived one refuses a contact's job.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import { company360, companyBackstop } from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse } from "../../testing/story-utils";
import { CompanyScreen } from "./companies";
import { render } from "./companies.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const JOB = {
  id: "rel-1",
  kind: "employment",
  contact_id: "c-1",
  company_id: "o-1",
  role: "Head of procurement",
  can_update: true,
  can_archive: true,
  is_current_primary: true,
  source: "manual",
  captured_by: "human:u-1",
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

async function openProfile(company: Partial<typeof company360.company>) {
  const shown = { ...company360.company, ...company };
  stubFetch(
    async (url) => {
      const { pathname } = new URL(url, "https://test.local");
      if (pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({
            allow: {
              company: ["read", "update"],
              contact: ["read", "update"],
              relationship: ["read", "create", "update", "delete"],
            },
          }),
        );
      }
      if (pathname.endsWith("/relationships")) {
        return jsonResponse({ data: [JOB], page: { has_more: false } });
      }
      if (pathname.endsWith("/site-reads/latest")) {
        return new Response(null, { status: 204 });
      }
      if (/\/companies\/[^/]+$/.test(pathname)) {
        return jsonResponse(shown);
      }
      return companyBackstop(url);
    },
    { company360: { ...company360, company: shown } },
  );
  render(<CompanyScreen id="o-1" />);
  await userEvent.click(
    await screen.findByRole("button", { name: en["tab.profile"] }),
  );
  return screen.findByTestId("remove-relationship");
}

it("keeps a contact's job live on a colleague's company", async () => {
  expect(takesPress(await openProfile({ writable: false }))).toBe(true);
  expect(takesPress(screen.getByTestId("edit-record"))).toBe(true);
  expect(takesPress(screen.getByTestId("add-relationship"))).toBe(true);
});

it("disables the same job on an archived company, by the page's sentence", async () => {
  const remove = await openProfile({
    writable: false,
    archived_at: "2026-07-13T00:00:00Z",
  });
  for (const verb of [
    remove,
    screen.getByTestId("edit-record"),
    screen.getByTestId("add-relationship"),
  ]) {
    expect(verb).toHaveAttribute("aria-disabled", "true");
    expect(verb).toHaveAccessibleDescription(en["record.archivedReadOnly"]);
  }
});
