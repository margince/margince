// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { DealSay } from "../../components/dealsay";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadArrival, useArrivalText } from "../../components/leadinquiry";
import { hideLeadScore } from "../../components/leadscoremark";
import { LeadSpam } from "../../components/leadspam";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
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
import { DueMark } from "./daily.due";
import type { Fold, Prospects } from "./daily.leads.shown";
import { FoldedLine } from "./home.leads";
import { LeadAction } from "./homeleadaction";
import {
  attemptWords,
  type HomeLeadRow,
  leadDueText,
  leadExcerpt,
  leadHref,
  leadOpenLabel,
  leadSourceText,
  leadWords,
  quietLeadWords,
  replyOverdue,
} from "./homeleadrow";
import { useHomeLeadScore } from "./homeleadscore";

type Lead = HomeLeadRow | Prospects[number];

/** Who the lead is, what they say, and what is due: the shape every lead row takes. */
function LeadRow({
  name,
  who,
  score,
  tone,
  full,
  aside,
  children,
  foot,
}: Readonly<{
  /** The name as the control that opens the lead. */
  name: ReactNode;
  who: readonly (string | false | null | undefined)[];
  score: ReactNode;
  tone?: string;
  /** On the Leads page the row runs across, and its score stands at the end. */
  full: boolean;
  /** When the lead came in and where from. The front page keeps it in the
   *  score's reason, and prints it where a lead has no score. */
  aside?: ReactNode;
  children?: ReactNode;
  foot: ReactNode;
}>) {
  const line = who.filter(Boolean).join(", ");
  return (
    <li
      className="daily-lead-card"
      data-tone={tone}
      data-page={full || undefined}
    >
      <div className="daily-lead-who">
        <Heading
          size="small"
          as={full ? "h4" : "h3"}
          className="daily-lead-name"
        >
          {name}
        </Heading>
        <p className="daily-lead-company">
          {line && <span>{line}</span>}
          {!full && (score ?? aside)}
        </p>
      </div>
      <div className="daily-lead-say">{children}</div>
      <div className="daily-lead-foot">{foot}</div>
      {full && (
        <div className="daily-lead-aside">
          {score}
          {aside}
        </div>
      )}
    </li>
  );
}

/** Where a lead came from and when it arrived, on the lines the Leads page has room for. */
function LeadOrigin({ row }: Readonly<{ row: Lead }>) {
  const t = useT();
  return (
    <>
      <LeadArrival lead={row} />
      {"source" in row && row.source && (
        <span>{leadSourceText(row as HomeLeadRow, t)}</span>
      )}
    </>
  );
}

/** What a lead says: the message it sent, or Margince's words until that is read. */
function LeadSays({
  row,
  front,
}: Readonly<{ row: HomeLeadRow; front: boolean }>) {
  const { t, locale } = useRowWords();
  const said = <DealSay words={leadWords(row, t, locale)} inline />;
  const unread = leadExcerpt(row);
  const Excerpt = front ? ActivityExcerpt : VisibleExcerpt;
  return unread ? <Excerpt key={unread} id={unread} fallback={said} /> : said;
}

/**
 * One lead to answer. Its name opens it in the Worklist's Leads view, and the
 * verbs in its foot act without opening it. A notice (an automatic reply, a
 * bounce) shows what it is instead of a reply score that no reply earned. A
 * lead nobody owns carries its two choices instead: open it, or hand it on.
 */
export function LeadCard({
  row,
  full,
}: Readonly<{ row: HomeLeadRow; full: boolean }>) {
  const words = useRowWords();
  const { t, now } = words;
  const assessment = leadAssessment(row, t);
  const arrived = useArrivalText()(row)?.text;
  const score = useHomeLeadScore(
    row,
    isLeadNotice(row),
    "print",
    full ? undefined : [arrived, leadSourceText(row, t)],
  );
  const open = () => openQueue(`lead:${row.id}`, "leads");
  const task = attemptWords(row.next_attempt)?.said;
  return (
    <LeadRow
      full={full}
      tone={assessment?.tone}
      who={[row.company]}
      score={isLeadNotice(row) || hideLeadScore(row) ? null : score.mark}
      name={
        row.unassigned ? (
          <AppLink href={leadHref(row)}>{row.name}</AppLink>
        ) : (
          <button type="button" className="link-button" onClick={open}>
            {row.name}
          </button>
        )
      }
      aside={<LeadOrigin row={row} />}
      foot={
        <>
          {row.unassigned && (
            <span data-urgent>{t("home.lead.unassigned")}</span>
          )}
          {(isLeadNotice(row) || nonBuyer(row)) && (
            <span className="daily-lead-state">{assessment?.word}</span>
          )}
          <DueMark
            text={leadDueText(row, words)}
            urgent={replyOverdue(row, now)}
            own={!!task && task === leadWords(row, t, words.locale).said}
          />
          <span className="daily-lead-verbs">
            {row.unassigned ? (
              <LeadAction row={row} quiet />
            ) : (
              <>
                <button
                  type="button"
                  className="link-button daily-arrow-link"
                  aria-label={t("home.row.verbFor", {
                    verb: leadOpenLabel(row, t),
                    title: row.name,
                  })}
                  onClick={open}
                >
                  {leadOpenLabel(row, t)}
                </button>
                {row.suggest_deal && (
                  <LeadDealReview
                    lead={row}
                    className="link-button daily-arrow-link"
                  />
                )}
              </>
            )}
            <LeadSpam id={row.id} name={row.name} variant="link" />
          </span>
        </>
      }
    >
      <LeadSays row={row} front={!full} />
    </LeadRow>
  );
}

/** Leads parked as dormant stay one press away, as on the classic Home. */
export function DormantLine({
  leads,
}: Readonly<{ leads?: HomeDeals["leads"] }>) {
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
  full,
  groupLabel,
  prospect = false,
}: Readonly<{
  row: Prospects[number];
  full: boolean;
  groupLabel: boolean;
  prospect?: boolean;
}>) {
  const t = useT();
  const assessment = leadAssessment(row, t);
  const arrived = useArrivalText()(row)?.text;
  const score = useHomeLeadScore(
    row,
    isLeadNotice(row),
    "print",
    full ? undefined : [arrived],
  );
  const clock = useRowWords();
  const attempt = row.preview_basis === "task" ? row.next_attempt : undefined;
  const deadline = attempt?.at && whenText(attempt.at, attempt.has_time, clock);
  const arrivalOnly = groupLabel && arrived;
  const words =
    attemptWords(attempt) ?? quietLeadWords(row, assessment, t, clock.locale);
  return (
    <LeadRow
      full={full}
      tone={assessment?.tone}
      who={[row.title, row.company]}
      score={score.mark}
      name={<AppLink href={leadHref(row)}>{row.name}</AppLink>}
      aside={full && <LeadOrigin row={row} />}
      foot={
        <>
          <DueMark text={deadline || undefined} own={!!attempt?.subject} />
          <span className="daily-lead-state">
            {prospect ? (
              t("daily.leads.revisit")
            ) : arrivalOnly ? null : (
              <QuietLeadLabel row={row} assessment={assessment} />
            )}
          </span>
        </>
      }
    >
      {arrivalOnly ? (
        <LeadArrival lead={row} />
      ) : (
        <DealSay words={words} inline />
      )}
    </LeadRow>
  );
}

export function QuietLeads({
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
      <ul className="daily-lead-cards" data-page={full || undefined}>
        {shown.map((row) => (
          <QuietLeadCard
            key={row.id}
            row={row}
            full={full}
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
