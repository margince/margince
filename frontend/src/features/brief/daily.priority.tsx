// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId } from "react";
import { DealSay } from "../../components/dealsay";
import { dealConversation } from "../../components/homedealaction";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadScoreMark } from "../../components/leadscoremark";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { FactLine } from "../../design-system/factline";
import { Heading } from "../../design-system/heading";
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
import {
  amountOf,
  dealHref,
  sourceFacts,
  sourceName,
} from "../../lib/homedealrow";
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
import { DailyPlate } from "./daily.art";
import { DueMark, useOwnWords } from "./daily.due";
import { DailyStrip } from "./daily.empty";
import { openWords, useEntryWhen } from "./daily.entry";
import { Kicker } from "./daily.kicker";
import {
  type DailyAdvice,
  type DailyFront,
  nextRows,
  priorityWords,
  type Recommendation,
  recordWords,
} from "./daily.model";
import { quietWords } from "./daily.quiet";
import { reviewEmail, reviewSummary } from "./daily.review";
import type { Scene } from "./daily.scenes";
import { UpNext } from "./daily.upnext";
import { HOME_DAY_TIMING } from "./elementtiming";
import { HomeForecast } from "./home.forecast";
import type { QueueEntry } from "./home.queue";
import { type HomeLeadRow, leadExcerpt, leadHref } from "./homeleadrow";

/** The mail or call a deal recommendation stands on, a link where it can be
 *  opened. A task is the story itself, so it is not named again. */
