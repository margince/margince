// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListChecks } from "lucide-react";
import type { components } from "../../../api/schema";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../../../design-system/overviewcard";
import { formatDayMonthNearYear, formatPercent } from "../../../format/format";
import { type Locale, type Translator, useLocale, useT } from "../../../i18n";
import { useCompanyZone } from "../../../lib/companyzone";
import { useViewerZone } from "../../../lib/viewerzone";
import { dealStatements } from "./dealfacts";
import type { DealStandingInputs } from "./dealstanding";

type Deal = components["schemas"]["Deal"];

type Words = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  companyZone?: string;
}>;

/**
 * Where a deal's figures come from: the stage's own probability, one a colleague
 * set, a provisional close date and an amount nobody confirmed. Each line says
 * so, so a sentence about the buyer's intent never rests on one of them as if
 * the buyer had confirmed it.
 */
export function valueOrigins(
  deal: Deal,
  asOf: string,
  { t, locale, zone, companyZone }: Words,
): { key: string; title: string; sub: string }[] {
  if (deal.status !== "open") {
    return [];
  }
  const out: { key: string; title: string; sub: string }[] = [];
  if (deal.win_probability != null) {
    const source = deal.win_probability_source;
    out.push({
      key: "probability",
      title: t("deal.value.probability", {
        percent: formatPercent(deal.win_probability / 100, locale),
      }),
      sub:
        source === "human"
          ? deal.win_probability_set_by_name
            ? t("deal.value.probability.human", {
                name: deal.win_probability_set_by_name,
              })
            : t("deal.value.probability.humanUnnamed")
          : source === "margince"
            ? t("deal.value.probability.margince")
            : t("deal.value.probability.stage"),
    });
  }
  if (deal.expected_close_date && deal.close_date_provisional) {
    out.push({
      key: "close",
      title: t("deal.value.closeSet", {
        date: formatDayMonthNearYear(
          deal.expected_close_date,
          locale,
          companyZone ?? zone,
          new Date(asOf),
        ),
      }),
      sub: t("deal.value.closeProvisional"),
    });
  }
  if (deal.ai_written_fields?.includes("amount_minor")) {
    out.push({
      key: "amount",
      title: t("deal.value.label"),
      sub: t("deal.value.amountUnconfirmed"),
    });
  }
  return out;
}

/**
 * The three facts about the deal's next step, each its own statement, and the
 * origin of the figures beside them. Absent evidence draws nothing.
 */
export function DealFactsCard({
  inputs,
}: Readonly<{ inputs: DealStandingInputs }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const words = { t, locale, zone, companyZone };
  const statements = dealStatements(inputs.card?.evidence, inputs, words);
  const origins = valueOrigins(inputs.deal, inputs.asOf, words);
  if (statements.length === 0 && origins.length === 0) {
    return null;
  }
  return (
    <OverviewCard
      title={t("deal.facts.label")}
      glyph={ListChecks}
      foot={inputs.card?.mail_coverage ? t("deal.facts.mailScope") : undefined}
    >
      <OverviewList>
        {statements.map((statement) => (
          <OverviewRow
            key={statement.key}
            title={statement.text}
            sub={statement.sub}
          />
        ))}
        {origins.map((origin) => (
          <OverviewRow key={origin.key} title={origin.title} sub={origin.sub} />
        ))}
      </OverviewList>
    </OverviewCard>
  );
}
