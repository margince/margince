// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it, vi } from "vitest";
import type { DayMark } from "../../design-system/standingtimeline";
import { UTC_ZONE } from "../../format/timezone";
import { type Translator, translate } from "../../i18n";
import { en } from "../../i18n/en";
import { meetingRow } from "../../testing/brief.fixtures";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { type DayDoors, type DayWords, dayMarks } from "./home.daymarks";

const t = ((key, params) => translate("en", key, params)) as Translator;
const NOW = Date.parse("2026-09-03T08:00:00Z");
const hours = (n: number) => new Date(NOW + n * 3_600_000).toISOString();
const words: DayWords = {
  t,
  locale: "en",
  zone: UTC_ZONE,
  now: NOW,
  otherWhen: () => undefined,
};

function marksOf(day: ReturnType<typeof homeDeals>) {
  const doors: DayDoors = { meeting: vi.fn(), queue: vi.fn() };
  const marks = dayMarks(day, words, doors);
  const mark = (key: string): DayMark => {
    const found = marks.find((each) => each.key === key);
    if (!found) throw new Error(`no mark ${key}`);
    return found;
  };
  return { marks, mark, doors };
}

describe("a meeting on the day", () => {
  it("stands on their side at its start, ringed while it needs prep", () => {
    const { mark } = marksOf(
      homeDeals([], [], {
        meetings: [
          meetingRow("next", false, hours(2)),
          meetingRow("began", false, hours(-1)),
        ],
      }),
    );
    expect(mark("meeting:next")).toMatchObject({
      side: "theirs",
      precision: "instant",
      kind: "meeting",
      needsPrep: true,
      action: en["worklist.verb.open_meeting_brief"],
    });
    expect(mark("meeting:began").needsPrep).toBe(false);
  });

  it("goes with the untimed work when only its day is known", () => {
    const offsite = {
      ...meetingRow("day", true, hours(2)),
      occurred_precision: "day" as const,
    };
    const { mark } = marksOf(homeDeals([], [], { meetings: [offsite] }));
    expect(mark("meeting:day").precision).toBe("day");
  });

  it("opens its brief, not the drawer", () => {
    const meeting = meetingRow("m", false, hours(2));
    const { mark, doors } = marksOf(homeDeals([], [], { meetings: [meeting] }));
    mark("meeting:m").onOpen?.();
    expect(doors.meeting).toHaveBeenCalledWith(meeting);
    expect(doors.queue).not.toHaveBeenCalled();
  });

  it("is drawn once when a deal's step is to prepare it", () => {
    const at = hours(2);
    const prepare = dealRow("d", "act_now", {
      due: { at, has_time: true, owner: "seller" },
      action: { kind: "open_meeting_brief", label: { verb: "Prepare" } },
    });
    const { marks } = marksOf(
      homeDeals([prepare], [], { meetings: [meetingRow("m", false, at)] }),
    );
    expect(marks.map((each) => each.key)).toEqual(["meeting:m"]);
  });
});

