// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { SheetSection } from "../../design-system/sheetsection";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { whenText } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useSectionView } from "./home.currency";
import { LeadStory } from "./home.dailystory";
import { briefsFirst, foldAlike, glanceOf } from "./home.glance";
import { HomeFoldLine } from "./home.row";
import {
  type HomeLeadRow,
  leadFoldKey,
  leadFromText,
  leadHref,
  leadsInHomeOrder,
} from "./homeleadrow";

type SectionRead = Parameters<typeof useSectionView>[2];

/** The leads the side column briefs: every lead in Home's order that is no story. */
export function leadsForSheet(
  data: HomeDeals,
  stories: ReadonlySet<string>,
): HomeLeadRow[] {
  return leadsInHomeOrder(data.leads.rows).filter(
    (lead) => !stories.has(`lead:${lead.id}`),
  );
}

/** The one folded line: how many leads owe nothing today, and when the next is due. */
function FoldedLine({
  folded,
}: Readonly<{ folded: NonNullable<HomeDeals["leads"]["folded"]> }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const count = formatNumber(folded.count, locale);
  const next = folded.next_due_at;
  return (
    <p className="home-foot">
      {next
        ? plural("home.leads.later", folded.count, {
            count,
            when: whenText(next, true, { t, locale, zone, now }),
          })
        : plural("home.leads.laterUndated", folded.count, { count })}
    </p>
  );
}

/** The leads the seller answered today that have not written back. They owe nothing. */
function WaitingLines({
  waiting,
}: Readonly<{ waiting: NonNullable<HomeDeals["leads"]["waiting"]> }>) {
  const t = useT();
  return (
    <ul className="home-waiting">
      {waiting.map((lead) => (
        <li key={lead.id}>
          <AppLink href={leadHref(lead)}>{lead.name}</AppLink>
          {lead.company ? `, ${lead.company}` : ""}
          {` · ${t("home.lead.replySent")}`}
        </li>
      ))}
    </ul>
  );
}

const GROUP_WORDS = {
  reply_due: "home.leads.group.reply_due",
  answered: "home.leads.group.answered",
  attempt_due: "home.leads.group.attempt_due",
} as const satisfies Record<HomeLeadRow["state"], string>;

/** Whether the section has anything to print besides its briefs. */
export const leadsAside = (data: HomeDeals): boolean =>
  !!data.leads.folded || !!data.leads.waiting?.length;

/**
 * New leads: a brief for each lead that is no story, with leads that read alike
 * folded into one line. Then the leads answered today and the ones that owe
 * nothing today.
 */
export function LeadsSection({
  data,
  rows,
  read,
}: Readonly<{
  data: HomeDeals;
  rows: readonly HomeLeadRow[];
  read: SectionRead;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set());
  const reveal = (key: string) => setRevealed((was) => new Set([...was, key]));
  const folded = data.leads.folded;
  const view = useSectionView(data.sections.leads, rows.length, read);
  const glance = glanceOf(
    foldAlike(rows, (row) => leadFoldKey(row, t), revealed),
    revealed.has("more"),
  );
  return (
    <SheetSection
      title={t("home.leads.title")}
      action={
        <AppLink className="quiet-link" href={routeHash({ screen: "leads" })}>
          {t("home.leads.openList")}
        </AppLink>
      }
    >
      {view.state !== "empty" && (
        <SurfaceState
          state={view.state}
          emptyLabel={view.emptyLabel}
          loadingLabel={t("home.leads.title")}
          detail={view.detail}
        >
          {briefsFirst(glance.shown).map((entry) => {
            if (entry.kind === "row") {
              return (
                <LeadStory key={entry.row.id} row={entry.row} size="brief" />
              );
            }
            const [first] = entry.rows;
            const words =
              first && Object.hasOwn(GROUP_WORDS, first.state)
                ? GROUP_WORDS[first.state]
                : undefined;
            if (!first || !words) {
              return entry.rows.map((row) => (
                <LeadStory key={row.id} row={row} size="brief" />
              ));
            }
            return (
              <HomeFoldLine
                key={entry.key}
                text={plural(words, entry.rows.length, {
                  count: formatNumber(entry.rows.length, locale),
                  from: leadFromText(first, t),
                })}
                onShow={() => reveal(entry.key)}
              />
            );
          })}
          {glance.hiddenRows > 0 && (
            <HomeFoldLine
              text={plural("home.leads.moreRows", glance.hiddenRows, {
                count: formatNumber(glance.hiddenRows, locale),
              })}
              onShow={() => reveal("more")}
            />
          )}
        </SurfaceState>
      )}
      {data.leads.waiting && <WaitingLines waiting={data.leads.waiting} />}
      {folded && <FoldedLine folded={folded} />}
    </SheetSection>
  );
}
