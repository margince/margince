// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../../api/schema";
import type { StandingVerdict } from "../../../design-system/howitstands";
import { formatMoneyCompact } from "../../../format/format";
import { UTC_ZONE } from "../../../format/timezone";
import { translate } from "../../../i18n";
import { deal, stages } from "../deals.testkit";
import {
  closedDealSignals,
  moveWords,
  openDealSignals,
  openDealStatus,
} from "./dealfocusmap";
import type { DealStandingHead } from "./dealhowitstands";
import type { DealStandingInputs } from "./dealstanding";

type Activity = components["schemas"]["Activity"];

// The deal's Focus card says only what its served fields support: no On track
// beside an open finding, no tile with nothing to say.

const AS_OF = "2026-05-30T09:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const words = { t, locale: "en", zone: UTC_ZONE } as const;

function inputs(over: Partial<DealStandingInputs> = {}): DealStandingInputs {
  return {
    deal: deal({
      stage_id: "s2",
      last_activity_at: "2026-05-28T09:00:00Z",
      expected_close_date: "2026-06-30",
    }),
    stages,
    asOf: AS_OF,
    activities: [],
    offers: [],
    coverage: { withheld: false, pending: false },
    ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
    ...over,
  };
}

const live: DealStandingHead = {
  verdict: { word: "On track", tone: "success" },
  standing: "live",
  sources: { by: "records" },
  readAt: AS_OF,
};

describe("the move's words", () => {
  it("takes the last sentence as the step and the rest as why", () => {
    expect(
      moveWords(
        "The last exchange was 19 days ago. Book a meeting with Dana, the champion.",
      ),
    ).toEqual({
      title: "Book a meeting with Dana, the champion.",
      why: "The last exchange was 19 days ago.",
    });
  });

  it("keeps a reason of one sentence whole", () => {
    expect(moveWords("Review the follow-up: Meeting slots")).toEqual({
      title: "Review the follow-up: Meeting slots",
    });
  });
});

describe("an open deal's status line", () => {
  it("reads Active, not On track, while a finding is open, and names it", () => {
    const focus = openDealStatus(
      live,
      live.verdict,
      [{ key: "single_threaded-0", title: "Single-threaded" }],
      inputs(),
      words,
    );
    expect(focus.status.word).toBe(t("deal.verdict.active"));
    expect(focus.status.tone).toBe("warning");
    expect(focus.status.driver).toBe("Single-threaded");
    expect(focus.driving).toBe("people");
  });

  it("keeps On track with no finding, dated by the last activity", () => {
    const focus = openDealStatus(live, live.verdict, [], inputs(), words);
    expect(focus.status.word).toBe("On track");
    expect(focus.status.driver).toBe(
      t("deal.standing.momentum.activeSub", { date: "28 May" }),
    );
  });

  it("lights the value tile for a passed close", () => {
    const focus = openDealStatus(
      live,
      live.verdict,
      [{ key: "close", title: "Close date passed" }],
      inputs(),
      words,
    );
    expect(focus.driving).toBe("value");
  });

  it("dates a reading a day old or more, and not a fresh one", () => {
    const old = { ...live, readAt: "2026-05-26T09:00:00Z" };
    expect(
      openDealStatus(old, old.verdict, [], inputs(), words).status.updated,
    ).toBe(t("focus.updated", { date: "26 May" }));
    expect(
      openDealStatus(live, live.verdict, [], inputs(), words).status.updated,
    ).toBeUndefined();
  });

  it("says a fact off the record is the record's, undated", () => {
    const fact: StandingVerdict = { word: "Gone quiet", tone: "danger" };
    const focus = openDealStatus(
      { ...live, readAt: "2026-05-01T09:00:00Z" },
      fact,
      [],
      inputs({ deal: deal({ stage_id: "s2", stalled: true }) }),
      words,
    );
    expect(focus.fromRecords).toBe(true);
    expect(focus.status.updated).toBeUndefined();
    expect(focus.driving).toBe("stage");
  });
});

function meeting(over: Partial<Activity>): Activity {
  return {
    id: "m1",
    kind: "meeting",
    meeting_status: "booked",
    subject: "Walkthrough",
    occurred_at: "2026-06-04T09:00:00Z",
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: AS_OF,
    updated_at: AS_OF,
    ...over,
  };
}

describe("an open deal's signals", () => {
  it("shows value, stage with its age, the next meeting and who is engaged", () => {
    const signals = openDealSignals(
      inputs({
        activities: [meeting({})],
        coverage: {
          withheld: false,
          pending: false,
          coverage: {
            deal_id: "d1",
            stakeholders: [
              {
                contact_id: "c1",
                contact_name: "Dana",
                role: "champion",
                engaged: true,
              },
              {
                contact_id: "c2",
                contact_name: "Ola",
                role: "user",
                engaged: false,
              },
            ],
            our_side: [],
            risks: [],
            sections_omitted: [],
          },
        },
      }),
      { days: 5, current: true },
      words,
    );
    expect(signals.map((signal) => signal.key)).toEqual([
      "value",
      "stage",
      "meeting",
      "people",
    ]);
    expect(signals[1]).toMatchObject({
      value: "Proposal",
      detail: "5 days in this stage",
    });
    expect(signals[2]).toMatchObject({ value: "4 Jun", detail: "Walkthrough" });
    expect(signals[3]).toMatchObject({ value: "1 of 2", detail: "Dana" });
  });

  it("says no meeting is booked, and leaves out a committee it could not read", () => {
    const signals = openDealSignals(inputs(), undefined, words);
    expect(signals.find((signal) => signal.key === "meeting")?.value).toBe(
      t("deal.focus.noMeeting"),
    );
    expect(signals.some((signal) => signal.key === "people")).toBe(false);
  });

  it("drops the value tile of a deal with no amount, chance or close", () => {
    const bare = deal({
      stage_id: "s2",
      amount_minor: null,
      currency: null,
    });
    const signals = openDealSignals(inputs({ deal: bare }), undefined, words);
    expect(signals.some((signal) => signal.key === "value")).toBe(false);
  });

  it("says a withheld amount is not shown", () => {
    const masked = deal({ stage_id: "s2", masked_fields: ["amount_minor"] });
    const [value] = openDealSignals(inputs({ deal: masked }), undefined, words);
    expect(value.value).toBe(t("record.notShown"));
  });
});

describe("a closed deal's signals", () => {
  it("shows value, the close day, how long it ran, and its project", () => {
    const won = deal({
      status: "won",
      created_at: "2026-05-01T09:00:00Z",
      closed_at: "2026-05-21T09:00:00Z",
    });
    const signals = closedDealSignals(
      { deal: won, asOf: AS_OF },
      { name: "Delivery", withheld: false },
      words,
    );
    expect(signals.map((signal) => [signal.key, signal.value])).toEqual([
      ["value", formatMoneyCompact(4_800_000, "EUR", "en")],
      ["closed", "21 May"],
      ["cycle", "20 days"],
      ["project", "Delivery"],
    ]);
  });

  it("leaves out a project the deal has none of", () => {
    const lost = deal({ status: "lost", closed_at: "2026-05-21T09:00:00Z" });
    const signals = closedDealSignals(
      { deal: lost, asOf: AS_OF },
      { withheld: false },
      words,
    );
    expect(signals.some((signal) => signal.key === "project")).toBe(false);
  });
});
