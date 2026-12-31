import type { components } from "../api/schema";
import { confidenceLevel } from "../design-system/trust";
import {
  forReader,
  holdsEveryWord,
  searchWords,
  stable,
} from "../format/collate";
import type { Locale, Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { labelFor } from "./labelfor";

type CompanyFact = components["schemas"]["CompanyFact"];
type FactField = CompanyFact["field"];
type FactCategory = CompanyFact["category"];
type FactSuspectReason = NonNullable<CompanyFact["suspect_reason"]>;

/**
 * canonical is the form two spellings of one fact share.
 *
 * Case, punctuation and spacing carry no meaning in a scraped value, so
 * "Shop-Devs", "Shop Devs" and "shop devs" collapse to one key. Diacritics are
 * deliberately KEPT: in German they distinguish real words, and folding them
 * would merge facts that differ.
 */
export function canonical(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();
}

/** FACT_FIELD_LABELS names every fact field in the reader's language.
 *
 * The profile-field map in coldfieldlabels.ts covers a different vocabulary.
 * So a fact field fell through its fallback and rendered as raw English
 * snake_case ("served industry", "company size") inside an otherwise German page.
 */
export const FACT_FIELD_LABELS: Record<FactField, MessageKey> = {
  founded_year: "co.factField.founded_year",
  employee_range: "co.factField.employee_range",
  phone: "co.factField.phone",
  contact_email: "co.factField.contact_email",
  location: "co.factField.location",
  service: "co.factField.service",
  product: "co.factField.product",
  capability: "co.factField.capability",
  served_industry: "co.factField.served_industry",
  company_size: "co.factField.company_size",
  geography: "co.factField.geography",
  language: "co.factField.language",
  certification: "co.factField.certification",
  partner: "co.factField.partner",
  named_customer: "co.factField.named_customer",
  technology: "co.factField.technology",
  quantified_outcome: "co.factField.quantified_outcome",
  mail_provider: "co.factField.mail_provider",
  email_security: "co.factField.email_security",
  hosting_provider: "co.factField.hosting_provider",
  operated_service: "co.factField.operated_service",
};

export function factFieldLabelKey(field: FactField): MessageKey {
  return labelFor(FACT_FIELD_LABELS, field);
}

/** FACT_KIND_LABELS names each field as a row of many values: "Products". */
const FACT_KIND_LABELS: Record<FactField, MessageKey> = {
  ...FACT_FIELD_LABELS,
  location: "co.factKind.location",
  service: "co.factKind.service",
  product: "co.factKind.product",
  capability: "co.factKind.capability",
  served_industry: "co.factKind.served_industry",
  company_size: "co.factKind.company_size",
  geography: "co.factKind.geography",
  language: "co.factKind.language",
  certification: "co.factKind.certification",
  partner: "co.factKind.partner",
  named_customer: "co.factKind.named_customer",
  quantified_outcome: "co.factKind.quantified_outcome",
};

export function factKindLabelKey(field: FactField): MessageKey {
  return labelFor(FACT_KIND_LABELS, field);
}

/** FACT_CATEGORY_LABELS names every fact category in the reader's language. */
export const FACT_CATEGORY_LABELS: Record<FactCategory, MessageKey> = {
  company: "company.factCategory.company",
  offering: "company.factCategory.offering",
  market: "company.factCategory.market",
  signal: "company.factCategory.signal",
};

export function factCategoryLabelKey(category: FactCategory): MessageKey {
  return labelFor(FACT_CATEGORY_LABELS, category);
}

/** One offering is often read as all three; the most concrete one ranks first. */
const OFFERING_RANK: Partial<Record<FactField, number>> = {
  product: 0,
  service: 1,
  capability: 2,
};

/** The order every category-grouped fact list reads in, company outward. */
export const FACT_CATEGORY_ORDER: FactCategory[] = [
  "company",
  "offering",
  "market",
  "signal",
];

export type FactKindGroupId =
  | "offering"
  | "market"
  | "proof"
  | "company"
  | "other";

export type FactKind = { field: FactField; facts: CompanyFact[] };
export type FactKindGroup = { id: FactKindGroupId; kinds: FactKind[] };

const FACT_KIND_GROUPS: readonly Readonly<{
  id: FactKindGroupId;
  fields: readonly FactField[];
}>[] = [
  { id: "offering", fields: ["product", "service", "capability"] },
  {
    id: "market",
    fields: [
      "named_customer",
      "served_industry",
      "geography",
      "company_size",
      "language",
    ],
  },
  { id: "proof", fields: ["certification", "partner", "quantified_outcome"] },
  {
    id: "company",
    fields: [
      "founded_year",
      "employee_range",
      "location",
      "phone",
      "contact_email",
    ],
  },
];

const FACT_KIND_GROUP_LABELS: Record<FactKindGroupId, MessageKey> = {
  offering: "company.factCategory.offering",
  market: "company.factCategory.market",
  proof: "co.factGroup.proof",
  company: "company.factCategory.company",
  other: "co.factGroup.other",
};

export function factKindGroupLabelKey(id: FactKindGroupId): MessageKey {
  return FACT_KIND_GROUP_LABELS[id];
}

/**
 * factKinds arranges every given fact as one row per kind, under four groups.
 * A field this build does not place goes under "other", so it still shows.
 */
export function factKinds(
  facts: readonly CompanyFact[],
  locale: Locale,
): FactKindGroup[] {
  const byField = new Map<FactField, CompanyFact[]>();
  for (const fact of facts) {
    byField.set(fact.field, [...(byField.get(fact.field) ?? []), fact]);
  }
  const placed = new Set(FACT_KIND_GROUPS.flatMap((group) => group.fields));
  const groups = [
    ...FACT_KIND_GROUPS,
    {
      id: "other" as const,
      fields: [...byField.keys()]
        .filter((field) => !placed.has(field))
        .sort(stable),
    },
  ];
  return groups
    .map(({ id, fields }) => ({
      id,
      kinds: fields.flatMap((field) => {
        const held = byField.get(field);
        return held
          ? [{ field, facts: held.sort((a, b) => byValue(a, b, locale)) }]
          : [];
      }),
    }))
    .filter((group) => group.kinds.length > 0);
}

function byValue(a: CompanyFact, b: CompanyFact, locale: Locale): number {
  return forReader(a.value, b.value, locale) || stable(a.id, b.id);
}

/** Whether a human confirmed this fact or stated it. */
export function isConfirmedFact(fact: CompanyFact): boolean {
  return fact.source === "human" || Boolean(fact.verified_at);
}

export type FactCheckReason =
  | { kind: "suspect"; reason: FactSuspectReason }
  // `of` is the fact that stays unflagged; its `field` differs from the
  // flagged one's when the same offering is listed under two kinds.
  | { kind: "duplicate"; of: CompanyFact }
  | { kind: "lowConfidence" };

export type FactCheck = { fact: CompanyFact; reason: FactCheckReason };

const FACT_SUSPECT_LABELS: Record<FactSuspectReason, MessageKey> = {
  phone_shaped_location: "co.factSuspect.phoneShapedLocation",
  not_a_phone: "co.factSuspect.notAPhone",
  not_a_year: "co.factSuspect.notAYear",
  not_an_email: "co.factSuspect.notAnEmail",
  not_a_size: "co.factSuspect.notASize",
};

/** The reason in the reader's words, for the fact it was given for. */
export function factCheckLabel(
  { fact, reason }: FactCheck,
  t: Translator,
): string {
  switch (reason.kind) {
    case "suspect":
      return t(labelFor(FACT_SUSPECT_LABELS, reason.reason));
    case "duplicate":
      return reason.of.field === fact.field
        ? t("co.factCheck.similar", { value: reason.of.value })
        : t("co.factCheck.alsoUnder", {
            kind: t(factKindLabelKey(reason.of.field)),
          });
    case "lowConfidence":
      return t("evidence.confidence.low");
  }
}

const CHECK_ORDER: Record<FactCheckReason["kind"], number> = {
  suspect: 0,
  duplicate: 1,
  lowConfidence: 2,
};

/**
 * factChecks lists the machine-read facts a reader should look at, each with
 * its most pressing reason: suspect first, then duplicates, then low confidence.
 */
export function factChecks(
  facts: readonly CompanyFact[],
  locale: Locale,
): FactCheck[] {
  const kinds = byKindAndName(facts);
  const sameOffering = bestByKey(facts, sameOfferingKey);
  const reasonFor = (fact: CompanyFact): FactCheckReason | undefined => {
    if (fact.suspect_reason) {
      return { kind: "suspect", reason: fact.suspect_reason };
    }
    const listedTwice = sameOffering.get(sameOfferingKey(fact) ?? "");
    const best =
      bestTwin(fact, kinds.get(kindAndName(fact)) ?? []) ??
      (listedTwice === fact ? undefined : listedTwice);
    if (best) {
      return { kind: "duplicate", of: best };
    }
    return confidenceLevel(fact.confidence) === "low"
      ? { kind: "lowConfidence" }
      : undefined;
  };
  return facts
    .filter((fact) => !isConfirmedFact(fact))
    .flatMap((fact) => {
      const reason = reasonFor(fact);
      return reason ? [{ fact, reason }] : [];
    })
    .sort(
      (a, b) =>
        CHECK_ORDER[a.reason.kind] - CHECK_ORDER[b.reason.kind] ||
        byValue(a.fact, b.fact, locale),
    );
}

const TRAILING_QUALIFIER = / ?\([^()]*\) ?$/;

// First of all, so no pattern below looks across an unbounded run of spaces.
function singleSpaced(value: string): string {
  return value.replace(/\s+/g, " ");
}

// `canonical` drops every sign, and here a sign beside a word or number tells
// two facts apart: "C++" and "C#", "+30 %" and "-30 %".
const WORD = /[\p{L}\p{N}]+/u;
// "C++", "C ++", "C#" and "50+", but not "Sales + service" or "No. #5".
const PLUSES = /(?<=[\p{L}\p{N}] ?)\+{2,}/u;
const PLUS = /(?<=[\p{L}\p{N}])\+(?![\p{L}\p{N}+])/u;
const HASH = /(?<=[\p{L}\p{N}])#|(?<=[\p{L}\p{N}] ?)#(?! ?[\p{L}\p{N}])/u;
// "+30 %" and "-30 %", but not the dash of a range: "10-20" or "10 -20".
const POSITIVE = /(?<![\p{L}\p{N}])\+(?=\p{N})/u;
const NEGATIVE = /(?<![\p{L}\p{N}]|\p{N} )[-−–](?=\p{N})/u;
// After a number, only a unit tells a sign from the dash of a range: "2024 -5 %".
const NEGATIVE_AMOUNT =
  /(?<![\p{L}\p{N}])[-−–](?=\p{N}+(?:[., ]\p{N}+)* ?[%°\p{Sc}])/u;
const COMPARISON = /[<>≤≥±](?= ?\p{N})/u;
const PERCENT = /(?<=\p{N} ?)%/u;
const CURRENCY = /\p{Sc}/u;
const TELLING_PARTS = new RegExp(
  [
    WORD,
    PLUSES,
    PLUS,
    HASH,
    POSITIVE,
    NEGATIVE,
    NEGATIVE_AMOUNT,
    COMPARISON,
    PERCENT,
    CURRENCY,
  ]
    .map((part) => part.source)
    .join("|"),
  "gu",
);

function tellingName(value: string, field: FactField): string {
  // A phone number is its digits, however they are grouped.
  if (field === "phone") return canonical(value).replaceAll(" ", "");
  const parts = singleSpaced(value).toLowerCase().match(TELLING_PARTS) ?? [];
  // "€5" and "5 €" are one amount, so the currency has one place.
  return [
    ...parts.filter((part) => !CURRENCY.test(part)),
    ...parts.filter((part) => CURRENCY.test(part)),
  ]
    .join(" ")
    .replace(/[−–]/g, "-");
}

function bareName(fact: CompanyFact): string {
  const value = singleSpaced(fact.value);
  return (
    tellingName(value.replace(TRAILING_QUALIFIER, ""), fact.field) ||
    tellingName(fact.value, fact.field)
  );
}

function kindAndName(fact: CompanyFact): string {
  return `${fact.field} ${bareName(fact)}`;
}

function byKindAndName(
  facts: readonly CompanyFact[],
): Map<string, CompanyFact[]> {
  const kinds = new Map<string, CompanyFact[]>();
  for (const fact of facts) {
    const key = kindAndName(fact);
    kinds.set(key, [...(kinds.get(key) ?? []), fact]);
  }
  return kinds;
}

// The best fact that says what this one says and outranks it. Two different
// qualifiers name two things, so one is dropped only against a bare name.
function bestTwin(
  fact: CompanyFact,
  sameName: readonly CompanyFact[],
): CompanyFact | undefined {
  const full = tellingName(fact.value, fact.field);
  const bare = bareName(fact);
  return sameName
    .filter((other) => {
      const name = tellingName(other.value, other.field);
      return (
        name !== "" &&
        !other.suspect_reason &&
        (name === full || name === bare || full === bare) &&
        outranks(other, fact)
      );
    })
    .reduce<CompanyFact | undefined>(
      (best, other) => (best && outranks(best, other) ? best : other),
      undefined,
    );
}

function sameOfferingKey(fact: CompanyFact): string | undefined {
  return fact.field in OFFERING_RANK
    ? tellingName(fact.value, fact.field) || undefined
    : undefined;
}

// The one fact per key that is never the duplicate. A suspect fact never
// stands for its key: it would send the reader to the wrong value.
function bestByKey(
  facts: readonly CompanyFact[],
  keyOf: (fact: CompanyFact) => string | undefined,
): Map<string, CompanyFact> {
  const best = new Map<string, CompanyFact>();
  for (const fact of facts) {
    const key = keyOf(fact);
    if (!key || fact.suspect_reason) continue;
    const held = best.get(key);
    if (!held || outranks(fact, held)) best.set(key, fact);
  }
  return best;
}

// Not confirmed first: then confirming the flagged fact flags its twin instead.
function outranks(a: CompanyFact, b: CompanyFact): boolean {
  const byRank =
    (OFFERING_RANK[a.field] ?? 0) - (OFFERING_RANK[b.field] ?? 0) ||
    (b.confidence ?? 0) - (a.confidence ?? 0) ||
    b.value.length - a.value.length ||
    stable(a.id, b.id);
  return byRank < 0;
}

/** Whether every word typed is in the fact's value or its kind's name. */
export function factMatches(
  fact: CompanyFact,
  query: string,
  t: Translator,
): boolean {
  return holdsEveryWord(searchWords(query), [
    fact.value,
    t(factFieldLabelKey(fact.field)),
    t(factKindLabelKey(fact.field)),
  ]);
}
