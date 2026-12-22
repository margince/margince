// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { UTC_ZONE } from "../../../format/timezone";
import { translate, translatePlural } from "../../../i18n";
import { deal, stages } from "../deals.testkit";
import { closedVerdict, dealDims } from "./dealhowitstands";
import type { DealStandingInputs } from "./dealstanding";

type DealStatusCard = components["schemas"]["DealStatusCard"];
type DealCoverage = components["schemas"]["DealCoverage"];

// The Risk reading counts what the records flag. It never rates a deal, and a
// read it could not make is not "none found".

const AS_OF = "2026-05-30T09:00:00Z";
const t = (
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values);
const words = { t, locale: "en", zone: UTC_ZONE } as const;

function card(over: Partial<DealStatusCard> = {}): DealStatusCard {
  return {
    deal_id: "d1",
    story: { sentences: [] },
    generated_at: AS_OF,
    generated_by: "model",
    ...over,
  };
}

function coverage(risks: DealCoverage["risks"]): DealCoverage {
  return {
    deal_id: "d1",
    stakeholders: [],
    our_side: [],
    risks,
    sections_omitted: [],
  };
}

function dimsOf(over: Partial<DealStandingInputs>) {
  const inputs: DealStandingInputs = {
    deal: deal({ stage_id: "s2" }),
    stages,
    asOf: AS_OF,
    activities: [],
    offers: [],
    coverage: { coverage: coverage([]), withheld: false, pending: false },
    card: card(),
    ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
    ...over,
  };
  return dealDims(inputs, words);
}

function lossReason(key: string, label: string) {
  return {
    id: "r-1",
    key,
    label,
    active: false,
    sort_order: 10,
    system: true,
    version: 1,
    created_at: "2026-10-01T08:00:00Z",
    updated_at: "2026-10-01T08:00:00Z",
  };
}

// Won and lost are final: the card heads with the outcome, not a reading of a
// deal still being decided.
describe("a closed deal's verdict", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(AS_OF));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("names the year of a close in another year", () => {
    expect(
      closedVerdict(
        deal({ status: "won", closed_at: "2020-01-01T12:00:00Z" }),
        words,
      )?.sentence,
    ).toBe(t("deal.standing.closedOn", { date: "1 Jan 2020" }));
  });

  it("heads a won deal with the win and the day it closed", () => {
    expect(
      closedVerdict(
        deal({ status: "won", closed_at: "2026-05-13T12:00:00Z" }),
        words,
      ),
    ).toEqual({
      word: t("deals.statusWon"),
      sentence: t("deal.standing.closedOn", { date: "13 May" }),
      tone: "success",
      writtenBy: "deterministic",
    });
  });

  it("keeps a lost deal's note out of its headline", () => {
    expect(
      closedVerdict(
        deal({
          status: "lost",
          closed_at: "2026-05-13T12:00:00Z",
          lost_reason: "  Budget frozen  ",
        }),
        words,
      ),
    ).toEqual({
      word: t("deals.statusLost"),
      sentence: t("deal.standing.closedOn", { date: "13 May" }),
      note: "Budget frozen",
      tone: "neutral",
      writtenBy: "deterministic",
    });
  });

  it("heads with the reason and sets the note under it", () => {
    const verdict = closedVerdict(
      deal({
        status: "lost",
        closed_at: "2026-05-13T12:00:00Z",
        lost_reason_code: "price",
        lost_reason: "Went with the cheaper bid",
      }),
      words,
      [lossReason("price", "Price")],
    );
    expect(verdict?.sentence).toBe(
      `${t("deal.standing.closedOn", { date: "13 May" })} · Price`,
    );
    expect(verdict?.note).toBe("Went with the cheaper bid");
  });

  it("says a code-only loss by its reason's label", () => {
    const reasons = [lossReason("price", "Price")];
    expect(
      closedVerdict(
        deal({
          status: "lost",
          closed_at: "2026-05-13T12:00:00Z",
          lost_reason_code: "price",
        }),
        words,
        reasons,
      )?.sentence,
    ).toBe(`${t("deal.standing.closedOn", { date: "13 May" })} · Price`);
  });

  it("names how a deal won without a contract was won", () => {
    expect(
      closedVerdict(
        deal({
          status: "won",
          closed_at: "2026-05-13T12:00:00Z",
          won_without_contract_reason: "purchase_order",
        }),
        words,
      ),
    ).toEqual({
      word: t("deals.statusWon"),
      sentence: `${t("deal.standing.closedOn", { date: "13 May" })} · ${t("deals.winReasonPurchaseOrder")}`,
      tone: "success",
      writtenBy: "deterministic",
    });
  });

  it("sets an Other win's details under the headline", () => {
    const verdict = closedVerdict(
      deal({
        status: "won",
        closed_at: "2026-05-13T12:00:00Z",
        won_without_contract_reason: "other",
        won_without_contract_detail: "  Handshake at the fair  ",
      }),
      words,
    );
    expect(verdict?.sentence).toBe(
      `${t("deal.standing.closedOn", { date: "13 May" })} · ${t("deals.winReasonOther")}`,
    );
    expect(verdict?.note).toBe("Handshake at the fair");
  });

  it("claims no day an imported close does not carry", () => {
    expect(closedVerdict(deal({ status: "won" }), words)?.sentence).toBe(
      undefined,
    );
  });

  it("leaves an open deal to its reading", () => {
    expect(closedVerdict(deal({}), words)).toBe(undefined);
  });
});

describe("a closed deal's readings", () => {
  it("keeps who sat on the deal and drops momentum and risk", () => {
    const inputs: DealStandingInputs = {
      deal: deal({ status: "won", stalled: true }),
      stages,
      asOf: AS_OF,
      activities: [],
      offers: [],
      coverage: { coverage: coverage([]), withheld: false, pending: false },
      card: card({ reply_to: "m1" }),
      ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
    };
    expect(dealDims(inputs, words).map((dim) => dim.key)).toEqual(["coverage"]);
  });
});

describe("the three questions on an open deal", () => {
  it("asks who engaged, who champions and what is at risk, in that order", () => {
    const dims = dimsOf({});
    expect(dims.map((dim) => dim.key)).toEqual([
      "engaged",
      "champion",
      "obligation",
    ]);
  });

  it("names a reply owed as an obligation at risk", () => {
    const dim = dimsOf({
      card: card({
        reply_to: "m1",
        request_basis: {
          kind: "current_request",
          scope: "deal",
          source_activity_id: "m1",
          source_at: "2026-05-29T09:00:00Z",
          source_precision: "instant",
          source_version: 1,
          evaluated_at: AS_OF,
          policy_version: "test",
        },
      }),
    })[2];
    expect(dim.value).toBe(
      translatePlural("en", "deal.question.obligation.atRisk", 1, {
        count: "1",
      }),
    );
    expect(dim.tone).toBe("warning");
  });

  it("says not shown when the coverage is withheld from the reader", () => {
    const dims = dimsOf({
      coverage: { coverage: undefined, withheld: true, pending: false },
    });
    expect(dims[0].value).toBe(t("record.notShown"));
    expect(dims[1].value).toBe(t("record.notShown"));
  });
});
