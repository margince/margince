// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { CompanyZoneProvider } from "../lib/companyzone";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { OpenTaskRow, openTaskOf } from "./opentaskrow";

afterEach(cleanup);

// The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
const AS_OF = "2026-12-04T00:30:00Z";
const DUE_THIRD_IN_BERLIN: components["schemas"]["Activity"] = {
  id: "t-1",
  kind: "task",
  subject: "Send the contract",
  occurred_at: "2026-12-01T09:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
  is_done: false,
  due_at: "2026-12-03T22:59:59Z",
  due_has_time: false,
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-12-01T09:00:00Z",
  updated_at: "2026-12-01T09:00:00Z",
};

function drawRow(task: components["schemas"]["Activity"]) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
          <CompanyZoneProvider zone="Europe/Berlin">
            <OpenTaskRow
              task={openTaskOf(task, AS_OF, "Untitled task", "Europe/Berlin")}
              asOf={AS_OF}
            />
          </CompanyZoneProvider>
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("an open task row for a task with only a date", () => {
  it("names the company's day it is due beside the days it is late", () => {
    drawRow(DUE_THIRD_IN_BERLIN);
    expect(screen.getByText(/Due 3 Dec/)).toBeTruthy();
    expect(screen.getByText("1 day late")).toBeTruthy();
  });

  it("marks a late task as a failure and one due today for attention", () => {
    drawRow(DUE_THIRD_IN_BERLIN);
    drawRow({ ...DUE_THIRD_IN_BERLIN, due_at: "2026-12-04T22:59:59Z" });
    const badgeOf = (label: string) =>
      screen.getByText(label).closest(".badge")?.className;
    expect(badgeOf("1 day late")).toBe("badge badge-danger badge-status");
    expect(badgeOf("Due today")).toBe("badge badge-warning badge-status");
  });

  it("names no zone for a day picked on the reader's own clock", () => {
    drawRow({
      ...DUE_THIRD_IN_BERLIN,
      due_at: "2026-12-05T16:59:59Z",
      due_intent: {
        wall_clock: "2026-12-05T23:59:59",
        timezone: "Asia/Ho_Chi_Minh",
      },
    });
    expect(screen.getByText(/Due 5 Dec$/)).toBeTruthy();
  });

  it("names the zone of a day picked on another clock", () => {
    drawRow({
      ...DUE_THIRD_IN_BERLIN,
      due_at: "2026-12-06T07:59:59Z",
      due_intent: {
        wall_clock: "2026-12-05T23:59:59",
        timezone: "America/Los_Angeles",
      },
    });
    expect(
      screen.getByText(/Due 5 Dec \(America\/Los_Angeles\)$/),
    ).toBeTruthy();
  });
});
