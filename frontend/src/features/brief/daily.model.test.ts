// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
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
import { buildQueue, taskContactMode } from "./home.queue";

const t: Translator = (key, params) => translate("en", key, params);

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
  const { advice } = dailyFront(data);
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
      const front = dailyFront(after);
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
    expect(dailyFront(live).urgent).toHaveLength(0);
    expect(done(live).counts).toMatchObject({
      work_through: 1,
      other_things: 1,
      deals_need_you: 0,
    });
  });

  it("does not repeat a reviewed task when the deal opens a separate internal check", () => {
    const before = taskFirst(true);
    const front = dailyFront({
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
    expect(dailyFront(revised).advice).toMatchObject({ nextAvailable: false });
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
    const { advice } = dailyFront(data);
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
    expect(dailyFront(data).round.length).toBeGreaterThan(0);
  });

  it("drops a first pick whose record Home no longer holds, and leads with the next one once", () => {
    const data = morning(four, `deal:${id(4)}`, [id(4)]);
    expect(picks(data)).toEqual({
      first: `sent:${id(1)}`,
      upNext: [`sent:${id(2)}`, `activity:${id(3)}`],
    });
    expect(dailyFront(data).advice).toMatchObject({ nextAvailable: true });
  });

  it("marks the review's own first as no stand-in", () => {
    expect(dailyFront(morning(four, `sent:${id(1)}`)).advice).toMatchObject({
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
      const front = dailyFront(data);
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
    const request = {
      ...row,
      source: { ...row.source, party: { id: id(7), name: "Sam" } },
    };
    expect(
      priorityWords(
        { ...rec, deal: request, action: "act", priorityOnly: true },
        t,
        "en",
      ),
    ).toMatchObject({ title: "Review the message from Sam.", named: false });
    const legacy = {
      ...rec,
      title: `${row.name} — No messages yet. Lead in status engaged.`,
    };
    expect(priorityWords(legacy, t, "en").title).toBe(row.name);
    expect(
      priorityWords({ ...legacy, title: legacy.title + " Call Sam." }, t, "en")
        .title,
    ).toBe(`${row.name} — Call Sam.`);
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
    const title = "Call Ana 2 Dec 2026";
    const saved = { ...rec(taskRow(id(8), title)), priorityOnly: false, title };
    expect(priorityWords(saved, t, "vi").title).toBe(title);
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
    const { advice } = dailyFront(data);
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
    const { advice } = dailyFront(data);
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
      dailyFront({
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
    expect(dailyFront({ ...base, review: undefined }).advice.state).toBe(
      "none",
    );
  });

  it("keeps the advice, marked stale, when a refresh failed", () => {
    const { advice } = dailyFront(morning(four, `sent:${id(1)}`), true);
    expect(advice.state === "reviewed" && advice.stale).toBe(true);
  });
});

describe("the Focus round a front page proposes", () => {
  it("takes the recommended rows first, then the queue's order, five at most", () => {
    const data = morning(four, `deal:${id(4)}`);
    const { round } = dailyFront(data);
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
    const front = dailyFront(day);
    expect(front.round).toEqual([
      `awaiting_reply:${id(1)}`,
      `awaiting_reply:${id(2)}`,
      `task:${id(3)}`,
      `deal:${id(4)}`,
      `deal:${id(7)}`,
    ]);
    expect(
      dailyFront({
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
    const queue = buildQueue(dailyUnreviewed);
    expect(dailyFront(dailyUnreviewed).round).toEqual(
      queue.slice(0, ROUND_ROWS).map((entry) => entry.key),
    );
  });

  it("leads the seeded morning with its reviewed follow-up", () => {
    const { advice } = dailyFront(dailyDay);
    expect(advice.state === "reviewed" && advice.first?.title).toContain(
      "Mara has not replied",
    );
    expect(dailyFront(dailyQuiet).advice).toMatchObject({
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
  const wordsOf = (deal: typeof quoted) => recordWords({ deal }, t, "en");
  expect(wordsOf(quoted)).toEqual({
    quote: "“Can we move the start to February?”",
  });
  expect(wordsOf(dealRow("b", "act_now")).quote).toBeUndefined();
});

describe("isClearDay", () => {
  const clear = (data: HomeDeals, stale = false) =>
    isClearDay(data, dailyFront(data, stale), stale);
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
    const front = dailyFront(day);
    expect(
      front.advice.state === "reviewed" && front.advice.first?.obligation,
    ).toBe(`activity:${id(9)}`);
    // Even with the Worklist count left out, the open recommendation keeps the day busy.
    expect(isClearDay(day, { ...front, queue: [] }, false)).toBe(false);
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
  expect(buildQueue(day)).toHaveLength(3);
  expect(dailyFront(day).round).toEqual([`task:${id(8)}`]);
});

it("keeps the current lead read authoritative when a previous queue still names it", () => {
  const lead = leadRow(id(1));
  const queue = buildQueue(withLeads(homeDeals(), [lead]));
  expect(queue).toHaveLength(1);
  const obligation = `lead:${lead.id}`;
  const withoutLead = homeDeals([], [], {
    priority_order: [{ obligation, origin: "live" }],
  });
  expect(recommendations(withoutLead, queue)).toEqual([]);
});

it("keeps sent and inbound advice attached to their own work even with the same id", () => {
  const sent = sentOffer(1, "Follow up");
  const inbound = {
    ...taskRow(sent.id, "Answer the buyer"),
    source: "customer_waiting" as const,
  };
  const data = homeDeals([], [sent, inbound]);
  const decisions: Decision[] = ["mail", "sent"].map((kind) => ({
    obligation: `${kind}:${sent.id}`,
    action: "check",
    why: "Check the reply.",
  }));
  const picks = recommendations(
    { ...data, review: { coverage: "complete", decisions } },
    buildQueue(data),
  );
  expect(picks.map((row) => row.item)).toEqual([inbound, sent]);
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
  const queue = buildQueue(data);
  const picks = recommendations(
    {
      ...data,
      review: {
        coverage: "complete",
        first: obligation,
        decisions: [{ obligation, action: "act", why: "Delivery is due." }],
      },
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
    const rows = nextRows(dailyFront(data), t, "en");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      worklist: true,
      title: work.title,
      entry: { item: work },
    });
    expect(
      nextRows(
        dailyFront(homeWithoutRows([{ id: work.id, source: "task" }], data)),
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
      nextRows(dailyFront({ ...reviewed, other_work: rows }), t, "en"),
    ).toEqual([]);
    expect(
      nextRows(dailyFront({ ...data, other_work: rows }), t, "en"),
    ).toHaveLength(1);
  });
});

it("shows the server's live priority without attributing it to a review", () => {
  const task = { ...taskRow(id(1), "Submit pricing"), urgent: true };
  const data = homeDeals([], [task], {
    priority_order: [{ origin: "live", obligation: `activity:${id(1)}` }],
  });
  const front = dailyFront(data);
  expect(front.advice).toMatchObject({
    first: { live: true, priorityOnly: true, item: task },
  });
  expect(front.urgent).toEqual([]);
  const empty = dailyFront({ ...data, priority_order: [] });
  expect(empty.urgent).toEqual([]);
  expect(empty.advice).not.toHaveProperty("first");
});

it.each([false, true])(
  "keeps a restored internal check first and private with explicit order %s",
  (ordered) => {
    const promise = {
      ...taskRow(id(1), "Confirm revised pricing"),
      promise_recipients: [
        {
          claim_id: id(3),
          contact_id: id(4),
          display_name: "Jo",
          status: "open" as const,
        },
      ],
    };
    const second = act(`activity:${id(2)}`, "Prepare the renewal.");
    const first: Decision = {
      obligation: `activity:${promise.id}`,
      action: "check",
      why: "Verify pricing with finance.",
      priority_only: true,
    };
    const items = [first, second];
    const data = homeDeals([], [taskRow(id(2), "Prepare renewal"), promise], {
      review: {
        coverage: "complete",
        first: second.obligation,
        decisions: [second],
      },
      plan: { mode: "dated", as_of: "2026-08-30T04:00:00Z", items },
      priority_order: ordered
        ? items.map(({ obligation }) => ({
            obligation,
            origin: "reviewed" as const,
          }))
        : undefined,
    });
    const front = dailyFront(data);
    expect(front.advice).toMatchObject({
      first: { action: "check", obligation: first.obligation },
      previous: data.plan?.as_of,
    });
    expect(taskContactMode(data, promise.id)).toBe("none");
    expect(front.round).toEqual([`task:${id(1)}`, `task:${id(2)}`]);
  },
);

it("does not reopen a detached check from an undated fallback", () => {
  const decision = act(`activity:${id(1)}`, "Confirm delivery.");
  const day = homeDeals([], [], {
    plan: { mode: "dated", items: [decision] },
    priority_order: [{ obligation: decision.obligation, origin: "reviewed" }],
  });
  expect(dailyFront(day).advice).toEqual({ state: "pending" });
});

it("keeps the first decision for a repeated obligation on both Home and Focus", () => {
  const deal = dealRow(id(1), "act_now", { counts_for_today: true });
  const obligation = `deal:${deal.id}`;
  const first: Decision = {
    obligation,
    action: "check",
    why: "Confirm with finance first.",
  };
  const day = homeDeals([deal], [], {
    plan: {
      mode: "personal",
      items: [first, act(obligation, "Email the buyer.")],
    },
    priority_order: [
      { obligation, origin: "reviewed" },
      { obligation, origin: "reviewed" },
    ],
  });
  const front = dailyFront(day);
  expect(front.queue).toMatchObject([{ reviewAction: "check" }]);
  expect(front.advice).toMatchObject({
    first: { action: "check", title: first.why },
    upNext: [],
  });
});

it.each(["act", "check"] as const)(
  "keeps the deal's reviewed %s and explanation when its task rises above another priority",
  (action) => {
    const task = taskRow(id(2), "Revise the quote");
    const deal = dealRow(id(1), "act_now", {
      counts_for_today: true,
      action: { kind: "open_task", task_id: task.id, label: { verb: "Open" } },
    });
    const other = taskRow(id(3), "Call another buyer");
    const advice = {
      obligation: `deal:${deal.id}`,
      action,
      why: "Procurement meets tomorrow.",
    };
    const call = act(`activity:${other.id}`, "Call before Friday.");
    const day = homeDeals([deal], [task, other], {
      plan: { mode: "personal", items: [call, advice] },
      priority_order: [
        { obligation: `activity:${task.id}`, origin: "live" },
        { obligation: call.obligation, origin: "reviewed" },
        { obligation: advice.obligation, origin: "reviewed" },
      ],
    });
    const front = dailyFront(day);
    expect(front.round[0]).toBe(advice.obligation);
    expect(front.advice).toMatchObject({
      first: { action, title: advice.why, obligation: advice.obligation },
      upNext: [{ obligation: call.obligation }],
    });
  },
);

it.each([
  ["task", "activity"],
  ["conversation_claim", "activity"],
  ["customer_waiting", "mail"],
  ["awaiting_reply", "sent"],
] as const)(
  "removes the exact %s recommendation until a refused write restores it",
  (source, prefix) => {
    const row = { ...taskRow(id(1), "Review the request"), source };
    const first = act(`${prefix}:${row.id}`, "The buyer needs a decision.");
    const other = act(`lead:${row.id}`, "An unrelated prospect replied.");
    const day = homeDeals([], [row], {
      plan: { mode: "personal", items: [first, other] },
      priority_order: [first, other].map(({ obligation }) => ({
        obligation,
        origin: "reviewed",
      })),
    });
    const removed = homeWithoutRows([row], day);
    expect(dailyFront(removed).advice).toMatchObject({
      first: { obligation: other.obligation },
      upNext: [],
    });
    expect(dailyFront(day).advice).toMatchObject({
      first: { obligation: first.obligation, item: row },
    });
  },
);
