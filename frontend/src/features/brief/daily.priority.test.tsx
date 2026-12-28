/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { activityDay } from "../../format/activitywhen";
import { formatDateAbbrev } from "../../format/format.dates";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { OpenSourceProvider } from "../../lib/opensource";
import { render } from "../../testing/brief.testkit";
import { dailyQuiet } from "../../testing/daily.fixtures";
import { dealRow, leadRow } from "../../testing/home.fixtures";
import type { DailyFront, Recommendation } from "./daily.model";
import { dailyFront } from "./daily.model";
import { DailyPriority } from "./daily.priority";

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

const arrivedAt = "2026-08-24T08:00:00Z";

function frontWith(rec: Recommendation, partial = false): DailyFront {
  return {
    advice: {
      state: "reviewed",
      first: rec,
      nextAvailable: false,
      upNext: [],
      partial,
      stale: false,
    },
    priorities: new Map(),
    urgent: [],
    round: [],
    queue: [],
  };
}

function renderLeadPriority(lead: ReturnType<typeof leadRow>) {
  render(
    <DailyPriority
      data={undefined}
      front={frontWith({
        obligation: "o1",
        kind: "lead",
        id: lead.id,
        action: "act",
        title: "Reply to the form lead",
        more: "",
        lead,
        suggestDeal: false,
      })}
      pending={false}
      stale={false}
    />,
  );
  return document.querySelector(".daily-kicker")?.textContent ?? "";
}

it("keeps a cached lead visible without its arrival day or a trailing separator", () => {
  const lead = leadRow("lead-1");
  Reflect.deleteProperty(lead, "arrived_at");
  const kicker = renderLeadPriority(lead);
  expect(kicker).toContain(lead.name);
  expect(kicker.endsWith(en["home.lead.source.webform"])).toBe(true);
});

it("omits an unreadable arrival date", () => {
  const kicker = renderLeadPriority(
    leadRow("lead-1", { arrived_at: "unknown" }),
  );
  expect(kicker.endsWith(en["home.lead.source.webform"])).toBe(true);
});

it("tells a website form lead's source and arrival day, and marks the advice as Margince AI's", () => {
  const kicker = renderLeadPriority(
    leadRow("lead-1", { arrived_at: arrivedAt }),
  );
  expect(kicker).toContain(en["home.lead.source.webform"]);
  expect(kicker).toContain(
    activityDay(arrivedAt, "instant", "en", browserZone(), formatDateAbbrev),
  );
  // The paper draws no bubble, so this plain label is the one mark of the AI.
  expect(screen.getAllByText(en["daily.priority.suggestedByAi"])).toHaveLength(
    1,
  );
  expect(document.querySelector(".daily-lead .badge-ai")).toBeNull();
  expect(screen.queryByText(en["trust.agentUnnamed"])).toBeNull();
});

it("keeps a verified task on the front page even outside every list", () => {
  const task = "00000000-0000-4000-8000-000000000016";
  const data = {
    ...dailyQuiet,
    plan: {
      mode: "dated" as const,
      as_of: arrivedAt,
      items: [
        {
          action: "check" as const,
          obligation: `activity:${task}`,
          why: "Confirm the quote deadline.",
        },
      ],
    },
  };
  render(
    <DailyPriority
      data={data}
      front={dailyFront(data)}
      stale={false}
      pending={false}
    />,
  );
  expect(screen.getByText("Confirm the quote deadline.")).toBeTruthy();
  expect(
    screen
      .getByRole("link", { name: en["home.action.openTask"] })
      .getAttribute("href"),
  ).toContain(task);
  expect(screen.getByText(/AI review from/)).toBeTruthy();
});

it("prints a task's own text as a headline, and a record's name as a name", () => {
  const story = (words: Partial<Recommendation>) => {
    cleanup();
    render(
      <DailyPriority
        data={dailyQuiet}
        front={frontWith({
          kind: "deal",
          id: "a",
          obligation: "deal:a",
          action: "act",
          title: "Compare both deliveries",
          more: "",
          named: true,
          suggestDeal: false,
          ...words,
        })}
        stale={false}
        pending={false}
      />,
    );
    return screen
      .getByRole("heading", { level: 3 })
      .querySelector("[data-voice]");
  };
  expect(story({ task: true })).toBeTruthy();
  expect(story({})).toBeNull();
});

