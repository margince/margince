// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { translate, translatePlural } from "../../i18n";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealStatusCardPanel } from "./dealstatus";
import { type DealRowWords, homeRowMove } from "./dealstatus.homerow";

type DealStatusCard = components["schemas"]["DealStatusReading"];
type HomeDealRow = components["schemas"]["HomeDealRow"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const permitted = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
};

// The row the server builds for Home and for this card with the same code.
const homeRow: HomeDealRow = {
  id: "demo-deal",
  name: "Demo deal",
  state: "act_now",
  rank: 0,
  reader_role: "deal_owner",
  sentence: {
    text: "The buyer's request is due today.",
    made_by: "rule",
    made_at: "2030-01-15T06:00:00Z",
  },
  source: {
    kind: "request",
    party: { id: "c1", name: "Mira Keller" },
    at: "2030-01-15T06:40:00Z",
  },
  due: { at: "2030-01-15T09:00:00Z", has_time: true, owner: "buyer" },
  action: { kind: "call", label: { verb: "call", object: "Mira Keller" } },
  contact: {
    id: "c1",
    name: "Mira Keller",
    has_phone: true,
    has_email: true,
    call: permitted,
    email: permitted,
    missing: [],
  },
  more_requests: 0,
  more_requests_at_least: false,
  mail_coverage_partial: false,
  new_since_brief: false,
  counts_for_today: true,
} as HomeDealRow;

function card(over: Partial<DealStatusCard>): DealStatusCard {
  return {
    deal_id: "demo-deal",
    story: { sentences: [{ text: "The story of the deal.", evidence: [] }] },
    verdict: {
      standing: "drifting",
      because: {
        sentences: [{ text: "The card's own generic headline.", evidence: [] }],
      },
    },
    generated_at: "2030-01-15T06:00:00Z",
    generated_by: "deterministic",
    ...over,
  } as DealStatusCard;
}

function show(answer: DealStatusCard) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () => jsonResponse(answer),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
  });
  render(
    <StoryProviders>
      <DealStatusCardPanel deal={{ id: "demo-deal", name: "Demo deal" }} />
    </StoryProviders>,
  );
}

it("heads the overview with the state, sentence, source, due time and action of the Home row", async () => {
  show(card({ home_row: homeRow }));
  expect(
    await screen.findByText("The buyer's request is due today."),
  ).toBeInTheDocument();
  expect(screen.getByText("Act now")).toBeInTheDocument();
  expect(screen.getByText(/^Request from Mira Keller/)).toBeInTheDocument();
  expect(screen.getByText(/^Mira asked:/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /^Call Mira/ })).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own generic headline."),
  ).not.toBeInTheDocument();
});

it("sets a buyer's quote on the status line as plain text", async () => {
  const source = {
    ...homeRow.source,
    email_excerpt: "Please call before 11:00",
  };
  show(card({ home_row: { ...homeRow, source } }));
  const quote = await screen.findByText("“Please call before 11:00”");
  expect(quote.closest("[data-voice]")).toBeNull();
});

it("sets an absence on the status line as plain text", async () => {
  const row = {
    ...homeRow,
    state: "waiting",
    sentence: {
      ...homeRow.sentence,
      text: "No next step recorded.",
      states_absence: true,
    },
    source: { kind: "none" },
    due: undefined,
    action: undefined,
  } as HomeDealRow;
  show(card({ home_row: row }));
  const words = await screen.findByText("No next step recorded.");
  expect(words.closest("[data-voice]")).toBeNull();
});

it("keeps the card's own headline when the server sent no Home row", async () => {
  show(card({}));
  expect(
    await screen.findByText("The card's own generic headline."),
  ).toBeInTheDocument();
  expect(screen.queryByText("Act now")).not.toBeInTheDocument();
});

const conflictingMove: DealStatusCard["next"] = {
  action: "draft_email",
  reason: "The card's own conflicting move.",
  arguments: {},
  evidence: [],
} as DealStatusCard["next"];

