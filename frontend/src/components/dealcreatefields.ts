// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createElement } from "react";
import type { components } from "../api/schema";
import { ProbabilityRing } from "../design-system/probabilityring";
import { Voice } from "../design-system/voice";
import { monthEndAfter, todayIn } from "../format/calendarday";
import { formatMoneyWhole, formatPercent } from "../format/format";
import { typedMinorUnits } from "../format/minorunits";
import { useLocale, useT } from "../i18n";
import {
  acquisitionOptions,
  useAcquisitionSources,
} from "../lib/acquisitionsources.queries";
import { useLeadingCurrencies } from "../lib/leadingcurrencies";
import { useViewerZone } from "../lib/viewerzone";
import type { CreateField } from "./create";
import type { FormSection } from "./create.fields";
import { amountField, currencyField } from "./currencyfield";
import {
  partnerFields,
  useNoPartnersYet,
  usePartnerOptions,
} from "./dealpartnerfields";
import {
  type ProjectOwnerPicker,
  projectOwnerField,
} from "./projectownerfield";

type Stage = components["schemas"]["Stage"];

const DEAL_DETAILS: FormSection = {
  key: "details",
  label: "create.moreDetails",
  fold: true,
};

/**
 * The fields every New deal form shares. `head` is what makes a deal: value,
 * stage with its usual chance, close and owner. `details` fold under More
 * details. A caller puts its own fields (company, project) around them.
 */
export function useDealCreateFields(
  owner: ProjectOwnerPicker,
  stages: readonly Stage[],
  opts: Readonly<{
    partners?: { value: string; label: string }[];
    initialStage?: string;
  }> = {},
): { head: CreateField[]; details: CreateField[] } {
  const t = useT();
  const { locale } = useLocale();
  const leading = useLeadingCurrencies();
  const today = todayIn(useViewerZone());
  const fetchedPartners = usePartnerOptions([]);
  const noPartnersYet = useNoPartnersYet();
  const sources = useAcquisitionSources().data;
  const currencyOf = (values: Record<string, string>) =>
    values.currency || leading[0];

  // The stage's usual chance, and what it makes of the amount typed so far.
  const chanceLine = (values: Record<string, string>) => {
    const stage = stages.find((each) => each.id === values.stage_id);
    if (!stage) return undefined;
    const chance = stage.win_probability / 100;
    const percent = formatPercent(chance, locale);
    const typed = typedMinorUnits(
      values.amount ?? "",
      currencyOf(values),
      locale,
    );
    const line =
      "minor" in typed && typed.minor > 0
        ? t("deals.createExpected", {
            amount: formatMoneyWhole(
              Math.round(typed.minor * chance),
              currencyOf(values),
              locale,
            ),
            stage: stage.name,
            percent,
          })
        : t("deals.createChance", { stage: stage.name, percent });
    return createElement(
      "span",
      { className: "create-said-hint" },
      createElement(Voice, { inline: true }, line),
    );
  };

  // A quarter ends in month 3, 6, 9 or 12: the next one is the end after this.
  const month = Number(today.slice(5, 7));
  const nextQuarterEnd = monthEndAfter(today, ((3 - (month % 3)) % 3) + 3);

  const head: CreateField[] = [
    amountField(
      {
        key: "amount",
        label: "deals.amount",
        hint: t("deals.amountHint"),
        wireField: "amount_minor",
      },
      { currency: currencyOf, locale, t, nonNegative: true },
    ),
    currencyField(leading, locale),
    {
      key: "stage_id",
      label: "create.stage",
      type: "select",
      required: true,
      // A stage the board named but this form does not offer falls back to the first.
      initial: stages.some((stage) => stage.id === opts.initialStage)
        ? opts.initialStage
        : undefined,
      options: stages.map((stage) => ({ value: stage.id, label: stage.name })),
      segments: {
        icons: Object.fromEntries(
          stages.map((stage) => [
            stage.id,
            createElement(ProbabilityRing, {
              percent: stage.win_probability,
              glyph: true,
            }),
          ]),
        ),
      },
      hintFor: chanceLine,
    },
    {
      key: "expected_close_date",
      label: "create.expectedClose",
      type: "date",
      presets: [
        { value: monthEndAfter(today, 0), label: t("deals.closeThisMonth") },
        { value: monthEndAfter(today, 1), label: t("deals.closeNextMonth") },
        { value: nextQuarterEnd, label: t("deals.closeNextQuarter") },
      ],
    },
    ...projectOwnerField(t, owner, {
      key: "owner_id",
      label: "list.owner",
      mode: "create",
    }),
  ];
  const details = (
    [
      {
        key: "acquisition_source",
        label: "deal.acquisitionSource",
        type: "select",
        options: acquisitionOptions(t, sources ?? [], null),
      },
      ...partnerFields(t, opts.partners ?? fetchedPartners, {
        noneYet: noPartnersYet,
      }),
      { key: "work_starts_on", label: "deals.workStarts", type: "date" },
    ] satisfies CreateField[]
  ).map((field): CreateField => ({ ...field, section: DEAL_DETAILS }));
  return { head, details };
}
