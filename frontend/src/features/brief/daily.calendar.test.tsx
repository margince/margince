// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { meeting } from "../../testing/meetingfixture";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import { StoryProviders, storyQueryClient } from "../../testing/story-utils";
import { DailyCalendar } from "./daily.calendar";
import { DailyWeek } from "./daily.week";

// Mid-morning in the fixture zone, so meetings hours apart stay on one day.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-06-15T09:00:00Z"));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("says the calendar is not refreshed even when it has no other meeting to list", async () => {
  let failing = false;
  const calls = stubApi({
    "GET /activities": () =>
      failing
        ? jsonResponse({ title: "unavailable", status: 503 }, 503)
        : jsonResponse({
            data: [],
            page: { has_more: false },
            calendar: "connected",
          }),
  });
  const client = storyQueryClient();
  render(
    <StoryProviders client={client}>
      <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
    </StoryProviders>,
  );
  await waitFor(() =>
    expect(calls.some((call) => call.path === "/activities")).toBe(true),
  );
  await waitFor(() =>
    expect(screen.queryByText(en["common.loading"])).toBeNull(),
  );
  expect(screen.queryByText(en["state.stale"])).toBeNull();

  failing = true;
  await act(() => client.refetchQueries({ queryKey: ["activities"] }));
  expect(await screen.findByText(en["state.stale"])).toBeTruthy();
});

it("keeps the partial line beside the stale one when a cut page has no other meeting", async () => {
  let failing = false;
  stubApi({
    "GET /activities": () =>
      failing
        ? jsonResponse({ title: "unavailable", status: 503 }, 503)
        : jsonResponse({
            data: [],
            page: { has_more: true },
            calendar: "connected",
          }),
  });
  const client = storyQueryClient();
  render(
    <StoryProviders client={client}>
      <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
    </StoryProviders>,
  );
  expect(await screen.findByText(en["daily.calendar.partial"])).toBeTruthy();

  failing = true;
  await act(() => client.refetchQueries({ queryKey: ["activities"] }));
  expect(await screen.findByText(en["state.stale"])).toBeTruthy();
  expect(screen.getByText(en["daily.calendar.partial"])).toBeTruthy();
});

/** An hour's meeting that starts this many minutes after this time tomorrow. */
const tomorrow = (n: number, minutes: number, title: string) => ({
  ...meeting(
    `00000000-0000-4000-8000-00000000009${n}`,
    new Date(Date.now() + (24 * 60 + minutes) * 60_000).toISOString(),
    title,
    "booked",
  ),
  duration_seconds: 3600,
});

it("marks the meetings that overlap in the list", async () => {
  stubApi({
    "GET /activities": () =>
      jsonResponse({
        data: [
          tomorrow(1, 0, "Meeting a"),
          tomorrow(2, 30, "Meeting b"),
          tomorrow(3, 180, "Meeting c"),
        ],
        page: { has_more: false },
        calendar: "connected",
      }),
  });
  render(
    <StoryProviders client={storyQueryClient()}>
      <ViewerZoneProvider zone={FIXTURE_TIMEZONE}>
        <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
      </ViewerZoneProvider>
    </StoryProviders>,
  );
  await screen.findByText(/Meeting a/);
  // The mark sits on the meeting that starts before the other has ended.
  const mark = screen.getByText(en["daily.week.overlap"]);
  expect(mark.closest("button")?.textContent).toContain("Meeting b");
  expect(screen.getByText(/Meeting c/).textContent).toBe("Meeting c");
});

it("says a day it could not read is not known, so it does not look free", async () => {
  stubApi({
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  render(
    <StoryProviders client={storyQueryClient()}>
      <DailyWeek
        meetings={[]}
        section={undefined}
        read={{ pending: false, refreshFailed: false, onRetry: () => {} }}
        onOpenMeeting={() => {}}
      />
    </StoryProviders>,
  );
  expect(
    (await screen.findAllByText(en["daily.week.dayUnread"])).length,
  ).toBeGreaterThan(0);
});