describe("a deal on the day", () => {
  const due = (at: string, owner: "buyer" | "seller", has_time = true) => ({
    at,
    has_time,
    owner,
  });

  it("puts the buyer's date on their side and the seller's on ours", () => {
    const { mark } = marksOf(
      homeDeals([
        dealRow("buyer", "act_now", { due: due(hours(3), "buyer") }),
        dealRow("seller", "act_now", { due: due(hours(3), "seller") }),
      ]),
    );
    expect(mark("deal:buyer").side).toBe("theirs");
    expect(mark("deal:seller").side).toBe("ours");
  });

  it("is late from the day before, and absent from tomorrow on", () => {
    const { marks, mark } = marksOf(
      homeDeals([
        dealRow("old", "act_now", { due: due(hours(-30), "seller", false) }),
        dealRow("passed", "act_now", { due: due(hours(-1), "seller") }),
        dealRow("ahead", "act_now", { due: due(hours(2), "seller") }),
        dealRow("tomorrow", "act_now", { due: due(hours(30), "seller") }),
      ]),
    );
    expect(mark("deal:old").late).toBe(true);
    expect(mark("deal:passed").late).toBe(true);
    expect(mark("deal:ahead").late).toBe(false);
    expect(marks.some((each) => each.key === "deal:tomorrow")).toBe(false);
  });

  it("opens the drawer on its verb with the tool the verb names", () => {
    const { mark, doors } = marksOf(
      homeDeals([
        dealRow("plan", "review", {
          due: due(hours(1), "seller"),
          action: { kind: "create_task", label: { verb: "Add task" } },
        }),
        dealRow("task", "act_now", {
          due: due(hours(1), "seller"),
          action: {
            kind: "open_task",
            label: { verb: "Open task" },
            task_id: "t-9",
          },
        }),
      ]),
    );
    mark("deal:plan").onOpen?.();
    mark("deal:task").onOpen?.();
    expect(doors.queue).toHaveBeenCalledWith("deal:plan", "plan");
    expect(doors.queue).toHaveBeenCalledWith("task:t-9", undefined);
  });

  it("names no verb for a scheduled deal and opens it read only", () => {
    const { mark, doors } = marksOf(
      homeDeals([dealRow("s", "scheduled", { due: due(hours(1), "seller") })]),
    );
    expect(mark("deal:s").action).toBeUndefined();
    mark("deal:s").onOpen?.();
    expect(doors.queue).toHaveBeenCalledWith("deal:s");
  });
});

describe("a lead on the day", () => {
  it("puts a first reply on their side, late once it is overdue", () => {
    const overdue = leadRow("l", {
      reply: { sla_deadline_at: hours(-1), state: "breached" },
    });
    const { mark } = marksOf(withLeads(homeDeals(), [overdue]));
    expect(mark("lead:l")).toMatchObject({ side: "theirs", late: true });
  });

  it("opens the composer for an attempt by email", () => {
    const attempt = leadRow("a", {
      state: "attempt_due",
      reply: undefined,
      next_attempt: { at: hours(1), has_time: false, subject: null },
    });
    const { mark, doors } = marksOf(withLeads(homeDeals(), [attempt]));
    expect(mark("lead:a")).toMatchObject({ side: "ours", precision: "day" });
    mark("lead:a").onOpen?.();
    expect(doors.queue).toHaveBeenCalledWith("lead:a", "write");
  });
});

describe("other work on the day", () => {
  it("puts an overdue task in the late group with its own verb", () => {
    const task = {
      ...taskRow("t", "Send the order form"),
      due_at: hours(-20),
      due_has_time: false,
      due_group: "overdue" as const,
      overdue: true,
    };
    const { mark, doors } = marksOf(homeDeals([], [task]));
    expect(mark("task:t")).toMatchObject({
      side: "ours",
      late: true,
      action: en["home.action.openTask"],
    });
    mark("task:t").onOpen?.();
    expect(doors.queue).toHaveBeenCalledWith("task:t");
  });

  it("keeps a decision to the day it expires, late once that day has passed", () => {
    const decision = (id: string, dueAt: string) => ({
      ...taskRow(id, "Approve the discount"),
      source: "approval" as const,
      category: "decisions" as const,
      due_at: dueAt,
      due_group: undefined,
      overdue: false,
    });
    const { marks, mark } = marksOf(
      homeDeals(
        [],
        [
          decision("today", hours(4)),
          decision("gone", hours(-30)),
          decision("week", hours(24 * 6)),
        ],
      ),
    );
    expect(mark("approval:today").late).toBe(false);
    expect(mark("approval:gone").late).toBe(true);
    expect(marks.some((each) => each.key === "approval:week")).toBe(false);
  });

  it("leaves out work that names no date", () => {
    const decision = { ...taskRow("d", "Decide"), source: "approval" as const };
    expect(marksOf(homeDeals([], [decision])).marks).toEqual([]);
  });
});
