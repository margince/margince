// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useRowWords } from "../../lib/rowwords";
import { foldedLeadText, leadHref } from "./homeleadrow";

/** The one folded line: how many leads owe nothing today, and when the next is due. */
export function FoldedLine({
  folded,
}: Readonly<{ folded: NonNullable<HomeDeals["leads"]["folded"]> }>) {
  const words = useRowWords();
  const plural = usePlural();
  return (
    <p className="home-foot">{foldedLeadText(folded, { ...words, plural })}</p>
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
