// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { translate } from "../../i18n";
import {
  firstTouchWait,
  leadFocusMove,
  leadFocusSignals,
  leadFocusStatus,
} from "./leadfocusmap";
import { lead } from "./leads.testkit";
import type { ReadingContext } from "./leadstandingparts";

type Lead = components["schemas"]["Lead"];

// The lead's Focus card says what the record shows: how long a lead has
// waited and what engaged it. It never states the rule behind a status.

const AS_OF = "2026-06-06T15:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const ctx: ReadingContext = {
  t,
  locale: "en",
  zone: UTC_ZONE,
  record: UTC_ZONE,
  asOf: AS_OF,
};

function newLead(over: Partial<Lead> = {}): Lead {
  return { ...lead, status: "new", ...over };
}

describe("a lead's status line", () => {
  it("leads with the wait for the first touch, not the status word", () => {
    const focus = leadFocusStatus(newLead(), ctx, []);
    expect(focus.status.word).toBe("No first touch");
    expect(focus.status.driver).toBe("Added 5 days ago");
    expect(focus.status.tone).toBe("warning");
    expect(focus.driving).toBe("speed");
  });

  it("says when a response target is overdue", () => {
    const focus = leadFocusStatus(
      newLead({
        sla_deadline_at: "2026-06-03T09:00:00Z",
        sla_state: "breached",
      }),
      ctx,
      [],
    );
    expect(focus.status.driver).toBe("Was due 3 Jun");
    expect(focus.status.tone).toBe("danger");
  });

  it("reads a lead added today as no wait yet", () => {
    const wait = firstTouchWait(newLead({ created_at: AS_OF }), ctx);
    expect(wait).toEqual({ days: 0, words: "Added today", tone: "neutral" });
  });

  it("never states the Engaged rule as a fact without a reply or meeting", () => {
    const focus = leadFocusStatus(
      newLead({ status: "engaged", first_response_at: null }),
      ctx,
      [],
    );
    expect(focus.status.word).toBe(t("lead.focus.unconfirmed"));
    expect(focus.status.driver).toBe(t("lead.focus.engagedUnbacked"));
    expect(focus.status.tone).toBe("neutral");
  });

  it("names the reply that engaged the lead", () => {
    const focus = leadFocusStatus(
      newLead({
        status: "engaged",
        qualification_evidence: {
          trigger: "inbound_reply",
          occurred_at: "2026-06-04T10:00:00Z",
        },
      }),
      ctx,
      [],
    );
    expect(focus.status.word).toBe(t("lead.standing.inMotion"));
    expect(focus.status.driver).toMatch(/^Jonas Petersen replied on 4 Jun/);
  });
});

describe("a lead's signals", () => {
  it("draws speed, fit with its top factor, source, and an unlinked company", () => {
    const signals = leadFocusSignals(
      newLead(),
      [
        { factor: "decision_maker_title", points: 15 },
        { factor: "high_intent_source", points: 10 },
      ],
      ctx,
    );
    expect(signals.map((signal) => signal.key)).toEqual([
      "speed",
      "fit",
      "source",
      "company",
    ]);
    expect(signals[0]).toMatchObject({
      value: t("standing.noneYet"),
      detail: undefined,
    });
    expect(signals[1]).toMatchObject({ value: "72" });
    expect(signals[1].detail).toBe(t("lead.factor.decision_maker_title"));
    // Neutral, as the score reads in the list and on the board: no verdict.
    expect(signals[1].tone).toBeUndefined();
    expect(signals[3]).toMatchObject({ value: "Nordwind Logistik" });
  });

  it("leaves the company out once one is linked", () => {
    const signals = leadFocusSignals(
      newLead({ company_id: "c-1" }),
      undefined,
      ctx,
    );
    expect(signals.map((signal) => signal.key)).not.toContain("company");
  });
});

describe("a lead's move", () => {
  it("asks for the first touch while there is none and no task", () => {
    expect(leadFocusMove(newLead(), ctx)).toMatchObject({
      kind: "firstTouch",
      title: t("lead.focus.firstTouch"),
      urgent: true,
    });
  });

  it("has none once touched with nothing planned, nor on a closed lead", () => {
    expect(
      leadFocusMove(
        newLead({ first_response_at: "2026-06-02T09:00:00Z" }),
        ctx,
      ),
    ).toEqual({ kind: "none" });
    expect(
      leadFocusMove(newLead({ archived_at: "2026-06-05T09:00:00Z" }), ctx),
    ).toEqual({ kind: "none" });
  });

  it("names the next open task, late when its day has passed", () => {
    expect(
      leadFocusMove(
        newLead({
          next_task_subject: "Follow up with the new lead",
          next_task_due_at: "2026-06-03T00:00:00Z",
        }),
        ctx,
      ),
    ).toMatchObject({ kind: "task", urgent: true });
  });
});

