// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import { leadSignal } from "./leadsignal";

type Lead = components["schemas"]["Lead"];

const ZONE = FIXTURE_TIMEZONE;
// Noon on 11 Dec 2026 in the record's zone, whatever the machine's clock.
const NOW = Date.parse("2026-12-11T11:00:00Z");

function lead(fields: Partial<Lead>): Lead {
  return {
    id: "lead-1",
    status: "new",
    score: 50,
    source: "manual",
    captured_by: "human:u-1",
    version: 1,
    created_at: "2026-12-01T09:00:00Z",
    updated_at: "2026-12-01T09:00:00Z",
    ...fields,
  } as Lead;
}

describe("a lead row's signal", () => {
  it("is the owed first reply, counted down, before a next step", () => {
    expect(
      leadSignal(
        lead({
          sla_state: "within_target",
          sla_deadline_at: "2026-12-11T13:30:00Z",
          next_task_subject: "Call back",
          next_task_due_at: "2026-12-12T09:00:00Z",
        }),
        NOW,
        ZONE,
      ),
    ).toEqual({
      kind: "replyDue",
      within: { unit: "hour", count: 2 },
      soon: false,
    });
  });

  it("calls the reply soon once the server marks it at risk", () => {
    expect(
      leadSignal(
        lead({ sla_state: "at_risk", sla_deadline_at: "2026-12-11T11:20:00Z" }),
        NOW,
        ZONE,
      ),
    ).toEqual({
      kind: "replyDue",
      within: { unit: "minute", count: 20 },
      soon: true,
    });
  });

  it("is overdue once the deadline has passed, whatever state the row was read in", () => {
    expect(
      leadSignal(
        lead({
          sla_state: "within_target",
          sla_deadline_at: "2026-12-10T08:00:00Z",
        }),
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "replyOverdue", by: { unit: "day", count: 1 } });
  });

  it("is the next step, its day before its words, when no reply is owed", () => {
    expect(
      leadSignal(
        lead({
          next_task_subject: "Send the pricing sheet",
          next_task_due_at: "2026-12-13T09:00:00Z",
          next_task_due_has_time: true,
        }),
        NOW,
        ZONE,
      ),
    ).toEqual({
      kind: "nextStep",
      due: "2026-12-13T09:00:00Z",
      overdueDays: 0,
      subject: "Send the pricing sheet",
    });
  });

  it("counts the days a next step is past its day", () => {
    expect(
      leadSignal(
        lead({
          next_task_subject: "Call back",
          next_task_due_at: "2026-12-08T09:00:00Z",
          next_task_due_has_time: true,
        }),
        NOW,
        ZONE,
      ),
    ).toMatchObject({ kind: "nextStep", overdueDays: 3 });
  });

  it("falls back to the last touch, and to nothing", () => {
    expect(
      leadSignal(
        lead({
          last_activity_at: "2026-12-07T11:00:00Z",
          last_activity_precision: "instant",
        }),
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "touched", age: { unit: "day", count: 4 } });
    expect(leadSignal(lead({}), NOW, ZONE)).toBeNull();
  });
});
