/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { CompanyZoneProvider } from "../../lib/companyzone";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { installFetchStub, meRoute } from "../../testing/story-utils";
import { CompanyFocusCard } from "./companyfocus";

afterEach(cleanup);

type Company360 = components["schemas"]["Company360"];

// Due 23:00 Berlin on the 11th, read at 10:00 Berlin on the 13th: 35 hours,
// so the server's elapsed count says one day while the calendar says two.
const VIEW: Company360 = {
  as_of: "2026-08-13T08:00:00Z",
  company: {
    id: "o-1",
    display_name: "Acme",
    source: "manual",
    captured_by: "human:test",
    created_at: "2026-08-01T09:00:00Z",
    updated_at: "2026-08-01T09:00:00Z",
  },
  sections_omitted: [],
  moment: {
    claim_key: "moment:account_promise_task:t-1",
    evidence_fingerprint: "fp-1",
    rule: "overdue_promise",
    headline: "You owe them: send the contract",
    why_now: "Due one day ago and still open.",
    confidence: "observed_fact",
    evidence: [{ type: "task", id: "t-1", label: "Send the contract" }],
    recommended_action: {
      kind: "complete_task",
      label: "Open the task",
      state: "available",
    },
  },
  next_steps: {
    data: [
      {
        activity_id: "t-1",
        subject: "Send the contract",
        due_at: "2026-08-11T21:00:00Z",
        overdue: true,
      },
    ],
    page: { has_more: false, next_cursor: null },
  },
};

describe("the Focus card's late promise", () => {
  it("says the same number of days in its badge and its sentence", () => {
    installFetchStub({ "GET /me": meRoute({}) });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ViewerZoneProvider zone="Europe/Berlin">
            <CompanyFocusCard
              view={VIEW}
              onOpenTab={() => {}}
              onOpenTasks={() => {}}
            />
          </ViewerZoneProvider>
        </LocaleProvider>
      </QueryClientProvider>,
    );
    expect(screen.getByText("2 days late")).toBeTruthy();
    // The step's line opens with who holds the task.
    expect(screen.getByText(/Due 2 days ago and still open\./)).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["promise.late.sentence_one"]),
    ).toBeNull();
    vi.unstubAllGlobals();
  });

  it("leaves what is owed to the step, never the status line", async () => {
    installFetchStub({ "GET /me": meRoute({}) });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ViewerZoneProvider zone="Europe/Berlin">
            <CompanyFocusCard
              // Health withheld, so no rating gives the status a reason.
              view={{ ...VIEW, sections_omitted: ["health"] }}
              onOpenTab={() => {}}
              onOpenTasks={() => {}}
            />
          </ViewerZoneProvider>
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const status = await screen.findByRole("heading", { level: 2 });
    expect(status.textContent).toBe(englishCopy["record.notShown"]);
    expect(screen.getAllByText(/Due 2 days ago and still open\./)).toHaveLength(
      1,
    );
    vi.unstubAllGlobals();
  });
});

describe("the Focus card's task with only a date", () => {
  // The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
  const dueThirdInBerlin: Company360 = {
    ...VIEW,
    as_of: "2026-12-04T00:30:00Z",
    moment: undefined,
    next_steps: {
      data: [
        {
          activity_id: "t-1",
          subject: "Send the contract",
          due_at: "2026-12-03T22:59:59Z",
          due_has_time: false,
          overdue: true,
        },
      ],
      page: { has_more: false, next_cursor: null },
    },
  };

  it("names the company's day it is due beside the days it is late", () => {
    installFetchStub({ "GET /me": meRoute({}) });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
            <CompanyZoneProvider zone="Europe/Berlin">
              <CompanyFocusCard
                view={dueThirdInBerlin}
                onOpenTab={() => {}}
                onOpenTasks={() => {}}
              />
            </CompanyZoneProvider>
          </ViewerZoneProvider>
        </LocaleProvider>
      </QueryClientProvider>,
    );
    expect(screen.getByText(/Due 3 Dec/)).toBeTruthy();
    expect(screen.getByText("1 day late")).toBeTruthy();
    vi.unstubAllGlobals();
  });
});
