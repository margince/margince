// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { Locale, Translator } from "../../i18n";
import { translate } from "../../i18n";
import { consequenceLine } from "./worklist.consequence";
import { row } from "./worklist.fixtures";
import { cardLine, happenedLines, todoLine } from "./worklisthappened";

const t: Translator = (key, params) => translate("en", key, params);

// A fixed zone, so each fact falls on the same day on every runner. The
// reader's now is in the same year.
const clock = {
  locale: "en" as Locale,
  zone: "UTC",
  recordZone: "UTC",
  now: new Date("2026-11-10T12:00:00Z"),
};

const SONYA = {
  id: "0198c4f1-2b6a-7c3d-9e0f-00000000501a",
  label: "Sonya Beck",
};

describe("what happened behind a row", () => {
  it("names who wrote and when on a waiting message", () => {
    const told = happenedLines(
      row({
        source: "customer_waiting",
        occurred_at: "2026-11-07T12:00:00Z",
        contact: SONYA,
      }),
      t,
      clock,
    );
    expect(told.told).toBe(true);
    expect(told.lines).toEqual([
      "Sonya Beck wrote on 7 Nov, and nobody has answered yet.",
    ]);
  });

  it("says the event without a name when the row has none", () => {
    expect(
      happenedLines(
        row({ source: "bounce", occurred_at: "2026-11-07T12:00:00Z" }),
        t,
        clock,
      ).lines,
    ).toEqual(["An email bounced on 7 Nov."]);
  });

  it("leaves out an event whose moment is missing", () => {
    const told = happenedLines(
      row({ source: "customer_waiting", contact: SONYA }),
      t,
      clock,
    );
    expect(told).toEqual({ lines: [], told: false });
  });

  it("tells an open task's due day and that it is late", () => {
    expect(
      happenedLines(
        row({ due_at: "2026-11-09T12:00:00Z", overdue: true }),
        t,
        clock,
      ).lines,
    ).toEqual(["It was due on 9 Nov and is still open."]);
  });

  it("names a stopped automation by the condition it reports", () => {
    expect(
      happenedLines(
        row({
          source: "automation_run",
          occurred_at: "2026-11-09T12:00:00Z",
          cause_label: "Welcome sequence",
        }),
        t,
        clock,
      ).lines,
    ).toEqual(["The automation Welcome sequence stopped on 9 Nov."]);
  });

  it("tells a stalled AI task from a failed one, dated by when it was queued or started", () => {
    const run = (kind: string) =>
      happenedLines(
        row({
          source: "ai_work_health",
          kind,
          occurred_at: "2026-11-09T12:00:00Z",
          cause_label: "Website triage",
        }),
        t,
        clock,
      ).lines;
    expect(run("failed")).toEqual([
      "The AI task Website triage failed on 9 Nov.",
    ]);
    expect(run("stalled")).toEqual([
      "The AI task Website triage has not finished since 9 Nov.",
    ]);
  });

  it("tells a silent connection from one that stopped syncing, mail from calendar", () => {
    const capture = (kind: string, medium: "mailbox" | "calendar") =>
      happenedLines(
        row({
          source: "capture_health",
          kind,
          occurred_at: "2026-11-09T12:00:00Z",
          cause_label: "anna@example.com",
          connection: { provider: "gmail", medium },
        }),
        t,
        clock,
      ).lines;
    expect(capture("capture_silent", "mailbox")).toEqual([
      "The mailbox anna@example.com has captured no mail since 9 Nov.",
    ]);
    expect(capture("sync_failing", "mailbox")).toEqual([
      "The mailbox anna@example.com has not synced since 9 Nov.",
    ]);
    expect(capture("sync_failing", "calendar")).toEqual([
      "The calendar anna@example.com has not synced since 9 Nov.",
    ]);
    expect(capture("backfill_failed", "mailbox")).toEqual([
      "The mail history import for anna@example.com failed on 9 Nov.",
    ]);
    expect(capture("capture_silent", "calendar")).toEqual([
      "The calendar anna@example.com has captured no meetings since 9 Nov.",
    ]);
  });

  it("adds the last contact each way, and none a reader cannot open", () => {
    const lines = happenedLines(
      row({
        source: "relationship_decay",
        occurred_at: "2026-09-01T12:00:00Z",
        contact: {
          ...SONYA,
          touch: {
            last_inbound_at: "2026-09-01T12:00:00Z",
            last_outbound_at: null,
          },
        },
      }),
      t,
      clock,
    ).lines;
    expect(lines).toEqual([
      "The last recorded contact with Sonya Beck was on 1 Sept.",
      "Last contact from Sonya Beck: 1 Sept.",
      "Last contact to Sonya Beck: none you can open.",
    ]);
  });

  it("gives a deal's own figures under its name", () => {
    const lines = happenedLines(
      row({
        source: "deal_at_risk",
        subject: { type: "deal", id: SONYA.id, label: "Depot rollout" },
        deal: { amount_minor: 5_800_000, currency: "EUR" },
      }),
      t,
      clock,
    ).lines;
    expect(lines).toEqual(["Depot rollout: €58,000.00."]);
  });
});

