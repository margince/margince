// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { stable } from "../../format/collate";
import { homeWithoutRows } from "../../lib/homerows";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { drawerLists } from "./home.drawerread";
import { liveEntry } from "./home.pinned";
import {
  buildQueue,
  namesEntry,
  nextCommitment,
  taskContactMode,
} from "./home.queue";

it("moves the reviewed task ahead without losing a second task on the same day", () => {
  const home = homeDeals(
    [dealRow("a", "act_now")],
    [taskRow("b", "Send scope"), taskRow("c", "Call buyer")],
    {
      review: {
        coverage: "complete",
        first: "activity:c",
        decisions: [
          { obligation: "activity:c", action: "act", why: "The call is due." },
        ],
      },
    },
  );
  const ids = buildQueue(home).map((entry) => entry.key);
  expect(ids[0]).toBe("task:c");
  expect(ids.sort(stable)).toEqual(["deal:a", "task:b", "task:c"]);
});

it.each([
  ["customer_waiting", "mail"],
  ["awaiting_reply", "sent"],
] as const)("uses %s when a task shares the message ID", (source, kind) => {
  const item = taskRow("m", "Confirm dates");
  const home = homeDeals([], [item, { ...item, source }], {
    review: {
      coverage: "complete",
      first: `${kind}:m`,
      decisions: [
        { obligation: `${kind}:m`, action: "act", why: "Reply by noon." },
      ],
    },
  });
  expect(buildQueue(home).map((entry) => entry.key)).toEqual([
    `${source}:m`,
    "task:m",
  ]);
});

it("opens a task filed on a deal once and leaves the other task available", () => {
  const task = taskRow("job", "Discuss terms");
  const row = dealRow("deal", "act_now", {
    counts_for_today: true,
    action: { kind: "open_task", task_id: "job", label: { verb: "Open" } },
  });
  const later = homeDeals(
    [row],
    [{ ...task, due_at: "2026-12-23T10:00:00Z", due_group: "later" }],
  );
  const queue = buildQueue(later);
  expect(queue.map((entry) => entry.key)).toEqual(["deal:deal"]);
  expect(nextCommitment(later, queue, 0)).toBeUndefined();
  const day = homeDeals([row], [task, taskRow("other", "Confirm dates")]);
  expect(buildQueue(day).map((e) => e.key)).toEqual([
    "deal:deal",
    "task:other",
  ]);
});

it.each(["waiting", "scheduled"] as const)(
  "keeps a verified private check actionable when the deal is %s",
  (state) => {
    const row = dealRow("a", state, {
      reader_role: "account_owner",
      private_check: true,
      counts_for_today: true,
      action: undefined,
    });
    expect(buildQueue(homeDeals([row]))).toMatchObject([
      { key: "deal:a", reviewAction: "check" },
    ]);
  },
);

it("respects a pause even when the previous review proposed a check", () => {
  const row = dealRow("a", "waiting", {
    pause_ends_at: "2026-10-01T00:00:00Z",
  });
  const day = homeDeals([row], [], {
    review: {
      coverage: "complete",
      first: "deal:a",
      decisions: [
        { obligation: "deal:a", action: "check", why: "Check with sales." },
      ],
    },
  });
  expect(buildQueue(day)).toEqual([]);
});

it("keeps contact optional for a promise and out of a private check", () => {
  const home = homeDeals(
    [],
    [
      {
        ...taskRow("a", "Share scope"),
        promise_recipients: [
          {
            claim_id: "claim",
            contact_id: "buyer",
            display_name: "Jo",
            status: "open",
          },
        ],
      },
      taskRow("b", "Verify delivery"),
      taskRow("c", "Call buyer"),
    ],
    {
      review: {
        coverage: "complete",
        first: "activity:b",
        decisions: [
          {
            obligation: "activity:b",
            action: "check",
            why: "Ask inside the team.",
          },
        ],
      },
    },
  );
  expect(taskContactMode(home, "a")).toBe("menu");
  const position = {
    obligation: "activity:a",
    action: "check" as const,
    why: "Share scope",
    priority_only: true,
  };
  expect(
    taskContactMode(
      {
        ...home,
        deals: [
          dealRow("contract", "act_now", {
            separate_task: true,
            action: {
              kind: "open_task",
              task_id: "a",
              label: { verb: "Open" },
            },
          }),
        ],
        plan: { mode: "dated", as_of: home.as_of, items: [position] },
      },
      "a",
    ),
  ).toBe("menu");
  expect(taskContactMode(home, "b")).toBe("none");
  expect(taskContactMode(home, "c")).toBeUndefined();
});

