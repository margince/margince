// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { stateWord, whenText } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { useSectionView } from "./home.currency";
import { foldAlike, glanceOf } from "./home.glance";
import { HomeNumber } from "./home.number";
import { HomeFoldLine, HomeRow } from "./home.row";
import { LeadAction } from "./homeleadaction";
import {
  type HomeLeadRow,
  leadDueText,
  leadFromText,
  leadHref,
  leadMark,
  leadSentence,
  leadSourceText,
  leadsInHomeOrder,
  replyOverdue,
} from "./homeleadrow";
import { LeadScoreMark } from "./leadscoremark";

type SectionRead = Parameters<typeof useSectionView>[2];

function LeadRow({ row }: Readonly<{ row: HomeLeadRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const show = () => openQueue(`lead:${row.id}`);
  const mark = leadMark(row);
  return (
    <HomeRow
      mark={mark}
      stateLabel={stateWord(mark, t)}
      title={row.name}
      onTitle={show}
      context={row.company ?? undefined}
      flag={row.unassigned ? t("home.lead.unassigned") : undefined}
      fresh={row.new_since_brief}
      sentence={leadSentence(row, t)}
      source={leadSourceText(row, t)}
      due={leadDueText(row, words)}
      urgent={replyOverdue(row, now)}
      aside={<LeadScoreMark score={row.score} />}
      action={
        <>
          <LeadAction row={row} onPress={show} />
          {row.action.kind === "call" && (
            <HomeNumber phone={row.channels.phone} />
          )}
        </>
      }
    />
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
        <li key={lead.id} className="t-caption">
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

/**
 * Leads: the open leads the seller owns and the unassigned ones whose first
 * reply is overdue. Every lead with something due today is a row, in the order
 * the server sent. The rest are one folded line.
 */
export function LeadsSection({
  data,
  read,
}: Readonly<{ data: HomeDeals | undefined; read: SectionRead }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set());
  const reveal = (key: string) => setRevealed((was) => new Set([...was, key]));
  const rows = leadsInHomeOrder(data?.leads.rows ?? []);
  const folded = data?.leads.folded;
  const view = useSectionView(
    data?.sections.leads,
    rows.length,
    read,
    "home.leads.empty",
  );
  const glance = glanceOf(
    foldAlike(
      rows,
      (row) => `${leadSentence(row, t)}|${leadSourceText(row, t)}`,
      revealed,
    ),
    revealed.has("more"),
  );
  return (
    <Panel
      title={t("home.leads.title")}
      flatHead
      titleAction={
        <AppLink className="link-button" href={routeHash({ screen: "leads" })}>
          {t("home.leads.openList")}
        </AppLink>
      }
    >
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.leads.title")}
        detail={view.detail}
      >
        {glance.shown.map((entry) => {
          if (entry.kind === "row") {
            return <LeadRow key={entry.row.id} row={entry.row} />;
          }
          const [first] = entry.rows;
          const words =
            first && Object.hasOwn(GROUP_WORDS, first.state)
              ? GROUP_WORDS[first.state]
              : undefined;
          if (!first || !words) {
            return entry.rows.map((row) => <LeadRow key={row.id} row={row} />);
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
      {data?.leads.waiting && <WaitingLines waiting={data.leads.waiting} />}
      {folded && <FoldedLine folded={folded} />}
    </Panel>
  );
}
