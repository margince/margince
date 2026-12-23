// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { dealConversation } from "../../components/homedealaction";
import { LeadDealReview } from "../../components/leaddealreview";
import { AppLink } from "../../design-system/applink";
import { Badge, Button, Card, PendingBody } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { formatNumber } from "../../format/format";
import { formatDateTime } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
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
import { Kicker } from "./daily.kicker";
import {
  type DailyAdvice,
  type DailyFront,
  nextRows,
  quietWords,
  type Recommendation,
} from "./daily.model";
import { UpNext } from "./daily.upnext";
import { HOME_DAY_TIMING } from "./elementtiming";
import { checkLabel } from "./home.check";
import { HomeForecast } from "./home.forecast";
import type { QueueEntry } from "./home.queue";
import { leadHref } from "./homeleadrow";

/** The words on the button that opens a recommendation's Worklist entry. */
function openWords(entry: QueueEntry, t: Translator): string {
  if (entry.kind === "lead") return t("daily.priority.enquiry");
  if (entry.kind === "deal") {
    if (entry.reviewAction === "check") return checkLabel(entry.deal, t);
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
function LeadStory({
  rec,
  nextAvailable,
}: Readonly<{ rec: Recommendation; nextAvailable: boolean }>) {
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
    <Card as="article" className="daily-lead" ariaLabelledBy={titleId}>
      <div>
        <div className="daily-lead-top">
          <div className="daily-lead-context">
            {nextAvailable && (
              <span className="daily-lead-next">
                {t("daily.priority.nextAvailable")}
              </span>
            )}
            <Kicker rec={rec} />
            <Badge
              job="category"
              tone="ai"
              detail={t("daily.priority.suggestedByAi")}
            >
              {t("aiBadge.ai")}
            </Badge>
          </div>
          {amount?.kind === "amount" && (
            <span className="daily-lead-amount t-num">{amount.text}</span>
          )}
        </div>
        <Heading
          size="large"
          as="h2"
          id={titleId}
          className="daily-lead-title"
          elementtiming={HOME_DAY_TIMING}
        >
          <Voice as="span" kind="suggestion">
            {rec.title}
          </Voice>
        </Heading>
        {rec.more && (
          <div className="daily-lead-dek">
            <Voice kind="insight">{rec.more}</Voice>
          </div>
        )}
        <div className="daily-lead-go">
          <RecommendationGo rec={rec} />
          {rec.suggestDeal && lead && <LeadDealReview lead={lead} />}
          {deal && <DealSource deal={deal} words={{ t, locale, zone, now }} />}
        </div>
      </div>
      {deal && <LeadFacts deal={deal} />}
    </Card>
  );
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
  if (pending)
    return (
      <div className="daily-lead">
        <PendingBody label={t("common.loading")} lines={2} />
      </div>
    );
  return (
    <DailyStrip
      titleId="brief-today"
      title={quietWords(t, plural, locale, data, front, stale)}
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
  const t = useT();
  const { advice } = front;
  const first = advice.state === "reviewed" ? advice.first : undefined;
  const upNext = nextRows(front, t, locale);
  const staleAsOf = data ? formatDateTime(data.as_of, locale, zone) : undefined;
  return (
    <div className="daily-front" data-single={upNext.length === 0 || undefined}>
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
        <AdviceNote advice={advice} staleAsOf={staleAsOf} led={!!first} />
      </div>
      {upNext.length > 0 && <UpNext recs={upNext} />}
    </div>
  );
}
