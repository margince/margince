// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { foldedLeadText, leadHref } from "./homeleadrow";

/** The one folded line: how many leads owe nothing today, and when the next is due. */
export function FoldedLine({
  folded,
}: Readonly<{ folded: NonNullable<HomeDeals["leads"]["folded"]> }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  return (
    <p className="home-foot">
      {foldedLeadText(folded, { t, plural, locale, zone, now })}
    </p>
  );
}

/** The leads the seller answered today that have not written back. They owe nothing. */
export function WaitingLines({
  waiting,
}: Readonly<{ waiting: NonNullable<HomeDeals["leads"]["waiting"]> }>) {
  const t = useT();
  return (
    <ul className="home-waiting">
      {waiting.map((lead) => (
        <li key={lead.id} className="t-caption">
          <AppLink href={leadHref(lead)}>{lead.name}</AppLink>
          {lead.company ? `, ${lead.company}` : ""}
          {` · ${t("home.lead.replySent")}`}
        </li>
      ))}
    </ul>
  );
}
