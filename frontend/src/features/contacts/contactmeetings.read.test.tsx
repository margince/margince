// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { formatTimeRange } from "../../format/meetingtime";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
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
    attachable: true,
    first_name: "Dana",
    primary_email: "dana@buyer.example",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  activities: { data: [], page: { has_more: false } },
};

function meeting(id: string, at: string, row: Partial<Activity> = {}) {
  return {
    id,
    occurred_at: at,
    occurred_precision: "instant",
    offers_email: false,
    kind: "meeting",
    subject: `Call ${id}`,
    duration_seconds: 1800,
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    content_state: "available",
    meeting_status: "held",
    created_at: "2026-09-01T08:00:00Z",
    updated_at: "2026-09-01T08:00:00Z",
    ...row,
  } satisfies Activity;
}

function page(rows: Activity[], nextCursor?: string) {
  return jsonResponse({
    data: rows,
    page: { has_more: Boolean(nextCursor), next_cursor: nextCursor ?? null },
  });
}

function mount(routes: RouteMap, shown: Contact360 = view) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }, { seat: "full" }),
    ...routes,
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={FIXTURE_TIMEZONE}>
          <ContactMeetingsTab view={shown} />
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const weekly = Array.from({ length: 20 }, (_, week) =>
  meeting(
    `w${week}`,
    new Date(
      Date.parse("2026-09-23T09:00:00Z") - week * 7 * 864e5,
    ).toISOString(),
  ),
);

it("counts the past year with a plus while older pages are unread", async () => {
  mount({ "GET /activities": () => page(weekly, "c-2") });
  expect(await screen.findByText("20+ held in the past year")).toBeTruthy();
});

it("keeps the rows read when an older page fails, and offers a Retry under Past", async () => {
  mount({
    "GET /activities": (_body, url) =>
      url?.searchParams.get("cursor")
        ? jsonResponse(
            { title: "Internal error", status: 500, code: "internal" },
            500,
          )
        : page(weekly.slice(0, 3), "c-2"),
  });
  const user = userEvent.setup();
  const past = await screen.findByRole("region", { name: "Past" });
  await within(past).findByText("Call w0");

  await user.click(
    within(past).getByRole("button", {
      name: en["contact.meetings.showOlder"],
    }),
  );

  expect(
    await within(past).findByRole("button", { name: "Retry" }),
  ).toBeTruthy();
  expect(within(past).getByText("Call w0")).toBeTruthy();
  expect(screen.getByText(en["contact.meetings.rhythm.title"])).toBeTruthy();
  const upcoming = screen.getByRole("region", { name: "Upcoming" });
  expect(within(upcoming).queryByRole("button", { name: "Retry" })).toBeNull();
});

it("draws no start-only time for the next meeting while its row is still being read", async () => {
  let release: (() => void) | undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const next = meeting("n-1", "2026-10-02T09:00:00Z", {
    meeting_status: "booked",
  });
  mount(
    {
      "GET /activities": async () => {
        await gate;
        return page([next]);
      },
    },
    {
      ...view,
      next_meeting: {
        activity_id: next.id,
        starts_at: next.occurred_at,
        occurred_precision: "instant",
        subject: next.subject,
        participants: [],
      },
    },
  );
  expect(await screen.findByText("Call n-1")).toBeTruthy();
  expect(screen.queryByText("09:00")).toBeNull();

  release?.();

  expect(
    await screen.findByText(
      formatTimeRange(
        next.occurred_at,
        "2026-10-02T09:30:00Z",
        "en",
        FIXTURE_TIMEZONE,
      ),
    ),
  ).toBeTruthy();
});
