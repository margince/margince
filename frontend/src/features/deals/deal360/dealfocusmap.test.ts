// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../../api/schema";
import { formatMoneyCompact } from "../../../format/format";
import { UTC_ZONE } from "../../../format/timezone";
import { translate } from "../../../i18n";
import type { StandingVerdict } from "../../../lib/standingverdict";
import { FIXTURE_TIMEZONE } from "../../../testing/mefixture";
import { deal, stages } from "../deals.testkit";
import { dealStatements } from "./dealfacts";
import {
  closedDealSignals,
  driverSignal,
  driverWords,
  moveWords,
  openDealSignals,
  openDealStatus,
} from "./dealfocusmap";
import type { DealStandingHead } from "./dealhowitstands";
import type { DealStandingInputs } from "./dealstanding";

type Activity = components["schemas"]["Activity"];

// The deal's Focus card says only what its served fields support: the
// server's driver beside its call, no tile with nothing to say.

const AS_OF = "2026-05-30T09:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const words = {
  t,
  locale: "en",
  zone: UTC_ZONE,
  companyZone: UTC_ZONE,
} as const;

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

type Driver = components["schemas"]["DealVerdictDriver"];

// The card's call, as the server serves it with the fact it rests on.
function called(
  standing: string,
  driver?: Driver,
): Partial<DealStandingInputs> {
  return {
    card: {
      deal_id: "d1",
      story: { sentences: [] },
      generated_at: AS_OF,
      generated_by: "deterministic",
      verdict: { standing, because: { sentences: [] }, driver },
    },
  };
}

const slipping: DealStandingHead = {
  verdict: { word: "Slipping", tone: "warning" },
  standing: "drifting",
  sources: { by: "records" },
  readAt: AS_OF,
};

