// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { DealSay } from "../../components/dealsay";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadArrival, useArrivalText } from "../../components/leadinquiry";
import { LeadSpam } from "../../components/leadspam";
import { AppLink } from "../../design-system/applink";
import { ArrowRight } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { activityDay } from "../../format/activitywhen";
import {
  formatDayMonth,
  formatNumber,
  identifierNumber,
} from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { whenText } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import {
  isLeadNotice,
  leadAssessment,
  missingAssessment,
  nonBuyer,
} from "../../lib/leadassessment";
import { reviewCopy } from "../../lib/reviewcopy";
import { routeHash } from "../../lib/router";
import { useRowWords } from "../../lib/rowwords";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { ActivityExcerpt, VisibleExcerpt } from "./daily.activityexcerpt";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { type Fold, leadCards, type Prospects } from "./daily.leads.shown";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
import { LeadAction } from "./homeleadaction";
import {
  attemptWords,
  type HomeLeadRow,
  leadDueText,
  leadExcerpt,
  leadHref,
  leadOpenLabel,
  leadSourceText,
  leadsInHomeOrder,
  leadWords,
  quietLeadWords,
  replyOverdue,
} from "./homeleadrow";
import { useHomeLeadScore } from "./homeleadscore";

type SectionRead = Parameters<typeof useSectionView>[2];

/** The lead by name, when it came in, and one line of facts. */
function LeadWho({
  row,
  facts,
}: Readonly<{
  row: HomeLeadRow | Prospects[number];
  facts: readonly (string | false | null | undefined)[];
}>) {
  const line = facts.filter(Boolean).join(" · ");
  return (
    <>
      <span className="daily-lead-name">{row.name}</span>
      <LeadArrival lead={row} />
      {line && <span className="daily-lead-company">{line}</span>}
    </>
  );
}

/** What a lead's card says, whichever way it opens. */
function LeadCardWords({
  row,
  mark,
  opens,
  front,
}: Readonly<{
  row: HomeLeadRow;
  mark: ReactNode;
  front: boolean;
  opens?: ReactNode;
}>) {
  const words = useRowWords();
  const { t, now } = words;
  const due = leadDueText(row, words);
  const assessment = leadAssessment(row, t);
  const said = <DealSay words={leadWords(row, t, words.locale)} inline />;
  const unread = leadExcerpt(row);
  const source = leadSourceText(row, t);
  const Excerpt = front ? ActivityExcerpt : VisibleExcerpt;
  return (
    <>
      <span className="daily-lead-card-top">
        {(isLeadNotice(row) || nonBuyer(row)) && (
          <span className="daily-lead-state">{assessment?.word}</span>
        )}
        {mark}
        {due && (
          <span
            className="daily-lead-due"
            data-urgent={replyOverdue(row, now) || undefined}
          >
            {due}
          </span>
        )}
      </span>
      <LeadWho
        row={row}
        facts={[row.company, row.unassigned && t("home.lead.unassigned")]}
      />
      <span className="daily-lead-say">
        {unread ? <Excerpt key={unread} id={unread} fallback={said} /> : said}
      </span>
      {source && <span className="daily-lead-source">{source}</span>}
      {opens && <span className="daily-lead-foot">{opens}</span>}
    </>
  );
}

/** Rare and undoable, so it is one quiet word across from the way in. */
function LeadSpamLink({ row }: Readonly<{ row: HomeLeadRow }>) {
  return (
    <span className="daily-lead-spam">
      <LeadSpam id={row.id} name={row.name} variant="link" />
    </span>
  );
}

/**
 * One lead as a card: the whole card opens it in the Worklist's Leads view,
 * where every lead is listed. A notice (an automatic reply, a bounce) shows
 * what it is instead of a reply score that no reply earned. A lead nobody owns
 * carries its two choices instead: open it, or hand it to a colleague.
 */
