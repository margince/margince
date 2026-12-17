// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { AppLink } from "../../design-system/applink";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { isLeadNotice, leadAssessment } from "../../lib/leadassessment";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { SectionHead, SeeSection } from "./daily.deals";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { entrySentence } from "./daily.model";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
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

/**
 * One lead as a card: the whole card opens it in the Worklist's Leads view,
 * where every lead is listed. A notice (an automatic reply, a bounce) shows
 * what it is instead of a reply score that no reply earned.
 */
function LeadCard({ row }: Readonly<{ row: HomeLeadRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const due = leadDueText(row, words);
  const assessment = leadAssessment(row, t);
  const said = entrySentence(
    { key: `lead:${row.id}`, kind: "lead", lead: row },
    t,
  );
  return (
    <li>
      <button
        type="button"
        className="daily-lead-card"
        data-tone={assessment?.tone}
        onClick={() => openQueue(`lead:${row.id}`, "leads")}
      >
        <span className="daily-lead-card-top">
          {isLeadNotice(row) ? (
            <span className="daily-lead-state">{assessment?.word}</span>
          ) : (
            <span className="daily-lead-score">
              {assessment?.word ?? t("daily.leads.score")}
              <span className="daily-score t-num">
                {formatNumber(row.score, locale)}
              </span>
            </span>
          )}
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
        {(row.company || row.unassigned) && (
          <span className="daily-lead-company">
            {[row.company, row.unassigned && t("home.lead.unassigned")]
              .filter(Boolean)
              .join(" · ")}
          </span>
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
      {row.suggest_deal && (
        <LeadDealReview lead={row} className="link-button" />
      )}
    </li>
  );
}

/** Leads parked as dormant stay one press away, as on the classic Home. */
function DormantLine({ count }: Readonly<{ count: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const viewer = useViewerId(count > 0);
  if (count === 0) return null;
  const text = plural("home.leads.dormant", count, {
    count: formatNumber(count, locale),
  });
  return (
    <p className="daily-foot">
      {viewer ? (
        <AppLink
          href={`${routeHash({ screen: "leads" })}?${new URLSearchParams({ owner_id: viewer, status: "dormant" })}`}
        >
          {text}
        </AppLink>
      ) : (
        text
      )}
    </p>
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
  const dormant = data?.leads.dormant_count ?? 0;
  const none =
    view.currency === "confirmed_empty" &&
    !folded &&
    !data?.leads.waiting?.length &&
    dormant === 0;
  if (none && full)
    return (
      <DailyStrip
        title={t("daily.leads.empty")}
        note={t("daily.leads.emptyNote")}
        action={<DailyAdd kind="lead" />}
      />
    );
  // A confirmed empty day is one quiet line on the front page: the plain
  // answer and the ways to the leads that owe nothing today.
  if (!full && view.currency === "confirmed_empty")
    return (
      <section
        className="daily-section"
        id="home-leads"
        aria-labelledby={titleId}
      >
        <SectionHead
          id={titleId}
          title={t("daily.page.leads")}
          more={<SeeSection page="leads" label={t("daily.leads.seeAll")} />}
        />
        {none ? (
          <DailyEmptyLine
            text={t("daily.leads.empty")}
            action={<DailyAdd kind="lead" />}
          />
        ) : (
          <div className="daily-leads-quiet-line">
            <p className="daily-foot">{view.emptyLabel}</p>
            {folded && <FoldedLine folded={folded} />}
            <DormantLine count={dormant} />
          </div>
        )}
      </section>
    );
  return (
    <section
      className="daily-section"
      id="home-leads"
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.page.leads")}
        more={
          full ? (
            <AppLink
              className="daily-arrow-link"
              href={routeHash({ screen: "leads" })}
            >
              {t("daily.leads.seeAll")}
            </AppLink>
          ) : (
            <SeeSection page="leads" label={t("daily.leads.seeAll")} />
          )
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
      <DormantLine count={dormant} />
    </section>
  );
}