describe("the reason a row's maker wrote down", () => {
  const why = {
    text: "Anna Weber wrote that the rollout moves to March. Review the close date.",
  };

  it("leads the card and its details, before the due day", () => {
    const task = row({ due_at: "2026-11-16T12:00:00Z", why });
    expect(cardLine(task, t, clock)).toBe(why.text);
    expect(happenedLines(task, t, clock)).toEqual({
      lines: [why.text, "It is due on 16 Nov."],
      told: true,
    });
  });

  it("is not said twice where the task's own panel already reads it", () => {
    const task = row({ due_at: "2026-11-16T12:00:00Z", why });
    expect(happenedLines(task, t, clock, true)).toEqual({
      lines: ["It is due on 16 Nov."],
      told: true,
    });
  });

  it("leaves a row without one to its own event", () => {
    const task = row({ due_at: "2026-11-16T12:00:00Z" });
    expect(cardLine(task, t, clock)).toBe("It is due on 16 Nov.");
  });
});

describe("what waiting costs", () => {
  it("keeps the legal deadline and nothing else", () => {
    expect(
      consequenceLine(row({ consequence: "legal_deadline_missed" }), t),
    ).toBe("Legal deadline at risk");
  });

  it.each([
    "buyer_waits",
    "promise_breaks",
    "deal_drifts",
    "deal_slips_past_close",
    "meeting_unprepared",
    "task_slips",
    "work_blocked",
    "customer_never_received",
    "you_believe_it_happened",
    "mailbox_blind",
    "data_drifts",
    "none",
    "a_newer_consequence",
  ])("says nothing for %s", (consequence) => {
    expect(
      consequenceLine(
        Object.assign(row({ contact: SONYA }), { consequence }),
        t,
      ),
    ).toBeNull();
  });
});

