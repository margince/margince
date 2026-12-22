// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { AppLink } from "../../design-system/applink";
import { Card } from "../../design-system/atoms";
import { SurfaceState } from "../../design-system/surfacestate";
import { Voice } from "../../design-system/voice";
import { activityDay } from "../../format/activitywhen";
import {
  formatDayMonth,
  formatNumber,
  identifierNumber,
} from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import {
  isLeadNotice,
  leadAssessment,
  missingAssessment,
  nonBuyer,
} from "../../lib/leadassessment";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { entrySentence } from "./daily.model";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
import {
  type HomeLeadRow,
  leadDueText,
  leadHref,
  leadSourceText,
  leadsInHomeOrder,
  replyOverdue,
} from "./homeleadrow";
import { LeadScoreMark } from "./leadscoremark";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many lead cards the front page shows. */
const LEADS_ON_FRONT = 3;

function CardScore({
  score,
  label,
}: Readonly<{ score: number; label?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <span className="daily-lead-score">
      <LeadScoreMark score={score} />
      {label ?? t("daily.leads.score")}{" "}
      <span className="daily-score t-num">{formatNumber(score, locale)}</span>
    </span>
  );
}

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
      <Card as="div" className="daily-lead-shell">
        <button
          type="button"
          className="daily-lead-card"
          data-tone={assessment?.tone}
          onClick={() => openQueue(`lead:${row.id}`, "leads")}
        >
          <span className="daily-lead-card-top">
            {isLeadNotice(row) || nonBuyer(row) ? (
              <span className="daily-lead-state">{assessment?.word}</span>
            ) : (
              <CardScore score={row.score} label={assessment?.word} />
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
            <span className="daily-lead-say">
              {said.voice ? (
                <Voice as="span" kind="insight" wide>
                  {said.text}
                </Voice>
              ) : (
                said.text
              )}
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
      </Card>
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

type Fold = NonNullable<HomeDeals["leads"]["folded"]>;

function contextLeads(full: boolean, quiet: boolean, folded?: Fold) {
  if (full) return folded?.entries ?? [];
  if (!quiet) return [];
  return (folded?.entries ?? [])
    .filter(
      (row) => row.preview === true && !nonBuyer(row) && !isLeadNotice(row),
    )
    .slice(0, LEADS_ON_FRONT);
}

type Prospects = NonNullable<HomeDeals["leads"]["prospects"]>;

function prospectCards(
  quiet: boolean,
  shown: Prospects,
  leads?: HomeDeals["leads"],
) {
  if (!quiet || shown.length >= LEADS_ON_FRONT) return [];
  return (leads?.prospects ?? [])
    .filter(
      (row) =>
        !nonBuyer(row) &&
        !isLeadNotice(row) &&
        !shown.some((card) => card.id === row.id),
    )
    .slice(0, LEADS_ON_FRONT - shown.length);
}

function ProspectCard({ row }: Readonly<{ row: Prospects[number] }>) {
  const t = useT();
  return (
    <li>
      <Card as="div" className="daily-lead-shell">
        <AppLink href={leadHref(row)} className="daily-lead-card">
          <span className="daily-lead-card-top">
            <span className="daily-lead-state">{t("daily.leads.revisit")}</span>
            <CardScore score={row.score} />
          </span>
          <span className="daily-lead-name">{row.name}</span>
          <span className="daily-lead-company">
            {[row.title, row.company].filter(Boolean).join(" · ")}
          </span>
          {row.assessment_status === "dormant" ? (
            <span className="daily-lead-say">
              {t("daily.leads.dormantCheck")}
            </span>
          ) : row.activity_year ? (
            <span className="daily-lead-say">
              {t("daily.leads.lastActivity", {
                year: identifierNumber(row.activity_year),
              })}
            </span>
          ) : null}
        </AppLink>
      </Card>
    </li>
  );
}

function QuietLeads({
  prospects,
  folded,
  full,
  shown,
}: Readonly<{
  folded?: Fold;
  prospects: Prospects;
  full: boolean;
  shown: NonNullable<Fold["entries"]>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const zone = useViewerZone();
  const uncertain = !full || shown.some(missingAssessment);
  if (!shown.length && !prospects.length)
    return folded ? <FoldedLine folded={folded} /> : null;
  return (
    <>
      {folded &&
        (uncertain ? (
          <FoldedLine folded={folded} />
        ) : (
          <p className="daily-foot">
            {plural("daily.leads.context", folded.count, {
              shown: formatNumber(shown.length, locale),
              count: formatNumber(folded.count, locale),
            })}
          </p>
        ))}
      <ul className="daily-lead-cards">
        {shown.map((row) => {
          const assessment = leadAssessment(row, t);
          const reason = row.assessment_reason?.trim();
          const shared = row.shared_email_at;
          return (
            <li key={row.id}>
              <Card as="div" className="daily-lead-shell">
                <AppLink
                  href={leadHref(row)}
                  className="daily-lead-card"
                  data-tone={assessment?.tone}
                >
                  <span className="daily-lead-card-top">
                    <span className="daily-lead-state">
                      {shared
                        ? t("daily.leads.shared", {
                            date: activityDay(
                              shared,
                              row.shared_email_precision ?? "instant",
                              locale,
                              zone,
                              formatDayMonth,
                            ),
                          })
                        : missingAssessment(row)
                          ? t("daily.leads.unassessed")
                          : assessment?.word}
                    </span>
                    {!shared &&
                      !isLeadNotice(row) &&
                      !nonBuyer(row) &&
                      !missingAssessment(row) && (
                        <CardScore score={row.score} />
                      )}
                  </span>
                  <span className="daily-lead-name">{row.name}</span>
                  {row.company && (
                    <span className="daily-lead-company">{row.company}</span>
                  )}
                  {(shared || reason) && (
                    <span className="daily-lead-say">
                      <Voice as="span" kind="insight" wide>
                        {reason
                          ? (assessment?.driver ?? reason)
                          : t("daily.leads.recipient")}
                      </Voice>
                    </span>
                  )}
                </AppLink>
              </Card>
            </li>
          );
        })}
        {prospects.map((row) => (
          <ProspectCard key={row.id} row={row} />
        ))}
      </ul>
      {!uncertain && folded?.next_due_at && <FoldedLine folded={folded} />}
    </>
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
  const quiet =
    view.currency === "confirmed_empty" && !data?.leads.waiting?.length;
  const none = !folded && dormant === 0;
  if (quiet && none && full)
    return (
      <section
        className="daily-section"
        id="home-leads"
        aria-labelledby={titleId}
      >
        <SectionHead id={titleId} title={t("daily.page.leads")} />
        <DailyStrip
          title={t("daily.leads.empty")}
          note={t("daily.leads.emptyNote")}
          action={<DailyAdd kind="lead" />}
        />
      </section>
    );
  const context = contextLeads(full, quiet, folded);
  const prospects = prospectCards(quiet, context, data?.leads);
  if (!full && quiet && !context.length && !prospects.length)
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
        <QuietLine
          folded={folded}
          dormant={dormant}
          none={none}
          label={view.emptyLabel}
        />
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
      {(view.currency !== "confirmed_empty" ||
        (!folded?.entries?.length && !prospects.length)) && (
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
      )}
      {data?.leads.waiting && <WaitingLines waiting={data.leads.waiting} />}
      <QuietLeads
        folded={folded}
        full={full}
        shown={context}
        prospects={prospects}
      />
      <DormantLine count={dormant} />
    </section>
  );
}

function QuietLine({
  folded,
  dormant,
  label,
  none,
}: Readonly<{ none: boolean; folded?: Fold; dormant: number; label: string }>) {
  const t = useT();

  return none ? (
    <DailyEmptyLine
      text={t("daily.leads.empty")}
      action={<DailyAdd kind="lead" />}
    />
  ) : (
    <div className="daily-leads-quiet-line">
      {!folded?.entries?.some(missingAssessment) && (
        <p className="daily-foot">{label}</p>
      )}
      {folded && <FoldedLine folded={folded} />}
      <DormantLine count={dormant} />
    </div>
  );
}
