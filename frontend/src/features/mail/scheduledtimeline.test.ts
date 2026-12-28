// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { queueCounts, type ScheduledSend } from "./scheduledqueue";
import {
  readQueue,
  relativeDay,
  relativeWeek,
  timelineGroups,
} from "./scheduledtimeline";

const ZONE = "Europe/Berlin";

function send(
  id: string,
  at: string,
  status: ScheduledSend["status"] = "scheduled",
): ScheduledSend {
  return {
    id,
    status,
    scheduled_at: at,
    scheduled_tz: ZONE,
    subject: id,
    to: ["a@acme.test"],
    version: 1,
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
  };
}

const MONDAY = 1;

describe("timelineGroups by day", () => {
  it("sorts by send time and breaks days on the reader's wall clock, not UTC", () => {
    const days = timelineGroups(
      [
        send("late", "2026-10-21T22:30:00Z"),
        send("early", "2026-10-20T07:00:00Z"),
        send("same-day", "2026-10-20T15:00:00Z"),
      ],
      ZONE,
      "upcoming",
      MONDAY,
    );
    // 22:30Z is 00:30 on the 22nd in Berlin (CEST), so it is the next day's.
    expect(days.map((d) => [d.day, d.sends.map((s) => s.id)])).toEqual([
      ["2026-10-20", ["early", "same-day"]],
      ["2026-10-22", ["late"]],
    ]);
  });

  it("groups History by the week each row closed, latest first", () => {
    const closed = (id: string, at: string): ScheduledSend => ({
      ...send(id, "2026-10-01T09:00:00Z", "sent"),
      sent_at: at,
    });
    const weeks = timelineGroups(
      [
        closed("older", "2026-10-18T09:00:00Z"),
        closed("newest", "2026-10-20T16:00:00Z"),
        closed("morning", "2026-10-20T08:00:00Z"),
      ],
      ZONE,
      "history",
      MONDAY,
    );
    expect(weeks.map((w) => [w.day, w.at, w.sends.map((s) => s.id)])).toEqual([
      ["2026-10-19", "2026-10-20T16:00:00Z", ["newest", "morning"]],
      ["2026-10-12", "2026-10-18T09:00:00Z", ["older"]],
    ]);
  });

  it("returns no days for an empty queue", () => {
    expect(timelineGroups([], ZONE, "upcoming", MONDAY)).toEqual([]);
  });
});

describe("relativeDay", () => {
  const now = new Date("2026-10-20T10:00:00Z");

  it("names yesterday, today and tomorrow and nothing else", () => {
    expect(relativeDay("2026-10-19", now, ZONE)).toBe("yesterday");
    expect(relativeDay("2026-10-20", now, ZONE)).toBe("today");
    expect(relativeDay("2026-10-21", now, ZONE)).toBe("tomorrow");
    expect(relativeDay("2026-10-22", now, ZONE)).toBeNull();
    expect(relativeDay("2026-10-18", now, ZONE)).toBeNull();
  });

  it("rolls over a month end", () => {
    const eve = new Date("2026-10-31T10:00:00Z");
    expect(relativeDay("2026-11-01", eve, ZONE)).toBe("tomorrow");
    expect(
      relativeDay("2026-09-30", new Date("2026-10-01T10:00:00Z"), ZONE),
    ).toBe("yesterday");
  });
});

describe("readQueue", () => {
  const delivery = (
    id: string,
    state: "in_progress" | "sent" | "parked" | "privacy_stopped",
  ): ScheduledSend => ({
    ...send(id, "2026-10-19T09:00:00Z", state === "sent" ? "sent" : "released"),
    delivery_status: state,
    delivery_outcome: state === "parked" ? "the mailbox refused it" : undefined,
  });

  it("keeps privacy stops in history with no retry due", () => {
    const stopped = delivery("private", "privacy_stopped");
    const queue = readQueue([stopped]);
    expect(queue.history).toEqual([stopped]);
    expect(queue.next).toBeFalsy();
  });

  it("cuts the queue into the three tabs and names the message that goes next", () => {
    const queue = readQueue([
      send("later", "2026-10-22T09:00:00Z"),
      send("today", "2026-10-20T15:00:00Z"),
      send("stuck", "2026-10-19T09:00:00Z", "held"),
      delivery("sending", "in_progress"),
      delivery("failed", "parked"),
      send("done", "2026-10-18T09:00:00Z", "sent"),
      send("gone", "2026-10-17T09:00:00Z", "cancelled"),
    ]);
    expect(queue.upcoming.map((s) => s.id)).toEqual([
      "later",
      "today",
      "sending",
    ]);
    expect(queue.attention.map((s) => s.id)).toEqual(["stuck", "failed"]);
    expect(queue.history.map((s) => s.id)).toEqual(["done", "gone"]);
    expect(queue.next?.id).toBe("today");
  });

  it("counts exactly the rows each tab lists", () => {
    const sends = [
      send("a", "2026-10-22T09:00:00Z"),
      delivery("b", "in_progress"),
      delivery("c", "parked"),
      send("d", "2026-10-19T09:00:00Z", "held"),
      send("e", "2026-10-18T09:00:00Z", "sent"),
    ];
    const queue = readQueue(sends);
    expect(queue.counts).toEqual({
      upcoming: queue.upcoming.length,
      attention: queue.attention.length,
      history: queue.history.length,
    });
    expect(queue.counts).toEqual({ upcoming: 2, attention: 2, history: 1 });
    expect(queue.counts).toEqual(queueCounts(sends));
  });

  it("keeps a delivery in progress out of history", () => {
    const queue = readQueue([delivery("sending", "in_progress")]);
    expect(queue.history).toEqual([]);
    expect(queue.upcoming.map((s) => s.id)).toEqual(["sending"]);
  });

  it("orders history by when each row closed, newest first", () => {
    const queue = readQueue([
      {
        ...send("early-slot-sent-last", "2026-10-18T08:00:00Z", "sent"),
        sent_at: "2026-10-18T10:00:00Z",
      },
      {
        ...send("late-slot-sent-first", "2026-10-18T09:00:00Z", "sent"),
        sent_at: "2026-10-18T09:30:00Z",
      },
      {
        ...send("deleted-in-between", "2026-10-25T09:00:00Z", "cancelled"),
        updated_at: "2026-10-18T09:45:00Z",
      },
    ]);
    expect(queue.history.map((s) => s.id)).toEqual([
      "early-slot-sent-last",
      "deleted-in-between",
      "late-slot-sent-first",
    ]);
  });

  it("has no next message when nothing waits", () => {
    expect(readQueue([]).next).toBeUndefined();
  });
});

