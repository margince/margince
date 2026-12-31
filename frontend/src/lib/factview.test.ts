import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { type Locale, type Translator, translate } from "../i18n";
import { readFact } from "../testing/company.fixtures";
import {
  canonical,
  FACT_FIELD_LABELS,
  factCheckLabel,
  factChecks,
  factFieldLabelKey,
  factKindLabelKey,
  factKinds,
  factMatches,
} from "./factview";

type CompanyFact = components["schemas"]["CompanyFact"];

function fact(over: Partial<CompanyFact> = {}): CompanyFact {
  return readFact({
    category: "market",
    field: "served_industry",
    value: "E-Commerce",
    confidence: undefined,
    ...over,
  });
}

// The real catalogue lookup, not a stub: the ordering cases below turn on what
// a label actually SAYS in German, so a double that returned the key would
// prove the sort ran and nothing about what it produced.
const tFor =
  (locale: Locale): Translator =>
  (key, params) =>
    translate(locale, key, params);

describe("canonical", () => {
  it("collapses the spellings a scrape produces of one value", () => {
    expect(canonical("Shop-Devs")).toBe(canonical("Shop Devs"));
    expect(canonical("shop devs")).toBe(canonical("Shop-Devs"));
  });

  it("keeps diacritics, which carry meaning in German", () => {
    expect(canonical("Prüfung")).not.toBe(canonical("Prufung"));
  });
});

describe("factFieldLabelKey", () => {
  it("names every field the schema allows", () => {
    // The exhaustiveness is enforced by the TYPE: FACT_FIELD_LABELS is a
    // Record<FactField, MessageKey>, so a fact field added to the contract
    // fails the typecheck until it is named here. This walks that map to prove
    // the second half — every entry resolves to its own key, so no field
    // reaches a German reader as English snake_case. A hand-written list would
    // have proved neither: its annotation rejects invalid names without
    // requiring the valid ones.
    const fields = Object.keys(FACT_FIELD_LABELS) as CompanyFact["field"][];
    expect(fields.length).toBeGreaterThan(0);
    for (const field of fields) {
      expect(factFieldLabelKey(field)).toBe(`co.factField.${field}`);
    }
  });
});

describe("factKinds", () => {
  const of = (
    id: string,
    field: CompanyFact["field"],
    value: string,
    over: Partial<CompanyFact> = {},
  ) => fact({ id, field, value, value_key: value, ...over });

  it("reads Offering, Market, Proof, Company, with one row per kind", () => {
    const groups = factKinds(
      [
        of("1", "phone", "+49 30 5550 100"),
        of("2", "partner", "Baltic Tooling"),
        of("3", "named_customer", "Arctos Marine"),
        of("4", "service", "Repair"),
        of("5", "product", "Valve block"),
        of("6", "founded_year", "1974"),
      ],
      "en",
    );
    expect(groups.map((g) => [g.id, g.kinds.map((k) => k.field)])).toEqual([
      ["offering", ["product", "service"]],
      ["market", ["named_customer"]],
      ["proof", ["partner"]],
      ["company", ["founded_year", "phone"]],
    ]);
  });

  it("orders values in the reader's alphabet and collapses none", () => {
    const facts = [
      of("1", "location", "Zwickau"),
      of("2", "location", "Ähtäri"),
      of("3", "location", "Bremen"),
      of("4", "location", "bremen", { confidence: 0.99 }),
    ];
    const [company] = factKinds(facts, "de");
    expect(company?.kinds[0]?.facts.map((f) => f.value)).toEqual([
      "Ähtäri",
      "bremen",
      "Bremen",
      "Zwickau",
    ]);
  });

  it("shows a field a newer server sent under Other", () => {
    const later = "award" as CompanyFact["field"];
    const groups = factKinds([of("1", later, "Best plant")], "en");
    expect(groups).toHaveLength(1);
    expect(groups[0]?.id).toBe("other");
    expect(groups[0]?.kinds[0]?.facts[0]?.value).toBe("Best plant");
    expect(tFor("en")(factKindLabelKey(later))).not.toBe("");
  });
});

