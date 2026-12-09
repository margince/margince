import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import type { Translator } from "../../i18n";
import {
  ladderDates,
  leadDims,
  leadNext,
  nextBookedMeeting,
  type ReadingContext,
} from "./leadstandingparts";

type Lead = components["schemas"]["Lead"];
type Activity = components["schemas"]["Activity"];

// Each reading names the fact it is read from, so the fake translator echoes
// the key and its parameters rather than catalog copy.
const t: Translator = (key: string, params?: Record<string, string>) =>
  params ? `${key}:${JSON.stringify(params)}` : key;

const ctx: ReadingContext = {
  t,
  locale: "en",
  zone: UTC_ZONE,
  record: UTC_ZONE,
  asOf: "2026-08-13T10:00:00Z",
};

function lead(extra: Partial<Lead> = {}): Lead {
  return {
    id: "l1",
    full_name: "Jonas Weber",
    status: "engaged",
    score: 72,
    source: "webform",
    captured_by: "human:u1",
    created_at: "2026-08-02T08:00:00Z",
    updated_at: "2026-08-09T08:00:00Z",
    ...extra,
  };
}

function activity(extra: Partial<Activity>): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    id: "a1",
    kind: "email",
    occurred_at: "2026-08-09T09:00:00Z",
    is_done: true,
    source: "manual",
    captured_by: "human:u1",
    created_at: "2026-08-09T09:00:00Z",
    updated_at: "2026-08-09T09:00:00Z",
    ...extra,
  };
}

describe("ladderDates", () => {
  it("dates each reached rung by its newest move in, and the current one as now", () => {
    const dates = ladderDates(
      lead(),
      [
        { new_value: "contacted", changed_at: "2026-08-04T10:00:00Z" },
        { new_value: "engaged", changed_at: "2026-08-09T10:00:00Z" },
        { new_value: "contacted", changed_at: "2026-08-03T10:00:00Z" },
      ],
      ctx,
    );
    expect(dates).toEqual({
      new: "2 Aug",
      contacted: "4 Aug",
      engaged: 'lead.ladder.enteredNow:{"at":"9 Aug"}',
    });
  });

  // No recorded move means no date: a rung is never dated by a guess.
  it("leaves a rung with no recorded move undated", () => {
    expect(ladderDates(lead({ status: "contacted" }), [], ctx)).toEqual({
      new: "2 Aug",
    });
  });

  it("dates a system-set Engaged by the signal it moved on", () => {
    const dates = ladderDates(
      lead({
        status_set_by: "system",
        qualification_evidence: {
          trigger: "inbound_reply",
          occurred_at: "2026-08-09T09:00:00Z",
        },
      }),
      [],
      ctx,
    );
    expect(dates.engaged).toBe('lead.ladder.enteredNow:{"at":"9 Aug"}');
  });

  // A `day` signal sits at noon on the record's clock, which west of it is
  // the evening before. The rung keeps the record's date.
  it("dates the signal on the record's clock, not the reader's", () => {
    const dates = ladderDates(
      lead({
        status_set_by: "system",
        qualification_evidence: {
          trigger: "meeting_held",
          occurred_at: "2026-08-09T05:00:00Z",
        },
      }),
      [],
      { ...ctx, zone: "America/Los_Angeles", record: "Asia/Ho_Chi_Minh" },
    );
    expect(dates.engaged).toBe('lead.ladder.enteredNow:{"at":"9 Aug"}');
  });

  it("dates every open rung of a closed lead, with none of them now", () => {
    const dates = ladderDates(
      lead({ status: "promoted" }),
      [
        { new_value: "contacted", changed_at: "2026-08-04T10:00:00Z" },
        { new_value: "engaged", changed_at: "2026-08-09T10:00:00Z" },
      ],
      ctx,
    );
    expect(dates).toEqual({
      new: "2 Aug",
      contacted: "4 Aug",
      engaged: "9 Aug",
    });
  });
});

const factors = [
  { factor: "meeting_booked", points: 24.6, base_points: 25 },
  { factor: "reply", points: 20 },
  { factor: "decision_maker_title", points: 15 },
  { factor: "manual:budget_hint", points: 5, signal_kind: "fact" as const },
];

