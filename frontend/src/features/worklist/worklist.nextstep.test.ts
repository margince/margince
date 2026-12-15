// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { Locale, Translator } from "../../i18n";
import { translate } from "../../i18n";
import { row } from "./worklist.fixtures";
import { askKey, askSentence } from "./worklistask";
import { happenedLines, todoLine } from "./worklisthappened";

const t: Translator = (key, params) => translate("en", key, params);
const clock = {
  locale: "en" as Locale,
  zone: "UTC",
  recordZone: "UTC",
  now: new Date("2026-11-10T12:00:00Z"),
};
const READ_ONLY = [{ kind: "read_only" }] as never;

describe("a meeting without a recorded outcome", () => {
  const dated = row({
    source: "meeting_outcome",
    occurred_at: "2026-11-07T12:00:00Z",
  });

  it("says the missing outcome beside the date, named or not", () => {
    expect(happenedLines(dated, t, clock).lines).toEqual([
      "7 Nov · No outcome recorded",
    ]);
    expect(
      happenedLines(
        { ...dated, contact: { id: "c1", label: "Sonya Beck" } },
        t,
        clock,
      ).lines,
    ).toEqual(["Sonya Beck · 7 Nov · No outcome recorded"]);
  });

  it("keeps only the calendar route once the controls answer the rest", () => {
    expect(todoLine(dated, t, true)).toBe(
      "You can also cancel from the calendar invitation.",
    );
  });

  it("asks for the outcome and names the route when no date was told", () => {
    const undated = row({ source: "meeting_outcome" });
    expect(askSentence(undated, t)).toBe(
      "Record the outcome or mark the meeting as not held. You can also cancel from the calendar invitation.",
    );
  });

  it("never offers the calendar route to an attendee who cannot edit", () => {
    const attendee = { ...dated, because: READ_ONLY };
    expect(askKey(attendee)).toBe("worklist.ask.meeting_outcome.read_only");
    expect(todoLine(attendee, t, true)).toBe(
      "Only the organizer can log the outcome.",
    );
  });
});

describe("a stock ask that yields to what the row already says", () => {
  it.each(["contact_case", "notice_case"] as const)(
    "drops the %s ask when the untitled row names the duty",
    (source) => {
      expect(askKey(row({ source }))).toBeNull();
      expect(askKey(row({ source, title: "Anna Meier" }))).not.toBeNull();
    },
  );

  it("drops the domain ask once a coded reason is present", () => {
    const bare = row({ source: "domain_question" });
    expect(askKey(bare)).toBe("worklist.ask.domain_question");
    expect(
      askKey({ ...bare, domain_reason_code: "vendor" } as never),
    ).toBeNull();
  });

  it("asks a reader who can add recipients, and nobody else", () => {
    const bare = row({ source: "recipient_suggestion" });
    expect(askSentence(bare, t)).toBe("Add anyone to Contacts?");
    expect(askKey({ ...bare, because: READ_ONLY })).toBeNull();
    expect(askKey({ ...bare, detail: "Two people on the thread" })).toBeNull();
  });
});
