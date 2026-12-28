// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { type Translator, translate, translatePlural } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { taskRow } from "../../testing/brief.fixtures";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dailyFront, nextRows, priorityWords } from "./daily.model";
import { reviewSummary } from "./daily.review";
import { colleague } from "./home.check";

const t: Translator = (key, params) => translate("en", key, params);
type Decision = NonNullable<HomeDeals["review"]>["decisions"][number];

it.each(["routine", "unranked", "unreviewed", "represented"])(
  "keeps a colleague check apart from the seller's delivery task and its deadline (%s)",
  (mode) => {
    const task = {
      ...taskRow("00000000-0000-4000-8000-000000000002", "Send options"),
      why: { text: "Compare freight for one shipment and two." },
    };
    const deal = dealRow("00000000-0000-4000-8000-000000000001", "act_now", {
      counts_for_today: true,
      source: { kind: "task", task_instructions: task.why.text },
      action: { kind: "open_task", task_id: task.id, label: { verb: "Open" } },
      due: { at: "2026-09-02T10:00:00Z", has_time: true, owner: "seller" },
    });
    const check: Decision = {
      obligation: `deal:${deal.id}`,
      action: "check",
      why: "Ask the engineer to confirm the dimensions.",
    };
    const routine: Decision = {
      obligation: `activity:${task.id}`,
      action: "routine",
      why: "Internal routine.",
    };
    const front = dailyFront(
      homeDeals([deal], mode === "represented" ? [] : [task], {
        review: {
          coverage: "complete",
          decisions: mode === "unreviewed" ? [check] : [check, routine],
        },
        plan: { mode: "personal", items: [check] },
        priority_order: [
          { obligation: check.obligation, origin: "reviewed" },
          ...(mode === "unranked"
            ? []
            : [{ obligation: routine.obligation, origin: "live" as const }]),
        ],
      }),
    );
    expect(front.queue).toHaveLength(2);
    expect(front.queue[0]).toMatchObject({
      kind: "deal",
      reviewAction: "check",
      deal: { sentence: { text: check.why } },
    });
    expect(front.queue[0]?.at).toBeUndefined();
    if (mode === "unranked") {
      expect(front.queue[1]?.key).toBe(`task:${task.id}`);
      return;
    }
    expect(nextRows(front, t, "en")).toMatchObject([
      { title: task.why.text, more: "" },
    ]);
    expect(
      reviewSummary(
        front.advice,
        t,
        (key, count, params) => translatePlural("en", key, count, params),
        "en",
      ),
    ).toBe("AI review");
  },
);

const sellerTask = taskRow(
  "00000000-0000-4000-8000-000000000003",
  "Compare shipping options",
);
const order = dealRow("00000000-0000-4000-8000-000000000004", "act_now", {
  counts_for_today: true,
  action: {
    kind: "open_task",
    task_id: sellerTask.id,
    label: { verb: "Open" },
  },
  source: { kind: "task", task_title: sellerTask.title },
  sentence: {
    made_by: "model",
    made_at: "2026-09-02T09:00:00Z",
    text: "Ask the engineer about measurements.",
  },
  due: { at: "2026-09-02T10:00:00Z", has_time: true, owner: "seller" },
});
const checkOrder: Decision = {
  obligation: `deal:${order.id}`,
  action: "check",
  why: "Ask the engineer about measurements.",
};
const send: Decision = {
  obligation: `activity:${sellerTask.id}`,
  action: "act",
  why: "Send the freight quote.",
};

