// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { type Translator, translate } from "../i18n";
import { taskRow } from "../testing/brief.fixtures";
import { dealRow, leadRow } from "../testing/home.fixtures";
import { WORK_KINDS, workKind } from "./workkind";
import { WORKLIST_KINDS } from "./worklistkinds.gen";
import type { WorklistItem } from "./worklisttypes";
import {
  dealWorkWords,
  itemWorkWords,
  leadWorkWords,
  type WorkWords,
} from "./workrow";

const t: Translator = (key, params) => translate("en", key, params);
const words: WorkWords = {
  t,
  locale: "en",
  zone: "Europe/Berlin",
  companyZone: "Europe/Berlin",
  now: Date.parse("2026-12-25T09:50:00Z"),
};

const item = (
  source: WorklistItem["source"],
  over: Partial<WorklistItem> = {},
): WorklistItem => ({
  ...taskRow("i1", "A title"),
  due_at: undefined,
  subject: undefined,
  overdue: undefined,
  source,
  ...over,
});
const other = (row: WorklistItem) => workKind({ kind: "other", item: row });

const dueAt = (at: string, has_time: boolean, owner = "seller") =>
  dealRow("d1", "act_now", {
    due: { at, has_time, owner: owner as "seller" },
  });

describe("the time of a row", () => {
  const timeOf = (at: string, hasTime: boolean, owner?: string) =>
    dealWorkWords(dueAt(at, hasTime, owner), words).time;

  it("counts a passed day as late, and says its date in full", () => {
    expect(timeOf("2026-12-21T22:59:59Z", false)).toEqual({
      text: "4 d late",
      spoken: "4 days late, due Monday 21 December",
      late: true,
    });
  });

  it("shows today's clock, late once it has passed", () => {
    expect(timeOf("2026-12-25T13:00:00Z", true)).toEqual({
      text: "14:00",
      spoken: "due 14:00",
    });
    expect(timeOf("2026-12-25T09:00:00Z", true)).toMatchObject({
      text: "10:00",
      late: true,
    });
  });

  it("never calls a day with no clock late before it ends", () => {
    expect(timeOf("2026-12-25T03:07:00Z", false)).toEqual({
      text: "today",
      spoken: "due today",
    });
  });

  it("shows a later day as its date, with the year only when it differs", () => {
    expect(timeOf("2026-12-28T13:00:00Z", true)).toEqual({
      text: "28 Dec",
      spoken: "due Monday 28 December, 14:00",
    });
    expect(timeOf("2027-01-04T22:59:59Z", false)?.text).toBe("4 Jan 2027");
  });

  it("never calls Margince's own check late", () => {
    expect(timeOf("2026-12-23T09:00:00Z", true, "margince")).toEqual({
      text: "23 Dec",
      spoken: "Margince checks again: Wednesday 23 December, 10:00",
    });
  });

  it("never makes the reader late for a deadline on a colleague's deal", () => {
    const row = dealRow("d1", "act_now", {
      due: { at: "2026-12-21T22:59:59Z", has_time: false, owner: "seller" },
      reader_role: "viewer",
    });
    expect(dealWorkWords(row, words).time).toEqual({
      text: "21 Dec",
      spoken: "due Monday 21 December",
    });
  });

  it("says that the buyer's window ended, which counts no days", () => {
    const row = dealRow("d1", "act_now", {
      source: { kind: "request", party: { id: "p", name: "Mira Weber" } },
      due: {
        at: "2026-12-21T10:00:00Z",
        has_time: true,
        owner: "buyer",
        window_passed: true,
      },
    });
    const { time } = dealWorkWords(row, words);
    expect(time).toMatchObject({ text: "21 Dec", late: true });
    expect(time?.spoken).toMatch(/^Mira’s window ended: 21/);
  });

  it("dates a legal deadline by its day, and says when it is only the latest one", () => {
    const duty = (over: Partial<WorklistItem>) =>
      itemWorkWords(item("notice_case", over), words).time;
    const exact = duty({ due_at: "2026-12-28T13:37:00Z" });
    expect(exact).toEqual({
      text: "28 Dec",
      spoken: "due Monday 28 December",
    });
    const acquisition = {
      deadline_is_upper_bound: true,
    } as WorklistItem["acquisition"];
    expect(duty({ due_at: "2026-12-28T13:37:00Z", acquisition })).toEqual({
      text: "28 Dec",
      spoken: "By Monday 28 December at the latest",
    });
    expect(
      duty({ due_at: "2026-12-21T13:37:00Z", acquisition, overdue: true }),
    ).toEqual({
      text: "4 d late",
      spoken: "By Monday 21 December at the latest, 4 days late",
      late: true,
    });
  });

  it("keeps a legal deadline late on the day it passed, as the server says", () => {
    const passed = { due_at: "2026-12-25T08:00:00Z", overdue: true };
    const late = { text: "today", spoken: "late since today", late: true };
    for (const source of ["notice_case", "dsr"] as const)
      expect(itemWorkWords(item(source, passed), words).time).toEqual(late);
    const acquisition = {
      deadline_is_upper_bound: true,
    } as WorklistItem["acquisition"];
    expect(
      itemWorkWords(item("notice_case", { ...passed, acquisition }), words)
        .time,
    ).toEqual({
      ...late,
      spoken: "By Friday 25 December at the latest, late since today",
    });
  });

  it("dates a data request by its day, with no clock", () => {
    expect(
      itemWorkWords(item("dsr", { due_at: "2026-12-28T13:37:00Z" }), words)
        .time,
    ).toEqual({ text: "28 Dec", spoken: "due Monday 28 December" });
  });

  it("counts a task by the company's day and takes lateness from the server", () => {
    const due = {
      due_at: "2026-12-21T22:59:59Z",
      due_has_time: false,
      overdue: true,
    };
    const abroad = { ...words, zone: "Asia/Ho_Chi_Minh" };
    expect(itemWorkWords(item("task", due), abroad).time?.text).toBe(
      "4 d late",
    );
    expect(
      itemWorkWords(item("task", { ...due, overdue: false }), abroad).time,
    ).toEqual({ text: "21 Dec", spoken: "due Monday 21 December" });
  });
});