describe("an open deal's status line", () => {
  it("prints the server's driver beside the word and lights its signal", () => {
    const focus = openDealStatus(
      slipping,
      slipping.verdict,
      inputs(called("drifting", { kind: "no_next_step", days: 19 })),
      words,
    );
    expect(focus.status.word).toBe("Slipping");
    expect(focus.status.driver).toBe(
      "Nothing agreed, last exchange 19 days ago",
    );
    expect(focus.driving).toBe("meeting");
  });

  it.each<[Driver, string, string | undefined]>([
    [{ kind: "no_activity" }, "Nothing filed yet", "stage"],
    [
      { kind: "close_passed", days: 5 },
      "Close date passed 5 days ago",
      "value",
    ],
    [{ kind: "coverage_gap" }, "No engaged champion", "committee"],
    [{ kind: "overdue_task", count: 2 }, "2 tasks overdue", undefined],
    [{ kind: "meeting_booked", days: 3 }, "Meeting in 3 days", "meeting"],
    [{ kind: "no_next_step" }, "Nothing agreed yet", "meeting"],
  ])("words %o and names its tile", (driver, line, tile) => {
    const focus = openDealStatus(
      slipping,
      slipping.verdict,
      inputs(called("drifting", driver)),
      words,
    );
    expect(focus.status.driver).toBe(line);
    expect(focus.driving).toBe(tile);
  });

  it("has no words for a kind this build does not know", () => {
    expect(driverWords({ kind: "budget_frozen" }, words)).toBeUndefined();
    expect(driverSignal("budget_frozen")).toBeUndefined();
  });

  it("keeps a model's sentence, which its receipts cite", () => {
    const head: DealStandingHead = {
      ...slipping,
      verdict: { ...slipping.verdict, sentence: "Dana stopped answering." },
      sources: { by: "model", count: 3 },
    };
    const focus = openDealStatus(
      head,
      head.verdict,
      inputs(called("drifting", { kind: "going_cold", days: 30 })),
      words,
    );
    expect(focus.status.driver).toBe("Dana stopped answering.");
    expect(focus.driving).toBe("meeting");
  });

  it("dates the last activity when no driver is served", () => {
    const focus = openDealStatus(live, live.verdict, inputs(), words);
    expect(focus.status.word).toBe("On track");
    expect(focus.status.driver).toBe(
      t("deal.standing.momentum.activeSub", { date: "28 May" }),
    );
  });

  it("dates a reading a day old or more, and not a fresh one", () => {
    const old = { ...live, readAt: "2026-05-26T09:00:00Z" };
    expect(
      openDealStatus(old, old.verdict, inputs(), words).status.updated,
    ).toBe(t("focus.updated", { date: "26 May" }));
    expect(
      openDealStatus(live, live.verdict, inputs(), words).status.updated,
    ).toBeUndefined();
  });

  it("keeps the model's date and source when the activity scope note is added", () => {
    const old: DealStandingHead = {
      ...live,
      readAt: "2026-05-26T09:00:00Z",
      sources: { by: "model", count: 1 },
    };
    const focus = openDealStatus(
      old,
      { ...old.verdict, note: t("deal.verdict.clockScope") },
      inputs(),
      words,
    );
    expect(focus.fromRecords).toBe(false);
    expect(focus.status.updated).toBe(t("focus.updated", { date: "26 May" }));
  });

  it("says a fact off the record is the record's, undated", () => {
    const fact: StandingVerdict = { word: "Gone quiet", tone: "danger" };
    const focus = openDealStatus(
      { ...live, readAt: "2026-05-01T09:00:00Z" },
      fact,
      inputs({
        deal: deal({ stage_id: "s2", stalled: true }),
        ...called("drifting", { kind: "no_next_step", days: 4 }),
      }),
      words,
    );
    expect(focus.fromRecords).toBe(true);
    expect(focus.status.updated).toBeUndefined();
    expect(focus.status.driver).not.toBe(
      "Nothing agreed, last exchange 4 days ago",
    );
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
      "committee",
    ]);
    expect(signals[1]).toMatchObject({
      value: "Proposal",
      detail: "5 days in this stage",
    });
    expect(signals[2]).toMatchObject({ value: "4 Jun", detail: "Walkthrough" });
    expect(signals[3]).toMatchObject({ value: "1 of 2", detail: "Dana" });
  });

  const withEvidence = (
    evidence: components["schemas"]["DealStatusCard"]["evidence"],
  ) =>
    ({
      card: { ...called("on_track").card, evidence },
    }) as Partial<DealStandingInputs>;

  it("names a calendar meeting that came in with no status", () => {
    const calendar = meeting({ meeting_status: undefined, id: "cal" });
    const signals = openDealSignals(
      inputs({ activities: [calendar] }),
      undefined,
      words,
    );
    expect(signals.find((s) => s.key === "meeting")).toMatchObject({
      value: "4 Jun",
      detail: "Walkthrough",
    });
  });

  it("falls back to loaded rows, and names none that is called off, past or withheld", () => {
    const rows = [
      meeting({ id: "a", meeting_status: "canceled" }),
      meeting({ id: "b", occurred_at: "2026-05-01T09:00:00Z" }),
      meeting({ id: "c", meeting_status: null, content_state: "withheld" }),
    ];
    const signals = openDealSignals(
      inputs({ activities: rows }),
      undefined,
      words,
    );
    expect(signals.some((s) => s.key === "meeting")).toBe(false);
  });

  it("names the loaded meeting that is ahead when no card was read", () => {
    const rows = [
      meeting({ id: "w", content_state: "withheld", subject: "Secret" }),
      meeting({ id: "ok", occurred_at: "2026-06-06T09:00:00Z" }),
    ];
    const signals = openDealSignals(
      inputs({ activities: rows }),
      undefined,
      words,
    );
    expect(signals.find((s) => s.key === "meeting")).toMatchObject({
      value: "6 Jun",
      detail: "Walkthrough",
    });
  });

  it("judges a date-only meeting's day in the installation zone, not the reader's", () => {
    const rows = [
      meeting({
        occurred_at: "2026-05-30T12:00:00Z",
        occurred_precision: "day",
      }),
    ];
    const late = "2026-05-30T22:30:00Z";
    const read = (companyZone: string) =>
      openDealSignals(inputs({ activities: rows, asOf: late }), undefined, {
        ...words,
        companyZone,
      }).some((s) => s.key === "meeting");
    expect(read(UTC_ZONE)).toBe(true);
    expect(read(FIXTURE_TIMEZONE)).toBe(false);
  });

  it("names the meeting the server answered even when no loaded row holds it", () => {
    const signals = openDealSignals(
      inputs(
        withEvidence({
          next_meeting: {
            activity_id: "m9",
            subject: "Kickoff",
            at: "2026-06-09T09:00:00Z",
            at_precision: "instant",
          },
        }),
      ),
      undefined,
      words,
    );
    expect(signals.find((s) => s.key === "meeting")).toMatchObject({
      value: "9 Jun",
      detail: "Kickoff",
    });
  });

  it("names the meeting the card's sentence names, over a later loaded row", () => {
    const served = {
      activity_id: "m9",
      subject: "Kickoff",
      at: "2026-06-09T09:00:00Z",
      at_precision: "instant" as const,
    };
    const later = meeting({ id: "late", occurred_at: "2026-06-20T09:00:00Z" });
    const standing = inputs({
      activities: [later],
      ...withEvidence({ next_meeting: served }),
    });
    const tile = openDealSignals(standing, undefined, words).find(
      (signal) => signal.key === "meeting",
    );
    const sentence = dealStatements(
      standing.card?.evidence,
      standing,
      words,
    )[0];
    expect(tile).toMatchObject({ value: "9 Jun", detail: "Kickoff" });
    expect(sentence.text).toContain("09/06/2026");
    expect(sentence.text).not.toContain("20/06/2026");
  });

  it("leaves the tile out when no card was read and no loaded row shows a meeting", () => {
    const signals = openDealSignals(inputs(), undefined, words);
    expect(signals.some((signal) => signal.key === "meeting")).toBe(false);
  });

  it("says no meeting is booked, and leaves out a committee it could not read", () => {
    const signals = openDealSignals(inputs(withEvidence({})), undefined, words);
    expect(signals.find((signal) => signal.key === "meeting")?.value).toBe(
      t("deal.focus.noMeeting"),
    );
    expect(signals.some((signal) => signal.key === "committee")).toBe(false);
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

  it("states no run for a deal closed before its recorded start", () => {
    const imported = deal({
      status: "won",
      created_at: "2026-05-21T09:00:00Z",
      closed_at: "2026-05-01T09:00:00Z",
    });
    const signals = closedDealSignals(
      { deal: imported, asOf: AS_OF },
      { withheld: false },
      words,
    );
    expect(signals.map((signal) => signal.key)).toEqual(["value", "closed"]);
  });
});
