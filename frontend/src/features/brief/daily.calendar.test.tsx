// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { meeting } from "../../testing/meetingfixture";
import { StoryProviders, storyQueryClient } from "../../testing/story-utils";
import { DailyCalendar } from "./daily.calendar";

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

it("lists the meetings that were read of a day the page was cut on", async () => {
  vi.useFakeTimers({
    now: Date.parse("2026-12-11T09:12:00Z"),
    toFake: ["Date"],
  });
  stubApi({
    "GET /activities": () =>
      jsonResponse({
        data: [
          meeting("m-1", "2026-12-11T12:00:00Z", "Pilot review", "booked"),
          meeting("m-2", "2026-12-11T13:00:00Z", "Rollout planning", "booked"),
        ],
        page: { has_more: true },
        calendar: "connected",
      }),
  });
  render(
    <StoryProviders client={storyQueryClient()}>
      <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
    </StoryProviders>,
  );
  expect(
    await screen.findByRole("button", { name: /Pilot review/ }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: /Rollout planning/ })).toBeTruthy();
  expect(screen.getByText(en["daily.calendar.partial"])).toBeTruthy();
});
