// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ShellWindows } from "../../testing/shellwindows";
import { jsonResponse } from "../../testing/story-utils";
import { ContactTimelineTab } from "./contacttabs";

// All is the conversation and Changes is the record's edits. All can go wrong
// by letting a field change back in among the mail. A capped page can go wrong
// by reading as the whole ledger.

type Contact360 = components["schemas"]["Contact360"];
type SectionActivity = NonNullable<Contact360["activities"]>["data"][number];

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

function activity(
  row: Pick<SectionActivity, "id" | "kind" | "occurred_at"> &
    Partial<SectionActivity>,
): SectionActivity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    ...CAPTURED,
    ...row,
  };
}

function viewWith(hasMore: boolean): Contact360 {
  return {
    as_of: "2026-08-13T09:00:00Z",
    contact: { id: "p-1", full_name: "Dana Buyer", ...CAPTURED },
    sections_omitted: [],
    activities: {
      data: [
        activity({
          id: "a-1",
          kind: "email",
          subject: "Fleet renewal",
          occurred_at: "2026-08-11T12:00:00Z",
        }),
        activity({
          id: "a-2",
          kind: "email",
          subject: "Depot access",
          occurred_at: "2026-08-09T08:00:00Z",
        }),
      ],
      page: { has_more: hasMore },
    },
  };
}

const ownerChange: components["schemas"]["FieldHistoryEntry"] = {
  id: "h-1",
  entity_type: "contact",
  entity_id: "p-1",
  field: "owner_id",
  old_value: null,
  new_value: "Lena Fischer",
  // Between the two activities above, where a time-ordered merge would put it.
  changed_at: "2026-08-10T09:00:00Z",
  actor_type: "human",
  actor_id: "u-1",
};

/**
 * changeReads records which change reads the tab made: the field-history feed,
 * which holds one change, and the record history behind Changes.
 */
function changeReads() {
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      calls.push(url);
      const data = url.includes("/field-history") ? [ownerChange] : [];
      return jsonResponse({ data, page: { has_more: false } });
    }),
  );
  return {
    changesRead: () => calls.some((url) => url.includes("/field-history")),
    historyRead: () =>
      calls.some((url) => /\/records\/[^/]+\/[^/]+\/history/.test(url)),
  };
}

function draw(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ShellWindows>{node}</ShellWindows>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("opens on All, which holds the exchanges and no field change", async () => {
  const feed = changeReads();
  draw(<ContactTimelineTab contactId="p-1" view={viewWith(false)} />);

  expect(screen.getByText("Fleet renewal")).toBeTruthy();
  expect(screen.getByText("Depot access")).toBeTruthy();
  expect(screen.queryByText(englishCopy["history.field.owner_id"])).toBeNull();
  expect(feed.changesRead()).toBe(false);
});

it("offers All, Threads and Changes, and no Activities cut", () => {
  draw(<ContactTimelineTab contactId="p-1" view={viewWith(false)} />);

  const cuts = screen
    .getByRole("group", { name: englishCopy["chronology.label"] })
    .querySelectorAll("button");
  expect([...cuts].map((cut) => cut.textContent)).toEqual([
    englishCopy["chronology.all"],
    englishCopy["chronology.conversations"],
    englishCopy["chronology.changes"],
  ]);
});

it("reads the record's history only once the reader asks for the changes", async () => {
  const user = userEvent.setup();
  const feed = changeReads();
  draw(<ContactTimelineTab contactId="p-1" view={viewWith(false)} />);

  expect(feed.historyRead()).toBe(false);

  await user.click(
    screen.getByRole("button", { name: englishCopy["chronology.changes"] }),
  );

  await waitFor(() => expect(feed.historyRead()).toBe(true));
  // An activity showing here would mean the filter narrowed nothing.
  expect(screen.queryByText("Fleet renewal")).toBeNull();
});

// A task further out than the Worklist's horizon shows its day nowhere else
// on the record. Its History row says when it is due and who holds it.
it("says when a task is due and who holds it", () => {
  const view = viewWith(false);
  draw(
    <ContactTimelineTab
      contactId="p-1"
      view={{
        ...view,
        activities: {
          data: [
            activity({
              id: "t-1",
              kind: "task",
              subject: "Call back about pricing",
              occurred_at: "2026-08-11T12:00:00Z",
              due_at: "2026-09-02T10:00:00Z",
              due_has_time: false,
              assignee_id: null,
            }),
          ],
          page: { has_more: false },
        },
      }}
    />,
  );

  const row = screen.getByText("Call back about pricing").closest("li");
  expect(row?.textContent).toMatch(/Unassigned · Due \S/);
});

it("says neither on a completed task", () => {
  const view = viewWith(false);
  draw(
    <ContactTimelineTab
      contactId="p-1"
      view={{
        ...view,
        activities: {
          data: [
            activity({
              id: "t-2",
              kind: "task",
              subject: "Sent the price list",
              occurred_at: "2026-08-11T12:00:00Z",
              due_at: "2026-08-02T10:00:00Z",
              is_done: true,
              assignee_id: null,
            }),
          ],
          page: { has_more: false },
        },
      }}
    />,
  );

  const row = screen.getByText("Sent the price list").closest("li");
  expect(row?.textContent).toContain("Completed");
  expect(row?.textContent).not.toMatch(/Due |Unassigned/);
});

// A page the list can read on from pages on; the notice is for a surface
// that cannot.
it("reads on past a capped page rather than stopping at it", () => {
  draw(<ContactTimelineTab contactId="p-1" view={viewWith(true)} />);

  expect(document.querySelector(".tl-pager")).not.toBeNull();
  expect(
    screen.queryByText(englishCopy["chronology.truncatedActivities"]),
  ).toBeNull();
});

it("keeps that notice off a page the server did not cut", () => {
  draw(<ContactTimelineTab contactId="p-1" view={viewWith(false)} />);

  expect(
    screen.queryByText(englishCopy["chronology.truncatedActivities"]),
  ).toBeNull();
});
