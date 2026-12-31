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

// How the facts read off a company's website are arranged for display.
//
// The reader's problem is volume, not shortage: one real account returns
// ninety-odd rows, in which "Shop Devs" and "Shop-Devs" are two entries and
// the same platform is listed under product, service and capability. Rendered
// flat and unranked, the card buries the page and the reader stops believing
// any of it.
//
// Grouping by canonical value is what collapses those, so this module is
// presentation: it decides what the reader sees ONE of, and in what order.
// The server is the authority on which facts exist and it is being taught the
// same canonical form; once it is, this stays correct and simply has nothing
// left to collapse.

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
export const FACT_KIND_LABELS: Record<FactField, MessageKey> = {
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

/**
 * OFFERING_RANK breaks the tie when one offering is filed under several fields.
 *
 * A company that sells a platform lists it as a product, a service and a
 * capability across its own pages, and all three land as separate facts. The
 * reader wants the thing once, named the most concrete way it was found.
 */
const OFFERING_RANK: Partial<Record<FactField, number>> = {
  product: 0,
  service: 1,
  capability: 2,
};

export type FactGroup = {
  category: FactCategory;
  facts: CompanyFact[];
};

/** The order every category-grouped fact list reads in, company outward. */
export const FACT_CATEGORY_ORDER: FactCategory[] = [
  "company",
  "offering",
  "market",
  "signal",
];

/** better reports whether `a` should survive a collapse against `b`. */
function better(a: CompanyFact, b: CompanyFact): boolean {
  // A human-held value outranks anything a read proposed, whatever the model
  // scored it and whatever field it was filed under: somebody looked at this
  // one. This has to be decided BEFORE the offering rank, or a site read's
  // `product` silently hides a human's `service` for the same offering —
  // machine over human, which is the one ordering this must never produce.
  if ((a.source === "human") !== (b.source === "human")) {
    return a.source === "human";
  }
  const rankA = OFFERING_RANK[a.field] ?? 0;
  const rankB = OFFERING_RANK[b.field] ?? 0;
  if (rankA !== rankB) {
    return rankA < rankB;
  }
  const confA = a.confidence ?? 0;
  const confB = b.confidence ?? 0;
  if (confA !== confB) {
    return confA > confB;
  }
  // Same rank, same confidence: the longer value is the more specific one, and
  // the one a reader learns more from.
  return a.value.length > b.value.length;
}

/**
 * groupFacts collapses duplicate spellings and orders what is left.
 *
 * Facts collapse within a category, not across the whole set: a company that
 * is both a `partner` and a `named_customer` is two true statements, and the
 * categories are what keep them apart. Inside `offering` the collapse spans
 * fields, because product/service/capability are three ways of saying the one
 * thing (see OFFERING_RANK); elsewhere the field is part of the identity.
 */
// listFacts groups and orders EVERY stored row, collapsing nothing.
//
// It is groupFacts' sibling, and the difference is the whole point. groupFacts
// answers "what does this company say", where three spellings of one offering
// are one answer and showing all three is noise. listFacts answers "what rows
// does this record hold", which is the question a surface that can DELETE a row
// has to be asking: the collapse drops the losing duplicates entirely, so a
// reader who removes the winner watches a row they never saw take its place,
// having deleted something and apparently changed nothing.
//
// Category ordering and the within-category sort are shared, because those are
// about reading rather than about identity.
export function listFacts(
  facts: readonly CompanyFact[],
  t: Translator,
  locale: Locale,
): FactGroup[] {
  const groups = new Map<FactCategory, CompanyFact[]>();
  for (const fact of facts) {
    groups.set(fact.category, [...(groups.get(fact.category) ?? []), fact]);
  }
  return FACT_CATEGORY_ORDER.filter((category) => groups.has(category)).map(
    (category) => ({
      category,
      facts: [...(groups.get(category) ?? [])].sort((a, b) =>
        order(a, b, t, locale),
      ),
    }),
  );
}

export function groupFacts(
  facts: readonly CompanyFact[],
  t: Translator,
  locale: Locale,
): FactGroup[] {
  const groups = new Map<FactCategory, Map<string, CompanyFact>>();
  for (const fact of facts) {
    const byKey = groups.get(fact.category) ?? new Map();
    groups.set(fact.category, byKey);
    // The SERVER's value_key is the identity whenever it sent one. Facts read
    // off a real site are "Name - what it does", and the server keys them on
    // the normalized name before that separator; recomputing from the whole
    // displayed string left "Frontic - Commerce platform" and "Frontic -
    // Storefront delivery" as two rows, so the collapse this module exists for
    // did nothing on exactly the shape production sends. canonical() remains
    // the fallback for a fact that carries no key.
    const identity = fact.value_key?.trim() || canonical(fact.value);
    // Inside offering the field drops out of the identity so the three
    // spellings of one offering meet; everywhere else it stays part of it.
    const key =
      fact.category === "offering" ? identity : `${fact.field} ${identity}`;
    const held = byKey.get(key);
    if (!held || better(fact, held)) {
      byKey.set(key, fact);
    }
  }
  return FACT_CATEGORY_ORDER.filter((category) => groups.has(category)).map(
    (category) => ({
      category,
      facts: [...(groups.get(category) ?? new Map()).values()].sort((a, b) =>
        order(a, b, t, locale),
      ),
    }),
  );
}

// Within a category: the most confident first, then by field and value.
//
// Both are RENDERED in the group, so the tiebreaker is a list a contact scans
// and it orders in that reader's own alphabet. Two things follow, and the field
// half is the one that is easy to get half right:
//
//   - The field sorts by its TRANSLATED LABEL, not by the wire identifier. The
//     row draws `t(factFieldLabelKey(field))`, so identifier order is an order
//     in words the reader never sees. In German, "Kontakt-E-Mail" sorts after
//     "Gegründet", the other way round from `contact_email` and `founded_year`.
//   - Both halves go through `forReader`, because code-unit order puts every
//     accented vowel after Z: "Ähnliche Marken" below "Zielgruppe".
//
// Two facts of equal confidence with the same label and value are the same
// fact, so this is still a total order on what a reader can tell apart.
function order(
  a: CompanyFact,
  b: CompanyFact,
  t: Translator,
  locale: Locale,
): number {
  const conf = (b.confidence ?? 0) - (a.confidence ?? 0);
  if (conf !== 0) {
    return conf;
  }
  return (
    forReader(
      t(factFieldLabelKey(a.field)),
      t(factFieldLabelKey(b.field)),
      locale,
    ) || forReader(a.value, b.value, locale)
  );
}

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
  const sameKind = bestByKey(facts, sameKindKey);
  const sameOffering = bestByKey(facts, sameOfferingKey);
  const reasonFor = (fact: CompanyFact): FactCheckReason | undefined => {
    if (fact.suspect_reason) {
      return { kind: "suspect", reason: fact.suspect_reason };
    }
    const best = [
      sameKind.get(sameKindKey(fact) ?? ""),
      sameOffering.get(sameOfferingKey(fact) ?? ""),
    ].find((one) => one !== undefined && one !== fact);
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

const TRAILING_QUALIFIER = /\s*\([^()]*\)\s*$/;

// A value with no letter or digit has no canonical form to share.
function sameKindKey(fact: CompanyFact): string | undefined {
  const name =
    canonical(fact.value.replace(TRAILING_QUALIFIER, "")) ||
    canonical(fact.value);
  return name ? `${fact.field} ${name}` : undefined;
}

function sameOfferingKey(fact: CompanyFact): string | undefined {
  return fact.field in OFFERING_RANK
    ? canonical(fact.value) || undefined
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
    if (!key || (fact.suspect_reason && !isConfirmedFact(fact))) continue;
    const held = best.get(key);
    if (!held || outranks(fact, held)) best.set(key, fact);
  }
  return best;
}

function outranks(a: CompanyFact, b: CompanyFact): boolean {
  if (isConfirmedFact(a) !== isConfirmedFact(b)) return isConfirmedFact(a);
  if (better(a, b) !== better(b, a)) return better(a, b);
  return stable(a.id, b.id) < 0;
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
