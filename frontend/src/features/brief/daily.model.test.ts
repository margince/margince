// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { type Translator, translate, translatePlural } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { homeWithoutRows } from "../../lib/homerows";
import { taskRow } from "../../testing/brief.fixtures";
import {
  dailyDay,
  dailyQuiet,
  dailyUnreviewed,
} from "../../testing/daily.fixtures";
import {
  dealRow,
  homeDeals,
  leadRow,
  withLeads,
} from "../../testing/home.fixtures";
import {
  dailyFront,
  entryHeadline,
  isClearDay,
  nextRows,
  priorityWords,
  ROUND_ROWS,
  recommendations,
  recordWords,
} from "./daily.model";
import { reviewSummary } from "./daily.review";
import { buildQueue } from "./home.queue";

const t: Translator = (key, params) => translate("en", key, params);
const queueOf = (data: HomeDeals) => buildQueue(data, 0, "en", browserZone());
const frontOf = (data: HomeDeals, stale = false) =>
  dailyFront(data, queueOf(data), stale);

const id = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
type WorklistItem = components["schemas"]["WorklistItem"];
type Decision = NonNullable<HomeDeals["review"]>["decisions"][number];

// A sent offer on a contact alone, a second offer, three tasks, and a deal the
// reader may read that is not on today's list.
const sentOffer = (n: number, title: string): WorklistItem => ({
  ...taskRow(id(n), title),
  source: "awaiting_reply" as const,
});
const morning = (
  decisions: readonly Decision[],
  first?: string,
  without: readonly string[] = [],
): HomeDeals => {
  const work = [
    sentOffer(1, "Proposal"),
    sentOffer(2, "Second offer"),
    taskRow(id(3), "Signature request"),
    taskRow(id(5), "Ordinary reminder"),
    taskRow(id(6), "Another reminder"),
  ].filter((item) => !without.includes(item.id));
  const deals = [
    dealRow(id(4), "waiting", { counts_for_today: false, action: undefined }),
  ].filter((row) => !without.includes(row.id));
  return homeDeals(deals, work, {
    review: { coverage: "complete", decisions: [...decisions], first },
  });
};

const act = (obligation: string, why: string): Decision => ({
  obligation,
  action: "act",
  why,
});
const four: readonly Decision[] = [
  act(`sent:${id(1)}`, "Follow up on the sent proposal."),
  act(`sent:${id(2)}`, "Check the second offer."),
  act(`activity:${id(3)}`, "Review the signature request."),
  {
    obligation: `deal:${id(4)}`,
    action: "check",
    why: "Check with the owner first.",
  },
  {
    obligation: `activity:${id(5)}`,
    action: "routine",
    why: "An ordinary reminder.",
  },
];

const picks = (data: HomeDeals) => {
  const { advice } = frontOf(data);
  if (advice.state !== "reviewed") return { first: undefined, upNext: [] };
  return {
    first: advice.first?.obligation,
    upNext: advice.upNext.map((rec) => rec.obligation),
  };
};