describe("what a told row asks", () => {
  it("drops an ask that only repeats a told event", () => {
    expect(
      todoLine(row({ source: "customer_waiting", contact: SONYA }), t, true),
    ).toBeNull();
    expect(
      todoLine(
        row({
          source: "deal_at_risk",
          contact: SONYA,
          subject: { type: "deal", id: SONYA.id, label: "Depot rollout" },
        }),
        t,
        true,
      ),
    ).toBeNull();
  });

  it.each(["mailbox", "calendar"] as const)(
    "leaves a %s connection's status to its event, and asks when untold",
    (medium) => {
      const capture = row({
        source: "capture_health",
        kind: "sync_failing",
        cause_label: "anna@example.com",
        connection: { provider: "gcal", medium },
      });
      expect(todoLine(capture, t, true)).toBeNull();
      expect(todoLine(capture, t, false)).toBe(
        translate(
          "en",
          medium === "calendar"
            ? "worklist.ask.capture_health.calendar"
            : "worklist.ask.capture_health",
        ),
      );
    },
  );

  it("keeps the recovery step of a failed history import", () => {
    const backfill = row({
      source: "capture_health",
      kind: "backfill_failed",
      cause_label: "anna@example.com",
      connection: { provider: "gmail", medium: "mailbox" },
    });
    expect(todoLine(backfill, t, true)).toBe(
      "Resume or restart the mailbox history import for anna@example.com in Settings.",
    );
    expect(todoLine({ ...backfill, cause_label: undefined }, t, true)).toBe(
      "Resume or restart the mailbox history import in Settings.",
    );
    expect(todoLine(backfill, t, false)).toBe(
      "The mail history import for anna@example.com failed. Resume or restart the mailbox history import for anna@example.com in Settings.",
    );
    expect(todoLine({ ...backfill, cause_label: undefined }, t, false)).toBe(
      "A mail history import failed. Resume or restart the mailbox history import in Settings.",
    );
  });

  it("keeps one address check per bounce, named or not, told or not", () => {
    const bounce = row({ source: "bounce", contact: SONYA });
    expect(todoLine(bounce, t, true)).toBe(
      "Check the address for Sonya Beck before resending.",
    );
    expect(todoLine(bounce, t, false)).toBe(
      "Email bounced. Check the address for Sonya Beck before resending.",
    );
    expect(todoLine(row({ source: "bounce" }), t, true)).toBe(
      "Check the address before resending.",
    );
    expect(todoLine(row({ source: "bounce" }), t, false)).toBe(
      "Email bounced. Check the address before resending.",
    );
  });

  it("keeps the provider check of a failed AI run", () => {
    expect(todoLine(row({ source: "ai_work_health" }), t, true)).toBe(
      "Check the AI provider in Settings.",
    );
  });

  it("says nothing for a failed send whose event is told, and names it when untold", () => {
    const unsent = row({ source: "undelivered", contact: SONYA });
    expect(todoLine(unsent, t, true)).toBeNull();
    expect(todoLine(unsent, t, false)).toBe(
      translate("en", "worklist.ask.undelivered"),
    );
  });

  it("says nothing for a source with no stock ask", () => {
    expect(todoLine(row({ source: "task" }), t, false)).toBeNull();
    expect(todoLine(row({ source: "meeting" }), t, true)).toBeNull();
  });

  it("keeps the whole ask of an invitation, a changed meeting and an unchecked reminder", () => {
    expect(
      todoLine(
        Object.assign(row({ source: "customer_waiting" }), {
          email_summary: { calendar_invitation: true },
        }),
        t,
        true,
      ),
    ).toBe(translate("en", "worklist.ask.invitation"));
    expect(
      todoLine(
        Object.assign(row({ source: "meeting" }), {
          email_summary: { calendar_change: { kind: "canceled" } },
        }),
        t,
        true,
      ),
    ).toBe("Meeting canceled");
    expect(
      todoLine(
        row({ source: "task", request_check: { state: "text_not_checked" } }),
        t,
        false,
      ),
    ).toBe(translate("en", "worklist.ask.task_unchecked"));
  });

  it("keeps the whole ask for a source with no shorter one", () => {
    expect(todoLine(row({ source: "dedupe_candidate" }), t, true)).toBe(
      translate("en", "worklist.ask.dedupe_candidate"),
    );
  });
});

describe("a card's line", () => {
  it("says the event, which the title and buttons act on", () => {
    expect(
      cardLine(
        row({
          source: "customer_waiting",
          occurred_at: "2026-11-07T12:00:00Z",
          contact: SONYA,
        }),
        t,
        clock,
      ),
    ).toBe("Sonya Beck wrote on 7 Nov, and nobody has answered yet.");
  });

  it("adds the last contact each way on a task", () => {
    expect(
      cardLine(
        row({
          due_at: "2026-11-09T12:00:00Z",
          overdue: true,
          contact: {
            ...SONYA,
            touch: {
              last_inbound_at: "2026-11-08T12:00:00Z",
              last_outbound_at: null,
            },
          },
        }),
        t,
        clock,
      ),
    ).toBe(
      "It was due on 9 Nov and is still open. Last contact from Sonya Beck: 8 Nov. Last contact to Sonya Beck: none you can open.",
    );
  });

  it("is absent for a row with no event of its own", () => {
    expect(cardLine(row({ source: "dedupe_candidate" }), t, clock)).toBeNull();
  });
});