describe("timelineGroups", () => {
  it("keeps a block per day outside History", () => {
    const sends = [
      send("a", "2026-11-02T09:00:00Z"),
      send("b", "2026-11-03T09:00:00Z"),
    ];
    expect(
      timelineGroups(sends, ZONE, "upcoming", MONDAY).map((d) => d.day),
    ).toEqual(["2026-11-02", "2026-11-03"]);
  });

  const closed = (id: string, at: string): ScheduledSend => ({
    ...send(id, "2026-10-01T09:00:00Z", "sent"),
    sent_at: at,
  });
  const weeks = (sends: ScheduledSend[], zone = ZONE) =>
    timelineGroups(sends, zone, "history", MONDAY).map((w) => [
      w.day,
      w.sends.map((s) => s.id),
    ]);

  it("starts a week on the reader's Monday, latest week first", () => {
    // 22:30Z is Sunday 23:30 in Berlin (CET); 23:30Z is already Monday 00:30.
    expect(
      weeks([
        closed("sunday-night", "2026-11-01T22:30:00Z"),
        closed("monday-early", "2026-11-01T23:30:00Z"),
        closed("monday-noon", "2026-11-02T11:00:00Z"),
      ]),
    ).toEqual([
      ["2026-11-02", ["monday-noon", "monday-early"]],
      ["2026-10-26", ["sunday-night"]],
    ]);
  });

  it("keeps one week across a month and a year change", () => {
    expect(
      weeks([
        closed("sunday-2027", "2027-01-03T10:00:00Z"),
        closed("new-year-eve", "2026-12-31T10:00:00Z"),
        closed("october-friday", "2026-10-02T10:00:00Z"),
        closed("september-wednesday", "2026-09-30T10:00:00Z"),
      ]),
    ).toEqual([
      ["2026-12-28", ["sunday-2027", "new-year-eve"]],
      ["2026-09-28", ["october-friday", "september-wednesday"]],
    ]);
  });

  it("files an instant under the week of the reader's own calendar day", () => {
    // Monday 01:30 in Auckland is Sunday 04:30 in Los Angeles.
    const sent = [closed("instant", "2026-11-08T12:30:00Z")];
    expect(weeks(sent, "Pacific/Auckland")).toEqual([
      ["2026-11-09", ["instant"]],
    ]);
    expect(weeks(sent, "America/Los_Angeles")).toEqual([
      ["2026-11-02", ["instant"]],
    ]);
  });
});

describe("timelineGroups by week", () => {
  it("opens the week on the locale's first day", () => {
    const thursday = [
      {
        ...send("thursday", "2026-12-01T09:00:00Z", "sent"),
        sent_at: "2026-12-17T09:00:00Z",
      },
    ];
    const monday = [
      {
        ...send("monday", "2026-12-01T09:00:00Z", "sent"),
        sent_at: "2026-12-14T09:00:00Z",
      },
    ];
    const opening = (sends: ScheduledSend[], firstDay: 0 | 1) =>
      timelineGroups(sends, ZONE, "history", firstDay)[0]?.day;
    expect(opening(thursday, MONDAY)).toBe("2026-12-14");
    expect(opening(monday, MONDAY)).toBe("2026-12-14");
    expect(opening(thursday, 0)).toBe("2026-12-13");
  });
});

describe("relativeWeek", () => {
  it("names this week and the one before by their Mondays", () => {
    const thursday = new Date("2026-12-17T10:00:00Z");
    expect(relativeWeek("2026-12-14", thursday, ZONE, MONDAY)).toBe("this");
    expect(relativeWeek("2026-12-07", thursday, ZONE, MONDAY)).toBe("last");
    expect(relativeWeek("2026-11-30", thursday, ZONE, MONDAY)).toBeNull();
  });

  it("reads the week on the reader's calendar across a year change", () => {
    // Saturday 2 January 2027 in Berlin: the week opened on Monday 28 December.
    const saturday = new Date("2027-01-02T09:00:00Z");
    expect(relativeWeek("2026-12-28", saturday, ZONE, MONDAY)).toBe("this");
    expect(relativeWeek("2026-12-21", saturday, ZONE, MONDAY)).toBe("last");
    // Sunday 23:30 in Berlin is already Monday 4 January in Auckland.
    const sundayNight = new Date("2027-01-03T22:30:00Z");
    expect(relativeWeek("2026-12-28", sundayNight, ZONE, MONDAY)).toBe("this");
    expect(
      relativeWeek("2027-01-04", sundayNight, "Pacific/Auckland", MONDAY),
    ).toBe("this");
  });
});
