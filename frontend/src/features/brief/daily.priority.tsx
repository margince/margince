// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useId } from "react";
import { DealSay } from "../../components/dealsay";
import { dealConversation } from "../../components/homedealaction";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadScoreMark } from "../../components/leadscoremark";
import { AppLink } from "../../design-system/applink";
import { Badge, Button } from "../../design-system/atoms";
import { FactLine } from "../../design-system/factline";
import { Heading } from "../../design-system/heading";
import { ArrowRight } from "../../design-system/icons";
import { Voice } from "../../design-system/voice";
import { formatNumber } from "../../format/format";
import { formatDateTime } from "../../format/format.dates";
import {
  type Locale,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { amountOf, dealHref, sourceName } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { isLeadNotice } from "../../lib/leadassessment";
import { useOpenSource } from "../../lib/opensource";
import { routeHash } from "../../lib/router";
import { useRowWords } from "../../lib/rowwords";
import { taskHref } from "../../lib/taskreminders";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { ActivityExcerpt } from "./daily.activityexcerpt";
import { useOwnWords } from "./daily.due";
import { DailyStrip } from "./daily.empty";
import { lateWords, openWords, useEntryWhen } from "./daily.entry";
import { Kicker } from "./daily.kicker";
import {
  type DailyAdvice,
  type DailyFront,
  nextRows,
  priorityWords,
  type Recommendation,
  recordWords,
} from "./daily.model";
import { dailySourceFacts } from "./daily.pipeline";
import { quietWords } from "./daily.quiet";
import { reviewEmail, reviewSummary } from "./daily.review";
import { UpNext } from "./daily.upnext";
import { HOME_DAY_TIMING } from "./elementtiming";
import { HomeForecast } from "./home.forecast";
import type { QueueEntry } from "./home.queue";
import { leadExcerpt, leadHref } from "./homeleadrow";

/** The source a deal recommendation stands on, linked when it can be opened. */
function DealSource({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const facts = dailySourceFacts(deal, useRowWords());
  if (facts.length === 0) return null;
  const ref = deal.source.ref;
  const href = ref ? subjectHref({ subject: ref }) : undefined;
  return href ? (
    <AppLink className="daily-source" href={href}>
      <FactLine facts={facts} />
    </AppLink>
  ) : (
    <span className="daily-source">
      <FactLine facts={facts} />
    </span>
  );
}

function RecommendationGo({ rec }: Readonly<{ rec: Recommendation }>) {
  const t = useT();
  const openSource = useOpenSource();
  if (rec.entry?.kind === "deal" && rec.entry.reviewAction !== "check") {
    // The one step of the leading card, filled as every other kind of it is.
    const conversation = dealConversation(
      rec.entry.deal,
      (id) => openQueue(`task:${id}`),
      true,
    );
    if (conversation) return conversation;
  }
  const email = reviewEmail(rec);
  if (email && openSource)
    return (
      <Button
        variant="primary"
        aria-haspopup="dialog"
        onClick={() => openSource(email)}
      >
        {t("deal.standing.next.openMessage")}
      </Button>
    );
  if (rec.entry) {
    const { key } = rec.entry;
    return (
      <Button variant="primary" onClick={() => openQueue(key, "focus")}>
        {openWords(rec.entry, t)}
      </Button>
    );
  }
  const link = (href: string, label: string) => (
    <AppLink className="btn btn-primary" href={href}>
      {label}
    </AppLink>
  );
  switch (rec.kind) {
    case "deal":
      return link(dealHref({ id: rec.id }), t("deal.openDeal"));
    case "lead":
      return link(leadHref({ id: rec.id }), t("notifications.action.openLead"));
    case "mail":
      return link(
        waitingMessageHref(rec.id),
        t("deal.standing.next.openMessage"),
      );
    case "activity":
      return link(taskHref(rec.id), t("home.action.openTask"));
    case "sent":
      return openSource ? (
        <Button
          variant="primary"
          aria-haspopup="dialog"
          onClick={() => openSource(rec.id)}
        >
          {t("daily.priority.followUp")}
        </Button>
      ) : (
        link(waitingMessageHref(rec.id), t("deal.standing.next.openMessage"))
      );
  }
}

/** When the story is due. A late one says since when. */
function StoryDue({ rec }: Readonly<{ rec: Recommendation }>) {
  const t = useT();
  const when = useEntryWhen();
  const due = rec.entry ? when(rec.entry) : undefined;
  if (!due?.text) return null;
  const late = "overdue" in due && due.overdue;
  return (
    <span
      className="daily-lead-when t-num"
      data-urgent={due.urgent || late || undefined}
    >
      {late ? lateWords(due.text, t) : due.text}
    </span>
  );
}

/**
 * The lead deal's stage and forecast under the story. A wide paper sets them
 * beside it, with the deal's name and value.
 */
function LeadFacts({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const amount = amountOf(deal, locale);
  return (
    <aside className="daily-lead-facts" aria-label={deal.name}>
      <AppLink className="daily-lead-facts-deal" href={dealHref(deal)}>
        {deal.name}
      </AppLink>
      <dl>
        {deal.stage_label && (
          <div>
            <dt>{t("daily.lead.stage")}</dt>
            <dd>{deal.stage_label}</dd>
          </div>
        )}
        {amount?.kind === "amount" && (
          <div data-wide>
            <dt>{t("daily.lead.value")}</dt>
            <dd className="t-num">{amount.text}</dd>
          </div>
        )}
        {deal.win_probability != null && (
          <div>
            <dt>{t("daily.lead.probability")}</dt>
            <dd>
              <HomeForecast row={deal} compact />
            </dd>
          </div>
        )}
      </dl>
    </aside>
  );
}

function LeadText({
  rec,
  titleId,
}: Readonly<{ rec: Recommendation; titleId: string }>) {
  const message =
    rec.priorityOnly && (rec.kind === "mail" ? rec.id : leadExcerpt(rec.lead));
  const details =
    rec.more || rec.plain || rec.quote ? (
      <div className="daily-lead-dek">
        <DealSay words={{ ...rec, said: rec.more }} inline />
      </div>
    ) : null;
  const record = rec.named && !rec.task;
  // Only the AI review's own headline is set large and Bold. A task that leads
  // without one has the light title of the band it stands in for.
  const print =
    rec.task || rec.priorityOnly ? "t-editorial" : "daily-lead-headline";
  return (
    <>
      <Heading
        size="large"
        as="h3"
        id={titleId}
        className={record ? "daily-lead-title" : `daily-lead-title ${print}`}
        elementtiming={HOME_DAY_TIMING}
      >
        {record ? rec.title : <Voice inline>{rec.title}</Voice>}
      </Heading>
      {message ? (
        <ActivityExcerpt
          id={message}
          fallback={details}
          className="daily-lead-dek"
        />
      ) : (
        (details ??
        (rec.item?.source === "task" && !rec.item.why?.text ? (
          <ActivityExcerpt
            id={rec.item.id}
            title={rec.title}
            className="daily-lead-dek"
          />
        ) : null))
      )}
    </>
  );
}

/**
 * The front page's lead: Margince's first recommendation, its reason, and the
 * way into it.
 */
function LeadStory({
  rec,
  nextAvailable,
}: Readonly<{ rec: Recommendation; nextAvailable: boolean }>) {
  const { locale } = useLocale();
  const t = useT();
  const deal =
    rec.deal ?? (rec.entry?.kind === "deal" ? rec.entry.deal : undefined);
  const lead =
    rec.lead ?? (rec.entry?.kind === "lead" ? rec.entry.lead : undefined);
  const amount = deal ? amountOf(deal, locale) : undefined;
  const titleId = useId();
  const own = useOwnWords()(rec);
  return (
    <article className="daily-lead" aria-labelledby={titleId}>
      <div>
        <div className="daily-lead-top">
          <div className="daily-lead-context">
            {nextAvailable && (
              <span className="daily-lead-next">
                {t("daily.priority.nextAvailable")}
              </span>
            )}
            <Kicker rec={rec} />
            <StoryDue rec={rec} />
            {!own && !rec.priorityOnly && !rec.named && (
              <Badge job="category">{t("daily.priority.suggestedByAi")}</Badge>
            )}
          </div>
          {amount?.kind === "amount" && (
            <span className="daily-lead-amount t-num">{amount.text}</span>
          )}
          {!deal && lead && !isLeadNotice(lead) && (
            <LeadScoreMark lead={lead} tabStop />
          )}
        </div>
        <LeadText rec={rec} titleId={titleId} />
        <div className="daily-lead-go">
          <RecommendationGo rec={rec} />
          {rec.suggestDeal && lead && <LeadDealReview lead={lead} />}
          {deal && <DealSource deal={deal} />}
        </div>
      </div>
      {deal && <LeadFacts deal={deal} />}
    </article>
  );
}

function pendingWords(
  next: QueueEntry | undefined,
  t: Translator,
  locale: Locale,
) {
  if (!next || next.kind === "other") return;
  if (next.kind === "lead") return recordWords({ lead: next.lead }, t, locale);
  const { deal } = next;
  const { source } = deal;
  const name = sourceName(deal);
  if (source.kind === "review" && source.activity_kind === "email" && name)
    return { said: t("homeReview.messageFrom", { name }), step: true };
  return recordWords({ deal }, t, locale);
}

/** What stands in the lead's place when no recommendation leads, with the way to the list. */
function QuietLead({
  data,
  front,
  pending,
  stale,
  work,
}: Readonly<{
  data: HomeDeals | undefined;
  front: DailyFront;
  pending: boolean;
  /** The last refresh failed, so what shows may be out of date. */
  stale: boolean;
  /** The number of items proposed for Focus. */
  work: number;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const countId = useId();
  if (pending && !data)
    return (
      <DailyStrip
        titleId="brief-loading"
        loading
        title={t("common.loading")}
        words={{ said: t("homeReview.steps"), step: true }}
        action={
          <AppLink href={routeHash({ screen: "worklist" })}>
            {t("home.workThrough")}
          </AppLink>
        }
      />
    );
  const next = front.advice.state === "pending" ? front.advice.next : undefined;
  return (
    <DailyStrip
      titleId="brief-today"
      title={quietWords(t, plural, locale, data, front, stale)}
      words={
        (stale ? undefined : pendingWords(next, t, locale)) ??
        (data?.plan?.mode === "quiet"
          ? undefined
          : { said: t("homeReview.steps"), step: true })
      }
      action={
        work > 0 ? (
          <>
            <button
              type="button"
              className="link-button daily-arrow-link"
              aria-describedby={countId}
              onClick={() => openQueue(undefined, "focus")}
            >
              {t("home.workThrough")}
              <ArrowRight aria-hidden="true" />
            </button>
            <span className="sr-only" id={countId}>
              {plural("home.workThrough.count", work, {
                count: formatNumber(work, locale),
              })}
            </span>
          </>
        ) : !data ? (
          <AppLink href={routeHash({ screen: "worklist" })}>
            {t("home.workThrough")}
          </AppLink>
        ) : (
          <Button variant="link" onClick={() => openQueue()}>
            {t("home.workThrough")}
          </Button>
        )
      }
    />
  );
}

/** What the advice stands on: a review being redone, a partial one, or an old answer. */
function AdviceNote({
  advice,
  staleAsOf,
}: Readonly<{
  advice: DailyAdvice;
  staleAsOf?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (advice.state === "none") return null;
  const notes =
    advice.state !== "reviewed"
      ? []
      : [
          advice.previous &&
            t(
              advice.first?.priorityOnly
                ? "daily.review.savedAt"
                : "homeReview.prepared",
              {
                when: formatDateTime(advice.previous, locale, zone),
              },
            ),
          advice.partial && t("homeReview.partial"),
          advice.stale &&
            staleAsOf &&
            t("state.staleAsOf", { when: staleAsOf }),
        ].filter(Boolean);
  return notes.length ? (
    <p className="daily-front-note">{notes.join(" ")}</p>
  ) : null;
}

/**
 * Margince's recommendations for today: the first one while it holds, and up
 * to four more. Without a recommendation the lead says why and opens the
 * Worklist; queue rows never stand in for advice.
 */
export function DailyPriority({
  data,
  front,
  pending,
  stale,
}: Readonly<{
  data: HomeDeals | undefined;
  front: DailyFront;
  pending: boolean;
  /** The last refresh failed, so what shows may be out of date. */
  stale: boolean;
}>) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const t = useT();
  const plural = usePlural();
  const { advice } = front;
  const first =
    advice.state === "reviewed" && advice.first
      ? priorityWords(advice.first, t, locale)
      : undefined;
  useEffect(() => {
    if (pending || !data) return;
    if (first && !first.priorityOnly) markJourney("home:ai-priority");
    else
      markJourney(
        data?.plan?.mode === "quiet" ? "home:quiet-plan" : "home:working-plan",
      );
  }, [first, pending, data]);
  const summary = reviewSummary(advice, t, plural, locale);
  const upNext = nextRows(front, t, locale);
  const staleAsOf = data ? formatDateTime(data.as_of, locale, zone) : undefined;
  return (
    <div className="daily-front" data-single={upNext.length === 0 || undefined}>
      <div className="daily-front-lead">
        {summary && (
          <Heading size="small" as="h2" className="daily-review-summary">
            {summary}
          </Heading>
        )}
        {first ? (
          <LeadStory
            rec={first}
            nextAvailable={advice.state === "reviewed" && advice.nextAvailable}
          />
        ) : (
          <QuietLead
            data={data}
            front={front}
            pending={pending}
            stale={stale}
            work={front.round.length}
          />
        )}
        {data?.plan?.as_of &&
          data.plan.mode !== "dated" &&
          !first?.priorityOnly && (
            <p className="daily-front-note">
              {t("homeReview.prepared", {
                when: formatDateTime(data.plan.as_of, locale, zone),
              })}
            </p>
          )}
        <AdviceNote advice={advice} staleAsOf={staleAsOf} />
      </div>
      {upNext.length > 0 && <UpNext recs={upNext} />}
    </div>
  );
}