it("keeps a working plan during the first read without inventing a review", () => {
  render(
    <DailyPriority
      data={undefined}
      front={dailyFront(undefined)}
      stale={false}
      pending
    />,
  );
  expect(screen.getByText(en["common.loading"])).toBeTruthy();
  expect(
    screen
      .getByRole("link", { name: en["home.workThrough"] })
      .getAttribute("href"),
  ).toContain("#/worklist");
  expect(
    screen.queryByRole("button", { name: en["home.workThrough"] }),
  ).toBeNull();
  expect(screen.queryByText(en["daily.priority.suggestedByAi"])).toBeNull();
});

it("dates the last review separately from the working steps", () => {
  const data = {
    ...dailyQuiet,
    plan: { mode: "working" as const, as_of: arrivedAt, items: [] },
  };
  render(
    <DailyPriority
      data={data}
      front={dailyFront(data)}
      stale={false}
      pending={false}
    />,
  );
  expect(screen.getByText(en["homeReview.pending"])).toBeTruthy();
  expect(screen.getByText(/AI review from/)).toBeTruthy();
  expect(screen.queryByText(en["daily.priority.suggestedByAi"])).toBeNull();
});

it("opens the reviewed deal email in its reply drawer and keeps the coverage warning", () => {
  const row = dealRow("deal", "act_now", {
    action: undefined,
    source: {
      kind: "exchange",
      activity_kind: "email",
      ref: { type: "activity", id: "letter" },
    },
  });
  const front = frontWith(
    {
      obligation: "deal:deal",
      kind: "deal",
      id: row.id,
      action: "act",
      title: "Reply about delivery",
      more: "The buyer needs dates by noon.",
      deal: row,
      suggestDeal: false,
    },
    true,
  );
  const opened: string[] = [];
  render(
    <OpenSourceProvider openSource={(id) => opened.push(id)}>
      <DailyPriority
        data={undefined}
        front={front}
        pending={false}
        stale={false}
      />
    </OpenSourceProvider>,
  );
  expect(screen.getByText(en["homeReview.partial"])).toBeTruthy();
  fireEvent.click(
    screen.getByRole("button", { name: en["deal.standing.next.openMessage"] }),
  );
  expect(opened).toEqual(["letter"]);
});

it("sets the AI review's headline large, and a task that leads by itself light", () => {
  const drawn = (rec: Partial<Recommendation>) => {
    render(
      <DailyPriority
        data={undefined}
        front={frontWith({
          obligation: "activity:t1",
          kind: "activity",
          id: "t1",
          action: "act",
          title: "Send the delivery options",
          more: "",
          suggestDeal: false,
          ...rec,
        })}
        pending={false}
        stale={false}
      />,
    );
    const title = document.querySelector(".daily-lead-title")?.classList;
    const look = title && [...title].slice(-1)[0];
    cleanup();
    return look;
  };
  expect(drawn({})).toBe("daily-lead-headline");
  expect(
    drawn({
      priorityOnly: true,
      live: true,
      deal: dealRow("d1", "act_now", {
        action: {
          kind: "open_task",
          label: { verb: "open_task" },
          task_id: "t1",
        },
        source: {
          kind: "task",
          task_instructions: "Compare two part deliveries.",
        },
      }),
    }),
  ).toBe("t-editorial");
});

it("shows a lead's potential on the lead story", () => {
  renderLeadPriority(
    leadRow("lead-1", { score: 90, score_reason: "Asked for prices." }),
  );
  expect(screen.getByText("90")).toBeTruthy();
});

it("says on the lead story since when its deal is overdue", () => {
  const deal = dealRow("late", "act_now", {
    due: { owner: "seller", at: "2020-01-06T09:00:00Z", has_time: false },
  });
  render(
    <DailyPriority
      data={undefined}
      front={frontWith({
        obligation: "o1",
        kind: "deal",
        id: deal.id,
        action: "act",
        title: "Send the offer",
        more: "",
        deal,
        entry: { kind: "deal", key: "deal:late", deal },
        suggestDeal: false,
      })}
      pending={false}
      stale={false}
    />,
  );
  const due = screen.getByText(/^overdue since /);
  expect(due.closest("[data-urgent]")).not.toBeNull();
});
