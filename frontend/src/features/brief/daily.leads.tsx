// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { AppLink } from "../../design-system/applink";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { SectionHead } from "./daily.deals";
import { entrySentence } from "./daily.model";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
import { HOME_LEADS_ID } from "./home.top";
import {
  type HomeLeadRow,
  leadDueText,
  leadSourceText,
  leadsInHomeOrder,
  replyOverdue,
} from "./homeleadrow";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many lead cards the front page shows. */
const LEADS_ON_FRONT = 3;

/** One lead as a card: the whole card opens it in the Worklist. */
function LeadCard({ row }: Readonly<{ row: HomeLeadRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const due = leadDueText(row, words);
  const said = entrySentence(
    { key: `lead:${row.id}`, kind: "lead", lead: row },
    t,
  );
  return (
    <li>
      <button
        type="button"
        className="daily-lead-card"
        onClick={() => openQueue(`lead:${row.id}`, "focus")}
      >
        <span className="daily-lead-card-top">
          <span className="daily-lead-score">
            {t("daily.leads.score")}
            <span className="daily-score t-num">
              {formatNumber(row.score, locale)}
            </span>
          </span>
          {due && (
            <span
              className="daily-lead-due"
              data-urgent={replyOverdue(row, now) || undefined}
            >
              {due}
            </span>
          )}
        </span>
        <span className="daily-lead-name">{row.name}</span>
        {row.company && (
          <span className="daily-lead-company">{row.company}</span>
        )}
        {said && (
          <span
            className={`daily-lead-say${said.voice ? " t-voice" : ""}`}
            data-voice={said.voice || undefined}
          >
            {said.text}
          </span>
        )}
        <span className="daily-lead-foot">
          <span>{leadSourceText(row, t)}</span>
          <span className="daily-arrow-link">
            {t("daily.priority.enquiry")}
            <ArrowRight aria-hidden="true" />
          </span>
        </span>
      </button>
    </li>
  );
}

/**
 * Leads: on the front page the first three as cards, on the Leads page every
 * lead Home lists, then the ones that owe nothing today.
 */
export function DailyLeads({
  data,
  read,
  full = false,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  full?: boolean;
}>) {
  const t = useT();
  const titleId = useId();
  const rows = leadsInHomeOrder(data?.leads.rows ?? []);
  const shown = full ? rows : rows.slice(0, LEADS_ON_FRONT);
  const view = useSectionView(data?.sections.leads, rows.length, read);
  const folded = data?.leads.folded;
  return (
    <section
      className="daily-section daily-leads"
      id={HOME_LEADS_ID}
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.page.leads")}
        more={
          <AppLink
            className="daily-arrow-link"
            href={routeHash({ screen: "leads" })}
          >
            {t("daily.leads.seeAll")}
          </AppLink>
        }
      />
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("daily.page.leads")}
        detail={view.detail}
      >
        <ul className="daily-lead-cards">
          {shown.map((row) => (
            <LeadCard key={row.id} row={row} />
          ))}
        </ul>
      </SurfaceState>
      {(full || rows.length <= LEADS_ON_FRONT) && data?.leads.waiting && (
        <WaitingLines waiting={data.leads.waiting} />
      )}
      {folded && <FoldedLine folded={folded} />}
    </section>
  );
}
