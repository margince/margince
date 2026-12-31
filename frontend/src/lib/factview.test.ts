import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { type Locale, type Translator, translate } from "../i18n";
import {
  canonical,
  FACT_FIELD_LABELS,
  factCheckLabel,
  factChecks,
  factFieldLabelKey,
  factKindLabelKey,
  factKinds,
  factMatches,
  groupFacts,
} from "./factview";

type CompanyFact = components["schemas"]["CompanyFact"];

function fact(over: Partial<CompanyFact> = {}): CompanyFact {
  return {
    // The stored row's id, so a claim written from this fact can cite
    // something the reader can open.
    id: "00000000-0000-4000-8000-000000000001",
    category: "market",
    field: "served_industry",
    value: "E-Commerce",
    value_key: "e-commerce",
    source: "site_read",
    captured_by: "agent:site-read",
    updated_at: "2026-07-29T07:37:00Z",
    ...over,
  };
}

// The real catalogue lookup, not a stub: the ordering cases below turn on what
// a label actually SAYS in German, so a double that returned the key would
// prove the sort ran and nothing about what it produced.
const tFor =
  (locale: Locale): Translator =>
  (key, params) =>
    translate(locale, key, params);

const values = (groups: ReturnType<typeof groupFacts>, category: string) =>
  groups.find((g) => g.category === category)?.facts.map((f) => f.value) ?? [];

const fields = (groups: ReturnType<typeof groupFacts>, category: string) =>
  groups.find((g) => g.category === category)?.facts.map((f) => f.field) ?? [];

describe("canonical", () => {
  it("collapses the spellings a scrape produces of one value", () => {
    expect(canonical("Shop-Devs")).toBe(canonical("Shop Devs"));
    expect(canonical("shop devs")).toBe(canonical("Shop-Devs"));
  });

  it("keeps diacritics, which carry meaning in German", () => {
    expect(canonical("Prüfung")).not.toBe(canonical("Prufung"));
  });
});