describe("factChecks", () => {
  const read = (id: string, over: Partial<CompanyFact>) =>
    fact({ id, value_key: id, confidence: 0.9, ...over });
  const flagged = (facts: CompanyFact[]) =>
    factChecks(facts, "en").map((check) => [
      check.fact.id,
      factCheckLabel(check, tFor("en")),
    ]);

  it("lists suspect facts, then duplicates, then low confidence", () => {
    expect(
      flagged([
        read("low", { value: "Large enterprises", confidence: 0.49 }),
        read("sure", { value: "Mid-sized companies", confidence: 0.5 }),
        read("a", { field: "service", value: "Contract manufacturing" }),
        read("b", {
          field: "service",
          value: "Contract Manufacturing (series)",
          confidence: 0.8,
        }),
        read("odd", {
          field: "location",
          value: "+49 40 5550 1288",
          suspect_reason: "phone_shaped_location",
          confidence: 0.2,
        }),
      ]),
    ).toEqual([
      ["odd", "Looks like a phone number"],
      ["b", "Similar to Contract manufacturing"],
      ["low", "Low confidence"],
    ]);
  });

  it("flags one offering listed under two kinds on the less concrete kind", () => {
    expect(
      flagged([
        read("cap", { field: "capability", value: "NordView Platform" }),
        read("prod", {
          field: "product",
          value: "NordView platform",
          confidence: 0.6,
        }),
      ]),
    ).toEqual([["cap", "Also listed under Products"]]);
  });

  it.each([
    ["C++ development", "C# development"],
    ["Office (Munich)", "Office (Berlin)"],
    ["+30 % output", "-30 % output"],
    ["ISO 9001 (Hamburg)", "ISO 9001 (Bremen)"],
    ["Rated A++", "Rated A+++"],
    ["€5 million revenue", "$5 million revenue"],
    ["Umsatz 2024 -5 %", "Umsatz 2024 5 %"],
    ["Berlin 2 -30 °C", "Berlin 2 30 °C"],
    ["Umsatz 2024 -5 000,50 €", "Umsatz 2024 5 000,50 €"],
  ])("keeps %s and %s apart", (one, other) => {
    expect(
      flagged([read("1", { value: one }), read("2", { value: other })]),
    ).toEqual([]);
  });

  it.each([
    ["Contract manufacturing", "Contract Manufacturing (series)"],
    ["Shop-Devs", "shop devs"],
    ["ISO-9001", "ISO 9001"],
    ["C++ development", "C++-Development"],
    ["Growth – 30 % output", "Growth 30 % output"],
    ["€5 million revenue", "5 million € revenue"],
    ["10–20 employees", "10 -20 employees"],
    ["C ++", "C++"],
    ["C  \u00a0++", "C++"],
  ])("flags %s and %s as similar", (one, other) => {
    expect(
      flagged([read("1", { value: one }), read("2", { value: other })]),
    ).toHaveLength(1);
  });

  it.each([
    ["+49 30 1234", "49 30 1234"],
    ["+49 30 1234-0", "+49 30 1234 -0"],
  ])("flags the phone numbers %s and %s as similar", (one, other) => {
    const phone = { category: "company", field: "phone" } as const;
    expect(
      flagged([
        read("1", { ...phone, value: one }),
        read("2", { ...phone, value: other }),
      ]),
    ).toHaveLength(1);
  });

  it("reads a value with a long run of spaces without a stall", () => {
    const spaced = `C${" ".repeat(100_000)}++`;
    expect(
      flagged([read("1", { value: spaced }), read("2", { value: "C++" })]),
    ).toHaveLength(1);
  });

  it("flags the bare name when two qualified ones stand beside it", () => {
    expect(
      flagged([
        read("bare", { value: "Office" }),
        read("m", { value: "Office (Munich)" }),
        read("b", { value: "Office (Berlin)" }),
      ]).map(([id]) => id),
    ).toEqual(["bare"]);
  });

  it("drops the qualifier only inside one kind", () => {
    expect(
      flagged([
        read("cap", { field: "capability", value: "NordView (cloud)" }),
        read("prod", { field: "product", value: "NordView" }),
      ]),
    ).toEqual([]);
  });

  it("keeps the same name under a partner and a customer apart", () => {
    expect(
      flagged([
        read("p", { field: "partner", value: "Arctos Marine" }),
        read("c", { field: "named_customer", value: "Arctos Marine" }),
      ]),
    ).toEqual([]);
  });

  it("flags one of two equal facts, whichever order they arrive in", () => {
    const pair = [read("1", { value: "Rail" }), read("2", { value: "RAIL" })];
    expect(flagged(pair)).toEqual(flagged([...pair].reverse()));
    expect(flagged(pair)).toHaveLength(1);
  });

  it("never flags what a human confirmed or stated", () => {
    expect(
      flagged([
        read("said", { value: "Rail", source: "human", confidence: 0.1 }),
        read("agreed", {
          value: "Rail (freight)",
          verified_at: "2026-07-29T07:37:00Z",
          suspect_reason: "not_a_size",
          confidence: 0.1,
        }),
        read("listed", { field: "partner", value: "Baltic Tooling" }),
      ]),
    ).toEqual([]);
  });

  describe("a verdict on one of a similar pair", () => {
    const confirmed = {
      source: "human",
      verified_at: "2026-07-29T07:37:00Z",
    } as const;
    const pairs: [string, Partial<CompanyFact>, Partial<CompanyFact>][] = [
      [
        "one kind",
        { field: "service", value: "Contract manufacturing" },
        {
          field: "service",
          value: "Contract manufacturing (series)",
          confidence: 0.8,
        },
      ],
      [
        "two kinds of offering",
        { field: "product", value: "NordView platform" },
        { field: "capability", value: "NordView platform" },
      ],
    ];

    it.each(pairs)("settles %s when it confirms the flagged one", (_, a, b) => {
      expect(flagged([read("a", a), read("b", b)]).map(([id]) => id)).toEqual([
        "b",
      ]);
      expect(
        flagged([read("a", a), read("b", { ...b, ...confirmed })]),
      ).toEqual([]);
    });

    it.each(pairs)(
      "leaves the flagged one of %s when it confirms the other",
      (_, a, b) => {
        expect(
          flagged([read("a", { ...a, ...confirmed }), read("b", b)]).map(
            ([id]) => id,
          ),
        ).toEqual(["b"]);
      },
    );

    it("does not flag a good fact once its suspect twin is confirmed", () => {
      const odd = {
        value: "Rail (freight)",
        suspect_reason: "not_a_size",
        confidence: 1,
      } as const;
      const good = read("good", { value: "Rail", confidence: 0.6 });
      expect(flagged([read("odd", odd), good]).map(([id]) => id)).toEqual([
        "odd",
      ]);
      expect(flagged([read("odd", { ...odd, ...confirmed }), good])).toEqual(
        [],
      );
    });
  });

  it("does not call an unrecorded confidence low", () => {
    expect(flagged([read("1", { confidence: null })])).toEqual([]);
  });

  it("does not compare a good fact with a suspect one", () => {
    expect(
      flagged([
        read("odd", { value: "Rail", suspect_reason: "not_a_size" }),
        read("ok", { value: "Rail", confidence: 0.6 }),
      ]).map(([id]) => id),
    ).toEqual(["odd"]);
  });
});

describe("factMatches", () => {
  const customer = fact({ field: "named_customer", value: "Präzision-Werk" });

  it("matches the value, folded, and either name of its kind", () => {
    const t = tFor("en");
    expect(factMatches(customer, "prazision werk", t)).toBe(true);
    expect(factMatches(customer, "customers", t)).toBe(true);
    expect(factMatches(customer, "customer prä", t)).toBe(true);
    expect(factMatches(customer, "partner", t)).toBe(false);
  });

  it("matches every fact while nothing is typed", () => {
    expect(factMatches(customer, "  ", tFor("en"))).toBe(true);
  });
});
