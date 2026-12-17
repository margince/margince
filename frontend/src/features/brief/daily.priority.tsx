// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { LeadDealReview } from "../../components/leaddealreview";
import { AppLink } from "../../design-system/applink";
import { Button, PendingBody } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { ProvenanceTag } from "../../design-system/provenance";
import { formatNumber } from "../../format/format";
import { formatDateTime } from "../../format/format.dates";
import { useNow } from "../../format/now";
import {
  type Locale,
  type PluralTranslator,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import {
  amountOf,
  dealHref,
  type RowWords,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { useOpenSource } from "../../lib/opensource";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { taskHref } from "../../lib/taskreminders";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { DailyStrip } from "./daily.empty";
import { entryAbout, useEntryWhen } from "./daily.entry";
import { Kicker } from "./daily.kicker";
import type { DailyAdvice, DailyFront, Recommendation } from "./daily.model";
import { HOME_DAY_TIMING } from "./elementtiming";
import { HomeForecast } from "./home.forecast";
import { everySourceAnswered } from "./home.model";
import type { QueueEntry } from "./home.queue";
import { leadHref } from "./homeleadrow";

/** The words on the button that opens a recommendation's Worklist entry. */
function openWords(entry: QueueEntry, t: Translator): string {
  if (entry.kind === "lead") return t("daily.priority.enquiry");
  if (entry.kind === "deal") {
    const kind = entry.deal.action?.kind;
    return kind === "call" || kind === "email"
      ? t("daily.priority.followUp")
      : t("daily.priority.open");
  }
  if (entry.item.source === "awaiting_reply")
    return t("daily.priority.followUp");
  return t("daily.priority.open");
}

/** The source a deal recommendation stands on, linked when it can be opened. */
function DealSource({
  deal,
  words,
}: Readonly<{ deal: HomeDealRow; words: RowWords }>) {
  const text = sourceText(deal, words);
  if (!text) return null;
  const ref = deal.source.ref;
  const href = ref ? subjectHref({ subject: ref }) : undefined;
  return href ? (
    <AppLink className="daily-source" href={href}>
      {text}
    </AppLink>
  ) : (
    <span className="daily-source">{text}</span>
  );
}

/**
 * The way into a recommendation. Its Worklist entry when it has one, opened
 * there; otherwise the record, message or task it names. Opening it
 * sends nothing and drafts nothing.
 */
function RecommendationGo({ rec }: Readonly<{ rec: Recommendation }>) {
  const t = useT();
  const openSource = useOpenSource();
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
      ) : null;
  }
}

/** The lead deal's stage, value and forecast, beside the story on a wide paper. */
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
          <div>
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

/**
 * The front page's lead: Margince's first recommendation, its reason, and the
 * way into it.
 */
function LeadStory({ rec }: Readonly<{ rec: Recommendation }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const deal =
    rec.deal ?? (rec.entry?.kind === "deal" ? rec.entry.deal : undefined);
  const lead =
    rec.lead ?? (rec.entry?.kind === "lead" ? rec.entry.lead : undefined);
  const amount = deal ? amountOf(deal, locale) : undefined;
  const titleId = useId();
  return (
    <article className="daily-lead" aria-labelledby={titleId}>
      <div>
        <div className="daily-lead-top">
          <div className="daily-lead-context">
            <Kicker rec={rec} />
            <ProvenanceTag provenance={{ kind: "agent" }} />
          </div>
          {amount?.kind === "amount" && (
            <span className="daily-lead-amount t-num">{amount.text}</span>
          )}
        </div>
        <Heading
          size="large"
          as="h2"
          id={titleId}
          className="daily-lead-title t-voice-headline"
          data-voice
          elementtiming={HOME_DAY_TIMING}
        >
          {rec.title}
        </Heading>
        {rec.more && (
          <p className="daily-lead-dek t-voice-story" data-voice>
            {rec.more}
          </p>
        )}
        <div className="daily-lead-go">
          <RecommendationGo rec={rec} />
          {rec.suggestDeal && lead && <LeadDealReview lead={lead} />}
          {deal && <DealSource deal={deal} words={{ t, locale, zone, now }} />}
        </div>
      </div>
      {deal && <LeadFacts deal={deal} />}
    </article>
  );
}