// Completing a task patches Home's cached read before the next one lands. The
// front page must then agree with Focus, which already moved on.
describe("the front page after a task is done", () => {
  const taskFirst = (link: boolean) => {
    const deals = link
      ? [
          dealRow(id(4), "act_now", {
            counts_for_today: true,
            action: {
              kind: "open_task",
              label: { verb: "Open" },
              task_id: id(3),
            },
          }),
        ]
      : [];
    return homeDeals(
      deals,
      [taskRow(id(3), "Signature request"), sentOffer(1, "Proposal")],
      {
        review: {
          coverage: "complete",
          first: `activity:${id(3)}`,
          decisions: [
            act(`activity:${id(3)}`, "Review the signature request."),
            act(`sent:${id(1)}`, "Follow up on the sent proposal."),
          ],
        },
      },
    );
  };
  const done = (data: HomeDeals) =>
    homeWithoutRows([{ source: "task", id: id(3) }], data);

  it.each([
    ["on its own", false],
    ["through the deal whose action it was", true],
  ])(
    "leads with the next published action once the first is done %s",
    (_, link) => {
      const before = taskFirst(link);
      expect(picks(before).first).toBe(`activity:${id(3)}`);
      const after = done(before);
      expect(picks(after)).toEqual({ first: `sent:${id(1)}`, upNext: [] });
      const front = frontOf(after);
      expect(front.advice).toMatchObject({ nextAvailable: true });
      // Focus starts its round on the same row the front page leads with.
      const lead =
        front.advice.state === "reviewed" ? front.advice.first : undefined;
      expect(front.round[0]).toBe(lead?.entry?.key);
    },
  );

  it("counts an urgent task named by its deal once through completion", () => {
    const before = taskFirst(true);
    const live: HomeDeals = {
      ...before,
      other_work: before.other_work.map((row) =>
        row.source === "task" ? { ...row, urgent: true } : row,
      ),
      counts: {
        ...before.counts,
        work_through: 2,
        other_things: 1,
        deals_need_you: 1,
      },
    };
    expect(frontOf(live).urgent).toHaveLength(0);
    expect(done(live).counts).toMatchObject({
      work_through: 1,
      other_things: 1,
      deals_need_you: 0,
    });
  });

  it("does not repeat a reviewed task when the deal opens a separate internal check", () => {
    const before = taskFirst(true);
    const front = frontOf({
      ...before,
      deals: before.deals.map((row) => ({ ...row, private_check: true })),
      other_work: before.other_work.map((row) =>
        row.source === "task" ? { ...row, urgent: true } : row,
      ),
    });
    expect(front.advice).toMatchObject({
      first: { obligation: `activity:${id(3)}` },
    });
    expect(front.urgent).toHaveLength(0);
  });

  it("keeps the task first when the write is refused and Home is read again", () => {
    // A refused write re-reads Home, which still holds the task.
    expect(picks(taskFirst(true)).first).toBe(`activity:${id(3)}`);
  });

  it("follows a new review revision that names its own first", () => {
    const after = done(taskFirst(false));
    const revised: HomeDeals = {
      ...after,
      review: {
        coverage: "complete",
        decisions: after.review?.decisions ?? [],
        first: `sent:${id(1)}`,
      },
    };
    expect(frontOf(revised).advice).toMatchObject({ nextAvailable: false });
    expect(picks(revised).first).toBe(`sent:${id(1)}`);
  });

  it("passes over a paused deal the review put first", () => {
    const paused = homeDeals(
      [
        dealRow(id(4), "act_now", {
          pause_ends_at: "2999-01-01T00:00:00Z",
        }),
      ],
      [sentOffer(1, "Proposal")],
      {
        review: {
          coverage: "pending",
          as_of: "2026-01-01T00:00:00Z",
          first: `deal:${id(4)}`,
          decisions: [
            act(`deal:${id(4)}`, "Call about the renewal."),
            act(`sent:${id(1)}`, "Follow up on the sent proposal."),
          ],
        },
      },
    );
    expect(picks(paused)).toEqual({ first: `sent:${id(1)}`, upNext: [] });
  });
});

