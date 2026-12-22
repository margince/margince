// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { ContactMeetingsTab } from "./contactmeetings";

type Activity = components["schemas"]["Activity"];
type Contact360 = components["schemas"]["Contact360"];

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const view: Contact360 = {
  as_of: "2026-09-30T09:00:00Z",
  sections_omitted: [],
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    first_name: "Dana",
    primary_email: "dana@buyer.example",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  activities: { data: [], page: { has_more: false } },
};

function meeting(id: string, at: string, row: Partial<Activity>): Activity {
  return {
    id,
    kind: "meeting",
    subject: `Call ${id}`,
    occurred_at: at,
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "gcal",
    captured_by: "connector:gcal",
    content_state: "available",
    created_at: "2026-08-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
    writable: true,
    awaiting_outcome: true,
    meeting_status: "booked",
    version: 3,
    ...row,
  };
}

// Each PATCH stores what the server would answer for that meeting.
function mount(initial: Activity[], answer: (row: Activity) => Activity) {
  let stored = initial;
  const routes: Record<string, (body: unknown) => Response> = {};
  for (const row of initial) {
    routes[`GET /activities/${row.id}`] = () =>
      jsonResponse(stored.find((one) => one.id === row.id));
    routes[`PATCH /activities/${row.id}`] = () => {
      const saved = answer(stored.find((one) => one.id === row.id) ?? row);
      stored = stored.map((one) => (one.id === row.id ? saved : one));
      return jsonResponse(saved);
    };
  }
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }, { seat: "full" }),
    "GET /activities": () =>
      jsonResponse({ data: stored, page: { has_more: false } }),
    ...routes,
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <ContactMeetingsTab view={view} />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const RECORDED = en["worklist.verb.meetingOutcomeRecorded"];
const AFTER_NO_SHOW = en["meeting.sendBookingLink"];

it("offers no Undo after a cancel of a meeting an invitation held, though the saved row no longer says so", async () => {
  mount(
    [
      meeting("m-1", "2026-08-31T09:00:00Z", {
        calendar_managed: true,
        invitation_status: "confirmed",
      }),
    ],
    (row) => ({
      ...row,
      meeting_status: "canceled",
      invitation_status: "canceled",
      calendar_managed: false,
      awaiting_outcome: false,
    }),
  );
  const user = userEvent.setup();
  const panel = await screen.findByRole("region", { name: "Past" });

  await user.click(
    await within(panel).findByRole("button", {
      name: "More actions for Call m-1",
    }),
  );
  await user.click(await screen.findByRole("button", { name: "Canceled" }));

  expect(await screen.findByText(RECORDED)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

it("offers Undo after a cancel of a meeting no invitation held", async () => {
  mount([meeting("m-1", "2026-08-31T09:00:00Z", {})], (row) => ({
    ...row,
    meeting_status: "canceled",
    awaiting_outcome: false,
  }));
  const user = userEvent.setup();
  const panel = await screen.findByRole("region", { name: "Past" });

  await user.click(
    await within(panel).findByRole("button", {
      name: "More actions for Call m-1",
    }),
  );
  await user.click(await screen.findByRole("button", { name: "Canceled" }));

  expect(await screen.findByRole("button", { name: "Undo" })).toBeTruthy();
});

it("keeps one meeting's next step when another meeting is answered after it", async () => {
  mount(
    [
      meeting("m-1", "2026-08-31T09:00:00Z", {}),
      meeting("m-2", "2026-08-30T09:00:00Z", {}),
    ],
    (row) => ({ ...row, meeting_status: "no_show", awaiting_outcome: false }),
  );
  const user = userEvent.setup();
  const panel = await screen.findByRole("region", { name: "Past" });

  for (const id of ["m-1", "m-2"]) {
    await user.click(
      await within(panel).findByRole("button", {
        name: `More actions for Call ${id}`,
      }),
    );
    await user.click(await screen.findByRole("button", { name: "No-show" }));
    await within(panel).findAllByRole("button", { name: AFTER_NO_SHOW });
  }

  expect(
    await within(panel).findAllByRole("button", { name: AFTER_NO_SHOW }),
  ).toHaveLength(2);
});
