// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CompaniesScreen } from "../features/companies/companies";
import { ContactsScreen } from "../features/contacts/contacts";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { type GrantSpec, meFixture } from "../testing/mefixture";

// The contacts and companies lists offer the same two bulk verbs over a
// selection, and both open the preview before anything is written. The row a
// reader ticks is the row the preview names, at the version the list showed.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

// The grants the bar's verbs ask: a record's update and delete, a task.
const WRITER: GrantSpec = {
  contact: ["read", "update", "delete"],
  company: ["read", "update", "delete"],
  activity: ["read", "create"],
};

function render(
  ui: ReactNode,
  allow: GrantSpec = WRITER,
  seat: "full" | "read" = "full",
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all", allow, seat }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

/** Opens the bar's More menu, which holds every verb past the owner's. */
async function openMore(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: en["bulk.moreVerbs"] }));
}

/** Serves one list page at `listPath`, the roster, and an empty preview. */
function stubList(listPath: string, rows: readonly unknown[]) {
  const previews: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request) => {
      const path = new URL(input.url, "https://test.local").pathname;
      if (path === "/v1/bulk/preview") {
        previews.push(await input.clone().json());
        return json({
          record_type: "contact",
          verb: "archive",
          count: 0,
          affected: [],
          excluded: [],
          sample: [],
          requires_confirmation: false,
        });
      }
      if (path === listPath) {
        return json({ data: rows, page: { next_cursor: null } });
      }
      return json({ data: [], page: { next_cursor: null } });
    }),
  );
  return previews;
}

const cases = [
  {
    screen: "contacts",
    ui: <ContactsScreen />,
    listPath: "/v1/contacts",
    recordType: "contact",
    row: {
      id: "c-1",
      full_name: "Anna Weber",
      captured_by: "human:u-1",
      source: "manual",
      version: 4,
    },
    name: "Anna Weber",
  },
  {
    screen: "companies",
    ui: <CompaniesScreen />,
    listPath: "/v1/companies",
    recordType: "company",
    row: {
      id: "co-1",
      display_name: "Brandt GmbH",
      captured_by: "human:u-1",
      source: "manual",
      version: 9,
    },
    name: "Brandt GmbH",
  },
] as const;

describe.each(cases)("the $screen list's bulk bar", (entry) => {
  it("appears once a row is selected, and archive previews that row at its version", async () => {
    const previews = stubList(entry.listPath, [entry.row]);
    const user = userEvent.setup();
    render(entry.ui);

    const tick = await screen.findByRole("checkbox", {
      name: en["bulk.selectRow"].replace("{name}", entry.name),
    });
    expect(
      screen.queryByRole("button", { name: en["bulk.archive"] }),
    ).toBeNull();

    await user.click(tick);
    expect(
      screen.getByRole("combobox", { name: en["bulk.owner"] }),
    ).toBeInTheDocument();
    await openMore(user);
    await user.click(
      await screen.findByRole("button", { name: en["bulk.archive"] }),
    );

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(en["bulk.nothing"]),
    ).toBeInTheDocument();
    await waitFor(() => expect(previews).toHaveLength(1));
    expect(previews[0]).toEqual({
      record_type: entry.recordType,
      verb: "archive",
      items: [{ id: entry.row.id, version: entry.row.version }],
    });
  });

  // The seeded Read-only role: every record kind read, nothing written. The
  // server refuses each of these verbs at its preview, so the bar refuses them
  // first and says why once.
  it("refuses a seat that may only read every verb that changes a record", async () => {
    stubList(entry.listPath, [entry.row]);
    const user = userEvent.setup();
    render(entry.ui, {
      contact: ["read"],
      company: ["read"],
      activity: ["read"],
    });

    await user.click(
      await screen.findByRole("checkbox", {
        name: en["bulk.selectRow"].replace("{name}", entry.name),
      }),
    );
    await openMore(user);
    const sentences = new Set<string | null>();
    for (const verb of [
      en["bulk.assign"],
      en["bulk.createTask"],
      en["bulk.addTag"],
      en["bulk.removeTag"],
      en["bulk.archive"],
    ]) {
      const button = await screen.findByRole("button", { name: verb });
      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).toHaveAccessibleDescription(en["record.roleReadsOnly"]);
      sentences.add(button.getAttribute("aria-describedby"));
    }
    expect(sentences.size).toBe(1);
  });

  // A read seat is clamped before any role is asked. The list offers it no
  // row to tick, so no bulk write can start, and the head says why once.
  it("gives a read seat no row to tick and no bulk verb, and names the seat", async () => {
    stubList(entry.listPath, [entry.row]);
    render(entry.ui, WRITER, "read");

    expect(await screen.findByText(en["settings.seatRefused"])).toBeVisible();
    expect((await screen.findAllByText(entry.name)).length).toBeGreaterThan(0);
    expect(
      screen.queryByRole("checkbox", {
        name: en["bulk.selectRow"].replace("{name}", entry.name),
      }),
    ).toBeNull();
    for (const verb of [
      en["bulk.assign"],
      en["bulk.moreVerbs"],
      en["bulk.archive"],
    ]) {
      expect(screen.queryByRole("button", { name: verb })).toBeNull();
    }
    expect(
      screen.queryByRole("combobox", { name: en["bulk.owner"] }),
    ).toBeNull();
  });
});
