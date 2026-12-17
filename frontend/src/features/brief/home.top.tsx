// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListChecks } from "lucide-react";
import { Fragment, type ReactNode, useId } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { Heading } from "../../design-system/heading";
import { usePrefersReducedMotion } from "../../design-system/motion";
import { ProvenanceTag } from "../../design-system/provenance";
import {
  formatDateTime,
  formatDayLong,
  formatNumber,
  formatTimeOfDay,
  hourInZone,
} from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { dealHref, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { useOpenSource } from "../../lib/opensource";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { taskHref } from "../../lib/taskreminders";
import { isUuid } from "../../lib/uuid";
import { useViewerZone } from "../../lib/viewerzone";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { NewTask } from "./brief.newtask";
import { openQueue } from "./brief.queue";
import { HOME_DAY_TIMING } from "./elementtiming";
import { greetingText } from "./home.greeting";
import { everySourceAnswered, sentenceCounts } from "./home.model";
import { commitmentWords } from "./home.nothingdue";
import { useWhen } from "./home.otherdue";
import { nextCommitment } from "./home.queue";
import { leadHref } from "./homeleadrow";

/** The ids the count sentence jumps to. */
export const HOME_DEALS_ID = "home-deals";
export const HOME_LEADS_ID = "home-leads";
export const HOME_OTHER_ID = "home-other";

/**
 * A count scrolls to its section and moves focus to the section's heading, which
 * has a name and shows where focus landed.
 */
function useJumpToHeading(): (id: string) => void {
  const reduced = usePrefersReducedMotion();
  return (id) => {
    const section = document.getElementById(id);
    if (!section) return;
    section.scrollIntoView({
      behavior: reduced ? "auto" : "smooth",
      block: "start",
    });
    section
      .querySelector<HTMLElement>(".panel-title")
      ?.focus({ preventScroll: true });
  };
}

function Jump({ to, children }: Readonly<{ to: string; children: ReactNode }>) {
  const jump = useJumpToHeading();
  return (
    <button type="button" className="home-count-jump" onClick={() => jump(to)}>
      {children}
    </button>
  );
}

/**
 * The one suggested call, named by the contact's full display name. A row with
 * no contact gets the count form, so a deal name is never offered as someone
 * to phone.
 */
function suggestedCall(
  deals: readonly HomeDealRow[],
  t: ReturnType<typeof useT>,
): string | undefined {
  const row = [...deals]
    .sort((a, b) => a.rank - b.rank)
    .find(
      (deal) =>
        deal.state === "suggested" &&
        deal.counts_for_today &&
        readersOwn(deal) &&
        !deal.pause_ends_at,
    );
  const name = row?.contact?.name;
  if (!row || !name || looksLikeEmail(name)) return undefined;
  return row.company?.name
    ? t("home.sentence.suggestsOne", { name, company: row.company.name })
    : t("home.sentence.suggestsOneAlone", { name });
}

/**
 * What the sentence says when nothing needs the reader. It says "all clear" only
 * for a fully read day with nothing planned. Otherwise it names the next
 * commitment, so a retry planned for 14:00 is not lost behind an all clear.
 */
function useEmptySentence(
  data: HomeDeals,
  suggested: number,
  stale: boolean,
): string {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const plural = usePlural();
  const whenOther = useWhen();
  if (stale || !everySourceAnswered(data.sections)) {
    return t("home.sentence.unread");
  }
  if (
    data.review?.first ||
    data.review?.coverage === "partial" ||
    data.review?.coverage === "pending"
  )
    return "";
  const pending = data.deals.filter((row) => row.assessment_pending).length;
  if (pending)
    return plural("home.deals.pending", pending, {
      count: formatNumber(pending, locale),
    });
  if (suggested > 0) return t("home.sentence.nothingDue");
  const next = nextCommitment(data, [], now);
  if (!next) {
    const failed = data.deals.find((row) => row.source.delivery_issue);
    return failed
      ? `${t("home.state.failedDelivery")} · ${failed.name}`
      : t("home.sentence.allClear");
  }
  return t(
    "home.sentence.nothingNow",
    commitmentWords(next, { t, locale, zone, now }, whenOther),
  );
}

/**
 * The count sentence. Each count jumps to its section. Obligations (deals that
 * need the reader, other things due today) and suggestions are counted apart.
 * A section that could not be read never turns into "all clear".
 */
export function CountSentence({
  data,
  staleAsOf,
}: Readonly<{
  data: HomeDeals;
  /** When the counts were last read, once a refresh has failed. */
  staleAsOf?: string;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { deals, leads, others, suggested } = sentenceCounts(data.counts);
  const parts: ReactNode[] = [];
  if (deals > 0) {
    parts.push(
      <Jump key="deals" to={HOME_DEALS_ID}>
        {plural("home.sentence.deals", deals, {
          count: formatNumber(deals, locale),
        })}
      </Jump>,
    );
  }
  if (leads > 0) {
    parts.push(
      <Jump key="leads" to={HOME_LEADS_ID}>
        {plural("home.sentence.leads", leads, {
          count: formatNumber(leads, locale),
        })}
      </Jump>,
    );
  }
  if (others > 0) {
    const key =
      parts.length > 0 ? "home.sentence.othersMixed" : "home.sentence.others";
    parts.push(
      <Jump key="others" to={HOME_OTHER_ID}>
        {plural(key, others, {
          count: formatNumber(others, locale),
        })}
      </Jump>,
    );
  }
  const joined = listFormat(locale, { type: "conjunction" }).formatToParts(
    parts.map((_, index) => String(index)),
  );
  const rest =
    (!data.review || data.review.coverage === "unavailable") && suggested > 0
      ? suggestedCall(data.deals, t)
      : undefined;
  const none = parts.length === 0;
  const stale = staleAsOf !== undefined;
  const empty = useEmptySentence(data, suggested, stale);
  return (
    <>
      {none
        ? empty
        : joined.map((part, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the list is fixed by position
            <Fragment key={index}>
              {part.type === "element" ? parts[Number(part.value)] : part.value}
            </Fragment>
          ))}
      {suggested > 0 && " "}
      {!none && !everySourceAnswered(data.sections) && (
        <span> {t("home.sentence.unread")}</span>
      )}
      {suggested > 0 && (
        <span className="home-count-suggested">
          <Jump to={HOME_DEALS_ID}>
            {suggested === 1 && rest
              ? rest
              : plural("home.sentence.suggests", suggested, {
                  count: formatNumber(suggested, locale),
                })}
          </Jump>
        </span>
      )}
      {stale && <span> {t("state.staleAsOf", { when: staleAsOf })}</span>}
    </>
  );
}

/**
 * The top of Home: when it was prepared, the greeting, the count sentence, and
 * the one button that opens the Worklist.
 */
export function HomeTop({
  data,
  firstName,
  dials,
  refreshFailedSince,
}: Readonly<{
  data: HomeDeals | undefined;
  firstName: string | null;
  dials: ReactNode;
  /** When the counts shown were read, once a later refresh has failed. */
  refreshFailedSince?: number;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const at = new Date(now);
  const brief = data?.brief_generated_at;
  const fresh = brief ? (data?.counts.new_since_brief ?? 0) : 0;
  const prepared = fresh > 0 ? brief : (data?.review?.as_of ?? brief);
  const total = data ? sentenceCounts(data.counts).total : 0;
  const countId = useId();
  const openSource = useOpenSource();
  const staleAsOf =
    data && refreshFailedSince !== undefined
      ? formatDateTime(new Date(refreshFailedSince).toISOString(), locale, zone)
      : undefined;
  return (
    <header className="home-top">
      <div>
        <div className="home-meta">
          <span>{formatDayLong(at.toISOString(), locale, zone)}</span>
          {prepared && (
            <span>
              {t("home.meta.prepared", {
                time: formatTimeOfDay(prepared, locale, zone),
              })}
              {fresh > 0 &&
                ` · ${plural("home.meta.newSince", fresh, { count: formatNumber(fresh, locale) })}`}
            </span>
          )}
          {data?.review && (
            <AppLink href={routeHash(settingsHref("account"))}>
              {t("homeReview.access")}
            </AppLink>
          )}
          {dials}
        </div>
        <Heading size="large" as="h1" className="t-voice-greeting">
          {greetingText(firstName, hourInZone(at, zone), t)}
        </Heading>
        {data?.review && !staleAsOf && (
          <PersonalPriority
            leads={data.leads.rows}
            review={data.review}
            onOpenEmail={openSource}
          />
        )}
        {data && (
          <p
            className="home-count t-voice-lead"
            id="brief-today"
            elementtiming={HOME_DAY_TIMING}
          >
            <CountSentence data={data} staleAsOf={staleAsOf} />
          </p>
        )}
      </div>
      <div className="home-tools">
        <NewTask />
        {total > 0 && (
          <>
            <Button
              variant="primary"
              aria-describedby={countId}
              onClick={() => {
                markJourney("home:drawer-press");
                openQueue();
              }}
            >
              <ListChecks aria-hidden="true" />
              {t("home.workThrough")}
            </Button>
            <span className="sr-only" id={countId}>
              {plural("home.workThrough.count", total, {
                count: formatNumber(total, locale),
              })}
            </span>
          </>
        )}
      </div>
    </header>
  );
}

function PersonalPriority({
  leads,
  review,
  onOpenEmail,
}: Readonly<{
  leads: HomeDeals["leads"]["rows"];
  review: NonNullable<HomeDeals["review"]>;
  onOpenEmail: ((id: string) => void) | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const incomplete = review.coverage === "partial";
  const pending = review.coverage === "pending";
  if (pending && !review.as_of)
    return <p className="t-caption">{t("homeReview.pending")}</p>;
  if (review.coverage === "unavailable")
    return <p className="t-caption">{t("homeReview.unavailable")}</p>;
  const active = review.decisions.flatMap(({ action, obligation, why }) => {
    if ((action !== "act" && action !== "check") || !why.trim()) return [];
    const control = priorityLink(obligation, t, onOpenEmail, leads);
    return control ? [{ obligation, why, control }] : [];
  });
  const badge = <ProvenanceTag provenance={{ kind: "agent" }} />;
  const first = active.find((item) => item.obligation === review.first);
  const rest = active.filter((item) => item !== first);
  return (
    <>
      {pending && review.as_of && (
        <p className="t-caption">
          {t("homeReview.previous", {
            when: formatDateTime(review.as_of, locale, zone),
          })}
        </p>
      )}
      {first && (
        <p className="home-count t-voice-lead">
          {badge} {first.why} {first.control}
        </p>
      )}
      {rest.length > 0 && (
        <Disclosure
          summary={
            <>
              {t("homeReview.more")} {badge}
            </>
          }
        >
          <ol className="home-priorities t-voice">
            {rest.map(({ obligation, why, control }) => (
              <li key={obligation}>
                {why} {control}
              </li>
            ))}
          </ol>
        </Disclosure>
      )}
      {incomplete && <p className="t-caption">{t("homeReview.partial")}</p>}
    </>
  );
}

function priorityLink(
  obligation: string,
  t: ReturnType<typeof useT>,
  onOpenEmail: ((id: string) => void) | null,
  leads: HomeDeals["leads"]["rows"],
) {
  const [kind, id] = obligation.split(":");
  if (!id || !isUuid(id)) return null;
  switch (kind) {
    case "deal":
      return <AppLink href={dealHref({ id })}>{t("deal.openDeal")}</AppLink>;
    case "lead": {
      const row = leads.find((row) => row.id === id);
      return (
        <>
          <AppLink href={leadHref({ id })}>
            {t("notifications.action.openLead")}
          </AppLink>{" "}
          {row?.suggest_deal && <LeadDealReview lead={row} />}
        </>
      );
    }
    case "mail":
      return (
        <AppLink href={waitingMessageHref(id)}>
          {t("deal.standing.next.openMessage")}
        </AppLink>
      );
    case "sent":
      if (!onOpenEmail) return null;
      return (
        <Button
          variant="link"
          aria-haspopup="dialog"
          onClick={() => onOpenEmail(id)}
        >
          {t("deal.standing.next.openMessage")}
        </Button>
      );
    case "activity":
      return <AppLink href={taskHref(id)}>{t("home.action.openTask")}</AppLink>;
    default:
      return null;
  }
}