/** The quiet lead's title: why nothing is marked first, in the order that matters. */
function quietWords(
  t: Translator,
  plural: PluralTranslator,
  locale: Locale,
  data: HomeDeals | undefined,
  advice: DailyAdvice,
  stale: boolean,
): string {
  if (stale || !data || !everySourceAnswered(data.sections))
    return t("home.sentence.unread");
  if (advice.state === "pending") return t("homeReview.pending");
  if (advice.state === "unavailable") return t("homeReview.unavailable");
  const unassessed = data.deals.filter((row) => row.assessment_pending).length;
  if (unassessed > 0)
    return plural("daily.priority.unassessed", unassessed, {
      count: formatNumber(unassessed, locale),
    });
  const bounced = data.deals.find((row) => row.source.delivery_issue);
  if (bounced) return t("daily.priority.undelivered", { name: bounced.name });
  return t("daily.priority.quiet");
}

/** What stands in the lead's place when no recommendation leads, with the way to the list. */
function QuietLead({
  data,
  advice,
  pending,
  stale,
  work,
}: Readonly<{
  data: HomeDeals | undefined;
  advice: DailyAdvice;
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
  if (pending)
    return (
      <div className="daily-lead">
        <PendingBody label={t("common.loading")} lines={2} />
      </div>
    );
  return (
    <DailyStrip
      titleId="brief-today"
      title={quietWords(t, plural, locale, data, advice, stale)}
      note={work > 0 ? t("daily.priority.inWorklist") : undefined}
      action={
        work > 0 && (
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
        )
      }
    />
  );
}

/** Where an Up next row's work sits, worded as the Worklist words its entry. */
function contextOf(rec: Recommendation): string | undefined {
  if (rec.entry) return entryAbout(rec.entry);
  if (rec.deal)
    return [rec.deal.company?.name, rec.deal.name].filter(Boolean).join(" · ");
  return rec.lead?.company ?? rec.item?.subject?.label ?? undefined;
}

/** Titles past this length take two lines in the list, so only three are shown. */
const LONG_TITLE = 60;

/**
 * One more recommendation as its clickable headline. A deadline stays only
 * once it has passed; the rest of the context shows when it is opened.
 */
function UpNextRow({
  rec,
  when,
}: Readonly<{ rec: Recommendation; when: ReturnType<typeof useEntryWhen> }>) {
  const due = rec.entry ? when(rec.entry) : undefined;
  const context = contextOf(rec);
  const title = (
    <>
      <span className="daily-entry-name t-voice-row" data-voice>
        {rec.title}
      </span>
      {(context || due?.text) && (
        <span className="daily-entry-meta">
          <span>{context}</span>
          {due?.text && (
            <span
              className="daily-entry-due t-num"
              data-urgent={due.urgent || undefined}
            >
              {due.text}
            </span>
          )}
        </span>
      )}
    </>
  );
  if (rec.entry) {
    const { key } = rec.entry;
    return (
      <button
        type="button"
        className="daily-next-row"
        onClick={() => openQueue(key, "focus")}
      >
        {title}
      </button>
    );
  }
  return <UpNextLink rec={rec}>{title}</UpNextLink>;
}

/** A recommendation with no Worklist entry opens what it names. */
function UpNextLink({
  rec,
  children,
}: Readonly<{ rec: Recommendation; children: ReactNode }>) {
  const openSource = useOpenSource();
  const href =
    rec.kind === "deal"
      ? dealHref({ id: rec.id })
      : rec.kind === "lead"
        ? leadHref({ id: rec.id })
        : rec.kind === "mail"
          ? waitingMessageHref(rec.id)
          : rec.kind === "activity"
            ? taskHref(rec.id)
            : undefined;
  if (href)
    return (
      <AppLink className="daily-next-row" href={href}>
        {children}
      </AppLink>
    );
  return (
    <button
      type="button"
      className="daily-next-row"
      aria-haspopup="dialog"
      disabled={!openSource}
      onClick={() => openSource?.(rec.id)}
    >
      {children}
    </button>
  );
}

/**
 * The other recommendations, in the review's order; hidden when there are
 * none. Five show when the column has room and the titles are short, three
 * otherwise, and "Show N more" opens the rest in place.
 */
function UpNext({ recs }: Readonly<{ recs: readonly Recommendation[] }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const when = useEntryWhen();
  const titleId = useId();
  const listId = useId();
  const [open, setOpen] = useState(false);
  const long = recs.slice(0, 5).some((rec) => rec.title.length > LONG_TITLE);
  const limit = long ? 3 : 5;
  const more = (at: "wide" | "narrow", hidden: number) =>
    hidden > 0 && (
      <button
        type="button"
        className="link-button daily-next-more"
        data-at={at}
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen(!open)}
      >
        {open
          ? t("daily.upNext.less")
          : plural("daily.upNext.more", hidden, {
              count: formatNumber(hidden, locale),
            })}
      </button>
    );
  return (
    <section className="daily-next" aria-labelledby={titleId}>
      <div className="daily-next-head">
        <Heading size="small" as="h2" id={titleId} className="daily-next-title">
          {t("daily.upNext")}
        </Heading>
        <button
          type="button"
          className="link-button daily-arrow-link"
          onClick={() => openQueue(undefined, "focus")}
        >
          {t("home.workThrough")}
          <ArrowRight aria-hidden="true" />
        </button>
      </div>
      <ol
        className="daily-next-list"
        id={listId}
        data-limit={limit}
        data-open={open || undefined}
      >
        {recs.map((rec) => (
          <li key={rec.obligation}>
            <UpNextRow rec={rec} when={when} />
          </li>
        ))}
      </ol>
      {more("wide", recs.length - limit)}
      {more("narrow", recs.length - 3)}
    </section>
  );
}

