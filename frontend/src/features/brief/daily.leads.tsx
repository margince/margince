// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadArrival } from "../../components/leadinquiry";
import { LeadSpam } from "../../components/leadspam";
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
import { valueFor } from "../../lib/labelfor";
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
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
import {
  type HomeLeadRow,
  leadDueText,
  leadHref,
  leadSentence,
  leadSourceText,
  leadsInHomeOrder,
  replyOverdue,
} from "./homeleadrow";
import { useHomeLeadScore } from "./homeleadscore";

type SectionRead = Parameters<typeof useSectionView>[2];

/** How many lead cards the front page shows. */
const LEADS_ON_FRONT = 3;

/** What Margince says about a lead, as the last line of its card. */
function LeadSay({ children }: Readonly<{ children: string }>) {
  return (
    <span className="daily-lead-say">
      <Voice as="span" kind="insight" wide>
        {children}
      </Voice>
    </span>
  );
}

/**
 * One lead as a card: the whole card opens it in the Worklist's Leads view,
 * where every lead is listed. The verbs in its foot act without opening it. A notice (an automatic reply, a bounce) shows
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
  const score = useHomeLeadScore(row, isLeadNotice(row));
  return (
    <li>
      <Card as="div" className="daily-lead-shell">
        <button
          type="button"
          {...score.focusProps}
          className="daily-lead-card"
          data-tone={assessment?.tone}
          onClick={() => openQueue(`lead:${row.id}`, "leads")}
        >
          <span className="daily-lead-card-top">
            {(isLeadNotice(row) || nonBuyer(row)) && (
              <span className="daily-lead-state">{assessment?.word}</span>
            )}
            {score.mark}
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
          <LeadArrival lead={row} />
          {(row.company || row.unassigned) && (
            <span className="daily-lead-company">
              {[row.company, row.unassigned && t("home.lead.unassigned")]
                .filter(Boolean)
                .join(" · ")}
            </span>
          )}
          <LeadSay>{leadSentence(row, t)}</LeadSay>
          <span className="sr-only">{t("daily.priority.enquiry")}</span>
        </button>
        <div className="daily-lead-foot">
          {row.suggest_deal && (
            <LeadDealReview
              lead={row}
              className="link-button daily-lead-review"
            />
          )}
          <span>{leadSourceText(row, t)}</span>
          <span className="daily-lead-verbs">
            <LeadSpam id={row.id} name={row.name} variant="link" />
            <span className="daily-arrow-link" aria-hidden="true">
              {t("daily.priority.enquiry")}
              <ArrowRight />
            </span>
          </span>
        </div>
      </Card>
    </li>
  );
}

/** Leads parked as dormant stay one press away, as on the classic Home. */
function DormantLine({ leads }: Readonly<{ leads?: HomeDeals["leads"] }>) {
  const count = leads?.dormant_count ?? 0;
  const active =
    (leads?.rows.length ?? 0) +
    (leads?.folded?.count ?? 0) +
    (leads?.waiting?.length ?? 0);
  const plural = usePlural();
  const { locale } = useLocale();
  const viewer = useViewerId(count > 0);
  if (count === 0) return null;
  const text = plural("home.leads.dormant", count, {
    count: formatNumber(count, locale),
  });
  return (
    <p className="daily-foot">
      {active > 0 && (
        <>
          {plural("home.leads.open", count + active, {
            count: formatNumber(count + active, locale),
          })}{" "}
          ·{" "}
        </>
      )}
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

type Prospects = NonNullable<HomeDeals["leads"]["prospects"]>;

function quietCards(
  folded: Fold | undefined,
  prospects: Prospects,
  full: boolean,
  quiet: boolean,
) {
  const ordered =
    folded?.entries ?? prospects.filter((p) => p.assessment_reason?.trim());
  if (full) return ordered;
  return quiet ? ordered.slice(0, LEADS_ON_FRONT) : [];
}

const previewLabels = {
  meeting: "daily.leads.meeting",
  task: "daily.leads.task",
  inquiry: "daily.leads.inquiry",
} as const;

function QuietLeadLabel({
  row,
  assessment,
}: Readonly<{
  row: Prospects[number];
  assessment: ReturnType<typeof leadAssessment>;
}>) {
  const t = useT();
  const zone = useViewerZone();
  const { locale } = useLocale();

  const shared = row.shared_email_at;
  if (
    !row.preview &&
    assessment?.wordKey === "lead.engagement.networking" &&
    row.assessment_reason?.trim()
  )
    return t("daily.leads.reconnect");
  return shared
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
      ? row.activity_year
        ? t("daily.leads.lastActivity", {
            year: identifierNumber(row.activity_year),
          })
        : t("lead.assessment.review")
      : assessment?.word;
}

function QuietLeadCard({
  row,
  prospect = false,
}: Readonly<{ row: Prospects[number]; prospect?: boolean }>) {
  const t = useT();
  const assessment = leadAssessment(row, t);
  const score = useHomeLeadScore(row, isLeadNotice(row));
  const shared = row.shared_email_at;
  const basis =
    row.preview_basis && row.preview_basis !== "shared"
      ? valueFor(previewLabels, row.preview_basis, undefined)
      : undefined;
  const reason = row.assessment_reason?.trim();
  const explanation = reason
    ? (assessment?.driver ?? reason)
    : shared
      ? t("daily.leads.recipient")
      : basis
        ? t(basis)
        : (assessment?.driver ?? t("lead.assessment.reviewWhy"));

  return (
    <li>
      <Card as="div" className="daily-lead-shell">
        <AppLink
          href={leadHref(row)}
          {...score.focusProps}
          className="daily-lead-card"
          data-tone={assessment?.tone}
        >
          <span className="daily-lead-card-top">
            <span className="daily-lead-state">
              {prospect ? (
                t("daily.leads.revisit")
              ) : (
                <QuietLeadLabel row={row} assessment={assessment} />
              )}
            </span>
            {score.mark}
          </span>
          <span className="daily-lead-name">{row.name}</span>
          <LeadArrival lead={row} />
          {(row.title || row.company) && (
            <span className="daily-lead-company">
              {[row.title, row.company].filter(Boolean).join(" · ")}
            </span>
          )}
          <LeadSay>{explanation}</LeadSay>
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
  const { locale } = useLocale();
  const plural = usePlural();
  const uncertain = !full || shown.some(missingAssessment);
  if (!shown.length) return folded ? <FoldedLine folded={folded} /> : null;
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
        {shown.map((row) => (
          <QuietLeadCard
            key={row.id}
            row={row}
            prospect={prospects.some(
              (p) => p.id === row.id && p.assessment_reason?.trim(),
            )}
          />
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
    !rows.length && view.currency !== "failed" && view.currency !== "loading";
  const waiting = data?.leads.waiting;
  const none =
    !folded &&
    dormant === 0 &&
    !waiting?.length &&
    !data?.leads.prospects?.length;
  if (view.currency === "confirmed_empty" && none && full)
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
  const prospects = data?.leads.prospects ?? [];
  const cards = quietCards(folded, prospects, full, quiet);
  if (
    !full &&
    !cards.length &&
    !waiting?.length &&
    view.currency === "confirmed_empty"
  )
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
        <QuietLine leads={data?.leads} none={none} label={view.emptyLabel} />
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
      {(view.currency !== "confirmed_empty" || !cards.length) && (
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
      {waiting && <WaitingLines waiting={waiting} />}
      <QuietLeads
        folded={folded}
        full={full}
        shown={cards}
        prospects={prospects}
      />
      <DormantLine leads={data?.leads} />
    </section>
  );
}

function QuietLine({
  leads,
  label,
  none,
}: Readonly<{ none: boolean; leads?: HomeDeals["leads"]; label: string }>) {
  const folded = leads?.folded;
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
      <DormantLine leads={leads} />
    </div>
  );
}