function LeadCard({
  row,
  front,
}: Readonly<{ row: HomeLeadRow; front: boolean }>) {
  const t = useT();
  const tone = leadAssessment(row, t)?.tone;
  // A card that is no button itself gives the score a stop of its own.
  const score = useHomeLeadScore(
    row,
    isLeadNotice(row),
    row.unassigned ? "panel" : "card",
  );
  return (
    <li>
      {row.unassigned ? (
        <div className="daily-lead-card" data-choices data-tone={tone}>
          <LeadCardWords front={front} row={row} mark={score.mark} />
          <span className="daily-lead-choices">
            <LeadAction row={row} />
            <LeadSpamLink row={row} />
          </span>
        </div>
      ) : (
        <button
          type="button"
          {...score.focusProps}
          className="daily-lead-card"
          data-icons-still
          data-tone={tone}
          onClick={() => openQueue(`lead:${row.id}`, "leads")}
        >
          <LeadCardWords
            front={front}
            row={row}
            mark={score.mark}
            opens={
              <span className="daily-arrow-link">
                {leadOpenLabel(row, t)}
                <ArrowRight aria-hidden="true" />
              </span>
            }
          />
        </button>
      )}
      {!row.unassigned && <LeadSpamLink row={row} />}
      {!row.unassigned && row.suggest_deal && (
        <span className="daily-lead-deal">
          <LeadDealReview lead={row} className="link-button" />
        </span>
      )}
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

/** A lead nobody has assessed yet, with nothing else to say about it. */
function needsQualification(row: Prospects[number]) {
  return (
    missingAssessment(row) &&
    !row.preview_basis &&
    !row.shared_email_at &&
    !row.next_attempt
  );
}

function QuietLeadCard({
  row,
  groupLabel,
  prospect = false,
}: Readonly<{
  row: Prospects[number];
  /** One line over the cards already says that none is assessed. */
  groupLabel: boolean;
  prospect?: boolean;
}>) {
  const t = useT();
  const assessment = leadAssessment(row, t);
  const score = useHomeLeadScore(row, isLeadNotice(row));
  const clock = useRowWords();
  const attempt = row.preview_basis === "task" ? row.next_attempt : undefined;
  const deadline = attempt?.at && whenText(attempt.at, attempt.has_time, clock);
  const words =
    attemptWords(attempt) ?? quietLeadWords(row, assessment, t, clock.locale);
  const arrived = useArrivalText()(row)?.text;
  const arrivalOnly = groupLabel && !!arrived;
  return (
    <li>
      <AppLink
        href={leadHref(row)}
        {...score.focusProps}
        className="daily-lead-card"
        data-icons-still
        data-tone={assessment?.tone}
      >
        <span className="daily-lead-card-top">
          <span className="daily-lead-state">
            {prospect ? (
              t("daily.leads.revisit")
            ) : arrivalOnly ? null : (
              <QuietLeadLabel row={row} assessment={assessment} />
            )}
          </span>
          {score.mark}
        </span>
        <LeadWho row={row} facts={[row.title, row.company, deadline]} />
        {!arrivalOnly && (
          <span className="daily-lead-say">
            <DealSay words={words} inline />
          </span>
        )}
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
  const t = useT();
  const groupLabel = !full && shown.every(needsQualification);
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
      {groupLabel && <p className="daily-foot">{t("daily.leads.qualify")}</p>}
      <ul className="daily-lead-cards">
        {shown.map((row) => (
          <QuietLeadCard
            key={row.id}
            row={row}
            groupLabel={groupLabel}
            prospect={prospects.some(
              (p) =>
                p.id === row.id &&
                row.lead_engagement === "commercial" &&
                reviewCopy(row.assessment_reason),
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
  const view = useSectionView(data?.sections.leads, rows.length, read);
  const {
    shown,
    folded,
    waiting,
    none,
    prospects,
    cards,
    outsideOnly,
    showActive,
  } = leadCards(data, rows, full, view.currency);
  if (view.currency === "confirmed_empty" && none && full)
    return (
      <DailyStrip
        title={t("daily.leads.empty")}
        words={{ said: t("daily.leads.emptyNote"), step: true }}
        action={<DailyAdd kind="lead" />}
      />
    );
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
      {showActive && (
        <SurfaceState
          state={view.state}
          emptyLabel={view.emptyLabel}
          loadingLabel={t("daily.page.leads")}
          detail={view.detail}
        >
          <ul className="daily-lead-cards">
            {shown.map((row) => (
              <LeadCard key={row.id} row={row} front={!full} />
            ))}
          </ul>
        </SurfaceState>
      )}
      {outsideOnly && !cards.length && (
        <p className="daily-foot">{t("daily.review.outsideSales")}</p>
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