it.each([true, false])(
  "keeps both decisions in the reviewed order, task first %s",
  (taskFirst) => {
    const items = taskFirst ? [send, checkOrder] : [checkOrder, send];
    const front = dailyFront(
      homeDeals([order], [sellerTask], {
        review: { coverage: "complete", decisions: items },
        plan: { mode: "personal", items },
        priority_order: items.map(({ obligation }) => ({
          obligation,
          origin: "reviewed",
        })),
      }),
    );
    if (front.advice.state !== "reviewed")
      throw new Error("Expected both decisions");
    expect(
      [front.advice.first, ...front.advice.upNext].map(
        (row) => row?.obligation,
      ),
    ).toEqual(items.map((row) => row.obligation));
    expect(
      front.queue.find((row) => row.key === checkOrder.obligation)?.at,
    ).toBeUndefined();
    expect(front.queue.map((row) => row.key)).toEqual(
      items.map((row) =>
        row === send ? `task:${sellerTask.id}` : checkOrder.obligation,
      ),
    );
  },
);

it("does not copy the check into a task with only a title", () => {
  const front = dailyFront(
    homeDeals([order], [], { plan: { mode: "personal", items: [checkOrder] } }),
  );
  const entry = front.queue.find((row) => row.key === send.obligation);
  expect(entry?.kind === "deal" && entry.deal.sentence.text).toBe("");
});

it("does not assign the colleague's task to the seller", () => {
  const colleague = {
    ...order,
    source: { ...order.source, task_assignee_id: "engineer" },
  };
  const front = dailyFront(
    homeDeals([colleague], [], {
      plan: { mode: "personal", items: [checkOrder] },
    }),
  );
  expect(front.queue.map((row) => row.key)).toEqual([checkOrder.obligation]);
});

it("keeps a priority without its previous explanation", () => {
  const front = dailyFront(
    homeDeals([order], [], {
      plan: {
        mode: "personal",
        items: [{ ...checkOrder, priority_only: true }],
      },
    }),
  );
  const entry = front.queue.find((row) => row.key === checkOrder.obligation);
  expect(entry?.kind === "deal" && entry.deal.sentence.text).toBe("");
  expect(front.queue.map((row) => row.key)).toContain(send.obligation);
});

it("opens the current task with its own instructions when only its position survived", () => {
  const task = {
    ...sellerTask,
    why: { text: "Compare both quotes including freight." },
  };
  const row = {
    ...order,
    source: { ...order.source, task_instructions: task.why.text },
  };
  const front = dailyFront(
    homeDeals([row], [task], {
      plan: {
        mode: "dated",
        as_of: "2026-09-01T00:00:00Z",
        items: [
          {
            obligation: send.obligation,
            action: "check",
            priority_only: true,
            why: "Earlier priority",
          },
        ],
      },
    }),
  );
  expect(front.queue).toMatchObject([{ kind: "deal", task: { id: task.id } }]);
  expect(front.advice.state).toBe("reviewed");
  if (front.advice.state !== "reviewed" || !front.advice.first)
    throw new Error("Missing saved task");
  expect(priorityWords(front.advice.first, t, "en")).toMatchObject({
    named: true,
    title: task.why.text,
    more: "",
  });
});

it("keeps evidence when the headline only describes missing mail", () => {
  const rec = {
    kind: "mail" as const,
    id: "a",
    obligation: "mail:a",
    action: "check" as const,
    title: "No messages yet.",
    more: "Sam booked a pilot on Friday.",
    suggestDeal: false,
  };
  expect(priorityWords(rec, t, "en")).toMatchObject({
    title: rec.more,
    more: "",
  });
});

it("offers a colleague check only when the recommendation names the known colleague", () => {
  const by = { id: "s", name: "Sam May" };
  const deal = dealRow("a", "review", {
    colleague: {
      last_contact: { kind: "email", by, at: "2026-08-28T09:00:00Z" },
    },
  });
  const sentence = { ...deal.sentence, text: "Ask Sam May about the scope." };
  expect(colleague({ ...deal, sentence })).toEqual(by);
  expect(
    colleague({
      ...deal,
      sentence: { ...sentence, text: "Confirm the scope." },
    }),
  ).toBeUndefined();
  expect(
    colleague({ ...deal, sentence, source: { kind: "task" } }),
  ).toBeUndefined();
});
