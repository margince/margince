// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { type Translator, translate } from "../../i18n";
import { ProblemError } from "../../lib/problem";
import type { FinanceRead } from "./company360.money";
import {
  companyFocusSignals,
  companyFocusStatus,
  engagedSignal,
} from "./companyfocusmap";

type Company360 = components["schemas"]["Company360"];
type StateStrip = components["schemas"]["Company360StateStrip"];
type Contact = components["schemas"]["Company360Contact"];

const t: Translator = (key, params) => translate("en", key, params);
const words = { t, locale: "en" as const, zone: "UTC" };

const company: components["schemas"]["Company"] = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const customer: StateStrip = {
  account: { status: "customer", relationship_types: ["customer"] },
  commercial: {
    open_count: 1,
    stalled_count: 0,
    priced_count: 1,
    converted_count: 0,
    open_pipeline_minor_base: 14_360_000,
    base_currency: "EUR",
    next_close_on: "2026-09-30",
  },
};

function view(overrides: Partial<Company360> = {}): Company360 {
  return {
    as_of: "2026-08-18T09:00:00Z",
    company,
    sections_omitted: [],
    state_strip: customer,
    ...overrides,
  };
}

const read = (over: Partial<FinanceRead> = {}): FinanceRead => ({
  data: {
    company_id: "o-1",
    state: "connected",
    last_synced_at: "2026-08-18T06:00:00Z",
    net_invoiced: { amount_minor: 18_642_000, currency: "EUR" },
  },
  isPending: false,
  isError: false,
  error: null,
  ...over,
});

const signals = (
  three60: Company360,
  money: Readonly<{
    read: FinanceRead;
    overdue: null | {
      amountMinor: number;
      currency: string;
    };
  }> = { read: read(), overdue: null },
  zone = "UTC",
) => companyFocusSignals(three60, money, { ...words, zone });

const byKey = (all: ReturnType<typeof signals>, key: string) =>
  all.find((signal) => signal.key === key);

describe("companyFocusStatus", () => {
  it.each([
    ["relationship", "lastContact"],
    ["commercial", "pipeline"],
    ["payment", "revenue"],
  ] as const)(
    "lights the signal a %s rating is read from, whose reason the Breakdown repeats",
    (dimension, key) => {
      expect(
        companyFocusStatus(
          {
            word: "co.health.rating.atRisk",
            tone: "danger",
            dimension,
            sentence: "Payment is overdue.",
          },
          "Payment is overdue.",
          t,
        ),
      ).toEqual({
        status: {
          word: "At risk",
          tone: "danger",
          driver: "Payment is overdue.",
          repeated: true,
        },
        driving: key,
      });
    },
  );

  it("lights the last contact when the dormancy rung made the call", () => {
    expect(
      companyFocusStatus({ word: "co.verdict.new", tone: "neutral" }, "x", t)
        .driving,
    ).toBe("lastContact");
  });

  it("sets an absence as plain text, and a model's line in its place in the voice", () => {
    const verdict = {
      word: "co.verdict.new",
      tone: "neutral",
      sentence: "No shared activity yet.",
      absent: true,
    } as const;
    expect(companyFocusStatus(verdict, verdict.sentence, t).status.typed).toBe(
      true,
    );
    expect(
      companyFocusStatus(verdict, "They ask for a price.", t).status.typed,
    ).toBeUndefined();
  });

  it("repeats no model's line, which says more than the rating's reason", () => {
    const { status } = companyFocusStatus(
      {
        word: "co.health.rating.atRisk",
        tone: "danger",
        dimension: "payment",
        sentence: "Payment is overdue.",
      },
      "They asked for a new payment date.",
      t,
    );
    expect(status.repeated).toBeUndefined();
  });
});

describe("companyFocusSignals", () => {
  it("reads open pipeline, last contact, revenue and engaged contacts, in order", () => {
    expect(signals(view()).map((signal) => signal.label)).toEqual([
      t("co.strip.pipeline"),
      t("co.strip.lastTouch"),
      t("co.strip.netInvoiced"),
      t("co.focus.engaged"),
    ]);
  });

  it("draws the open pipeline compactly, never at full length", () => {
    expect(byKey(signals(view()), "pipeline")?.value).toMatch(/143(\.6)?K/i);
  });

  it("says the pipeline is not shown to a reader with no deal grant", () => {
    expect(
      byKey(signals(view({ state_strip: undefined })), "pipeline")?.value,
    ).toBe(t("record.notShown"));
  });

  it("counts open deals no figure prices, and says they are unpriced", () => {
    const pipeline = byKey(
      signals(
        view({
          state_strip: {
            ...customer,
            commercial: {
              open_count: 2,
              stalled_count: 1,
              priced_count: 0,
              converted_count: 0,
            },
          },
        }),
      ),
      "pipeline",
    );
    expect(pipeline?.value).toBe("2");
    expect(pipeline?.detail).toContain(t("co.strip.unpriced"));
    expect(pipeline?.tone).toBe("warning");
  });
});

