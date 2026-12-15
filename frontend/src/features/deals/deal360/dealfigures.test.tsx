// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { ViewerZoneProvider } from "../../../lib/viewerzone";
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { UTC_ZONE } from "../../../format/timezone";
import {
  type Locale,
  LocaleProvider,
  translate,
  translatePlural,
} from "../../../i18n";
import { en } from "../../../i18n/en";
import { deal, stages } from "../deals.testkit";
import { DealTimeline, timelineEvents } from "./dealfigures";
import type { DealStandingInputs } from "./dealstanding";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Activity = components["schemas"]["Activity"];

const AS_OF = "2026-05-30T09:00:00Z";
const ENGLISH: Locale = "en";

const VIEWER = "u-reader";

function show(over: Partial<DealStandingInputs>) {
  const inputs: DealStandingInputs = {
    deal: deal({ stage_id: "s2" }),
    stages,
    asOf: AS_OF,
    activities: [],
    offers: [],
    coverage: { withheld: false, pending: false },
    ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
    ...over,
  };
  const client = new QueryClient();
  client.setQueryData(["me"], { user: { id: VIEWER } });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={UTC_ZONE}>
          <DealTimeline inputs={inputs} />
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function stubHistory(entries: unknown[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({ data: entries, page: { has_more: false } }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
    ),
  );
}

describe("what the axis marks", () => {
  const words = {
    t: (
      key: Parameters<typeof translate>[1],
      params?: Record<string, string>,
    ) => translate("en", key, params),
    plural: (
      base: Parameters<typeof translatePlural>[1],
      count: number,
      params?: Record<string, string>,
    ) => translatePlural("en", base, count, params),
    locale: ENGLISH,
    zone: UTC_ZONE,
    companyZone: UTC_ZONE,
  };
  const row = (over: Partial<Activity>): Activity => ({
    occurred_precision: "instant",
    offers_email: false,
    id: "row",
    kind: "meeting",
    occurred_at: AS_OF,
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: AS_OF,
    updated_at: AS_OF,
    ...over,
  });
  const marks = (over: Partial<DealStandingInputs>) =>
    timelineEvents(
      {
        deal: deal({ expected_close_date: "2026-06-30" }),
        stages,
        asOf: AS_OF,
        activities: [],
        offers: [],
        coverage: { withheld: false, pending: false },
        ladder: {
          advancing: false,
          advanceRefused: false,
          onAdvance: () => {},
        },
        ...over,
      },
      words,
    ).map((event) => [event.key, event.kind]);

  it("marks what happened, the buyer's last word, what is ahead and the close", () => {
    expect(
      marks({
        lastInbound: row({
          id: "mail",
          kind: "email",
          direction: "inbound",
          occurred_at: "2026-05-20T09:00:00Z",
        }),
        activities: [
          row({
            id: "held",
            meeting_status: "held",
            occurred_at: "2026-05-02T09:00:00Z",
          }),
          row({
            id: "gone",
            meeting_status: "canceled",
            occurred_at: "2026-05-03T09:00:00Z",
          }),
          row({
            id: "booked",
            meeting_status: "booked",
            occurred_at: "2026-06-10T09:00:00Z",
          }),
          row({ id: "late", kind: "task", due_at: "2026-05-25T00:00:00Z" }),
          row({ id: "due", kind: "task", due_at: "2026-06-05T00:00:00Z" }),
        ],
      }),
    ).toEqual([
      ["held", "done"],
      ["last-mail", "last"],
      ["booked", "ahead"],
      ["late", "late"],
      ["due", "ahead"],
      ["close", "end"],
    ]);
  });

  it("places a future calendar meeting with no status among the stops ahead", () => {
    expect(
      marks({
        activities: [
          row({
            id: "cal",
            kind: "meeting",
            meeting_status: null,
            occurred_at: "2026-06-10T09:00:00Z",
          }),
        ],
      }),
    ).toContainEqual(["cal", "ahead"]);
  });

  it("keeps a date-only meeting ahead while it is still its day on the company's calendar", () => {
    // 23:30 on 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
    const stop = timelineEvents(
      {
        deal: deal({ expected_close_date: "2026-12-30" }),
        stages,
        asOf: "2026-12-03T22:30:00Z",
        activities: [
          row({
            id: "cal",
            occurred_at: "2026-12-03T12:00:00Z",
            occurred_precision: "day",
          }),
        ],
        offers: [],
        coverage: { withheld: false, pending: false },
        ladder: {
          advancing: false,
          advanceRefused: false,
          onAdvance: () => {},
        },
      },
      { ...words, zone: "Asia/Ho_Chi_Minh", companyZone: "Europe/Berlin" },
    ).find((event) => event.key === "cal");
    // Midnight on 3 Dec in Berlin, the zone the axis labels its stops in.
    expect(stop).toMatchObject({
      kind: "ahead",
      at: "2026-12-02T23:00:00.000Z",
    });
  });

  it("dates a task with only a date on the company's day, as it counts it late", () => {
    // The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
    const task = timelineEvents(
      {
        deal: deal({ expected_close_date: "2026-12-30" }),
        stages,
        asOf: "2026-12-04T00:30:00Z",
        activities: [
          row({
            id: "task",
            kind: "task",
            due_at: "2026-12-03T22:59:59Z",
            due_has_time: false,
          }),
        ],
        offers: [],
        coverage: { withheld: false, pending: false },
        ladder: {
          advancing: false,
          advanceRefused: false,
          onAdvance: () => {},
        },
      },
      { ...words, zone: "Asia/Ho_Chi_Minh", companyZone: "Europe/Berlin" },
    ).find((event) => event.key === "task");
    expect(task).toMatchObject({ sub: "3 Dec", kind: "late" });
  });

  it("marks the buyer's last word the server dated, though no loaded row holds it", () => {
    expect(
      marks({
        lastInbound: row({
          id: "old",
          kind: "email",
          direction: "inbound",
          occurred_at: "2026-01-02T09:00:00Z",
        }),
      }),
    ).toContainEqual(["last-old", "last"]);
  });

  it("keeps the five newest conversations held", () => {
    const held = Array.from({ length: 7 }, (_, index) =>
      row({
        id: `m${index}`,
        kind: "call",
        occurred_at: `2026-05-0${index + 1}T09:00:00Z`,
      }),
    );
    const kept = marks({ activities: held }).filter(
      ([, kind]) => kind === "done",
    );
    expect(kept.map(([key]) => key)).toEqual(["m6", "m5", "m4", "m3", "m2"]);
  });

  const closeOf = (over: Parameters<typeof deal>[0]) =>
    timelineEvents(
      {
        deal: deal(over),
        stages,
        asOf: AS_OF,
        activities: [],
        offers: [],
        coverage: { withheld: false, pending: false },
        ladder: {
          advancing: false,
          advanceRefused: false,
          onAdvance: () => {},
        },
      },
      words,
    ).find((event) => event.key === "close");

  it("titles a closed deal's close by its outcome, never as expected", () => {
    const close = closeOf({
      status: "lost",
      closed_at: "2026-05-20T12:00:00Z",
    });
    expect(close?.title).toBe(en["deals.statusLost"]);
  });

  it("flags the day a deal was won or lost, never an open deal's expected close", () => {
    const decided = "2026-05-20T12:00:00Z";
    expect(closeOf({ status: "won", closed_at: decided })?.outcome).toBe("won");
    expect(closeOf({ status: "lost", closed_at: decided })?.outcome).toBe(
      "lost",
    );
    expect(
      closeOf({ expected_close_date: "2026-06-30" })?.outcome,
    ).toBeUndefined();
  });

  it("draws no close on a deal that closed without a day", () => {
    expect(
      marks({
        deal: deal({ status: "won", expected_close_date: "2026-05-01" }),
      }),
    ).toEqual([]);
  });
});

describe("a visit logged by its day alone", () => {
  const dayOnly = (over: Partial<Activity>): Activity => ({
    occurred_precision: "day",
    offers_email: false,
    id: "row",
    kind: "note",
    occurred_at: "2026-08-13T12:00:00Z",
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: "2026-08-13T12:00:00Z",
    updated_at: "2026-08-13T12:00:00Z",
    ...over,
  });

  it("puts a visit on the line by its day, with no clock", async () => {
    stubHistory([]);
    show({
      asOf: "2026-08-13T15:00:00Z",
      activities: [
        dayOnly({ id: "a-visit", subject: "Site visit", is_done: true }),
      ],
    });

    expect(screen.queryByText("Site visit")).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: "Note, 13 Aug" }),
    );
    const row = (await screen.findByText("Site visit")).parentElement;
    expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });
});