it("draws only the Home row's action when the card names a different move", async () => {
  show(card({ home_row: homeRow, next: conflictingMove }));
  expect(
    await screen.findByRole("link", { name: /^Call Mira/ }),
  ).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own conflicting move."),
  ).not.toBeInTheDocument();
});

it("draws no move at all for a reader whose Home row has no action", async () => {
  const { action: _action, ...viewer } = homeRow;
  show(
    card({
      home_row: { ...viewer, reader_role: "viewer" } as HomeDealRow,
      next: conflictingMove,
    }),
  );
  expect(
    await screen.findByText("The buyer's request is due today."),
  ).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own conflicting move."),
  ).not.toBeInTheDocument();
  expect(screen.queryByText("Call Mira")).not.toBeInTheDocument();
  expect(
    screen.queryByRole("link", { name: /^Call Mira/ }),
  ).not.toBeInTheDocument();
});

// A row about a task somebody filed. The rule's own line only counts its day.
const taskRow = {
  ...homeRow,
  sentence: { ...homeRow.sentence, text: "An open task is overdue." },
  source: {
    kind: "task",
    activity_kind: "task",
    task_title: "Send the revised proposal",
    task_assignee: "Ada Seller",
    at: "2030-01-12T06:40:00Z",
    ref: { type: "activity", id: "task-1" },
  },
  due: { at: "2030-01-14T22:59:59Z", has_time: false, owner: "seller" },
  action: {
    kind: "open_task",
    label: { verb: "open_task" },
    task_id: "task-1",
  },
} as HomeDealRow;

describe("a row about a task", () => {
  it("draws the task as the step, its facts under it, and the state word alone", async () => {
    show(card({ home_row: taskRow }));
    const title = await screen.findByText("Send the revised proposal");
    expect(title.closest(".focus-card-move")).not.toBeNull();
    expect(document.querySelector(".focus-card-status")).toHaveTextContent(
      /^Act now$/,
    );
    expect(document.querySelector(".focus-card-receipts")).toBeNull();
    expect(document.querySelector(".focus-card-sub")).toHaveTextContent(
      /Assigned to Ada Seller.*Your follow-up/,
    );
    expect(
      screen.getByRole("button", { name: en["home.action.openTask"] }),
    ).toHaveClass("btn-primary");
  });

  it("keeps what a model says besides the task by the state word", async () => {
    const said = "The buyer expects it before the board meets.";
    show(
      card({
        home_row: {
          ...taskRow,
          sentence: { ...taskRow.sentence, text: said, made_by: "model" },
        },
      }),
    );
    expect(await screen.findByText(said)).toBeInTheDocument();
    expect(document.querySelector(".focus-card-status")).toHaveTextContent(
      `Act now ${said}`,
    );
  });

  const words: DealRowWords = {
    t: (key, params) => translate("en", key, params),
    plural: (key, count, params) => translatePlural("en", key, count, params),
    locale: "en",
    zone: UTC_ZONE,
    companyZone: UTC_ZONE,
    now: Date.parse("2030-01-16T09:00:00Z"),
  };

  it("counts how late the task is, and says nothing while it is on time", () => {
    const late = homeRowMove(taskRow, words, vi.fn()).step?.late;
    expect(late).toEqual({ label: "2 days late", tone: "danger" });
    const early = { ...words, now: Date.parse("2030-01-13T09:00:00Z") };
    expect(homeRowMove(taskRow, early, vi.fn()).step?.late).toBeUndefined();
  });

  it("opens the task from a row that offers no action", async () => {
    const { action: _action, ...planned } = taskRow;
    show(card({ home_row: { ...planned, state: "scheduled" } as HomeDealRow }));
    expect(
      await screen.findByRole("button", { name: en["deal360.openTask"] }),
    ).toBeInTheDocument();
    expect(screen.queryByText(en["standing.next.none"])).toBeNull();
  });
});
