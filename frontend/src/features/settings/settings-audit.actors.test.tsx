/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { meFixture, READS_RECORDS } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { AuditLogCard } from "./settings-audit";

// The trail names who stands behind each entry, in German. The reader is "Du".
// A colleague's agent reads as that colleague, a bare connector as itself.

const READER = {
  id: "u1",
  email: "lena@seed.test",
  display_name: "Lena Fischer",
};

const ENTRIES = [
  {
    id: "al-1",
    actor_type: "human",
    actor_id: "human:u1",
    actor_name: "Lena Fischer",
    action: "update",
    entity_type: "deal",
    entity_id: "d-fleet",
    occurred_at: "2026-07-05T07:00:00Z",
  },
  {
    id: "al-2",
    actor_type: "agent",
    actor_id: "agent:runner",
    passport_id: "pp-1",
    on_behalf_of: "u2",
    on_behalf_of_name: "Marcus Brandt",
    action: "send_email",
    entity_type: "activity",
    entity_id: "01a11ea4-10cb-7576-ad76-0e5a3f9bbfae",
    occurred_at: "2026-07-05T06:00:00Z",
  },
  {
    id: "al-3",
    actor_type: "connector",
    actor_id: "connector:gmail",
    action: "create",
    entity_type: "contact",
    entity_id: "p-anna",
    occurred_at: "2026-07-05T05:00:00Z",
  },
];

// Two entries a page. A member filter answers as the server does: the member's
// own entries and the ones acted under their authority.
function auditServer() {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = new URL(String(input instanceof Request ? input.url : input));
    if (url.pathname.endsWith("/me")) {
      const me = meFixture({
        roles: ["admin"],
        allow: { ...READS_RECORDS, audit_log: ["read"] },
      });
      return jsonResponse({ ...me, user: { ...me.user, ...READER } });
    }
    if (url.pathname.endsWith("/users")) {
      return jsonResponse({
        data: [{ ...READER, status: "active", is_agent: false }],
        page: { next_cursor: null, has_more: false },
      });
    }
    if (!url.pathname.endsWith("/audit-log")) {
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }
    const member = url.searchParams.get("actor")?.replace(/^human:/, "");
    const rows = ENTRIES.filter(
      (entry) =>
        !member ||
        entry.actor_id === `human:${member}` ||
        entry.on_behalf_of === member,
    );
    const second = url.searchParams.has("cursor");
    const more = !second && rows.length > 2;
    return jsonResponse({
      data: second ? rows.slice(2) : rows.slice(0, 2),
      page: { next_cursor: more ? "c1" : null, has_more: more },
    });
  });
}

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  window.location.hash = "";
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

it("names each entry's actor in German, and loads more under the first page", async () => {
  const user = userEvent.setup();
  vi.stubGlobal("fetch", auditServer());
  render(<AuditLogCard />, "de");

  const trail = await screen.findByRole("table", {
    name: "Aufgezeichnete Aktionen",
  });
  expect(await within(trail).findByText("Du", { exact: true })).toBeVisible();
  expect(
    within(trail).getByText("Marcus Brandt", { exact: true }),
  ).toBeVisible();
  expect(within(trail).getByText("über einen Agenten")).toBeVisible();
  expect(within(trail).queryByText("agent:runner")).toBeNull();

  await user.click(screen.getByRole("button", { name: "Mehr laden" }));
  expect(
    await within(trail).findByText("connector:gmail", { exact: true }),
  ).toBeVisible();
});

// The English suite holds the dial's pick. This reads the German trail the
// filter leaves: the reader's own row, and no row of others.
it("keeps the reader's own entries, as Du, under a filter for that member", async () => {
  vi.stubGlobal("fetch", auditServer());
  window.location.hash = "#/settings/audit?actor=human%3Au1";
  render(<AuditLogCard />, "de");

  const trail = await screen.findByRole("table", {
    name: "Aufgezeichnete Aktionen",
  });
  expect(await within(trail).findByText("Du", { exact: true })).toBeVisible();
  expect(within(trail).queryByText("Marcus Brandt")).toBeNull();
  expect(within(trail).queryByText("connector:gmail")).toBeNull();
  expect(
    screen.getByRole("combobox", { name: "Ausgeführt von" }),
  ).toHaveTextContent("Lena Fischer");
});