/** What the advice stands on: a review being redone, a partial one, or an old answer. */
function AdviceNote({
  advice,
  staleAsOf,
  led,
}: Readonly<{
  advice: DailyAdvice;
  staleAsOf?: string;
  /** A recommendation leads, so a healthy review needs no line under it. */
  led: boolean;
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
            t("homeReview.previous", {
              when: formatDateTime(advice.previous, locale, zone),
            }),
          advice.partial && t("homeReview.partial"),
          advice.stale &&
            staleAsOf &&
            t("state.staleAsOf", { when: staleAsOf }),
        ].filter(Boolean);
  if (led && notes.length === 0) return null;
  return (
    <p className="daily-front-note">
      {notes.join(" ")}
      {notes.length > 0 && " "}
      <AppLink href={routeHash(settingsHref("account"))}>
        {t("homeReview.access")}
      </AppLink>
    </p>
  );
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
  const { advice } = front;
  const first = advice.state === "reviewed" ? advice.first : undefined;
  const upNext = advice.state === "reviewed" ? advice.upNext : [];
  const staleAsOf = data ? formatDateTime(data.as_of, locale, zone) : undefined;
  return (
    <div className="daily-front" data-single={upNext.length === 0 || undefined}>
      <div className="daily-front-lead">
        {first ? (
          <LeadStory rec={first} />
        ) : (
          <QuietLead
            data={data}
            advice={advice}
            pending={pending}
            stale={stale}
            work={front.round.length}
          />
        )}
        <AdviceNote advice={advice} staleAsOf={staleAsOf} led={!!first} />
      </div>
      {upNext.length > 0 && <UpNext recs={upNext} />}
    </div>
  );
}
