// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../../api/schema";
import { UTC_ZONE } from "../../../format/timezone";
import { translate } from "../../../i18n";
import type { StandingVerdict } from "../../../lib/standingverdict";
import { deal, stages } from "../deals.testkit";
import type { DealStandingInputs } from "./dealstanding";
import { openDealVerdict } from "./dealverdict";

type Deal = components["schemas"]["Deal"];
type DealStatusCard = components["schemas"]["DealStatusCard"];

const AS_OF = "2026-05-30T09:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const words = { t, locale: "en", zone: UTC_ZONE } as const;
const written: StandingVerdict = {
  word: "On track",
  sentence: "Last activity 2 days ago.",
  tone: "success",
  writtenBy: "deterministic",
};

function verdictFor(
  over: Partial<Deal>,
  card?: DealStatusCard,
  standing = "live",
): StandingVerdict {
  const inputs: DealStandingInputs = {
    deal: deal({ last_activity_at: "2026-05-28T10:00:00Z", ...over }),
    stages,
    asOf: AS_OF,
    activities: [],
    offers: [],
    coverage: { withheld: false, pending: false },
    card,
    ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
  };
  return openDealVerdict(written, standing, inputs, words);
}

describe("an open deal's verdict", () => {
  it("keeps the written call when no fact on the record overrides it", () => {
    expect(verdictFor({})).toEqual({
      ...written,
      note: t("deal.verdict.clockScope"),
    });
  });

  it("says the reader owes the buyer a reply, and for how long", () => {
    const card: DealStatusCard = {
      deal_id: "d1",
      story: { sentences: [] },
      generated_at: AS_OF,
      generated_by: "deterministic",
      reply_to: "a1",
      request_basis: {
        kind: "current_request",
        scope: "deal",
        source_activity_id: "a1",
        source_at: "2026-05-27T08:00:00Z",
        source_precision: "instant",
        source_version: 1,
        evaluated_at: AS_OF,
        policy_version: "test",
      },
    };
    expect(verdictFor({}, card)).toEqual({
      word: t("deal.verdict.yourMove"),
      sentence: "The buyer wrote 3 days ago and is waiting for a reply.",
      tone: "warning",
      writtenBy: "deterministic",
      note: t("deal.verdict.clockScope"),
    });
  });

  const replied = (
    over: Partial<NonNullable<DealStatusCard["our_reply"]>>,
  ): DealStatusCard => ({
    deal_id: "d1",
    story: { sentences: [] },
    generated_at: AS_OF,
    generated_by: "deterministic",
    our_reply: {
      request_activity_id: "a1",
      replied_at: "2026-05-27T18:00:00Z",
      replied_precision: "instant",
      by_reader: true,
      reminder_id: "t1",
      reminder_version: 2,
      ...over,
    },
  });

  it("says we replied, and when, once our reply is the newest message", () => {
    expect(verdictFor({}, replied({}))).toEqual({
      word: t("deal.verdict.youReplied"),
      sentence: t("deal.verdict.youRepliedOn", { date: "27 May" }),
      tone: "neutral",
      writtenBy: "deterministic",
      note: t("deal.verdict.clockScope"),
    });
  });

  it("names a colleague's reply as the team's", () => {
    expect(verdictFor({}, replied({ by_reader: false }))).toEqual({
      word: t("deal.verdict.teamReplied"),
      sentence: t("deal.verdict.teamRepliedOn", { date: "27 May" }),
      tone: "neutral",
      writtenBy: "deterministic",
      note: t("deal.verdict.clockScope"),
    });
  });

  it("quotes what is still asked after our reply", () => {
    const card = replied({
      replied_at: "2026-05-27T12:00:00Z",
      replied_precision: "day",
      still_asked: "send the signed order form",
    });
    expect(verdictFor({}, card).sentence).toBe(
      "You replied on 27 May. Still asked: send the signed order form",
    );
  });

  it("still calls a stalled deal gone quiet after our reply", () => {
    expect(verdictFor({ stalled: true }, replied({})).word).toBe(
      t("deal.verdict.goneQuiet"),
    );
  });

  it("calls a stalled deal gone quiet since its last activity", () => {
    expect(verdictFor({ stalled: true })).toEqual({
      word: t("deal.verdict.goneQuiet"),
      sentence: t("deal.verdict.goneQuietSince", { date: "28 May" }),
      tone: "danger",
      writtenBy: "deterministic",
      note: t("deal.verdict.clockScope"),
    });
  });

  it("dates a quiet deal's day entry by its own date far east of UTC", () => {
    const east = { t, locale: "en", zone: "Pacific/Kiritimati" } as const;
    const inputs = (precision: "day" | "instant"): DealStandingInputs => ({
      deal: deal({
        stalled: true,
        last_activity_at: "2026-05-28T12:00:00Z",
        last_activity_precision: precision,
      }),
      stages,
      asOf: AS_OF,
      activities: [],
      offers: [],
      coverage: { withheld: false, pending: false },
      ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
    });
    expect(openDealVerdict(written, "live", inputs("day"), east).sentence).toBe(
      t("deal.verdict.goneQuietSince", { date: "28 May" }),
    );
    expect(
      openDealVerdict(written, "live", inputs("instant"), east).sentence,
    ).toBe(t("deal.verdict.goneQuietSince", { date: "29 May" }));
  });

  it("calls a paused deal on hold until the agreed day", () => {
    expect(verdictFor({ wait_until: "2026-06-12T00:00:00Z" })).toMatchObject({
      word: t("deal.verdict.onHold"),
      tone: "neutral",
      note: t("deal.verdict.clockScope"),
    });
  });

  it.each([
    ["on the agreed day", "2026-05-30", "30 May"],
    ["after the agreed day", "2026-05-29", "29 May"],
  ])(
    "calls the wait over %s, as the server's stall rule does",
    (_, day, date) => {
      expect(verdictFor({ wait_until: day })).toEqual({
        word: t("deal.verdict.waitOver"),
        sentence: t("deal.verdict.waitOverSince", { date }),
        tone: "warning",
        writtenBy: "deterministic",
        note: t("deal.verdict.clockScope"),
      });
    },
  );

  it("flags a close date gone by", () => {
    expect(verdictFor({ expected_close_date: "2020-01-15" })).toMatchObject({
      word: t("deal.verdict.overdueToClose"),
      tone: "warning",
      note: t("deal.verdict.clockScope"),
    });
  });

  it("leaves a deal with nothing filed to the card, whose driver says so", () => {
    expect(verdictFor({ last_activity_at: null })).toBe(written);
  });

  it("keeps a named blocker over every recorded fact", () => {
    expect(verdictFor({ stalled: true }, undefined, "blocked")).toEqual({
      ...written,
      note: t("deal.verdict.clockScope"),
    });
  });
});

describe("a deal with no next step on file", () => {
  const noStep: DealStatusCard = {
    deal_id: "d1",
    story: { sentences: [] },
    generated_at: AS_OF,
    generated_by: "model",
    verdict: {
      standing: "drifting",
      because: { sentences: [] },
      driver: { kind: "no_next_step" },
    },
  };

  it("names the missing step and does not call the deal slipping", () => {
    const out = verdictFor({}, noStep, "drifting");
    expect(out.word).toBe(t("deal.verdict.noNextStep"));
    expect(out.tone).toBe("neutral");
  });

  it("leaves a drifting call that rests on another driver alone", () => {
    const other: DealStatusCard = {
      ...noStep,
      verdict: {
        standing: "drifting",
        because: { sentences: [] },
        driver: { kind: "going_cold" },
      },
    };
    expect(verdictFor({}, other, "drifting").word).toBe(written.word);
  });
});