it("keeps the first valid deadline, every address and the latest task version", () => {
  const task = {
    ...taskRow("job", "Discuss terms"),
    version: 4,
    due_group: "today" as const,
    due_at: "2026-12-11T06:00:00Z",
  };
  const row = dealRow("deal", "act_now", {
    counts_for_today: true,
    action: { kind: "open_task", task_id: "job", label: { verb: "Open" } },
  });
  const queue = buildQueue(
    homeDeals(
      [row],
      [task, { ...task, version: 3, due_at: "2026-12-11T03:00:00Z" }],
    ),
  );
  expect(queue).toMatchObject([
    { key: "deal:deal", at: task.due_at, task: { version: 4 } },
  ]);
  for (const key of ["task:job", "activity:job", "deal:deal"])
    expect(namesEntry(queue[0], key)).toBe(true);
});

it("keeps a separate check when only the task position survives", () => {
  const row = dealRow("a", "act_now", {
    counts_for_today: true,
    source: { kind: "task", task_title: "Send quote" },
    action: { kind: "open_task", task_id: "b", label: { verb: "Open" } },
  });
  const day = homeDeals([row], [], {
    plan: {
      mode: "dated",
      as_of: "2026-08-31T06:42:00Z",
      items: [
        {
          obligation: "activity:b",
          action: "check",
          priority_only: true,
          why: "Send quote",
        },
        { obligation: "deal:a", action: "check", why: "Check with Sam." },
      ],
    },
  });
  expect(buildQueue(day).map((entry) => entry.key)).toEqual([
    "activity:b",
    "deal:a",
  ]);
  expect(liveEntry(day, "activity:b")).toMatchObject({
    kind: "deal",
    deal: { id: "a" },
  });
  expect(liveEntry({ ...day, plan: undefined }, "activity:b")?.key).toBe(
    "activity:b",
  );
  expect(
    liveEntry({ ...day, deals: [{ ...row, action: undefined }] }, "activity:b"),
  ).toBeUndefined();
  expect(liveEntry({ ...day, deals: [] }, "activity:b")).toBeUndefined();
  for (const separate_task of [true, undefined]) {
    const waiting = buildQueue({
      ...day,
      deals: [{ ...row, state: "waiting", separate_task }],
    });
    expect(waiting).toMatchObject([{ key: "deal:a", reviewAction: "check" }]);
  }
  const shared = buildQueue({
    ...day,
    deals: [{ ...row, source: { kind: "none" }, counts_for_today: false }],
  });
  expect(shared).toMatchObject([{ key: "deal:a", reviewAction: "check" }]);
  const prefixed = buildQueue({
    ...day,
    deals: [{ ...row, sentence: { ...row.sentence, text: "Check with Sam." } }],
    plan: {
      mode: "personal",
      items: [
        {
          action: "check",
          obligation: "deal:a",
          why: `${row.name} — Check with Sam.`,
        },
      ],
    },
  });
  expect(prefixed.find((entry) => entry.key === "activity:b")).toMatchObject({
    deal: { sentence: { text: "" } },
  });
});

it("never takes mutation rights from a task assigned to someone else", () => {
  const task = {
    ...taskRow("job", "Check delivery"),
    version: 5,
    owner: { kind: "user" as const, id: "someone-else" },
  };
  const row = dealRow("deal", "act_now", {
    counts_for_today: true,
    source: { kind: "task", task_assignee_id: "seller" },
    action: {
      kind: "open_task",
      task_id: "job",
      label: { verb: "Update task" },
    },
  });
  const queue = buildQueue(homeDeals([row], [task]));
  expect(queue.map((entry) => entry.key)).toEqual(["deal:deal", "task:job"]);
  expect(queue[0]).not.toHaveProperty("task");
  expect(queue.find((entry) => namesEntry(entry, "activity:job"))?.key).toBe(
    "task:job",
  );
});

it.each([
  ["deal:a", "act"],
  ["activity:b", "check"],
])(
  "uses the published first pick %s for a deal and its task",
  (first, expected) => {
    const row = dealRow("a", "act_now", {
      counts_for_today: true,
      action: { kind: "open_task", task_id: "b", label: { verb: "Open" } },
    });
    const data = homeDeals([row], [taskRow("b", "Check the quote")], {
      review: {
        coverage: "complete",
        first,
        decisions: [
          { obligation: "deal:a", action: "act", why: "Send the quote." },
          {
            obligation: "activity:b",
            action: "check",
            why: "Confirm the price.",
          },
        ],
      },
    });
    expect(buildQueue(data)).toMatchObject([
      { key: "deal:a", reviewAction: expected },
      ...(expected === "check" ? [{ key: "task:b" }] : []),
    ]);
  },
);

