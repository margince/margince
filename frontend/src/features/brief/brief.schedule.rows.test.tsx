/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import { SchedulePanel } from "./brief.schedule";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const NOW = Date.parse("2026-08-21T06:50:00Z");

function draw(day: ReturnType<typeof readingsDay>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      Promise.resolve(
        Response.json({
          data: [],
          providers: [],
          seat_capture: { allowed: true },
        }),
      ),
    ),
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <SchedulePanel day={day} state="ready" now={NOW} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("draws a meeting known only by its date with no start time", () => {
  draw(
    readingsDay({}, [
      {
        ...meetingRow("m3", false, "2026-08-21T10:00:00Z"),
        occurred_precision: "day",
      },
    ]),
  );
  const row = screen
    .getByText("Weber GmbH · quarterly review")
    .closest(".rail-schedule-row");
  expect(row).not.toBeNull();
  expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("links every contact a meeting names, counts the rest and leaves the colleague out", () => {
  draw(
    readingsDay({}, [
      {
        ...meetingRow("m1", false, "2026-08-21T07:30:00Z"),
        contact: {
          id: "c-1",
          label: "Anna Weber",
          employer: { company_id: "co-1", company_name: "Weber GmbH" },
        },
        room: {
          participants: [
            { contact_id: "c-1", full_name: "Anna Weber" },
            { contact_id: "c-2", full_name: "Charlotte Nguyen" },
            { contact_id: "c-3", full_name: "Lena Hartmann" },
          ],
          other_participants: [
            { kind: "colleague", name: "Rita Rep" },
            { kind: "address", name: "procurement@weber.example" },
          ],
          participants_more: 4,
        },
      },
    ]),
  );
  const who = screen
    .getByRole("region")
    .querySelector(".rail-schedule-attendees");
  expect(who?.querySelectorAll("a")).toHaveLength(4);
  expect(who?.textContent).not.toContain("Rita Rep");
});
