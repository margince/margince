// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { translate } from "../../i18n";
import { taskRow } from "../../testing/brief.fixtures";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dailyFront, priorityWords } from "./daily.model";
import { leadKey } from "./daily.quiet";
import { dealTasks, featuredTasks } from "./daily.tasks";

const deal = "00000000-0000-4000-8000-000000000001";
const task = "00000000-0000-4000-8000-000000000002";
const request = dealRow(deal, "act_now", {
  counts_for_today: true,
  source: { kind: "request", ref: { type: "activity", id: "mail" } },
  action: { kind: "create_task", label: { verb: "Plan a task" } },
});
const own = {
  ...taskRow(task, "Send the quote"),
  owner: { kind: "user" as const, id: "me", label: "Reader" },
  subject: { id: deal, type: "deal" as const },
  why: { text: "Quote 25 annual seats." },
};

it("keeps both Worklist steps while showing the seller's task once in the briefing", () => {
  const data = homeDeals([request], [own], {
    plan: {
      mode: "personal",
      items: [
        {
          action: "act",
          obligation: `activity:${task}`,
          why: "Send the quote.",
        },
      ],
    },
    priority_order: [
      { origin: "live", obligation: `deal:${deal}` },
      { origin: "reviewed", obligation: `activity:${task}` },
    ],
  });
  const front = dailyFront(data, false, dealTasks(data, "me"));
  expect(front.queue).toHaveLength(2);
  expect(front.advice).toMatchObject({
    state: "reviewed",
    first: { deal: request, item: own },
    upNext: [],
  });
  if (front.advice.state !== "reviewed" || !front.advice.first)
    throw Error("No story");
  expect(
    priorityWords(
      front.advice.first,
      (key, params) => translate("en", key, params),
      "en",
    ),
  ).toMatchObject({
    title: own.title,
    more: request.sentence.text,
    plain: own.why.text,
  });
  expect(featuredTasks(front)).toEqual(new Set([task]));
});
it("does not guess between tasks or borrow another seller's instructions or an unrelated email", () => {
  for (const items of [
    [own, { ...own, id: "other" }],
    [{ ...own, owner: { ...own.owner, id: "colleague" } }],
    [{ ...own, source_record: { type: "activity" as const, id: "unrelated" } }],
  ]) {
    expect(dealTasks(homeDeals([request], items), "me").size).toBe(0);
  }
});

it("leaves a pending task in Other work if a failed refresh replaces the headline", () => {
  const data = homeDeals([], [own], { plan: { mode: "working", items: [] } });
  const front = dailyFront(data);
  expect(front.advice.state).toBe("pending");
  expect(featuredTasks(front, leadKey(data, front, false)).has(task)).toBe(
    true,
  );
  expect(featuredTasks(front, leadKey(data, front, true)).has(task)).toBe(
    false,
  );
});

it("never replaces a warning about missing evidence with a task", () => {
  const missing = {
    ...request,
    sentence: { ...request.sentence, states_absence: true },
  };
  expect(dealTasks(homeDeals([missing], [own]), "me").size).toBe(0);
});

it.each(["working", "personal"] as const)(
  "counts the seller task opened by the %s queue headline even without a pipeline",
  (mode) => {
    const row = dealRow(deal, "act_now", {
      counts_for_today: true,
      source: { kind: "task", task_instructions: own.why.text },
      action: { kind: "open_task", task_id: task, label: { verb: "Open" } },
    });
    const obligation = `deal:${deal}`;
    const day = homeDeals([row], [own], {
      plan:
        mode === "working"
          ? { mode, items: [] }
          : { mode, items: [{ obligation, action: "act", why: own.why.text }] },
    });
    const front = dailyFront(day, false, dealTasks(day, "me"));
    expect(front.advice).toMatchObject(
      mode === "working"
        ? { state: "pending", next: { kind: "deal" } }
        : { state: "reviewed", first: { deal: row } },
    );
    expect(featuredTasks(front, leadKey(day, front, false))).toEqual(
      new Set([task]),
    );
    if (mode === "working")
      expect(featuredTasks(front, leadKey(day, front, true))).toEqual(
        new Set(),
      );
  },
);

it("keeps a task visible when the headline only opens the buyer request", () => {
  const obligation = `deal:${deal}`;
  const day = homeDeals([request], [own], {
    plan: {
      mode: "personal",
      items: [{ obligation, action: "act", why: "Review the request." }],
    },
    priority_order: [{ obligation, origin: "reviewed" }],
  });
  const front = dailyFront(day, false, dealTasks(day, "me"));
  expect(front.advice).toMatchObject({
    state: "reviewed",
    first: { deal: request },
  });
  expect(featuredTasks(front, leadKey(day, front, false)).has(task)).toBe(
    false,
  );
});

it("localizes the review next to the task without rewriting the seller's words", () => {
  const text = "Angebot vom 3 Mar prüfen";
  const item = { ...own, why: { text } };
  const shown = priorityWords(
    {
      item,
      id: task,
      obligation: `activity:${task}`,
      kind: "activity",
      action: "act",
      title: "Angebot prüfen",
      more: "Die Anfrage kam am 2 Mar 2026.",
      suggestDeal: false,
    },
    (key, params) => translate("de", key, params),
    "de",
  );
  expect(shown).toMatchObject({
    title: text,
    more: "Die Anfrage kam am 2. März 2026.",
  });
});

it("keeps a recorded task title when a check has no linked activity", () => {
  const title = "Call Ana 2 Dec 2026";
  const saved = {
    obligation: `activity:${task}`,
    kind: "activity" as const,
    id: task,
    action: "check" as const,
    title,
    more: "",
    item: taskRow(task, title),
    suggestDeal: false,
  };
  expect(priorityWords(saved, (key) => key, "vi").title).toBe(title);
});
