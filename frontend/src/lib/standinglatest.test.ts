// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { UTC_ZONE } from "../format/timezone";
import { en } from "../i18n/en";
import {
  heardRows,
  latestEvidence,
  latestWord,
  rowEvidence,
  saidEvidence,
} from "./standinglatest";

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

const margincesNote = row({
  id: "note",
  kind: "note",
  occurred_at: "2026-08-09T11:32:00Z",
  automatic_kind: "product",
  body: "Win probability set to 40%: the customer wants smaller components.",
});

const theirMail = row({
  id: "mail",
  kind: "email",
  occurred_at: "2026-08-05T10:00:00Z",
  direction: "inbound",
  body: "Full text with the quoted thread under it",
  email_summary: {
    counterparty: "Dana Reyes",
    direction: "inbound",
    preview: "We would like to start with parts 1 and 2a.",
  } as Activity["email_summary"],
});

describe("a note whose change was overruled", () => {
  const overruled = { ...margincesNote, change_overruled: true };

  it("is skipped, so the card quotes the next newest thing said", () => {
    expect(latestWord([theirMail, overruled], words)).toMatchObject({
      id: "mail",
      byMargince: false,
    });
  });

  it("leaves the card with no quote when nothing else is said", () => {
    expect(latestWord([overruled], words)).toBeUndefined();
  });

  it("still quotes a note whose change stands", () => {
    expect(
      latestWord(
        [theirMail, { ...margincesNote, change_overruled: false }],
        words,
      ),
    ).toMatchObject({ id: "note" });
  });

  it("is no evidence when a card's advice names it", () => {
    expect(rowEvidence(overruled, words)).toBeUndefined();
    expect(rowEvidence(margincesNote, words)).toBeDefined();
  });

  it("is skipped by the contact and company card's quote", () => {
    const quoted = saidEvidence(
      [theirMail, overruled],
      { as_of: words.asOf, last_inbound_at: "2026-08-05T10:00:00Z" },
      words,
    );
    expect(quoted?.activityId).toBe("mail");
  });
});

describe("who wrote the newest word", () => {
  const filed = (generated_parts: ("subject" | "body")[]) =>
    latestWord(
      [
        {
          ...margincesNote,
          system_display: { locale: "en", generated_parts },
        },
      ],
      words,
    )?.writtenBy;

  it("is the model only where the server lists the body as generated", () => {
    expect(filed(["body"])).toBe("model");
    expect(filed(["subject"])).toBe("deterministic");
  });

  it("is unnamed on a row the server says nothing about", () => {
    expect(latestWord([margincesNote], words)?.writtenBy).toBeUndefined();
  });
});

describe("latestWord", () => {
  it("says the reason Margince gave for its newest change, marked as Margince's", () => {
    expect(latestWord([theirMail, margincesNote], words)).toMatchObject({
      byMargince: true,
      kind: "Note",
      when: "9 Aug",
      text: "Win probability set to 40%: the customer wants smaller components.",
    });
  });

  it("quotes a message by its own line and names who wrote it", () => {
    expect(latestWord([theirMail], words)).toMatchObject({
      byMargince: false,
      kind: "Email",
      detail: "From Dana Reyes",
      text: "We would like to start with parts 1 and 2a.",
    });
  });

  it("names the colleague who wrote a note", () => {
    const note = row({
      id: "n",
      kind: "note",
      occurred_at: "2026-08-10T10:00:00Z",
      body: "Budget signed off.",
      created_by: {
        actor_type: "human",
        actor_id: "u1",
        actor_name: "Uwe Morcinietz",
      },
    });
    expect(latestWord([note], words)?.detail).toBe("Uwe Morcinietz");
  });

  it("passes over rows that say nothing a reader may see", () => {
    const silent = [
      row({
        id: "task",
        kind: "task",
        occurred_at: "2026-08-12T10:00:00Z",
        subject: "Call back",
      }),
      row({
        id: "held-back",
        kind: "note",
        occurred_at: "2026-08-12T10:00:00Z",
        body: "x",
        content_state: "withheld",
      }),
      row({
        id: "noise",
        kind: "email",
        occurred_at: "2026-08-12T10:00:00Z",
        body: "x",
        capture_label: "other",
      }),
      row({
        id: "bulk",
        kind: "email",
        occurred_at: "2026-08-12T10:00:00Z",
        body: "x",
        automatic_kind: "bulk",
      }),
      row({
        id: "booked",
        kind: "meeting",
        occurred_at: "2026-08-12T10:00:00Z",
        body: "Agenda",
        meeting_status: "booked",
      }),
      row({
        id: "ahead",
        kind: "note",
        occurred_at: "2026-08-20T10:00:00Z",
        body: "Not yet said",
      }),
      row({
        id: "empty",
        kind: "note",
        occurred_at: "2026-08-12T10:00:00Z",
        body: "  ",
      }),
    ];
    expect(latestWord([...silent, theirMail], words)?.text).toBe(
      "We would like to start with parts 1 and 2a.",
    );
    expect(latestWord(silent, words)).toBeUndefined();
  });

  it("is nothing on a page with no timeline", () => {
    expect(latestWord(undefined, words)).toBeUndefined();
  });

  it("reads a note as the words it renders, not its markdown", () => {
    const quoted = row({
      id: "form",
      kind: "note",
      occurred_at: "2026-08-10T08:00:00Z",
      body: "> Hello, we need **ten** seats.\n> Call me back.",
    });
    expect(latestWord([quoted], words)?.text).toBe(
      "Hello, we need ten seats.\nCall me back.",
    );
  });

  it("keeps a transcript as it was spoken", () => {
    const transcript = row({
      id: "call",
      kind: "call",
      occurred_at: "2026-08-10T08:00:00Z",
      source_system: "transcript",
      body: "> said as it was",
    });
    expect(latestWord([transcript], words)?.text).toBe("> said as it was");
  });
});

describe("heardRows", () => {
  const unattributed = row({
    id: "chat",
    kind: "message",
    occurred_at: "2026-08-12T10:00:00Z",
    direction: "inbound",
    body: "Can you quote for 40 vans?",
  });

  it("leaves out a message from them later than the served last-from-them", () => {
    expect(
      heardRows(
        [theirMail, unattributed, margincesNote],
        theirMail.occurred_at,
      ),
    ).toEqual([theirMail, margincesNote]);
  });

  it("keeps every row of ours, and none of theirs when none was counted", () => {
    expect(heardRows([theirMail, margincesNote], null)).toEqual([
      margincesNote,
    ]);
  });
});

describe("latestEvidence", () => {
  it("heads the quote with what said it and when", () => {
    expect(latestEvidence(latestWord([theirMail], words))).toEqual({
      head: "Email · From Dana Reyes · 5 Aug",
      quote: "We would like to start with parts 1 and 2a.",
      byMargince: false,
      activityId: "mail",
      onOpen: undefined,
    });
  });

  it("has no evidence when nothing was said", () => {
    expect(latestEvidence(undefined)).toBeUndefined();
  });
});