describe("the money signal", () => {
  it("reads never billed on a prospect, whatever the connection", () => {
    const revenue = byKey(
      signals(
        view({
          state_strip: {
            ...customer,
            account: { status: "prospect", relationship_types: [] },
          },
        }),
      ),
      "revenue",
    );
    expect(revenue?.value).toBe(t("co.strip.fin.neverInvoiced"));
  });

  it("puts what is overdue under the year's revenue, in the danger tone", () => {
    const revenue = byKey(
      signals(view(), {
        read: read(),
        overdue: { amountMinor: 1_243_000, currency: "EUR" },
      }),
      "revenue",
    );
    expect(revenue?.value).toMatch(/186(\.4)?K/i);
    expect(revenue?.detail).toMatch(/12(\.4)?K overdue/i);
    expect(revenue?.tone).toBe("danger");
  });

  it.each([
    new ProblemError({ code: "permission_denied", status: 403 }),
    new ProblemError({ code: "not_found", status: 404 }),
  ])(
    "reads a $code refusal as not shown, never as a failed load",
    (refusal) => {
      const revenue = byKey(
        signals(view(), {
          read: read({
            data: undefined,
            isError: true,
            error: refusal,
          }),
          overdue: null,
        }),
        "revenue",
      );
      expect(revenue?.value).toBe(t("record.notShown"));
      expect(revenue?.detail).toBeUndefined();
    },
  );

  it("says a failed read failed", () => {
    const revenue = byKey(
      signals(view(), {
        read: read({
          data: undefined,
          isError: true,
          error: new Error("boom"),
        }),
        overdue: null,
      }),
      "revenue",
    );
    expect(revenue?.value).toBe(t("co.strip.fin.error"));
  });
});

describe("the last-contact signal", () => {
  const meeting = (at: string, precision: "instant" | "day" = "instant") =>
    view({
      last_contact: {
        at,
        occurred_precision: precision,
        kind: "meeting",
        activity_id: "00000000-0000-4000-8000-0000000000aa",
      },
    });

  it("names a meeting when no mail was ever exchanged", () => {
    const last = byKey(signals(meeting("2026-08-13T09:00:00Z")), "lastContact");
    expect(last?.value).toBe("5 d");
    expect(last?.detail).toContain(t("co.spine.kind.meeting"));
  });

  // 08:00 UTC, read at 18:00 UTC: yesterday for a reader seven hours ahead,
  // today in UTC. The count follows the zone the date beside it is drawn in.
  it.each([
    ["Asia/Bangkok", "1 d"],
    ["UTC", t("co.strip.lastTouch.today")],
  ])("counts the day in %s", (zone, shown) => {
    const three60 = {
      ...meeting("2026-08-17T08:00:00Z"),
      as_of: "2026-08-17T18:00:00Z",
    };
    expect(byKey(signals(three60, undefined, zone), "lastContact")?.value).toBe(
      shown,
    );
  });

  it("names a day entry by its own date, with no clock", () => {
    const three60 = {
      ...meeting("2026-08-13T12:00:00Z", "day"),
      as_of: "2026-08-14T09:00:00Z",
    };
    const last = byKey(
      signals(three60, undefined, "Pacific/Kiritimati"),
      "lastContact",
    );
    expect(last?.detail).toContain("13 Aug 2026");
    expect(last?.detail).not.toMatch(/\d{1,2}:\d{2}/);
  });

  it("says not shown when the reader may not see the last touch", () => {
    expect(
      byKey(signals(view({ sections_omitted: ["last_touch"] })), "lastContact")
        ?.value,
    ).toBe(t("record.notShown"));
  });

  it("says none when the server names no last contact", () => {
    expect(byKey(signals(view()), "lastContact")?.value).toBe(
      t("co.strip.lastTouch.never"),
    );
  });
});

describe("engagedSignal", () => {
  const contact = (id: string, name: string, last?: string): Contact => ({
    contact_id: id,
    full_name: name,
    attachable: true,
    deal_roles: [],
    consent: {},
    strength: {
      score: 40,
      bucket: "moderate",
      factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
      last_interaction: last,
    },
  });
  const roster = (contacts: Contact[], hasMore = false) => ({
    data: contacts,
    page: { has_more: hasMore },
  });

  it("counts the server's engaged contacts and names the newest in touch", () => {
    const engaged = engagedSignal(
      view({
        health: { active_contacts: 1 },
        contacts: roster([
          contact("p-1", "Dana Buyer", "2026-08-01T09:00:00Z"),
          contact("p-2", "Sam Seller"),
        ]),
      }),
      words,
    );
    expect(engaged).toMatchObject({ value: "1 of 2", detail: "Dana Buyer" });
    expect(engaged.tone).toBeUndefined();
  });

  it("warns when nobody on the account is engaged", () => {
    const engaged = engagedSignal(
      view({
        health: { active_contacts: 0 },
        contacts: roster([contact("p-1", "Dana Buyer")]),
      }),
      words,
    );
    expect(engaged).toMatchObject({ value: "0 of 1", tone: "warning" });
    expect(engaged.detail).toBeUndefined();
  });

  it("says a cut roster's total is a floor", () => {
    expect(
      engagedSignal(
        view({
          health: { active_contacts: 1 },
          contacts: roster(
            [contact("p-1", "Dana Buyer", "2026-08-01T09:00:00Z")],
            true,
          ),
        }),
        words,
      ).value,
    ).toBe("1 of 1+");
  });

  it("says not shown when the contacts are withheld, and none when there are none", () => {
    expect(
      engagedSignal(view({ sections_omitted: ["contacts"] }), words).value,
    ).toBe(t("record.notShown"));
    expect(engagedSignal(view({ contacts: roster([]) }), words).value).toBe(
      t("co.focus.noContacts"),
    );
  });
});
