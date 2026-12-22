// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { stable } from "../../format/collate";
import { browserZone } from "../../format/timezone";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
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
  const ids = buildQueue(home, 0, "en", browserZone()).map(
    (entry) => entry.key,
  );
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
  expect(
    buildQueue(home, 0, "en", browserZone()).map((entry) => entry.key),
  ).toEqual([`${source}:m`, "task:m"]);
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
  const queue = buildQueue(later, 0, "en", browserZone());
  expect(queue.map((entry) => entry.key)).toEqual(["deal:deal"]);
  expect(nextCommitment(later, queue, 0)).toBeUndefined();
  const day = homeDeals([row], [task, taskRow("other", "Confirm dates")]);
  expect(buildQueue(day, 0, "en", browserZone()).map((e) => e.key)).toEqual([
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
    expect(buildQueue(homeDeals([row]), 0, "en", browserZone())).toMatchObject([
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
  expect(buildQueue(day, 0, "en", browserZone())).toEqual([]);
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
    0,
    "en",
    browserZone(),
  );
  expect(queue).toMatchObject([
    { key: "deal:deal", at: task.due_at, task: { version: 4 } },
  ]);
  for (const key of ["task:job", "activity:job", "deal:deal"])
    expect(namesEntry(queue[0], key)).toBe(true);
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
  const queue = buildQueue(homeDeals([row], [task]), 0, "en", browserZone());
  expect(queue.map((entry) => entry.key)).toEqual(["deal:deal", "task:job"]);
  expect(queue[0]).not.toHaveProperty("task");
  expect(queue.find((entry) => namesEntry(entry, "activity:job"))?.key).toBe(
    "task:job",
  );
});