function DealSource({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const facts = sourceFacts(deal, useRowWords());
  if (facts.length === 0) return null;
  const ref = deal.source.ref;
  const href = ref ? subjectHref({ subject: ref }) : undefined;
  return href ? (
    <AppLink className="daily-source" href={href}>
      <FactLine facts={facts} />
    </AppLink>
  ) : deal.source.kind === "task" ? null : (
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

/** What the story's record stands at: a deal's stage, value and chance, or a lead's score. */
function StoryFacts({
  deal,
  lead,
}: Readonly<{ deal?: HomeDealRow; lead?: HomeLeadRow }>) {
  const t = useT();
  const { locale } = useLocale();
  if (lead)
    return isLeadNotice(lead) ? null : (
      <p className="daily-lead-facts">
        <LeadScoreMark lead={lead} words tabStop />
      </p>
    );
  if (!deal) return null;
  const amount = amountOf(deal, locale);
  return (
    <div className="daily-lead-facts">
      <dl>
        {deal.stage_label && (
          <div>
            <dt>{t("daily.lead.stage")}</dt>
            <dd>{deal.stage_label}</dd>
          </div>
        )}
        {amount?.kind === "amount" && (
          <div>
            <dt>{t("daily.lead.value")}</dt>
            <dd className="t-num">{amount.text}</dd>
          </div>
        )}
      </dl>
      <HomeForecast row={deal} words="meter" />
    </div>
  );
}

/** A headline past this length is set a step smaller. */
const LONG_HEADLINE = 64;

/** The engraving beside the story, by what it is about. */
const sceneFor = (deal: unknown, lead: unknown): Scene =>
  deal ? "flight" : lead ? "beacon" : "post";

function LeadText({
  rec,
  titleId,
}: Readonly<{ rec: Recommendation; titleId: string }>) {
  const message =
    rec.priorityOnly && (rec.kind === "mail" ? rec.id : leadExcerpt(rec.lead));
  const details =
    rec.more || rec.plain || rec.quote ? (
      <div className="daily-lead-dek">
        <DealSay words={{ ...rec, said: rec.more }} follows={!rec.named} />
      </div>
    ) : null;
  return (
    <>
      <Heading
        size="large"
        as="h2"
        id={titleId}
        className="daily-lead-title"
        data-long={rec.title.length > LONG_HEADLINE || undefined}
        elementtiming={HOME_DAY_TIMING}
      >
        {rec.named ? (
          rec.title
        ) : (
          <Voice as="span" kind="suggestion">
            {rec.title}
          </Voice>
        )}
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
 * The front page's lead: Margince's first recommendation, its reason, what the
 * record stands at, and the way into it.
 */
function LeadStory({
  rec,
  nextAvailable,
}: Readonly<{ rec: Recommendation; nextAvailable: boolean }>) {
  const t = useT();
  const when = useEntryWhen();
  const own = useOwnWords()(rec);
  const deal =
    rec.deal ?? (rec.entry?.kind === "deal" ? rec.entry.deal : undefined);
  const lead =
    rec.lead ?? (rec.entry?.kind === "lead" ? rec.entry.lead : undefined);
  const due = rec.entry ? when(rec.entry) : undefined;
  const titleId = useId();
  return (
    <article className="daily-lead" aria-labelledby={titleId}>
      <DailyPlate scene={sceneFor(deal, lead)} />
      <p className="daily-lead-context">
        <b className="daily-lead-next">
          {t(
            nextAvailable
              ? "daily.priority.nextAvailable"
              : "daily.priority.first",
          )}
        </b>
        <DueMark
          text={due?.text}
          overdue={due?.overdue}
          urgent={due?.urgent}
          own={own}
        />
        <Kicker rec={rec} />
        {/* The page's foot says who writes; a heading reads out its words alone. */}
        {!rec.priorityOnly && !rec.named && (
          <span className="sr-only">{t("daily.priority.suggestedByAi")}</span>
        )}
      </p>
      <LeadText rec={rec} titleId={titleId} />
      <StoryFacts deal={deal} lead={deal ? undefined : lead} />
      <div className="daily-lead-go">
        <RecommendationGo rec={rec} />
        {rec.suggestDeal && lead && <LeadDealReview lead={lead} />}
        {deal && <DealSource deal={deal} />}
      </div>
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
    return {
      said: t("homeReview.messageFrom", { name }),
      step: true,
    };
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
      kicker={next && !stale ? t("daily.priority.noReview") : undefined}
      scene="beacon"
      facts={
        !stale && (
          <StoryFacts
            deal={next?.kind === "deal" ? next.deal : undefined}
            lead={next?.kind === "lead" ? next.lead : undefined}
          />
        )
      }
      title={quietWords(t, plural, locale, data, front, stale)}
      words={stale ? undefined : pendingWords(next, t, locale)}
      action={
        work > 0 ? (
          <>
            <Button
              variant="primary"
              aria-describedby={countId}
              onClick={() => openQueue(undefined, "focus")}
            >
              {t("home.workThrough")}
            </Button>
            <span className="daily-front-note" id={countId}>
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
 * Margince's recommendations for today: the first one while it holds, and the
 * others beside it. Without a recommendation the lead says why and opens the
 * Worklist; queue rows never stand in for advice. `side` joins the others'
 * column, and `below` stands under the story.
 */
export function DailyPriority({
  data,
  front,
  pending,
  stale,
  side,
  below,
}: Readonly<{
  data: HomeDeals | undefined;
  front: DailyFront;
  pending: boolean;
  /** The last refresh failed, so what shows may be out of date. */
  stale: boolean;
  side?: ReactNode;
  below?: ReactNode;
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
    <div className="daily-front">
      <div className="daily-front-lead">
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
        {/* The nameplate says when the edition was prepared, so only another time is news. */}
        {data?.plan?.as_of &&
          data.plan.mode !== "dated" &&
          data.plan.as_of !== data.review?.as_of &&
          !first?.priorityOnly && (
            <p className="daily-front-note">
              {t("homeReview.prepared", {
                when: formatDateTime(data.plan.as_of, locale, zone),
              })}
            </p>
          )}
        <AdviceNote advice={advice} staleAsOf={staleAsOf} />
        {summary && upNext.length === 0 && (
          <p className="daily-front-note">{summary}</p>
        )}
      </div>
      <div className="daily-front-side">
        {upNext.length > 0 && <UpNext recs={upNext} summary={summary} />}
        {side}
      </div>
      {below && <div className="daily-front-below">{below}</div>}
    </div>
  );
}