describe("the front page's recommendations", () => {
  it("leads with a sent offer that has no deal and lists the three other priorities", () => {
    expect(picks(morning(four, `sent:${id(1)}`))).toEqual({
      first: `sent:${id(1)}`,
      upNext: [`sent:${id(2)}`, `activity:${id(3)}`, `deal:${id(4)}`],
    });
  });

  it("keeps an internal check that is not on today's list in front", () => {
    const data = morning(four, `deal:${id(4)}`);
    const { advice } = frontOf(data);
    expect(picks(data)).toEqual({
      first: `deal:${id(4)}`,
      upNext: [`sent:${id(1)}`, `sent:${id(2)}`, `activity:${id(3)}`],
    });
    if (advice.state !== "reviewed") return;
    expect(advice.first?.entry).toMatchObject({
      key: `deal:${id(4)}`,
      reviewAction: "check",
    });
    expect(advice.first?.deal?.id).toBe(id(4));
  });

  it("offers nothing on a complete review that names nothing, though work is left", () => {
    const data = morning([]);
    expect(picks(data)).toEqual({ first: undefined, upNext: [] });
    expect(frontOf(data).round.length).toBeGreaterThan(0);
  });

  it("drops a first pick whose record Home no longer holds, and leads with the next one once", () => {
    const data = morning(four, `deal:${id(4)}`, [id(4)]);
    expect(picks(data)).toEqual({
      first: `sent:${id(1)}`,
      upNext: [`sent:${id(2)}`, `activity:${id(3)}`],
    });
    expect(frontOf(data).advice).toMatchObject({ nextAvailable: true });
  });

  it("marks the review's own first as no stand-in", () => {
    expect(frontOf(morning(four, `sent:${id(1)}`)).advice).toMatchObject({
      nextAvailable: false,
    });
  });

  it("never pads Up next with queue rows", () => {
    expect(picks(morning(four.slice(0, 1), `sent:${id(1)}`))).toEqual({
      first: `sent:${id(1)}`,
      upNext: [],
    });
  });

  it("lists a repeated obligation once", () => {
    const repeated = [...four, act(`sent:${id(2)}`, "Check the second offer.")];
    expect(picks(morning(repeated, `sent:${id(1)}`)).upNext).toEqual([
      `sent:${id(2)}`,
      `activity:${id(3)}`,
      `deal:${id(4)}`,
    ]);
  });

  it("promotes no first pick the review asks to skip", () => {
    const skipped: Decision[] = [
      { obligation: `sent:${id(1)}`, action: "skip", why: "Follow up." },
    ];
    expect(picks(morning(skipped, `sent:${id(1)}`))).toEqual({
      first: undefined,
      upNext: [],
    });
  });

  it("counts genuine explanations separately from the saved order", () => {
    const saved: Decision = {
      obligation: `activity:${id(3)}`,
      action: "check",
      why: "Withheld",
      priority_only: true,
    };
    const summarize = (items: Decision[]) => {
      const data = morning(items);
      data.plan = { mode: "dated", as_of: data.as_of, items };
      const front = frontOf(data);
      const summary = reviewSummary(
        front.advice,
        t,
        (key, count, params) => translatePlural("en", key, count, params),
        "en",
      );
      return { summary, rows: nextRows(front, t, "en") };
    };
    expect(summarize([saved]).summary).toBe("Previous priorities");
    const mixed = summarize([act(`sent:${id(1)}`, "Confirm the price"), saved]);
    expect(mixed.summary).toBe("AI review · 1 action");
    expect(mixed.rows[0]?.title).toContain("Signature request");
    expect(mixed.rows[0]?.more).not.toContain("Withheld");
  });

  it("names a saved deal by its record and keeps the buyer's quote beside the reason", () => {
    const row = dealRow(id(4), "act_now", {
      source: { kind: "request", email_excerpt: "Can we start in February?" },
    });
    const rec = {
      obligation: `deal:${id(4)}`,
      kind: "deal" as const,
      id: id(4),
      action: "check" as const,
      title: "Older words",
      more: "",
      deal: row,
      suggestDeal: false,
    };
    expect(
      priorityWords({ ...rec, priorityOnly: true }, t, "en"),
    ).toMatchObject({
      title: row.name,
      named: true,
      more: "",
      quote: "“Can we start in February?”",
    });
    expect(priorityWords(rec, t, "en")).toBe(rec);
  });

  it("names a saved mail by its subject and keeps a saved task's step", () => {
    const rec = (item: WorklistItem) => ({
      obligation: `mail:${item.id}`,
      kind: "mail" as const,
      id: item.id,
      action: "check" as const,
      priorityOnly: true,
      title: "Older words",
      more: "",
      item,
      suggestDeal: false,
    });
    const mail = {
      ...taskRow(id(7), "Prices for 25 licences"),
      source: "customer_waiting" as const,
    };
    expect(priorityWords(rec(mail), t, "en")).toMatchObject({
      title: "Prices for 25 licences",
      named: true,
    });
    expect(
      priorityWords(rec(taskRow(id(8), "Call Ana")), t, "en"),
    ).toMatchObject({ title: "Call Ana", named: false });
  });

  it("titles a pick with its short headline and keeps the rest of the reason", () => {
    const data = morning(
      [
        {
          ...act(
            `sent:${id(1)}`,
            "Review the offer.\nThe buyer asked for dates.",
          ),
          headline: "Review the offer.",
        },
      ],
      `sent:${id(1)}`,
    );
    const { advice } = frontOf(data);
    if (advice.state !== "reviewed") throw new Error("expected a review");
    expect(advice.first?.title).toBe("Review the offer.");
    expect(advice.first?.more).toBe("The buyer asked for dates.");
  });

  it("keeps the evidence when a lead repeats its headline as the last step", () => {
    const title = "Send the quote.";
    const evidence = "The buyer confirmed the quantity.";
    const data = withLeads(
      morning([
        { ...act(`lead:${id(2)}`, `${evidence} ${title}`), headline: title },
      ]),
      [leadRow(id(2))],
    );
    const { advice } = frontOf(data);
    if (advice.state !== "reviewed") throw new Error("expected a review");
    expect(advice.first?.more).toBe(evidence);
  });

  it("ignores an obligation that is not a record kind and id", () => {
    expect(
      picks(
        morning([
          act("sent:not-an-id", "Follow up."),
          act(`note:${id(1)}`, "Read it."),
        ]),
      ),
    ).toEqual({ first: undefined, upNext: [] });
  });

  it("says when the review is pending, unavailable or being redone", () => {
    const base = morning(four, `sent:${id(1)}`);
    const withReview = (review: Partial<NonNullable<HomeDeals["review"]>>) =>
      frontOf({
        ...base,
        review: { coverage: "complete", decisions: [...four], ...review },
      }).advice;
    expect(withReview({ coverage: "pending" }).state).toBe("pending");
    expect(withReview({ coverage: "unavailable" }).state).toBe("unavailable");
    const redone = withReview({
      coverage: "pending",
      as_of: "2026-12-16T05:00:00Z",
    });
    expect(redone.state === "reviewed" && redone.previous).toBe(
      "2026-12-16T05:00:00Z",
    );
    expect(frontOf({ ...base, review: undefined }).advice.state).toBe("none");
  });

  it("keeps the advice, marked stale, when a refresh failed", () => {
    const { advice } = frontOf(morning(four, `sent:${id(1)}`), true);
    expect(advice.state === "reviewed" && advice.stale).toBe(true);
  });
});