describe("a Worklist item about a deal", () => {
  const quiet = (over: Partial<WorklistItem> = {}) =>
    itemWorkWords(
      item("deal_at_risk", {
        subject: { type: "deal", id: "d1", label: "Phase 2" },
        kind: "quiet",
        deal: { quiet_days: 9 },
        ...over,
      }),
      words,
    );

  it("goes by the deal, with its company's mark", () => {
    const deal_company = { id: "co-1", name: "Arvato" };
    expect(quiet({ deal_company })).toMatchObject({
      who: "Phase 2",
      recordId: "d1",
      mark: { kind: "company", name: "Arvato", identity: "co-1" },
    });
    expect(quiet().mark).toMatchObject({ kind: "deal", identity: "d1" });
  });

  it("keeps the mark of the contact a thread on a deal is with", () => {
    const { who, mark } = itemWorkWords(
      item("customer_waiting", {
        subject: { type: "deal", id: "d1", label: "Phase 2" },
        contact: { id: "c1", label: "Ana Brandt" },
        deal_company: { id: "co-1", name: "Arvato" },
      }),
      words,
    );
    expect(who).toBe("Ana Brandt");
    expect(mark).toMatchObject({ kind: "human", identity: "c1" });
  });

  it("says how long it has been quiet, and never calls that late", () => {
    expect(quiet().time).toEqual({
      text: "9 d",
      spoken: "no activity for 9 days",
    });
    expect(quiet({ kind: "close_overdue" }).time).toBeUndefined();
    expect(quiet({ deal: {} }).time).toBeUndefined();
  });
});

