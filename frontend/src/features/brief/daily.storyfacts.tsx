// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { LeadScoreMark } from "../../components/leadscoremark";
import { AppLink } from "../../design-system/applink";
import { useLocale, useT } from "../../i18n";
import { amountOf, dealHref, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { isLeadNotice } from "../../lib/leadassessment";
import { lateWords, useEntryWhen } from "./daily.entry";
import { HomeForecast } from "./home.forecast";
import type { QueueEntry } from "./home.queue";

/** When an entry is due. A late one says since when. */
export function EntryDue({
  entry,
  className,
}: Readonly<{ entry: QueueEntry | undefined; className: string }>) {
  const t = useT();
  const when = useEntryWhen();
  if (!entry) return null;
  const due = when(entry);
  if (!due.text) return null;
  const late = "overdue" in due && due.overdue;
  // A colleague's late deal reaches the reader only as a check, so it is not amber.
  const own = entry.kind !== "deal" || readersOwn(entry.deal);
  return (
    <span
      className={`${className} t-num`}
      data-urgent={due.urgent || (late && own) || undefined}
    >
      {late ? lateWords(due.text, t) : due.text}
    </span>
  );
}

/** A deal's stage, value and win chance, each under its own word. */
function DealFigures({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const amount = amountOf(deal, locale);
  return (
    <dl>
      {deal.stage_label && (
        <div>
          <dt>{t("daily.lead.stage")}</dt>
          <dd>{deal.stage_label}</dd>
        </div>
      )}
      {amount?.kind === "amount" && (
        <div data-wide>
          <dt>{t("daily.lead.value")}</dt>
          <dd className="t-num">{amount.text}</dd>
        </div>
      )}
      {deal.win_probability != null && (
        <div>
          <dt>{t("daily.lead.probability")}</dt>
          <dd>
            <HomeForecast row={deal} compact />
          </dd>
        </div>
      )}
    </dl>
  );
}

/**
 * The lead deal's stage and forecast under the story. A wide paper sets them
 * beside it, with the deal's name and value.
 */
export function LeadFacts({ deal }: Readonly<{ deal: HomeDealRow }>) {
  return (
    <aside className="daily-lead-facts" aria-label={deal.name}>
      <AppLink className="daily-lead-facts-deal" href={dealHref(deal)}>
        {deal.name}
      </AppLink>
      <DealFigures deal={deal} />
    </aside>
  );
}

/** The figures of the item that stands in for advice until the first AI review. */
export function StripFacts({ entry }: Readonly<{ entry: QueueEntry }>) {
  if (entry.kind === "deal")
    return (
      <div className="daily-strip-facts">
        <DealFigures deal={entry.deal} />
      </div>
    );
  if (entry.kind === "lead" && !isLeadNotice(entry.lead))
    return (
      <div className="daily-strip-facts">
        <LeadScoreMark lead={entry.lead} tabStop />
      </div>
    );
  return null;
}