describe("the Focus round a front page proposes", () => {
  it("takes the recommended rows first, then the queue's order, five at most", () => {
    const data = morning(four, `deal:${id(4)}`);
    const { round } = frontOf(data);
    expect(round).toEqual([
      `deal:${id(4)}`,
      `awaiting_reply:${id(1)}`,
      `awaiting_reply:${id(2)}`,
      `task:${id(3)}`,
      `task:${id(5)}`,
    ]);
    expect(round.length).toBeLessThanOrEqual(ROUND_ROWS);
  });

  it("keeps both private checks in the round, including an account owner's deal", () => {
    const data = morning(
      [
        ...four,
        {
          obligation: `deal:${id(7)}`,
          action: "check",
          why: "Ask the deal owner.",
        },
      ],
      `sent:${id(1)}`,
    );
    const associated = dealRow(id(7), "review", {
      reader_role: "account_owner",
      counts_for_today: false,
      action: undefined,
    });
    const day = { ...data, deals: [...data.deals, associated] };
    const front = frontOf(day);
    expect(front.round).toEqual([
      `awaiting_reply:${id(1)}`,
      `awaiting_reply:${id(2)}`,
      `task:${id(3)}`,
      `deal:${id(4)}`,
      `deal:${id(7)}`,
    ]);
    expect(
      frontOf({
        ...day,
        review: {
          ...data.review,
          coverage: "unavailable",
          decisions: four.slice(),
        },
      }).round,
    ).not.toContain(`deal:${id(4)}`);
  });

  it("follows the queue's own order when no review ranks the day", () => {
    const queue = queueOf(dailyUnreviewed);
    expect(dailyFront(dailyUnreviewed, queue).round).toEqual(
      queue.slice(0, ROUND_ROWS).map((entry) => entry.key),
    );
  });

  it("leads the seeded morning with its reviewed follow-up", () => {
    const { advice } = frontOf(dailyDay);
    expect(advice.state === "reviewed" && advice.first?.title).toContain(
      "Mara has not replied",
    );
    expect(frontOf(dailyQuiet).advice).toMatchObject({
      state: "reviewed",
      first: undefined,
      upNext: [],
    });
  });
});

