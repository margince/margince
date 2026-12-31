// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  SuggestionAnswers,
  SuggestionBasis,
} from "../../components/dealsuggestion";
import {
  type DealSuggestion,
  suggestedName,
  useDealSuggestions,
} from "../../components/dealsuggestions.queries";
import { Handshake } from "../../design-system/icons";
import { QuietVerbs } from "../../design-system/verbvolume";
import { WorkGroup, WorkRow } from "../../design-system/workrow";
import { formatMoneyWhole, formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import "../../components/dealsuggestion.css";

/** The deals Margince found on this account, as rows of its suggested next steps. */
export function CompanySuggestions({
  companyId,
}: Readonly<{ companyId: string }>) {
  const t = useT();
  const { data = [] } = useDealSuggestions({ company_id: companyId });
  if (data.length === 0) return null;
  return (
    <WorkGroup>
      {data.map((suggestion) => (
        <WorkRow
          key={suggestion.id}
          mark={{ icon: Handshake, tone: "ai", label: t("co.suggest.byline") }}
          title={null}
        >
          <FoundDeal suggestion={suggestion} />
        </WorkRow>
      ))}
    </WorkGroup>
  );
}

// The row's mark says that Margince found it, so the card carries no tag.
function FoundDeal({ suggestion }: Readonly<{ suggestion: DealSuggestion }>) {
  const t = useT();
  const { locale } = useLocale();
  const { amount_minor: amount, currency, confidence } = suggestion;
  return (
    <section
      className="dealsuggestion dealsuggestion-found"
      aria-label={t("trust.stagedProposal")}
      data-testid="deal-suggestion"
    >
      <p className="dealsuggestion-name">{suggestedName(suggestion, t)}</p>
      <p className="dealsuggestion-figures t-caption">
        {amount != null && currency && (
          <span>{formatMoneyWhole(amount, currency, locale)}</span>
        )}
        <span>
          {t("provider.profile.confidence", {
            percent: formatNumber(Math.round(confidence * 100), locale),
          })}
        </span>
      </p>
      <SuggestionBasis suggestion={suggestion} />
      <QuietVerbs>
        <SuggestionAnswers suggestion={suggestion} />
      </QuietVerbs>
    </section>
  );
}
