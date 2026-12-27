// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { routeHash } from "../../lib/router";
import { SeeSection } from "./daily.section";
import type { HomeLeadRow } from "./homeleadrow";

/** Beside the Leads title: how many leads have no owner yet, and the way to all of them. */
export function LeadsMore({
  full,
  rows,
}: Readonly<{ full: boolean; rows: readonly HomeLeadRow[] }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const open = rows.filter((row) => row.unassigned).length;
  const label = t("daily.leads.seeAll");
  return (
    <span className="daily-head-more">
      {open > 0 && (
        <span className="daily-foot t-num">
          {plural("daily.leads.unassigned", open, {
            count: formatNumber(open, locale),
          })}
        </span>
      )}
      {full ? (
        <AppLink
          className="daily-arrow-link"
          href={routeHash({ screen: "leads" })}
        >
          {label}
        </AppLink>
      ) : (
        <SeeSection page="leads" label={label} />
      )}
    </span>
  );
}

/** Over the Leads page's cards: how many leads need the reader today. */
export function LeadsDue({ count }: Readonly<{ count: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <p className="daily-foot">
      {count
        ? plural("daily.leads.needYou", count, {
            count: formatNumber(count, locale),
          })
        : t("daily.leads.noneDue")}
    </p>
  );
}