it("words a call or a mail as its step, and names a row without one by its record", () => {
  const write = dealRow("a", "act_now", {
    action: { kind: "email", label: { verb: "Write", object: "Ana" } },
  });
  const plain = dealRow("b", "review", { action: undefined });
  expect(
    entryHeadline({ kind: "deal", key: "deal:a", deal: write }, t, "en"),
  ).toEqual({ text: "Write to Ana" });
  expect(
    entryHeadline({ kind: "deal", key: "deal:b", deal: plain }, t, "en"),
  ).toEqual({ text: plain.name, named: true });
});

it("names a row by a typed subject, and a task by its step", () => {
  const meeting = {
    ...taskRow("m", "Quarterly review"),
    source: "meeting" as const,
  };
  const headlineOf = (item: WorklistItem) =>
    entryHeadline({ kind: "other", key: "other", item }, t, "en");
  expect(headlineOf(meeting)).toEqual({
    text: "Quarterly review",
    named: true,
  });
  expect(headlineOf(taskRow("a", "Call Ana"))).toEqual({ text: "Call Ana" });
});

it("asks for a lead by the name after a title, or the whole name of a title alone", () => {
  const headlineOf = (name: string) =>
    entryHeadline(
      { kind: "lead", key: "lead:a", lead: leadRow("a", { name }) },
      t,
      "en",
    ).text;
  expect(headlineOf("Dr. Anne Weiss")).toBe("Reply to Anne");
  expect(headlineOf("Dr. van Dijk")).toBe("Reply to van Dijk");
  expect(headlineOf("Prof. Dr.")).toBe("Reply to Prof. Dr.");
  expect(headlineOf(" Dr. ")).toBe("Reply to Dr.");
  expect(headlineOf("anne@example.test")).toBe("Reply to anne@example.test");
});

it("keeps the buyer's quoted words out of Margince's voice", () => {
  const quoted = dealRow("a", "act_now", {
    source: {
      kind: "request",
      ref: { type: "activity", id: "m" },
      email_excerpt: "Can we move the start to February?",
    },
  });
  const wordsOf = (deal: typeof quoted) => recordWords({ deal }, t);
  expect(wordsOf(quoted)).toEqual({
    quote: "“Can we move the start to February?”",
  });
  expect(wordsOf(dealRow("b", "act_now")).quote).toBeUndefined();
});

describe("isClearDay", () => {
  const clear = (data: HomeDeals, stale = false) =>
    isClearDay(data, frontOf(data, stale), queueOf(data).length, stale);
  const empty = homeDeals();

  it("calls an answered day with nothing in it clear", () => {
    expect(clear(empty)).toBe(true);
  });

  it("keeps system issues visible on a day without tasks", () => {
    expect(
      clear({ ...empty, counts: { ...empty.counts, system_issues: 1 } }),
    ).toBe(false);
  });

  it("is not clear while a read failed or a source did not answer", () => {
    expect(clear(empty, true)).toBe(false);
    expect(
      clear({
        ...empty,
        sections: {
          ...empty.sections,
          meetings: { state: "failed", failed_sources: ["calendar"] },
        },
      }),
    ).toBe(false);
  });

  it("is not clear while the review is pending, partial or still recommends", () => {
    const reviewed = (review: NonNullable<HomeDeals["review"]>) =>
      clear({ ...empty, review });
    expect(reviewed({ coverage: "complete", decisions: [] })).toBe(true);
    expect(reviewed({ coverage: "pending", decisions: [] })).toBe(false);
    expect(
      reviewed({
        coverage: "pending",
        as_of: "2026-08-30T05:00:00Z",
        decisions: [],
      }),
    ).toBe(false);
    expect(reviewed({ coverage: "partial", decisions: [] })).toBe(false);
    expect(reviewed({ coverage: "unavailable", decisions: [] })).toBe(false);
  });

  it("promotes a live recommendation when the review omitted first", () => {
    const task = taskRow(id(9), "Send the contract");
    const day = homeDeals([], [task], {
      review: {
        coverage: "complete",
        decisions: [
          { obligation: `activity:${id(9)}`, action: "act", why: "Due today." },
        ],
      },
    });
    const front = frontOf(day);
    expect(
      front.advice.state === "reviewed" && front.advice.first?.obligation,
    ).toBe(`activity:${id(9)}`);
    // Even with the Worklist count left out, the open recommendation keeps the day busy.
    expect(isClearDay(day, front, 0, false)).toBe(false);
  });

  it("is not clear with a recent milestone, a system issue or later work", () => {
    const milestone = {
      event_id: id(20),
      record_type: "deal" as const,
      record_id: id(21),
      occurred_at: "2026-08-30T10:00:00Z",
      kind: "won" as const,
    };
    expect(clear({ ...empty, progress: [milestone] })).toBe(false);
    expect(
      clear({
        ...empty,
        system: {
          ...empty.system,
          issues: [
            {
              id: "s1",
              kind: "capture",
              occurrences: 1,
              fix: { screen: "capture_settings" },
            },
          ],
        },
      }),
    ).toBe(false);
    expect(
      clear({
        ...empty,
        system: {
          ...empty.system,
          state: { state: "partial", failed_sources: ["ai"] },
        },
      }),
    ).toBe(false);
    expect(
      clear({
        ...empty,
        sections: {
          ...empty.sections,
          other_work: { state: "loaded", empty_reason: "work_outside_today" },
        },
      }),
    ).toBe(false);
  });

  it("is not clear with any deal, task or lead still on the books", () => {
    expect(clear(homeDeals([dealRow("a", "waiting")]))).toBe(false);
    expect(clear(homeDeals([], [taskRow(id(1), "Call back")]))).toBe(false);
    expect(
      clear({ ...empty, leads: { ...empty.leads, dormant_count: 3 } }),
    ).toBe(false);
  });
});

