// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { whenText } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { isLeadNotice, leadAssessment } from "../../lib/leadassessment";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { useSectionView } from "./home.currency";
import { HomeNumber } from "./home.number";
import { HomeRow } from "./home.row";
import { LeadAction } from "./homeleadaction";
import {
  type HomeLeadRow,
  leadDueText,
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
  return (
    <HomeRow
      mark={leadMark(row)}
      stateLabel={leadAssessment(row, t)?.word}
      title={row.name}
      onTitle={show}
      context={row.company ?? undefined}
      flag={row.unassigned ? t("home.lead.unassigned") : undefined}
      fresh={row.new_since_brief}
      sentence={leadSentence(row, t)}
      source={leadSourceText(row, t)}
      due={leadDueText(row, words)}
      urgent={replyOverdue(row, now)}
      aside={!isLeadNotice(row) && <LeadScoreMark score={row.score} />}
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
export function FoldedLine({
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
  const rows = leadsInHomeOrder(data?.leads.rows ?? []);
  const folded = data?.leads.folded;
  const dormant = data?.leads.dormant_count ?? 0;
  const viewer = useViewerId(dormant > 0);
  const dormantText = plural("home.leads.dormant", dormant, {
    count: formatNumber(dormant, locale),
  });
  const view = useSectionView(data?.sections.leads, rows.length, read);
  return (
    <Panel
      title={t("home.leads.title")}
      titleAction={
        <>
          <span className="t-caption home-section-meta">
            {plural("home.leads.meta", rows.length, {
              count: formatNumber(rows.length, locale),
            })}
          </span>
          <AppLink
            className="link-button"
            href={routeHash({ screen: "leads" })}
          >
            {t("home.leads.openList")}
          </AppLink>
        </>
      }
    >
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.leads.title")}
        detail={view.detail}
      >
        {rows.map((row) => (
          <LeadRow key={row.id} row={row} />
        ))}
      </SurfaceState>
      {data?.leads.waiting && <WaitingLines waiting={data.leads.waiting} />}
      {folded && <FoldedLine folded={folded} />}
      {dormant > 0 && (
        <p className="home-foot">
          {viewer ? (
            <AppLink
              href={`${routeHash({ screen: "leads" })}?${new URLSearchParams({ owner_id: viewer, status: "dormant" })}`}
            >
              {dormantText}
            </AppLink>
          ) : (
            dormantText
          )}
        </p>
      )}
    </Panel>
  );
}
