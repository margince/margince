/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../api/schema";
import { renderWithQueryClient } from "../testing/queryrender";
import { installFetchStub, meRoute } from "../testing/story-utils";
import { MeetingRow } from "./meetingrows";

type Activity = components["schemas"]["Activity"];

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

const MEETING: Activity = {
  id: "0198f011-cccc-7000-8000-000000000001",
  kind: "meeting",
  subject: "Depot walkthrough",
  occurred_at: "2026-09-24T08:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
  duration_seconds: 1800,
  meeting_status: "held",
  is_done: false,
  source: "manual",
  captured_by: "human:host",
  content_state: "available",
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
};

function rowOf(activity: Activity) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  renderWithQueryClient(<MeetingRow activity={activity} />);
  return screen
    .findByText("Depot walkthrough")
    .then((title) => title.closest("article"));
}

it("shows a meeting logged by its day with no clock", async () => {
  const row = await rowOf({ ...MEETING, occurred_precision: "day" });

  expect(row).not.toBeNull();
  expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("shows the span of a meeting logged at its hour", async () => {
  const row = await rowOf(MEETING);

  expect(row?.textContent).toMatch(/\d{1,2}:\d{2}/);
});
