// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { ViewerZoneProvider } from "../../../lib/viewerzone";
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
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
import { deal, offer, stages } from "../deals.testkit";
import { DealFigures, DealTimeline, timelineEvents } from "./dealfigures";
import type { DealStandingInputs } from "./dealstanding";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Activity = components["schemas"]["Activity"];

const AS_OF = "2026-05-30T09:00:00Z";
const ENGLISH: Locale = "en";

const VIEWER = "u-reader";

function show(over: Partial<DealStandingInputs>, withTimeline = false) {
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
          <DealFigures inputs={inputs} />
          {withTimeline && <DealTimeline inputs={inputs} />}
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function stageCell(): HTMLElement {
  const label = screen.getByText(en["deal.standing.figure.daysInStage"]);
  const cell = label.closest("section");
  if (!(cell instanceof HTMLElement)) {
    throw new Error("the Days in stage figure has no cell");
  }
  return cell;
}

function stubHistory(entries: unknown[], hasMore = false) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({ data: entries, page: { has_more: hasMore } }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
    ),
  );
}

function arrival(stageId: string, at: string) {
  return {
    id: `h-${stageId}`,
    entity_type: "deal",
    entity_id: "d1",
    field: "stage_id",
    new_value: stageId,
    changed_at: at,
    actor_type: "human",
    actor_id: "u1",
  };
}

describe("the offer under the deal's value", () => {
  it("names the accepted offer the value came from", () => {
    show({
      offers: [
        offer({
          id: "draft",
          offer_number: "A-1002",
          created_at: "2026-06-05T00:00:00Z",
        }),
        offer({
          id: "won",
          offer_number: "A-1001",
          status: "accepted",
          accepted_at: "2026-06-03T00:00:00Z",
        }),
      ],
    });
    expect(screen.getByText("Offer A-1001 · version 1")).toBeInTheDocument();
  });

  it("says when the offer it names is still in progress", () => {
    show({ offers: [offer({ offer_number: "A-1028" })] });
    expect(
      screen.getByText("Offer A-1028 · version 1 · Draft"),
    ).toBeInTheDocument();
  });
});

describe("Days in stage", () => {
  it("counts the days since the deal arrived in its stage, and names the stage", async () => {
    stubHistory([arrival("s2", "2026-05-20T09:00:00Z")]);
    show({});
    expect(await within(stageCell()).findByText("10 days")).toBeInTheDocument();
    expect(
      within(stageCell()).getByText(
        stages.find((stage) => stage.id === "s2")?.name ?? "",
      ),
    ).toBeInTheDocument();
  });

  it("says not shown, never zero, when the history names no arrival", async () => {
    // A complete empty history dates the stage from the deal's creation; an
    // unfinished one names no arrival at all.
    stubHistory([], true);
    show({});
    expect(
      await within(stageCell()).findByText(en["record.notShown"]),
    ).toBeInTheDocument();
    expect(within(stageCell()).queryByText(/day/)).toBeNull();
  });
});

describe("an open deal's probability", () => {
  it("reads the stage's probability and says it comes from the stage", () => {
    show({
      deal: deal({
        stage_id: "s2",
        win_probability: 40,
        win_probability_source: "stage",
        stage_win_probability: 40,
      }),
    });
    expect(screen.getByText("40%")).toBeInTheDocument();
    expect(
      screen.getByText(en["deal.winProbability.source.stage"]),
    ).toBeInTheDocument();
  });

  it("shows a probability set by hand beside the stage's own", () => {
    show({
      deal: deal({
        stage_id: "s2",
        win_probability: 75,
        win_probability_source: "human",
        stage_win_probability: 40,
      }),
    });
    expect(screen.getByText("75%")).toBeInTheDocument();
    expect(
      screen.getByText(
        `${en["deal.winProbability.source.human"]} · ${translate(
          ENGLISH,
          "deal.winProbability.stageValue",
          { percent: "40%" },
        )}`,
      ),
    ).toBeInTheDocument();
  });

  it.each([
    ["the reader", VIEWER, "Kim Reader", en["deal.winProbability.source.you"]],
    [
      "a colleague",
      "u-colleague",
      "Kim Colleague",
      translate(ENGLISH, "deal.winProbability.source.colleague", {
        name: "Kim Colleague",
      }),
    ],
    [
      "nobody the deal names",
      undefined,
      undefined,
      en["deal.winProbability.source.human"],
    ],
  ])("says who set it when %s did", (_, setterId, setterName, label) => {
    show({
      deal: deal({
        stage_id: "s2",
        win_probability: 75,
        win_probability_source: "human",
        win_probability_set_by_user_id: setterId,
        win_probability_set_by_name: setterName,
        stage_win_probability: 40,
      }),
    });
    expect(screen.getByText(new RegExp(`^${label} · `))).toBeInTheDocument();
  });

  it("names Margince when it lowered the probability", () => {
    show({
      deal: deal({
        win_probability: 10,
        win_probability_source: "margince",
        stage_win_probability: 40,
      }),
    });
    expect(screen.getByText("10%")).toBeInTheDocument();
    expect(
      screen.getByText(new RegExp(en["deal.winProbability.source.margince"])),
    ).toBeInTheDocument();
  });
});

