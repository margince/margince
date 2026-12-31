// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { profileFieldLabel } from "../../format/companyprofilelabels";
import { type Translator, useT } from "../../i18n";
import { useCompanyProfileFields } from "./evidenceverdict";

type Company = components["schemas"]["Company"];
type ProfileField = components["schemas"]["CompanyProfileField"];
type ProfileFieldKey = components["parameters"]["ProfileFieldKey"];

/** `description` is a column of the company; every other field is a profile field. */
export type NarrativeKey = "description" | ProfileFieldKey;

/** What the company sells and how, then who buys it and why, in reading order. */
export const NARRATIVE_SIDES = {
  sells: [
    "description",
    "offer_summary",
    "value_proposition",
    "usp",
    "sales_motion",
    "history",
  ],
  buys: [
    "icp",
    "buying_center",
    "customer_pains",
    "desired_outcomes",
    "buying_intents",
    "common_objections",
  ],
} as const satisfies Record<string, readonly NarrativeKey[]>;

export type NarrativeSide = keyof typeof NARRATIVE_SIDES;

export type NarrativeField = Readonly<{
  key: NarrativeKey;
  side: NarrativeSide;
  label: string;
  value: string;
  /** The stored row, absent for the description and for a field nobody filled. */
  row?: ProfileField;
}>;

/** The company in its own words, parted into the fields that hold text and the empty ones. */
export function useNarrative(company: Company) {
  const t = useT();
  const query = useCompanyProfileFields(company.id);
  const all = narrativeFields(company, query.data ?? [], t);
  return {
    query,
    loaded: query.isSuccess,
    filled: all.filter((field) => field.value !== ""),
    missing: all.filter((field) => field.value === ""),
  };
}

export function narrativeFields(
  company: Pick<Company, "description">,
  rows: readonly ProfileField[],
  t: Translator,
): NarrativeField[] {
  const repeated = repeatsDescription(
    "offer_summary",
    rows,
    company.description,
  );
  return (["sells", "buys"] as const).flatMap((side) =>
    NARRATIVE_SIDES[side]
      .filter((key) => !(key === "description" && repeated))
      .map((key): NarrativeField => {
        if (key === "description") {
          return {
            key,
            side,
            label: t("co.description.label"),
            value: company.description?.trim() ?? "",
          };
        }
        const row = rows.find((one) => one.field === key);
        return {
          key,
          side,
          label: profileFieldLabel(key, t),
          value: row?.value.trim() ?? "",
          row,
        };
      }),
  );
}

// Matching stored text appears once, with the offer's editor and evidence.
// A distinct description remains visible beside the offer.
export function repeatsDescription(
  field: NarrativeKey,
  fields: readonly { field: string; value: string }[],
  description: string | null | undefined,
): boolean {
  const offer = fields.find((one) => one.field === field)?.value.trim();
  return field === "offer_summary" && !!offer && offer === description?.trim();
}

// A site read fills these fields from the website only and leaves out what the
// site does not state. So after a finished read, an empty field is not on it.
export function emptyReason(
  status: components["schemas"]["SiteReadReport"]["status"] | null | undefined,
): "co.narrative.notOnSite" | "co.narrative.notReadYet" {
  return status === "done" || status === "partial"
    ? "co.narrative.notOnSite"
    : "co.narrative.notReadYet";
}