describe("the assessment and the workflow stage", () => {
  it("keeps the first touch available for a prospect", () => {
    const record = newLead({ assessment_status: "prospect" });
    expect(leadFocusStatus(record, ctx, []).status.word).toBe("Prospect");
    expect(leadFocusMove(record, ctx).kind).toBe("firstTouch");
  });
  it.each([
    ["dormant", "Dormant"],
    ["waiting", "Awaiting reply"],
    ["delivery_failed", "Delivery failed"],
    ["automatic_reply", "Automatic reply"],
  ] as const)(
    "shows %s without inventing a missed first touch",
    (assessment_status, label) => {
      const record = newLead({
        assessment_status,
        sla_state: "breached",
        sla_deadline_at: "2026-06-01T00:00:00Z",
      });
      const { status } = leadFocusStatus(record, ctx, []);
      expect(status.word).toBe(label);
      expect(status.driver).toBeTruthy();
      expect(leadFocusMove(record, ctx)).toEqual({ kind: "none" });
      expect(
        leadFocusSignals(record, undefined, ctx).find((s) => s.key === "speed")
          ?.tone,
      ).toBeUndefined();
    },
  );
  it("keeps the seller's promised task beside their own explanation", () => {
    const record = newLead({
      assessment_status: "review",
      assessment_reason: "The buyer changed the delivery address.",
      next_task_subject: "Check shipping costs",
    });
    expect(leadFocusStatus(record, ctx, []).status.driver).toBe(
      record.assessment_reason,
    );
    expect(leadFocusMove(record, ctx)).toMatchObject({
      kind: "task",
      title: record.next_task_subject,
    });
  });
});

it("keeps an actual first-reply deadline visible alongside a personal review", () => {
  const record = newLead({
    assessment_status: "review",
    assessment_reason: "The buyer wants two options.",
    sla_state: "breached",
    sla_deadline_at: "2026-06-03T09:00:00Z",
  });
  expect(leadFocusStatus(record, ctx, []).status.driver).toBe(
    record.assessment_reason,
  );
  expect(
    leadFocusSignals(record, undefined, ctx).find(
      (signal) => signal.key === "speed",
    )?.detail,
  ).toBe("Was due 3 Jun");
  expect(leadFocusMove(record, ctx)).toMatchObject({
    kind: "firstTouch",
    urgent: true,
  });
});

it("names the model as the writer of its own review only", () => {
  const writer = (over: Parameters<typeof newLead>[0]) =>
    leadFocusStatus(newLead(over), ctx, []).status.writtenBy;
  expect(
    writer({
      assessment_status: "review",
      assessment_reason: "The buyer wants two options.",
    }),
  ).toBe("model");
  expect(writer({ assessment_status: "review" })).toBe("deterministic");
  expect(writer({})).toBe("deterministic");
});

it("keeps qualification available after the rep replies to an engaged buyer", () => {
  const record = newLead({
    status: "engaged",
    email: "jonas@example.test",
    assessment_status: "waiting",
    qualification_evidence: {
      trigger: "inbound_reply",
      occurred_at: "2026-06-04T10:00:00Z",
    },
  });
  expect(leadFocusStatus(record, ctx, []).status.word).toBe("Awaiting reply");
  expect(leadFocusMove(record, ctx).kind).toBe("qualify");
});

it.each([
  ["vendor", "Vendor pitch"],
  ["spam", "Possible spam"],
  ["recruitment", "Recruitment"],
] as const)(
  "does not suggest converting a %s enquiry",
  (lead_intent, label) => {
    const record = newLead({
      lead_intent,
      status: "engaged",
      assessment_status: "review",
      assessment_reason: "Inbound mail.",
      qualification_evidence: { trigger: "inbound_reply" },
    });
    expect(leadFocusStatus(record, ctx, []).status.word).toBe(label);
    expect(leadFocusMove(record, ctx)).toEqual({ kind: "none" });
    const promised = leadFocusMove(
      { ...record, next_task_subject: "Reply as promised" },
      ctx,
    );
    expect(promised).toMatchObject({
      kind: "task",
      title: "Reply as promised",
    });
  },
);