describe("a closed deal's figures", () => {
  it("states the outcome's certainty instead of the stage default", () => {
    show({ deal: deal({ status: "won", closed_at: "2026-05-20T12:00:00Z" }) });
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(
      screen.getByText(en["deal.standing.figure.final"]),
    ).toBeInTheDocument();
    cleanup();
    show({ deal: deal({ status: "lost", closed_at: "2026-05-20T12:00:00Z" }) });
    expect(screen.getByText("0%")).toBeInTheDocument();
  });

  it("counts the days from opened to closed in place of days in stage", () => {
    show({ deal: deal({ status: "won", closed_at: "2026-06-11T12:00:00Z" }) });
    expect(
      screen.queryByText(en["deal.standing.figure.daysInStage"]),
    ).toBeNull();
    expect(
      screen.getByText(en["deal.standing.figure.daysToClose"]),
    ).toBeInTheDocument();
    expect(screen.getByText("10 days")).toBeInTheDocument();
    expect(screen.getByText("opened 1 Jun")).toBeInTheDocument();
  });

  it("counts no span when the close day falls before the deal was opened", () => {
    show({ deal: deal({ status: "won", closed_at: "2026-05-20T12:00:00Z" }) });
    expect(screen.getByText(en["field.unset"])).toBeInTheDocument();
    expect(screen.queryByText(/-\d+ days?/)).toBeNull();
  });
});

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

describe("an amount Margince read from the customer's mail", () => {
  it.each([
    [["amount_minor"], "deal.standing.figure.amountByModel"],
    [["amount_minor", "currency"], "deal.standing.figure.currencyGuessed"],
  ] as const)("says so under the value (%s)", (fields, key) => {
    stubHistory([]);
    show({
      deal: deal({
        stage_id: "s2",
        amount_minor: 1_000_000,
        currency: "EUR",
        ai_written_fields: [...fields],
      }),
    });
    expect(screen.getByText(en[key])).toBeInTheDocument();
  });

  it("says nothing once a rep edited it", () => {
    stubHistory([]);
    show({
      deal: deal({ stage_id: "s2", amount_minor: 1_000_000, currency: "EUR" }),
    });
    expect(
      screen.queryByText(en["deal.standing.figure.amountByModel"]),
    ).toBeNull();
  });
});

describe("a booking or a visit logged by its day alone", () => {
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

  it("stays the next step all day, and a visit is named by its day with no clock", async () => {
    stubHistory([]);
    show(
      {
        asOf: "2026-08-13T15:00:00Z",
        activities: [
          dayOnly({
            id: "a-walk",
            kind: "meeting",
            meeting_status: "booked",
            subject: "Walkthrough",
          }),
          dayOnly({ id: "a-visit", subject: "Site visit", is_done: true }),
        ],
      },
      true,
    );

    const next = screen
      .getByText(en["deal.standing.figure.next"])
      .closest("section");
    expect(next?.textContent).toMatch(/Walkthrough/);
    expect(next?.textContent).not.toContain(en["standing.noneYet"]);

    expect(screen.queryByText("Site visit")).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: "Note, 13 Aug" }),
    );
    const row = (await screen.findByText("Site visit")).parentElement;
    expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });
});
