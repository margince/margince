// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadArrival } from "../../components/leadinquiry";
import { LeadSpam } from "../../components/leadspam";
import { AppLink } from "../../design-system/applink";
import { SurfaceState } from "../../design-system/surfacestate";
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
import { HomeLeadScore } from "./homeleadscore";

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
          {isLeadNotice(row) || nonBuyer(row) ? (
            <span className="daily-lead-state">{assessment?.word}</span>
          ) : (
            <HomeLeadScore lead={row} />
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
        <LeadArrival lead={row} />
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
      <LeadSpam id={row.id} />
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
        row.lead_engagement === "commercial" &&
        row.assessment_status === "review" &&
        Boolean(row.assessment_reason?.trim()) &&
        !nonBuyer(row) &&
        !isLeadNotice(row) &&
        !shown.some((card) => card.id === row.id),
    )
    .slice(0, LEADS_ON_FRONT - shown.length);
}

function frontCards(full: boolean, quiet: boolean, leads?: HomeDeals["leads"]) {
  const folded = leads?.folded;
  const context = contextLeads(full, quiet, folded);
  const prospects = prospectCards(quiet, context, leads);
  const cards =
    !full && quiet && !context.length && !prospects.length
      ? openLeadCards(folded?.entries)
      : context;
  return { cards, prospects };
}

function openLeadCards(entries: Fold["entries"]) {
  const available = entries ?? [];
  const candidates = available.filter(
    (row) =>
      !isLeadNotice(row) &&
      row.lead_intent !== "spam" &&
      row.lead_engagement !== "rejection" &&
      row.lead_engagement !== "irrelevant",
  );
  const reconnect = candidates.filter(
    (row) =>
      row.lead_engagement === "networking" && row.assessment_reason?.trim(),
  );
  const others = candidates.filter(
    (row) =>
      !reconnect.includes(row) &&
      !nonBuyer(row) &&
      row.lead_engagement !== "colleague",
  );
  const picks = [...reconnect, ...others];
  return (picks.length ? picks : available).slice(0, LEADS_ON_FRONT);
}

const previewLabels = {
  meeting: "daily.leads.meeting",
  task: "daily.leads.task",
  inquiry: "daily.leads.inquiry",
} as const;

function QuietLeadLabel({
  row,
  word,
}: Readonly<{ row: Prospects[number]; word?: string }>) {
  const t = useT();
  const zone = useViewerZone();
  const { locale } = useLocale();

  const shared = row.shared_email_at;
  if (
    !row.preview &&
    row.lead_engagement === "networking" &&
    row.assessment_reason?.trim() &&
    row.lead_intent !== "spam"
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
      : word;
}

function QuietLeadCard({
  row,
  prospect = false,
}: Readonly<{ row: Prospects[number]; prospect?: boolean }>) {
  const t = useT();
  const assessment = leadAssessment(row, t);
  const shared = row.shared_email_at;
  const basis =
    row.preview_basis && row.preview_basis !== "shared"
      ? valueFor(previewLabels, row.preview_basis, undefined)
      : undefined;
  const reason = row.assessment_reason?.trim();

  return (
    <li>
      <AppLink
        href={leadHref(row)}
        className="daily-lead-card"
        data-tone={assessment?.tone}
      >
        <span className="daily-lead-card-top">
          <span className="daily-lead-state">
            {prospect ? (
              t("daily.leads.revisit")
            ) : (
              <QuietLeadLabel row={row} word={assessment?.word} />
            )}
          </span>
          {!isLeadNotice(row) && <HomeLeadScore lead={row} />}
        </span>
        <span className="daily-lead-name">{row.name}</span>
        <LeadArrival lead={row} />
        {(row.title || row.company) && (
          <span className="daily-lead-company">
            {[row.title, row.company].filter(Boolean).join(" · ")}
          </span>
        )}
        {shared && !reason ? (
          <span className="daily-lead-say t-voice">
            {t("daily.leads.recipient")}
          </span>
        ) : reason ? (
          <span className="daily-lead-say t-voice">
            {assessment?.driver ?? reason}
          </span>
        ) : basis ? (
          <span className="daily-lead-say">{t(basis)}</span>
        ) : null}
      </AppLink>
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
        {shown.map((row) => (
          <QuietLeadCard key={row.id} row={row} />
        ))}
        {prospects.map((row) => (
          <QuietLeadCard key={row.id} row={row} prospect />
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
  const none =
    !folded &&
    dormant === 0 &&
    !data?.leads.waiting?.length &&
    !data?.leads.prospects?.length;
  if (view.currency === "confirmed_empty" && none && full)
    return (
      <DailyStrip
        title={t("daily.leads.empty")}
        note={t("daily.leads.emptyNote")}
        action={<DailyAdd kind="lead" />}
      />
    );
  const { cards, prospects } = frontCards(full, quiet, data?.leads);
  if (
    !full &&
    !cards.length &&
    !prospects.length &&
    !data?.leads.waiting?.length &&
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
        shown={cards}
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