describe("groupFacts", () => {
  it("shows one row for two spellings of the same fact", () => {
    const groups = groupFacts(
      [fact({ value: "Shop Devs" }), fact({ value: "Shop-Devs" })],
      tFor("en"),
      "en",
    );
    expect(values(groups, "market")).toHaveLength(1);
  });

  it("keeps the same value under two different fields apart", () => {
    // A company can genuinely be both a partner and a named customer, and the
    // field is what distinguishes the two statements.
    const groups = groupFacts(
      [
        fact({ category: "signal", field: "partner", value: "bitExpert" }),
        fact({
          category: "signal",
          field: "named_customer",
          value: "bitExpert",
        }),
      ],
      tFor("en"),
      "en",
    );
    expect(values(groups, "signal")).toHaveLength(2);
  });

  it("collapses one offering listed as product, service and capability", () => {
    const groups = groupFacts(
      [
        fact({ category: "offering", field: "capability", value: "PaaS" }),
        fact({ category: "offering", field: "service", value: "PaaS" }),
        fact({ category: "offering", field: "product", value: "PaaS" }),
      ],
      tFor("en"),
      "en",
    );
    const offering = groups.find((g) => g.category === "offering");
    expect(offering?.facts).toHaveLength(1);
    // Product is the most concrete of the three, so it is the one kept.
    expect(offering?.facts[0].field).toBe("product");
  });

  it("collapses on the server's key, which is what real values need", () => {
    // Facts read off a site are "Name - what it does". The server already
    // normalized the name into value_key; recomputing identity from the whole
    // displayed string left these as two rows, so the collapse did nothing on
    // exactly the shape production sends.
    const groups = groupFacts(
      [
        fact({
          category: "offering",
          field: "product",
          value: "Frontic - Commerce platform",
          value_key: "frontic",
        }),
        fact({
          category: "offering",
          field: "service",
          value: "Frontic - Storefront delivery",
          value_key: "frontic",
        }),
      ],
      tFor("en"),
      "en",
    );
    expect(groups.find((g) => g.category === "offering")?.facts).toHaveLength(
      1,
    );
  });

  it("keeps a human value even when a machine one holds the better field", () => {
    // Product outranks service, and a human outranks a machine. Applying the
    // field rank first let a site read's product hide a human's service for
    // the same offering, which is machine over human.
    const groups = groupFacts(
      [
        fact({
          category: "offering",
          field: "product",
          value: "PaaS",
          source: "site_read",
          confidence: 0.9,
        }),
        fact({
          category: "offering",
          field: "service",
          value: "PaaS",
          source: "human",
        }),
      ],
      tFor("en"),
      "en",
    );
    const offering = groups.find((g) => g.category === "offering");
    expect(offering?.facts).toHaveLength(1);
    expect(offering?.facts[0].source).toBe("human");
  });

  it("keeps a human-held value over a more confident machine one", () => {
    const groups = groupFacts(
      [
        fact({ value: "E-Commerce", source: "site_read", confidence: 0.9 }),
        fact({ value: "e commerce", source: "human", confidence: 0.1 }),
      ],
      tFor("en"),
      "en",
    );
    expect(groups[0].facts[0].source).toBe("human");
  });

  it("orders the most confident fact first", () => {
    const groups = groupFacts(
      [
        fact({ value: "Agenturen", confidence: 0.2 }),
        fact({ value: "Shopbetreiber", confidence: 0.9 }),
      ],
      tFor("en"),
      "en",
    );
    expect(values(groups, "market")[0]).toBe("Shopbetreiber");
  });

  it("orders categories the same way every time", () => {
    const groups = groupFacts(
      [
        fact({ category: "signal", field: "technology", value: "Redis" }),
        fact({ category: "company", field: "phone", value: "+49 30 1" }),
        fact({ category: "offering", field: "product", value: "Frontic" }),
      ],
      tFor("en"),
      "en",
    );
    expect(groups.map((g) => g.category)).toEqual([
      "company",
      "offering",
      "signal",
    ]);
  });

  it("omits a category with no facts rather than drawing an empty heading", () => {
    const groups = groupFacts([fact({ category: "market" })], tFor("en"), "en");
    expect(groups.map((g) => g.category)).toEqual(["market"]);
  });

  it("breaks a field tie on the label the reader SEES, not the wire name", () => {
    // English labels sort like the identifiers: "Contact email" before "Founded".
    // German labels sort the other way round: "Gegründet" before "Kontakt-E-Mail".
    const tie = [
      fact({
        category: "company",
        field: "contact_email",
        value: "info@example.com",
        value_key: "info@example.com",
      }),
      fact({
        category: "company",
        field: "founded_year",
        value: "2014",
        value_key: "2014",
      }),
    ];
    expect(fields(groupFacts(tie, tFor("en"), "en"), "company")).toEqual([
      "contact_email",
      "founded_year",
    ]);
    expect(fields(groupFacts(tie, tFor("de"), "de"), "company")).toEqual([
      "founded_year",
      "contact_email",
    ]);
  });

  it("breaks a value tie in the READER's alphabet, not in code units", () => {
    // Both values are rendered, so the tiebreaker is a list a contact scans.
    // Code-unit order puts every accented vowel after Z, which is why a German
    // reader used to find "Ähnliche Marken" below "Zielgruppe" — the two
    // orderings disagree here, and only one of them is what the reader expects.
    const tie = [
      fact({ value: "Zielgruppe", value_key: "zielgruppe" }),
      fact({ value: "Ähnliche Marken", value_key: "ahnliche-marken" }),
      fact({ value: "Absatzmarkt", value_key: "absatzmarkt" }),
    ];
    expect(values(groupFacts(tie, tFor("de"), "de"), "market")).toEqual([
      "Absatzmarkt",
      "Ähnliche Marken",
      "Zielgruppe",
    ]);
  });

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
        read("read", { value: "rail", confidence: 1 }),
      ]).map(([id]) => id),
    ).toEqual(["read"]);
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
