// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import {
  type PluralTranslator,
  type Translator,
  translate,
  translatePlural,
} from "../i18n";
import { describeHit } from "./searchstanding";

type SearchResult = components["schemas"]["SearchResult"];

const t: Translator = (key, params) => translate("en", key, params);
const plural: PluralTranslator = (base, count, params) =>
  translatePlural("en", base, count, params);
const reading = {
  t,
  plural,
  locale: "en" as const,
  zone: "UTC",
  now: new Date("2026-11-17T12:00:00Z"),
  companyZone: "UTC",
};

function hit(type: string, standing?: SearchResult["standing"]): SearchResult {
  return { type, id: "00000000-0000-4000-8000-000000000001", standing };
}

describe("describeHit", () => {
  it("dates a date-only last touch by its own date far east of UTC", () => {
    const east = {
      ...reading,
      zone: "Pacific/Kiritimati",
      now: new Date("2026-11-17T12:00:00Z"),
    };
    const touched = (precision: "day" | "instant") =>
      describeHit(
        hit("company", {
          last_activity_at: "2026-11-10T12:00:00Z",
          last_activity_precision: precision,
        }),
        undefined,
        east,
      ).aside;
    expect(touched("day")).toBe(t("palette.lastContact", { when: "10 Nov" }));
    expect(touched("instant")).not.toContain("10 Nov");
  });

  it("gives an open deal its amount, its close date and its stage", () => {
    expect(
      describeHit(
        hit("deal", {
          state: "open",
          stage: "Negotiation",
          amount_minor: 42_000_000,
          currency: "EUR",
          due_on: "2026-12-12",
        }),
        undefined,
        reading,
      ),
    ).toEqual({
      subtitle: "€420,000 · closes 12 Dec",
      status: { kind: "neutral", label: "Negotiation" },
    });
  });

  it("names a won deal won rather than by its stage, and drops the close date", () => {
    expect(
      describeHit(
        hit("deal", {
          state: "won",
          stage: "Closed won",
          amount_minor: 6_400_000,
          currency: "EUR",
          due_on: "2026-10-02",
        }),
        undefined,
        reading,
      ),
    ).toEqual({
      subtitle: "€64,000",
      status: { kind: "done", label: "Won" },
    });
  });

  it("prints no amount the reader may not see", () => {
    const description = describeHit(
      hit("deal", {
        state: "open",
        stage: "Proposal",
        masked_fields: ["amount_minor", "currency"],
      }),
      undefined,
      reading,
    );
    expect(description.subtitle).toBeUndefined();
    expect(description.status?.label).toBe("Proposal");
  });

  it("marks an engaged lead as waiting on the rep, and a new one as quiet", () => {
    expect(
      describeHit(
        hit("lead", { state: "engaged" }),
        "Acme Robotics AG",
        reading,
      ),
    ).toEqual({
      subtitle: "Acme Robotics AG",
      status: { kind: "attention", label: "Engaged", dot: true },
    });
    expect(
      describeHit(hit("lead", { state: "new" }), "Acme Robotics AG", reading)
        .status,
    ).toEqual({ kind: "neutral", label: "New", dot: false });
  });

  it("gives a project its phase and appends its due date to the key", () => {
    expect(
      describeHit(
        hit("project", { state: "delivering", due_on: "2027-01-30" }),
        "ACME-12",
        reading,
      ),
    ).toEqual({
      subtitle: "ACME-12 · due 30 Jan 2027",
      status: { kind: "neutral", label: "Delivering" },
    });
  });

  it("gives a contact its job title and when it was last in touch", () => {
    expect(
      describeHit(
        hit("contact", {
          job_title: "Head of Procurement",
          last_activity_at: "2026-11-14T12:00:00Z",
        }),
        undefined,
        reading,
      ),
    ).toEqual({
      subtitle: "Head of Procurement",
      aside: "Last contact 3 days ago",
    });
  });

  it("keeps the employer a contact was found through over its title", () => {
    expect(
      describeHit(
        hit("contact", { job_title: "Head of Procurement" }),
        "Works at Acme GmbH",
        reading,
      ).subtitle,
    ).toBe("Works at Acme GmbH");
  });

  it("falls back to the plain second line for a hit with no standing", () => {
    expect(describeHit(hit("product"), "KAR-9910", reading)).toEqual({
      subtitle: "KAR-9910",
    });
  });

  describe("an activity hit", () => {
    const task = (
      activity: Partial<NonNullable<SearchResult["activity"]>>,
      extra: Partial<SearchResult> = {},
    ): SearchResult => ({
      ...hit("activity"),
      activity: {
        kind: "task",
        occurred_at: "2026-11-28T12:00:00Z",
        occurred_precision: "day",
        ...activity,
      },
      ...extra,
    });
    const brandt = {
      entity_type: "company",
      id: "00000000-0000-4000-8000-0000000000c1",
      name: "Brandt Automotive GmbH",
    } as const;

    it("names its kind, its day and the record it is on", () => {
      expect(
        describeHit(task({ linked: brandt }), "the snippet", reading),
      ).toEqual({ subtitle: "Task · 28 Nov · Brandt Automotive GmbH" });
    });

    it("drops a missing record and an unknown kind without an empty dot", () => {
      expect(describeHit(task({}), undefined, reading).subtitle).toBe(
        "Task · 28 Nov",
      );
      const unknown = task({
        kind: "fax" as NonNullable<SearchResult["activity"]>["kind"],
        linked: brandt,
      });
      expect(describeHit(unknown, undefined, reading).subtitle).toBe(
        "28 Nov · Brandt Automotive GmbH",
      );
    });

    it("dates a date-only activity by its own date far east of UTC", () => {
      const east = { ...reading, zone: "Pacific/Kiritimati" };
      expect(describeHit(task({}), undefined, east).subtitle).toBe(
        "Task · 28 Nov",
      );
    });

    const due = { due_at: "2026-12-03T22:59:59Z", due_has_time: false };

    it("dates an open task by the day it is due, as History does", () => {
      const open = task({ ...due, is_done: false, linked: brandt });
      expect(describeHit(open, undefined, reading).subtitle).toBe(
        "Task · Due 3 Dec · Brandt Automotive GmbH",
      );
    });

    it("draws a date-only due day as chosen, for a reader further east", () => {
      const chosen = task({
        due_at: "2026-12-03T22:59:59Z",
        due_has_time: false,
        due_intent: {
          wall_clock: "2026-12-03T23:59:59",
          timezone: "Europe/Berlin",
        },
        is_done: false,
      });
      const east = { ...reading, zone: "Asia/Ho_Chi_Minh" };
      expect(describeHit(chosen, undefined, east).subtitle).toBe(
        "Task · Due 3 Dec (Europe/Berlin)",
      );
    });

    it("names the year of a late due day and marks the task late", () => {
      const late = task({
        due_at: "2025-12-03T22:59:59Z",
        due_has_time: false,
        is_done: false,
      });
      expect(describeHit(late, undefined, reading)).toEqual({
        subtitle: "Task · Due 3 Dec 2025",
        status: { kind: "failure", label: "349 days late" },
      });
    });

    it("reads a date-only task with no chosen clock as a task row does", () => {
      const berlinDayEnd = task({
        due_at: "2026-12-03T22:59:59Z",
        due_has_time: false,
        is_done: false,
      });
      expect(
        describeHit(berlinDayEnd, undefined, {
          ...reading,
          zone: "Asia/Ho_Chi_Minh",
          companyZone: "Europe/Berlin",
          now: new Date("2026-12-04T00:30:00Z"),
        }),
      ).toEqual({
        subtitle: "Task · Due 3 Dec",
        status: { kind: "failure", label: "1 day late" },
      });
    });

    // 12:00 UTC is already 18 Nov in Kiritimati and still 17 Nov in Honolulu.
    it("counts a date-only due day on the company's calendar, as a task row does", () => {
      const dueToday = task({
        due_at: "2026-11-18T09:59:59Z",
        due_has_time: false,
        due_intent: {
          wall_clock: "2026-11-17T23:59:59",
          timezone: "Pacific/Honolulu",
        },
        is_done: false,
      });
      const east = { ...reading, zone: "Pacific/Kiritimati" };
      expect(
        describeHit(dueToday, undefined, {
          ...east,
          companyZone: "Pacific/Honolulu",
        }).status,
      ).toBeUndefined();
      expect(
        describeHit(dueToday, undefined, {
          ...east,
          companyZone: "Pacific/Kiritimati",
        }).status,
      ).toEqual({ kind: "failure", label: "1 day late" });
    });

    it("marks a task due earlier today overdue, and one still to come not at all", () => {
      const today = task({
        due_at: "2026-11-17T09:00:00Z",
        due_has_time: true,
        is_done: false,
      });
      expect(describeHit(today, undefined, reading).status).toEqual({
        kind: "failure",
        label: "Overdue",
      });
      expect(
        describeHit(task({ ...due, is_done: false }), undefined, reading)
          .status,
      ).toBeUndefined();
    });

    it("keeps the logged day of a done task and of a task with no due date", () => {
      const done = task({ ...due, is_done: true });
      expect(describeHit(done, undefined, reading).subtitle).toBe(
        "Task · 28 Nov",
      );
      const undated = task({ is_done: false });
      expect(describeHit(undated, undefined, reading).subtitle).toBe(
        "Task · 28 Nov",
      );
    });

    it("keeps the logged day of every other kind", () => {
      const call = task({ kind: "call", ...due, is_done: false });
      expect(describeHit(call, undefined, reading).subtitle).toBe(
        "Call · 28 Nov",
      );
    });

    it("leaves an email to the citation it already carries", () => {
      const mail = task(
        { kind: "email" },
        {
          email_summary: {
            activity_id: "00000000-0000-4000-8000-000000000001",
            occurred_at: "2026-11-28T09:15:00Z",
            occurred_precision: "instant",
            display_status: "team",
            attachment_count: 0,
            move: "needs_reply",
            version: 1,
          },
        },
      );
      expect(describeHit(mail, "the snippet", reading).subtitle).toBe(
        "the snippet",
      );
    });

    it("gives an email with no message row its kind and day", () => {
      expect(
        describeHit(task({ kind: "email" }), "the snippet", reading).subtitle,
      ).toBe("Email · 28 Nov");
    });
  });
});