describe("leadDims", () => {
  it("sums the score's own factors into Fit and Engagement", () => {
    const [fit, engagement] = leadDims(factors, ctx);
    expect(fit).toMatchObject({ value: "+15", tone: "success" });
    expect(engagement).toMatchObject({ value: "+45", tone: "success" });
  });

  // Unread is not "none": a breakdown not in hand says so instead of zero.
  it("says Not read while the breakdown is out, and None counted when it is empty", () => {
    const unread = leadDims(undefined, ctx);
    expect(unread[0]).toMatchObject({
      value: "lead.dims.notRead",
      tone: "neutral",
    });
    const empty = leadDims([], ctx);
    expect(empty[1]).toMatchObject({
      value: "lead.dims.noneCounted",
      tone: "neutral",
    });
  });
});

describe("nextBookedMeeting", () => {
  it("takes the soonest booked meeting ahead, never one held or called off", () => {
    const rows = [
      activity({
        id: "late",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-20T09:00:00Z",
      }),
      activity({
        id: "soon",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-15T09:00:00Z",
      }),
      activity({
        id: "gone",
        kind: "meeting",
        meeting_status: "canceled",
        occurred_at: "2026-08-14T09:00:00Z",
      }),
      activity({
        id: "past",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-10T09:00:00Z",
      }),
    ];
    expect(nextBookedMeeting(rows, ctx.asOf, ctx.record)?.id).toBe("soon");
  });
});

describe("leadNext for a next task with only a date", () => {
  const picked = {
    status: "contacted" as const,
    next_task_subject: "Call back",
    next_task_due_at: "2026-11-17T07:59:59Z",
    next_task_due_has_time: false,
    next_task_due_intent: {
      wall_clock: "2026-11-16T23:59:59",
      timezone: "America/Los_Angeles",
    },
    open_task_count: 1,
  };

  it("is late by the company's calendar once the picked day is over there", () => {
    const next = leadNext(lead(picked), {
      ...ctx,
      asOf: "2026-11-17T07:00:00Z",
      record: "Europe/Berlin",
    });
    expect(next.late).toMatchObject({ tone: "danger" });
  });

  it("prints the picked day to a reader far east of the picker", () => {
    const next = leadNext(lead(picked), {
      ...ctx,
      zone: "Asia/Tokyo",
      asOf: "2026-11-16T07:00:00Z",
      record: "Europe/Berlin",
    });
    expect(next.sub).toBe(`co.next.due:{"when":"16 Nov"}`);
  });

  it("is not late while the picked day is still running on the company's calendar", () => {
    const next = leadNext(lead(picked), {
      ...ctx,
      asOf: "2026-11-17T07:00:00Z",
      record: "America/Los_Angeles",
    });
    expect(next.late).toBeUndefined();
  });
});

describe("leadNext for a next task with only a date and no chosen clock", () => {
  it("names the company's day it is due, the day it is late by", () => {
    // The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
    const next = leadNext(
      lead({
        status: "contacted",
        next_task_subject: "Call back",
        next_task_due_at: "2026-12-03T22:59:59Z",
        next_task_due_has_time: false,
        open_task_count: 1,
      }),
      {
        ...ctx,
        zone: "Asia/Ho_Chi_Minh",
        record: "Europe/Berlin",
        asOf: "2026-12-04T00:30:00Z",
      },
    );
    expect(next).toMatchObject({
      late: { label: "co.next.overdue", tone: "danger", on: "3 Dec" },
    });
    expect(next.sub).toBeUndefined();
  });
});

describe("leadNext", () => {
  it("asks to qualify an engaged lead with evidence and an address", () => {
    const next = leadNext(
      lead({
        email: "jonas@weber.example",
        open_task_count: 1,
        qualification_evidence: {
          trigger: "meeting_booked",
          occurred_at: "2026-08-09T09:00:00Z",
        },
      }),
      ctx,
    );
    // The factor's own name: an echoed key reads as no label, so
    // `scoreFactorLabel` falls back to the name the server wrote.
    expect(next).toEqual({
      title: "lead.next.ready",
      late: { label: "meeting_booked", tone: "success" },
      sub: "lead.next.readyWhy",
      qualify: true,
      more: 1,
    });
  });

  it("falls back to the next open task, late when its due moment has passed", () => {
    const next = leadNext(
      lead({
        status: "contacted",
        next_task_subject: "Send the price sheet",
        next_task_due_at: "2026-08-10T09:00:00Z",
        open_task_count: 3,
      }),
      ctx,
    );
    expect(next).toMatchObject({
      title: "Send the price sheet",
      late: { label: "co.next.overdue", tone: "danger" },
      qualify: false,
      more: 2,
    });
  });

  it("asks nothing of a closed lead", () => {
    expect(
      leadNext(lead({ archived_at: "2026-08-12T09:00:00Z" }), ctx),
    ).toEqual({ qualify: false, more: 0 });
  });
});
