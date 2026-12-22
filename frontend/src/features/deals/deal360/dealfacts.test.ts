// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../../api/schema";
import { UTC_ZONE } from "../../../format/timezone";
import { translate } from "../../../i18n";
import { deal } from "../deals.testkit";
import { dealStatements } from "./dealfacts";
import { valueOrigins } from "./dealfactscard";

type Evidence = components["schemas"]["DealAdviceEvidence"];
type Task = components["schemas"]["DealAdviceTask"];

const AS_OF = "2026-12-12T09:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const words = { t, locale: "en", zone: UTC_ZONE } as const;

const review: Task = {
  task_id: "t1",
  subject: "Review the deal",
  due_at: "2026-12-14T09:00:00Z",
  origin: "margince",
};

function statements(evidence: Evidence | undefined) {
  return dealStatements(evidence, { asOf: AS_OF }, words);
}

describe("the three statements", () => {
  it("keeps a missing meeting, a missing agreed step and the review apart", () => {
    const out = statements({ review });
    expect(out.map((each) => each.key)).toEqual([
      "meeting",
      "agreed",
      "review",
    ]);
    expect(out[0].text).toBe(t("deal.facts.noMeeting"));
    expect(out[1].text).toBe(t("deal.facts.noAgreed"));
    expect(out[2].text).toBe(t("deal.facts.review", { date: "14 Dec" }));
  });

  it("never counts the review as an agreed step", () => {
    const out = statements({ review, next_steps: [] });
    expect(out.find((each) => each.key === "agreed")?.text).toBe(
      t("deal.facts.noAgreed"),
    );
  });

  it("marks an own reminder as not agreed with the buyer", () => {
    const own: Task = {
      task_id: "t2",
      subject: "Call Mai",
      due_at: "2026-12-15T09:00:00Z",
      origin: "own",
    };
    const out = statements({ next_steps: [own] });
    expect(out.find((each) => each.key === "agreed")?.sub).toBe(
      t("deal.facts.ownReminder", { subject: "Call Mai", date: "15 Dec" }),
    );
  });

  it("states the held time and the filed time for a past meeting", () => {
    const out = statements({
      last_held_meeting: {
        activity_id: "m1",
        at: "2026-12-11T10:00:00Z",
        at_precision: "instant",
        filed_at: "2026-12-12T08:00:00Z",
      },
    });
    expect(out[0].sub).toContain("11/12/2026, 10:00");
    expect(out[0].sub).toContain("12/12/2026, 08:00");
  });

  it("draws nothing when the card carries no evidence", () => {
    expect(statements(undefined)).toEqual([]);
  });
});

describe("when a review is overdue", () => {
  const dated = (over: Partial<Task>) =>
    statements({ review: { ...review, ...over } }).find(
      (each) => each.key === "review",
    );

  it("reads a date-only review due today as not overdue after midnight", () => {
    const out = dated({
      due_at: "2026-12-12T00:00:00Z",
      due_has_time: false,
      due_intent: { wall_clock: "2026-12-12T23:59:59", timezone: UTC_ZONE },
    });
    expect(out?.tone).toBe("neutral");
    expect(out?.text).toBe(t("deal.facts.review", { date: "12 Dec" }));
  });

  it("reads a date-only review due yesterday as overdue", () => {
    const out = dated({
      due_at: "2026-12-11T00:00:00Z",
      due_has_time: false,
      due_intent: { wall_clock: "2026-12-11T23:59:59", timezone: UTC_ZONE },
    });
    expect(out?.tone).toBe("warning");
    expect(out?.text).toBe(t("deal.facts.reviewOverdue", { date: "11 Dec" }));
  });

  it("reads a timed review whose hour has passed as overdue", () => {
    const out = dated({ due_at: "2026-12-12T08:00:00Z", due_has_time: true });
    expect(out?.tone).toBe("warning");
  });
});

describe("whose reminder a step is", () => {
  const step = (over: Partial<Task>) =>
    statements({
      next_steps: [
        {
          task_id: "t3",
          subject: "Call Mai",
          due_at: "2026-12-15T09:00:00Z",
          due_has_time: true,
          origin: "own",
          ...over,
        },
      ],
    }).find((each) => each.key === "agreed")?.sub;

  it("calls a step the reader holds their own reminder", () => {
    expect(step({ assigned_to_you: true })).toBe(
      t("deal.facts.ownReminder", { subject: "Call Mai", date: "15 Dec" }),
    );
  });

  it("names the colleague for a step another seat holds", () => {
    expect(step({ assigned_to_you: false, assignee_name: "Jonas" })).toBe(
      t("deal.facts.otherReminder", {
        name: "Jonas",
        subject: "Call Mai",
        date: "15 Dec",
      }),
    );
  });
});

describe("where a value comes from", () => {
  const open = deal({
    status: "open",
    win_probability: 40,
    win_probability_source: "stage",
    expected_close_date: "2026-12-31",
    close_date_provisional: true,
    ai_written_fields: ["amount_minor"],
  });

  it("names the stage default, the provisional close and the unconfirmed amount", () => {
    const out = valueOrigins(open, AS_OF, words);
    expect(out.map((each) => each.key)).toEqual([
      "probability",
      "close",
      "amount",
    ]);
    expect(out[0].sub).toBe(
      t("deal.winProbability.reason.stage", {
        stage: t("deal.winProbability.reason.stageUnnamed"),
      }),
    );
    expect(out[1].sub).toBe(t("deal.value.closeProvisional"));
    expect(out[2].sub).toBe(t("deal.value.amountUnconfirmed"));
  });

  it("does not attribute a manual probability to someone else without a setter", () => {
    const origins = valueOrigins(
      { ...open, win_probability_source: "human" },
      AS_OF,
      words,
    );
    expect(origins[0].sub).toContain(t("deal.winProbability.reason.human"));
    expect(origins[0].sub).not.toMatch(/colleague|you set/i);
  });

  it("names the colleague who set a probability", () => {
    const out = valueOrigins(
      {
        ...open,
        win_probability_source: "human",
        win_probability_set_by_name: "Mai",
      },
      AS_OF,
      words,
    );
    expect(out[0].sub).toContain(
      t("deal.winProbability.reason.colleague", { name: "Mai" }),
    );
  });

  it("says nothing about a closed deal", () => {
    expect(valueOrigins({ ...open, status: "won" }, AS_OF, words)).toEqual([]);
  });
});
