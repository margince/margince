// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { type Translator, translate } from "../i18n";
import { itemTitle } from "./worklistcopy";
import type { WORKLIST_KINDS } from "./worklistkinds.gen";
import type { WorklistItem } from "./worklisttypes";
import { detailWords, titleByMargince } from "./worklistvoice";

const t: Translator = (key, params) => translate("en", key, params);
type Kind = keyof typeof WORKLIST_KINDS;

const item = (
  source: Kind,
  over: Partial<WorklistItem> = {},
): WorklistItem => ({
  id: "row-1",
  source,
  category: "tasks",
  level: 2,
  consequence: "none",
  occurred_precision: "instant",
  because: [],
  actions: [],
  ...over,
});

// Whose words each kind's served title and detail are; a fault has no speaker. A new kind fails the
// build here until somebody decides both.
type Words = "margince" | "theirs" | "nobody";
const WHOSE: Readonly<Record<Kind, Readonly<{ title: Words; detail: Words }>>> =
  {
    ai_work_health: { title: "nobody", detail: "nobody" },
    approval: { title: "margince", detail: "margince" },
    automation_run: { title: "nobody", detail: "nobody" },
    awaiting_reply: { title: "margince", detail: "margince" },
    batch: { title: "margince", detail: "margince" },
    booking_health: { title: "nobody", detail: "nobody" },
    bounce: { title: "nobody", detail: "nobody" },
    brief_item: { title: "margince", detail: "margince" },
    capture_health: { title: "nobody", detail: "nobody" },
    contact_case: { title: "margince", detail: "margince" },
    conversation_claim: { title: "margince", detail: "theirs" },
    customer_waiting: { title: "theirs", detail: "margince" },
    deal_at_risk: { title: "margince", detail: "margince" },
    deal_suggestion: { title: "margince", detail: "margince" },
    dedupe_candidate: { title: "margince", detail: "margince" },
    domain_question: { title: "theirs", detail: "margince" },
    dsr: { title: "margince", detail: "margince" },
    failed_approval: { title: "nobody", detail: "nobody" },
    introduction_request: { title: "margince", detail: "theirs" },
    lead_response: { title: "margince", detail: "margince" },
    meeting: { title: "theirs", detail: "margince" },
    meeting_follow_up: { title: "margince", detail: "margince" },
    meeting_outcome: { title: "margince", detail: "margince" },
    notice: { title: "margince", detail: "margince" },
    notice_case: { title: "margince", detail: "margince" },
    recipient_suggestion: { title: "theirs", detail: "margince" },
    relationship_decay: { title: "margince", detail: "margince" },
    tag_suggestion: { title: "margince", detail: "margince" },
    task: { title: "margince", detail: "margince" },
    undelivered: { title: "nobody", detail: "nobody" },
    weekly_commitment: { title: "margince", detail: "margince" },
  };
const kinds = Object.keys(WHOSE) as Kind[];

const saidTitle = (row: WorklistItem) =>
  titleByMargince(row, itemTitle(row, t, "en"));

describe("whose words a worklist row shows", () => {
  it.each(kinds)("knows whose title and detail a %s row has", (kind) => {
    const row = item(kind, { title: "Pricing v2" });
    expect(saidTitle(row)).toBe(WHOSE[kind].title === "margince");
    const field = { margince: "said", theirs: "quote", nobody: "plain" };
    expect(Object.keys(detailWords(row, "The words", t))).toEqual([
      field[WHOSE[kind].detail],
    ]);
  });

  it("leaves a group of failures plain", () => {
    const row = item("batch", {
      batch: { key: "system_incident", count: 3, label: "Mail sync" },
    });
    expect(saidTitle(row)).toBe(false);
  });

  it("says a catalog title where the kind was served none", () => {
    expect(saidTitle(item("meeting"))).toBe(true);
    expect(saidTitle(item("customer_waiting"))).toBe(true);
  });

  it("leaves a record's own name plain, and a line about it in the voice", () => {
    const subject = {
      type: "deal",
      id: "d-1",
      label: "Fleet retrofit",
    } as const;
    expect(saidTitle(item("brief_item", { subject }))).toBe(false);
    expect(
      titleByMargince(
        item("brief_item", { subject, title: "Advance the renewal" }),
        "Advance the renewal",
      ),
    ).toBe(true);
  });

  it("keeps a task in the voice, even one named like its record", () => {
    const subject = {
      type: "deal",
      id: "d-1",
      label: "Fleet retrofit",
    } as const;
    expect(saidTitle(item("task", { subject, title: "Fleet retrofit" }))).toBe(
      true,
    );
  });

  it("quotes a promise's message and leaves a colleague's request unmarked", () => {
    expect(detailWords(item("conversation_claim"), "By Friday.", t)).toEqual({
      quote: "“By Friday.”",
    });
    expect(
      detailWords(item("introduction_request"), "Please introduce me.", t),
    ).toEqual({ quote: "Please introduce me." });
  });
});
