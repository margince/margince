// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { UTC_ZONE } from "../format/timezone";
import { en } from "../i18n/en";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { activityMarks, nextBookedMeeting } from "./standingmarks";

type Activity = components["schemas"]["Activity"];

const t = (key: keyof typeof en, params?: Record<string, string>): string =>
  Object.entries(params ?? {}).reduce<string>(
    (text, [name, value]) => text.replace(`{${name}}`, value),
    en[key],
  );

const row = (
  over: Partial<Activity> & Pick<Activity, "id" | "kind" | "occurred_at">,
): Activity => ({ is_done: false, ...over }) as Activity;

const words = {
  t,
  locale: "en",
  zone: UTC_ZONE,
  record: UTC_ZONE,
  asOf: "2026-08-13T09:00:00Z",
} as const;

describe("activityMarks", () => {
  it("names the way a message went and with whom, from the row alone", () => {
    const [mark] = activityMarks(
      [
        row({
          id: "a",
          kind: "email",
          occurred_at: "2026-08-01T10:00:00Z",
          subject: "Scope question",
          direction: "inbound",
          email_summary: {
            counterparty: "Dana Reyes",
            direction: "inbound",
          } as Activity["email_summary"],
        }),
      ],
      words,
    );

    expect(mark).toMatchObject({
      key: "a",
      kind: "email",
      side: "theirs",
      what: "Email",
      title: "Scope question",
      detail: "From Dana Reyes",
      when: "1 Aug",
    });
  });

  it("names the recorded author of a list row that carries no counterparty", () => {
    const [mark] = activityMarks(
      [
        row({
          id: "a",
          kind: "email",
          occurred_at: "2026-08-01T10:00:00Z",
          direction: "inbound",
          voice: {
            author: {
              kind: "contact_record",
              display_name: "Pia Sender",
              is_reader: false,
            },
            contact_role: "cc",
          },
        }),
      ],
      words,
    );

    expect(mark?.detail).toBe("From Pia Sender");
  });

  it("says only the kind for a row whose text is withheld, and invents no name", () => {
    const [mark] = activityMarks(
      [
        row({
          id: "w",
          kind: "call",
          occurred_at: "2026-08-01T10:00:00Z",
          subject: null,
        }),
      ],
      words,
    );

    expect(mark?.title).toBe("Call");
    expect(mark?.detail).toBeUndefined();
  });

  it("leaves out tasks, meetings not held, archived rows and anything after the read", () => {
    const marks = activityMarks(
      [
        row({ id: "t", kind: "task", occurred_at: "2026-08-01T10:00:00Z" }),
        row({
          id: "b",
          kind: "meeting",
          meeting_status: "booked",
          occurred_at: "2026-08-01T10:00:00Z",
        }),
        row({
          id: "c",
          kind: "meeting",
          meeting_status: "canceled",
          occurred_at: "2026-08-01T10:00:00Z",
        }),
        row({
          id: "x",
          kind: "note",
          archived_at: "2026-08-02T10:00:00Z",
          occurred_at: "2026-08-01T10:00:00Z",
        }),
        row({ id: "f", kind: "email", occurred_at: "2026-09-01T10:00:00Z" }),
        row({
          id: "ok",
          kind: "meeting",
          meeting_status: "held",
          occurred_at: "2026-08-01T10:00:00Z",
        }),
      ],
      words,
    );

    expect(marks.map((mark) => mark.key)).toEqual(["ok"]);
  });

  it("draws the side that wrote a message, not the way its copy travelled", () => {
    const colleagueCopy = row({
      id: "copy",
      kind: "email",
      occurred_at: "2026-08-02T10:00:00Z",
      direction: "inbound",
      voice: {
        author: {
          kind: "colleague",
          display_name: "Alex Seller",
          is_reader: false,
        },
        contact_role: "cc",
      },
    });
    const contactReply = row({
      id: "reply",
      kind: "email",
      occurred_at: "2026-08-03T10:00:00Z",
      direction: "outbound",
      voice: {
        author: {
          kind: "contact_record",
          display_name: "Casey Example",
          is_reader: false,
        },
        contact_role: "author",
      },
    });
    const [copy, reply] = activityMarks([colleagueCopy, contactReply], words);

    expect(copy).toMatchObject({ side: "ours", detail: "Sent" });
    expect(reply).toMatchObject({
      side: "theirs",
      detail: "From Casey Example",
    });
  });
});