it("keeps routine outcomes and data cleanup in Today without displacing a promise", () => {
  const task = taskRow(id(8), "Pass on feedback");
  const day = homeDeals(
    [],
    [
      {
        ...taskRow(id(6), "Past meeting"),
        source: "meeting_outcome",
        urgent: false,
      },
      {
        ...taskRow(id(7), "Identify company"),
        source: "domain_question",
        urgent: false,
      },
      task,
    ],
  );
  expect(queueOf(day)).toHaveLength(3);
  expect(frontOf(day).round).toEqual([`task:${id(8)}`]);
});

it("uses the current task version when an older signal arrives first", () => {
  const id = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00";
  const obligation = `activity:${id}`;
  const task = taskRow(id, "Confirm delivery");
  const data = homeDeals(
    [],
    [
      { ...task, version: 3 },
      { ...task, version: 4 },
    ],
  );
  const queue = buildQueue(data, 0, "en", browserZone());
  const picks = recommendations(
    data,
    {
      coverage: "complete",
      first: obligation,
      decisions: [{ obligation, action: "act", why: "Delivery is due." }],
    },
    queue,
  );
  expect(picks.map((pick) => pick.item?.version)).toEqual([4]);
});

describe("live tasks alongside a saved review", () => {
  const work = { ...taskRow(id(3), "Call the installer"), urgent: true };
  const data = homeDeals(
    [],
    [
      sentOffer(1, "Proposal"),
      work,
      {
        ...taskRow(id(5), "Due later"),
        urgent: true,
        due_at: "2027-01-01T10:00:00Z",
        due_group: "later",
      },
      taskRow(id(6), "Optional"),
    ],
    {
      review: {
        coverage: "pending",
        as_of: "2026-12-20T10:04:00Z",
        first: four[0].obligation,
        decisions: [four[0]],
      },
    },
  );
  it("keeps the reviewed lead and shows only the urgent live task until completion", () => {
    expect(picks(data).first).toBe(four[0].obligation);
    const rows = nextRows(frontOf(data), t, "en");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      worklist: true,
      title: work.title,
      entry: { item: work },
    });
    expect(
      nextRows(
        frontOf(homeWithoutRows([{ id: work.id, source: "task" }], data)),
        t,
        "en",
      ),
    ).toEqual([]);
  });
  it("keeps the freshest task version and never duplicates the reviewed task", () => {
    const reviewed = morning([four[2]], four[2].obligation);
    const rows = [
      { ...work, version: 1 },
      { ...work, version: 2 },
    ];
    expect(
      nextRows(frontOf({ ...reviewed, other_work: rows }), t, "en"),
    ).toEqual([]);
    expect(
      nextRows(frontOf({ ...data, other_work: rows }), t, "en"),
    ).toHaveLength(1);
  });
});