describe("a deal", () => {
  const said = (over: Parameters<typeof dealRow>[2]) =>
    dealWorkWords(dealRow("d1", "review", over), words).what;

  it("goes by its name, with its company's mark", () => {
    expect(dealWorkWords(dealRow("d1", "act_now"), words)).toMatchObject({
      who: "Deal d1",
      mark: { kind: "company", name: "Company d1", identity: "co-d1" },
      what: "The sentence for d1.",
      time: undefined,
    });
    expect(
      dealWorkWords(dealRow("d1", "act_now", { company: null }), words).mark,
    ).toMatchObject({ kind: "deal", identity: "d1" });
  });

  it("says its task, else a short line for what the server read", () => {
    expect(
      said({ source: { kind: "task", task_title: "Send the offer" } }),
    ).toBe("Send the offer");
    expect(said({ source: { kind: "review", activity_kind: "email" } })).toBe(
      "New message from the customer",
    );
    expect(said({ source: { kind: "readiness" } })).toBe(
      "Buying signals, suggest a call",
    );
  });
});

describe("a lead", () => {
  it("shows how long it has waited for a reply", () => {
    const lead = leadRow("l1", {
      last_inbound_at: "2026-12-20T18:20:00Z",
      next_attempt: {
        at: "2026-12-22T03:07:00Z",
        has_time: false,
        subject: "Follow up with the new lead",
      },
    });
    expect(leadWorkWords(lead, words)).toMatchObject({
      who: "Lead l1",
      what: "Company l1",
      mark: { kind: "lead" },
      time: {
        text: "5 d",
        spoken: "They wrote 5 days ago, on Sunday 20 December",
        late: true,
      },
    });
    expect(workKind({ kind: "lead", lead })).toBe("reply");
  });

  it("shows the attempt's subject only when the server says somebody typed it", () => {
    const what = (subject_by_system?: boolean) =>
      leadWorkWords(
        leadRow("l1", {
          state: "attempt_due",
          next_attempt: {
            at: null,
            has_time: false,
            subject: "Send the case study",
            subject_by_system,
          },
        }),
        words,
      ).what;
    expect(what(false)).toBe("Company l1 · Send the case study");
    expect(what(true)).toBe("Company l1");
    expect(what()).toBe("Company l1");
  });

  it("waits for a reply when it wrote again after our last message", () => {
    const lead = (wrote_again?: boolean) =>
      leadRow("l1", {
        state: "answered",
        wrote_again,
        last_inbound_at: "2026-12-20T18:20:00Z",
        reply: undefined,
        next_attempt: { at: "2026-12-22T03:07:00Z", has_time: false },
      });
    expect(workKind({ kind: "lead", lead: lead(true) })).toBe("reply");
    expect(leadWorkWords(lead(true), words).time?.text).toBe("5 d");
    expect(workKind({ kind: "lead", lead: lead() })).toBe("leads");
    expect(leadWorkWords(lead(), words).time?.text).toBe("3 d late");
  });

  it("is late on the day itself only once its reply target passed", () => {
    const today = (sla_deadline_at: string) =>
      leadWorkWords(
        leadRow("l1", {
          last_inbound_at: "2026-12-25T08:00:00Z",
          reply: { sla_deadline_at, state: "at_risk" },
        }),
        words,
      ).time;
    expect(today("2026-12-25T09:00:00Z")?.late).toBe(true);
    expect(today("2026-12-25T11:00:00Z")?.late).toBe(false);
  });

  it("waits for no reply when it only sent a bounce or a pitch", () => {
    const lead = leadRow("l1", {
      assessment_status: "delivery_failed",
      next_attempt: { at: "2026-12-22T03:07:00Z", has_time: false },
    });
    expect(workKind({ kind: "lead", lead })).toBe("leads");
    expect(leadWorkWords(lead, words).time?.text).toBe("3 d late");
  });
});