describe("an activity kind this build does not know", () => {
  it("is named with the neutral label rather than a blank", () => {
    const [mark] = activityMarks(
      [
        row({
          id: "u",
          kind: "a_kind_from_a_later_release" as Activity["kind"],
          occurred_at: "2026-08-01T10:00:00Z",
        }),
      ],
      words,
    );
    expect(mark?.what).toBe(en["common.unknownValue"]);
    expect(mark?.title).toBe(en["common.unknownValue"]);
  });
});

describe("nextBookedMeeting", () => {
  it("takes the soonest booked meeting ahead, never one held or called off", () => {
    const rows = [
      row({
        id: "late",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-20T09:00:00Z",
      }),
      row({
        id: "soon",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-15T09:00:00Z",
      }),
      row({
        id: "gone",
        kind: "meeting",
        meeting_status: "canceled",
        occurred_at: "2026-08-14T09:00:00Z",
      }),
      row({
        id: "past",
        kind: "meeting",
        meeting_status: "booked",
        occurred_at: "2026-08-10T09:00:00Z",
      }),
    ];
    expect(nextBookedMeeting(rows, words.asOf, words.record)?.id).toBe("soon");
  });

  it("counts a future meeting with a null or missing status as booked", () => {
    const at = "2026-08-15T09:00:00Z";
    const withNull = row({
      id: "n",
      kind: "meeting",
      meeting_status: null,
      occurred_at: at,
    });
    const missing = row({ id: "m", kind: "meeting", occurred_at: at });
    expect(nextBookedMeeting([withNull], words.asOf, words.record)?.id).toBe(
      "n",
    );
    expect(nextBookedMeeting([missing], words.asOf, words.record)?.id).toBe(
      "m",
    );
  });

  it("drops a past meeting and one that was held or called off, status or not", () => {
    const rows = [
      row({ id: "p", kind: "meeting", occurred_at: "2026-08-10T09:00:00Z" }),
      row({
        id: "h",
        kind: "meeting",
        meeting_status: "held",
        occurred_at: "2026-08-15T09:00:00Z",
      }),
      row({
        id: "r",
        kind: "meeting",
        meeting_status: "rescheduled",
        occurred_at: "2026-08-15T09:00:00Z",
      }),
    ];
    expect(nextBookedMeeting(rows, words.asOf, words.record)).toBeUndefined();
  });
});

describe("nextBookedMeeting, as the server reads a next meeting", () => {
  const ahead = "2026-08-15T09:00:00Z";
  const pick = (
    rows: Activity[],
    asOf: string = words.asOf,
    zone: string = UTC_ZONE,
  ) => nextBookedMeeting(rows, asOf, zone)?.id;

  it.each(["held", "canceled", "no_show", "rescheduled"] as const)(
    "never names a future meeting whose status is %s",
    (meeting_status) => {
      const rows = [
        row({ id: "x", kind: "meeting", meeting_status, occurred_at: ahead }),
      ];
      expect(pick(rows)).toBeUndefined();
    },
  );

  it("never names an archived meeting", () => {
    const rows = [
      row({
        id: "x",
        kind: "meeting",
        occurred_at: ahead,
        archived_at: "2026-08-01T09:00:00Z",
      }),
    ];
    expect(pick(rows)).toBeUndefined();
  });

  it("never names a meeting withheld from this reader", () => {
    const rows = [
      row({
        id: "x",
        kind: "meeting",
        occurred_at: ahead,
        content_state: "withheld",
      }),
    ];
    expect(pick(rows)).toBeUndefined();
  });

  it("reads a date-only meeting's day in the installation zone", () => {
    const rows = [
      row({
        id: "today",
        kind: "meeting",
        occurred_at: "2026-06-04T12:00:00Z",
        occurred_precision: "day",
      }),
    ];
    const lateEvening = "2026-06-04T22:30:00Z";
    expect(pick(rows, lateEvening, UTC_ZONE)).toBe("today");
    expect(pick(rows, lateEvening, FIXTURE_TIMEZONE)).toBeUndefined();
  });

  it("orders a date-only meeting by the start of its day, before a timed one", () => {
    const rows = [
      row({
        id: "timed",
        kind: "meeting",
        occurred_at: "2026-08-15T09:00:00Z",
      }),
      row({
        id: "dayonly",
        kind: "meeting",
        occurred_at: "2026-08-15T12:00:00Z",
        occurred_precision: "day",
      }),
    ];
    expect(pick(rows)).toBe("dayonly");
  });

  it("breaks a tie on the same start by id", () => {
    const rows = ["b", "a"].map((id) =>
      row({ id, kind: "meeting", occurred_at: ahead }),
    );
    expect(pick(rows)).toBe("a");
  });
});
