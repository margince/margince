/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../api/schema";
import { CompanyZoneProvider } from "../lib/companyzone";
import { renderWithQueryClient } from "../testing/queryrender";
import { installFetchStub, meRoute } from "../testing/story-utils";
import { HeldMeetingsList } from "./meetingsheld";

type Activity = components["schemas"]["Activity"];

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

// Fourteen hours ahead of UTC, so noon UTC is already the next day here. A
// day entry still reads its own date; an instant reads this zone's.
const RECORD_ZONE = "Pacific/Kiritimati";

const HELD: Activity = {
  id: "0198f011-dddd-7000-8000-000000000001",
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

it("shows a day entry with its own date and no clock, beside one with its hour", async () => {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  renderWithQueryClient(
    <CompanyZoneProvider zone={RECORD_ZONE}>
      <HeldMeetingsList
        verbs={() => null}
        held={[
          {
            ...HELD,
            id: "0198f011-dddd-7000-8000-000000000002",
            subject: "Site visit",
            occurred_at: "2026-09-24T12:00:00Z",
            occurred_precision: "day",
          },
          HELD,
        ]}
      />
    </CompanyZoneProvider>,
  );

  const day = (await screen.findByText("Site visit")).closest(
    ".meetingrows-row",
  );
  expect(day).not.toBeNull();
  expect(day?.textContent).toMatch(/24 Sept? 2026/);
  expect(day?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  const hour = screen
    .getByText("Depot walkthrough")
    .closest(".meetingrows-row");
  expect(hour?.textContent).toMatch(/\d{1,2}:\d{2}/);
});
