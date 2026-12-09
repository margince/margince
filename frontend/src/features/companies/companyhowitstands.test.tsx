// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { company, company360 } from "../../testing/company.fixtures";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyFocusCard } from "./companyfocus";

type Company360 = components["schemas"]["Company360"];
type Activity = components["schemas"]["Activity"];

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const written = {
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-08-13T15:00:00Z",
  updated_at: "2026-08-13T15:00:00Z",
  is_done: true,
} as const;

const wrote: Activity = {
  ...written,
  id: "a-wrote",
  kind: "email",
  direction: "inbound",
  subject: "Re: retrofit timeline",
  occurred_at: "2026-08-01T08:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
};

function view(activities: Activity[]): Company360 {
  return {
    ...company360,
    as_of: "2026-08-13T09:00:00Z",
    health: {
      relationship: {
        rating: "good",
        reason: "Last met them 24 days ago",
        reason_code: "last_met",
        reason_params: { days: 24 },
      },
    },
    activities: {
      data: activities,
      page: { has_more: false, next_cursor: null },
    },
  };
}

const paying = {
  company_id: company.id,
  state: "connected",
  net_invoiced: { amount_minor: 6_420_000, currency: "EUR" },
  overdue: { amount_minor: 0, currency: "EUR" },
  median_days_after_due: 1,
  payment_behaviour: [0, 2, 1, 0],
};

function show(read: Company360, finance: Record<string, unknown> = paying) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read"] }),
    [`GET /companies/${company.id}/finance-summary`]: () =>
      jsonResponse(finance),
  });
  render(
    <StoryProviders>
      <CompanyFocusCard
        view={read}
        onOpenTab={() => undefined}
        onOpenTasks={() => undefined}
      />
    </StoryProviders>,
  );
}

// Fourteen hours ahead of UTC, so the stored noon is already the next day for
// this reader. A day entry still reads its own date.
it("names a visit logged by its day without a clock", async () => {
  pretendReaderZone("Pacific/Kiritimati");
  show(
    view([
      wrote,
      {
        ...written,
        id: "a-visit",
        kind: "note",
        subject: "Site visit",
        occurred_at: "2026-08-13T12:00:00Z",
        occurred_precision: "day",
        offers_email: false,
      },
    ]),
  );

  const line = await screen.findByRole("group", { name: company.display_name });
  const stop = (
    await within(line).findByText("Site visit", {
      selector: ".standing-timeline-stop-lead",
    })
  ).parentElement;
  expect(stop?.textContent).toMatch(/13 Aug/);
  expect(stop?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("shows a lone rating as its word and leaves the headline unassessed", async () => {
  show(
    {
      ...view([]),
      health: {
        commercial: {
          rating: "strong",
          reason: "1 open deal, not stalled.",
          reason_code: "deals_none_stalled",
          reason_params: { count: 1 },
        },
      },
    },
    { ...paying, median_days_after_due: null, payment_behaviour: [] },
  );

  const headline = await screen.findByRole("heading", { level: 2 });
  expect(headline).toHaveTextContent(englishCopy["standing.notAssessed"]);
  await userEvent.click(
    screen.getByRole("button", { name: englishCopy["focus.measures"] }),
  );
  const measures = await screen.findByRole("dialog");
  expect(within(measures).getByText("Strong")).toBeInTheDocument();
  expect(
    within(measures).getAllByText(englishCopy["standing.notAssessed"]),
  ).toHaveLength(2);
});
