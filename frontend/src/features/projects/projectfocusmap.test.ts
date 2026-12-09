// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { UTC_ZONE } from "../../format/timezone";
import { translate, translatePlural } from "../../i18n";
import { project, project360 } from "../../testing/projects.fixtures";
import { projectFocusSignals, projectFocusStatus } from "./projectfocusmap";
import {
  aiJudgedProject360,
  deliveringProject360,
} from "./projectstanding.fixtures";

// The project's Focus card says what the record supports: no "Not assessed"
// headline, a closed project reads as closed, an empty tile is left out.

const ctx = {
  t: (key: Parameters<typeof translate>[1], values?: Record<string, string>) =>
    translate("en", key, values),
  plural: (
    base: Parameters<typeof translatePlural>[1],
    count: number,
    values?: Record<string, string>,
  ) => translatePlural("en", base, count, values),
  locale: "en",
  zone: UTC_ZONE,
} as const;

describe("a project's status line", () => {
  it("heads an unrated, undated project with its phase and its time there", () => {
    const focus = projectFocusStatus(project360(), ctx);
    expect(focus.status.word).toBe("Initiative");
    expect(focus.status.driver).toBe("31 days in this phase");
    expect(focus.status.tone).toBe("neutral");
    expect(focus.unrated).toBe(true);
  });

  it("reads a closed project as closed, with the day it ended", () => {
    const focus = projectFocusStatus(
      project360({
        project: project({ phase: "closed", ended_at: "2026-06-28T10:00:00Z" }),
      }),
      ctx,
    );
    expect(focus.status.word).toBe("Closed");
    expect(focus.status.driver).toBe("Closed on 28 Jun");
    expect(focus.unrated).toBe(false);
  });

  it("keeps the health job's reason and says the job wrote it", () => {
    const focus = projectFocusStatus(aiJudgedProject360(), ctx);
    expect(focus.byAI).toBe(true);
    expect(focus.status.driver).toBe(
      "Nothing has been filed on this project for at least 30 days.",
    );
  });
});

describe("a project's signals", () => {
  it("reads the end, the tasks and the value a new project has none of as absent", () => {
    const empty = project360({
      rollups: {
        open_deal_value: { amount_minor: 0, currency: "EUR" },
        won_deal_value: { amount_minor: 0, currency: "EUR" },
        open_commitments: 0,
        activity_count: 0,
        last_activity_at: null,
      },
    });
    const signals = projectFocusSignals(empty, undefined, ctx);
    expect(signals.map((signal) => signal.key)).toEqual([
      "end",
      "tasks",
      "won",
    ]);
    for (const signal of signals) {
      expect(signal).toMatchObject({ absent: true, tone: undefined });
    }
  });

  it("shows the value won", () => {
    expect(projectFocusSignals(project360(), undefined, ctx)).toContainEqual(
      expect.objectContaining({ key: "won", value: "€4,500" }),
    );
  });

  it("counts the won deals the total leaves out for want of a price", () => {
    const view = project360();
    const partial = project360({
      rollups: view.rollups && { ...view.rollups, won_deals_unpriced: 2 },
    });
    expect(projectFocusSignals(partial, undefined, ctx)).toContainEqual(
      expect.objectContaining({
        key: "won",
        value: "€4,500",
        detail: "2 deals not priced · excluded",
      }),
    );
    const unpriced = project360({
      rollups: view.rollups && {
        ...view.rollups,
        won_deal_value: { amount_minor: null, currency: "EUR" },
        won_deals_unpriced: 1,
      },
    });
    expect(projectFocusSignals(unpriced, undefined, ctx)).toContainEqual(
      expect.objectContaining({
        key: "won",
        value: "Not priced",
        detail: "1 deal not priced · excluded",
      }),
    );
  });

  it("draws the planned end, overdue tasks and the customer's last word", () => {
    const signals = projectFocusSignals(
      deliveringProject360(),
      {
        id: "a-in",
        kind: "email",
        subject: "Rollout dates",
        occurred_at: "2026-08-10T09:00:00Z",
        occurred_precision: "instant",
        offers_email: true,
        source: "capture",
        captured_by: "connector:gmail",
        is_done: false,
        created_at: "2026-08-10T09:00:00Z",
        updated_at: "2026-08-10T09:00:00Z",
      },
      ctx,
    );
    const keys = signals.map((signal) => signal.key);
    expect(keys.slice(0, 3)).toEqual(["end", "tasks", "update"]);
    expect(signals[2]).toMatchObject({
      value: "10 Aug",
      detail: "Rollout dates",
    });
  });

  it("says Not shown where the reader's role withholds the tasks", () => {
    const view = project360();
    const signals = projectFocusSignals(
      { ...view, commitments: undefined },
      undefined,
      ctx,
    );
    expect(signals).toContainEqual(
      expect.objectContaining({ key: "tasks", value: "Not shown" }),
    );
  });
});