describe("a Worklist item", () => {
  it("goes by its record, or by its own title without one", () => {
    const subject = { type: "company", id: "c1", label: "Ratepay" } as const;
    expect(itemWorkWords(item("task", { subject }), words)).toMatchObject({
      who: "Ratepay",
      what: "A title",
      mark: { kind: "company", identity: "c1" },
    });
    const bare = itemWorkWords(item("task"), words);
    expect(bare).toMatchObject({ who: "A title" });
    expect(bare.what).toBeUndefined();
    expect(bare.mark).toBeUndefined();
  });

  it("names a mail by who wrote, over its subject and their company", () => {
    const mail = {
      occurred_at: "2026-12-13T09:00:00Z",
      contact: {
        id: "p1",
        label: "Stephen Lynch",
        employer: { company_id: "c1", company_name: "Algolia" },
      },
      subject: { type: "deal", id: "d1", label: "Search" },
    } as const;
    expect(itemWorkWords(item("awaiting_reply", mail), words)).toMatchObject({
      who: "Stephen Lynch",
      what: "A title · Algolia",
      mark: { kind: "human", identity: "p1" },
      time: { text: "12 d", late: false },
    });
    const theirs = { ...mail, consequence: "buyer_waits" } as const;
    expect(
      itemWorkWords(item("customer_waiting", theirs), words).time?.late,
    ).toBe(true);
  });

  it("keeps the date of a mail or a meeting known only by its day", () => {
    const early = { ...words, zone: "Pacific/Auckland" };
    const day = {
      occurred_at: "2026-12-20T12:00:00Z",
      occurred_precision: "day",
    } as const;
    expect(
      itemWorkWords(item("awaiting_reply", day), early).time?.spoken,
    ).toContain("Sunday 20 December");
    expect(itemWorkWords(item("meeting_outcome", day), early).time).toEqual({
      text: "20 Dec",
      spoken: "scheduled Sunday 20 December",
    });
  });

  it("shows a meeting's start, which is never late", () => {
    const starts = (due_at: string) =>
      itemWorkWords(item("meeting", { due_at }), words).time;
    expect(starts("2026-12-25T09:00:00Z")).toEqual({
      text: "10:00",
      spoken: "starts 10:00",
    });
    expect(starts("2026-12-28T09:00:00Z")).toEqual({
      text: "28 Dec",
      spoken: "starts Monday 28 December, 10:00",
    });
  });

  it("does not say the record's name twice", () => {
    const subject = { type: "deal", id: "d1", label: "Depot" } as const;
    const at = (source: WorklistItem["source"], kind?: string) =>
      itemWorkWords(item(source, { title: "Depot", subject, kind }), words)
        .what;
    expect(at("deal_at_risk")).toBe("Has gone quiet");
    expect(at("deal_at_risk", "close_overdue")).toBe("Past its close date");
    expect(at("lead_response")).toBe("Waiting for a first reply");
    expect(at("relationship_decay")).toBe("No recent contact");
    expect(at("brief_item")).toBeTruthy();
    expect(at("brief_item")).not.toContain("Depot");
  });

  it("says what is asked about a domain, which is no record", () => {
    expect(
      itemWorkWords(item("domain_question", { title: "acme.test" }), words),
    ).toMatchObject({ who: "acme.test", what: "Unreviewed domain" });
  });

  it("has words and a kind for every source, with or without a title", () => {
    const sources = Object.keys(WORKLIST_KINDS) as WorklistItem["source"][];
    for (const source of sources) {
      for (const title of ["A title", undefined]) {
        const row = item(source, { title });
        expect(itemWorkWords(row, words).who, source).toBeTruthy();
        expect(WORK_KINDS).toContain(other(row));
      }
    }
  });
});

describe("the kind of work", () => {
  it("follows the server's category for a group of decisions", () => {
    expect(other(item("batch", { category: "decisions" }))).toBe("decisions");
    expect(other(item("batch", { category: "system" }))).toBe("upkeep");
  });

  it("files a task a customer waits on under their reply", () => {
    expect(other(item("task"))).toBe("tasks");
    expect(other(item("task", { consequence: "buyer_waits" }))).toBe("reply");
  });

  it("puts a source from a newer server under Other", () => {
    const newer = "from_tomorrow" as WorklistItem["source"];
    expect(other(item(newer))).toBe("upkeep");
    expect(itemWorkWords(item(newer), words).who).toBe("A title");
  });
});
