// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { en } from "../../i18n/en";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { meeting } from "../../testing/meetingfixture";
import { StoryProviders, storyQueryClient } from "../../testing/story-utils";
import { DailyCalendar } from "./daily.calendar";
import { DailyWeek } from "./daily.week";

afterEach(() => {
  cleanup();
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

const tomorrow = (n: number, clock: string, title: string) => ({
  ...meeting(
    `00000000-0000-4000-8000-00000000009${n}`,
    `${shiftCalendarDay(calendarDay(new Date(), "UTC"), 1)}T${clock}:00Z`,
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
          tomorrow(1, "09:00", "Meeting a"),
          tomorrow(2, "09:30", "Meeting b"),
          tomorrow(3, "12:00", "Meeting c"),
        ],
        page: { has_more: false },
        calendar: "connected",
      }),
  });
  render(
    <StoryProviders client={storyQueryClient()}>
      <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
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