it("uses a promoted task's internal check ahead of its deal's saved action", () => {
  const deal = dealRow("a", "act_now", {
    counts_for_today: true,
    action: { kind: "open_task", task_id: "b", label: { verb: "Open" } },
  });
  const data = homeDeals([deal], [taskRow("b", "Check pricing")], {
    plan: {
      mode: "personal",
      items: [
        { obligation: "deal:a", action: "act", why: "Send pricing." },
        {
          obligation: "activity:b",
          action: "check",
          why: "Check with finance.",
        },
      ],
    },
    priority_order: [
      { obligation: "activity:b", origin: "reviewed" },
      { obligation: "deal:a", origin: "reviewed" },
    ],
  });
  expect(buildQueue(data)).toMatchObject([
    { key: "deal:a", reviewAction: "check" },
    { key: "task:b" },
  ]);
});

it("keeps the deal's internal check when a live task moves ahead without advice", () => {
  const deal = dealRow("a", "act_now", {
    counts_for_today: true,
    action: { kind: "open_task", task_id: "b", label: { verb: "Open" } },
  });
  const data = homeDeals([deal], [taskRow("b", "Update pricing")], {
    plan: {
      mode: "personal",
      items: [
        { obligation: "deal:a", action: "check", why: "Confirm with finance." },
      ],
    },
    priority_order: [
      { obligation: "activity:b", origin: "live" },
      { obligation: "deal:a", origin: "reviewed" },
    ],
  });
  expect(buildQueue(data)).toMatchObject([
    { key: "deal:a", reviewAction: "check" },
    { key: "task:b" },
  ]);
});

it("keeps one place for a lead and its waiting email while preserving another request", () => {
  const message = {
    ...taskRow("request", "Quote"),
    source: "customer_waiting" as const,
  };
  const next = { ...message, id: "other" };
  const home = withLeads(homeDeals([], [message, next]), [
    leadRow("buyer", { last_inbound_id: message.id }),
  ]);
  const queue = buildQueue(home);
  const tabs = drawerLists(home, queue);
  expect(tabs.leads.map((row) => row.key)).toEqual(["lead:buyer"]);
  expect(tabs.today.find((row) => namesEntry(row, "mail:request"))?.at).toBe(
    home.leads.rows[0]?.reply?.sla_deadline_at,
  );
  expect(queue).toHaveLength(2);
  expect(
    queue.filter(
      (entry) =>
        namesEntry(entry, "lead:buyer") && namesEntry(entry, "mail:request"),
    ),
  ).toHaveLength(1);
  const without = homeWithoutRows([message], home);
  expect(without.counts.work_through).toBe(home.counts.work_through);
  expect(buildQueue(without).map((entry) => entry.key)).toContain("lead:buyer");
});

it.each(["account_owner", "deal_owner"] as const)(
  "keeps the seller's deadline off an internal check for %s",
  (reader_role) => {
    const row = dealRow("a", "review", {
      reader_role,
      counts_for_today: false,
      separate_task: false,
      source: { kind: "task", task_title: "Send quote" },
      action: { kind: "open_task", task_id: "b", label: { verb: "Open" } },
      due: { owner: "seller", at: "2027-08-09T00:00:00Z", has_time: false },
    });
    const queue = buildQueue(
      homeDeals([row], [], {
        plan: {
          mode: "personal",
          items: [
            {
              obligation: "deal:a",
              action: "check",
              why: "Confirm delivery with Sam.",
              headline: "No messages yet.",
            },
          ],
        },
      }),
    );
    expect(queue).toMatchObject([
      {
        kind: "deal",
        deal: {
          due: undefined,
          action: undefined,
          sentence: { text: "Confirm delivery with Sam." },
        },
      },
    ]);
  },
);

it("a dated rank keeps the current reply available only for the linked buyer request", () => {
  const task: ReturnType<typeof taskRow> = {
    ...taskRow("reply", "Send quote"),
    task_type: "reply",
    subject: { type: "deal", id: "quote" },
    source_record: { type: "activity", id: "mail" },
  };
  const deal = dealRow("quote", "act_now", {
    counts_for_today: true,
    action: {
      kind: "open_task",
      task_id: "reply",
      label: { verb: "open_task" },
    },
    source: { kind: "request", ref: task.source_record },
  });
  const home = homeDeals([deal], [task], {
    plan: {
      mode: "dated",
      as_of: "2026-09-01T10:00:00Z",
      items: [
        {
          obligation: "activity:reply",
          why: "Check latest",
          action: "check",
          priority_only: true,
        },
      ],
    },
  });
  expect(taskContactMode(home, "reply")).toBeUndefined();
  expect(
    taskContactMode(
      { ...home, deals: [{ ...deal, separate_task: false }] },
      "reply",
    ),
  ).toBe("none");
  expect(
    taskContactMode(
      { ...home, deals: [{ ...deal, private_check: true }] },
      "reply",
    ),
  ).toBe("none");
  expect(
    taskContactMode(
      {
        ...home,
        other_work: [
          { ...task, source_record: { type: "activity", id: "other" } },
        ],
      },
      "reply",
    ),
  ).toBe("none");
});
