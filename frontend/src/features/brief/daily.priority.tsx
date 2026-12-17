// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { useId } from "react";
import { AppLink } from "../../design-system/applink";
import { Button, PendingBody } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { ProvenanceTag } from "../../design-system/provenance";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import {
  amountOf,
  dealHref,
  isUrgent,
  type RowWords,
  sourceText,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { openQueue } from "./brief.queue";
import {
  type DailyFront,
  entryHeadline,
  entrySentence,
  type Said,
} from "./daily.model";
import { everySourceAnswered } from "./home.model";
import { useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";
import { leadDueText, replyOverdue } from "./homeleadrow";

/** Words set in Margince's voice when it wrote them, in the page's face when not. */
function Voiced({
  said,
  as: Tag = "p",
  lead,
  className,
}: Readonly<{
  said: Said;
  as?: "p" | "h2" | "h3" | "span";
  lead?: boolean;
  className: string;
}>) {
  const voice = said.voice ? (lead ? " t-voice-lead" : " t-voice") : "";
  return (
    <Tag
      className={`${className}${voice}`}
      data-voice={said.voice || undefined}
    >
      {said.text}
    </Tag>
  );
}

/** The button that opens the lead in the Worklist, named for what it opens. */
function openWords(entry: QueueEntry, t: Translator): string {
  if (entry.kind === "lead") return t("daily.priority.enquiry");
  if (entry.kind === "deal") {
    const kind = entry.deal.action?.kind;
    return kind === "call" || kind === "email"
      ? t("daily.priority.followUp")
      : t("daily.priority.open");
  }
  return t("daily.priority.open");
}

/** The record an entry is about, linked: company and deal, or the lead. */
function Kicker({ entry }: Readonly<{ entry: QueueEntry }>) {
  if (entry.kind === "deal") {
    const { deal } = entry;
    const company = deal.company;
    const companyRoute = company ? recordRoute("company", company.id) : null;
    return (
      <p className="daily-kicker">
        {company &&
          (companyRoute ? (
            <AppLink href={routeHash(companyRoute)}>{company.name}</AppLink>
          ) : (
            <span>{company.name}</span>
          ))}
        {company && (
          <span className="daily-kicker-rule" aria-hidden="true">
            /
          </span>
        )}
        <AppLink href={dealHref(deal)}>{deal.name}</AppLink>
      </p>
    );
  }
  if (entry.kind === "lead") {
    const route = recordRoute("lead", entry.lead.id);
    return (
      <p className="daily-kicker">
        {route ? (
          <AppLink href={routeHash(route)}>{entry.lead.name}</AppLink>
        ) : (
          <span>{entry.lead.name}</span>
        )}
        {entry.lead.company && (
          <>
            <span className="daily-kicker-rule" aria-hidden="true">
              /
            </span>
            <span>{entry.lead.company}</span>
          </>
        )}
      </p>
    );
  }
  const subject = entry.item.subject;
  const href = subject ? subjectHref({ subject }) : undefined;
  if (!subject?.label) return null;
  return (
    <p className="daily-kicker">
      {href ? (
        <AppLink href={href}>{subject.label}</AppLink>
      ) : (
        <span>{subject.label}</span>
      )}
    </p>
  );
}

/** The source the lead stands on, linked when it can be opened. */
function LeadSource({
  entry,
  words,
}: Readonly<{ entry: QueueEntry; words: RowWords }>) {
  if (entry.kind !== "deal") return null;
  const text = sourceText(entry.deal, words);
  if (!text) return null;
  const ref = entry.deal.source.ref;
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
 * The front page's lead: the one thing to start with, its reason, and the
 * button that opens exactly that entry in the Worklist. Opening it sends
 * nothing and drafts nothing.
 */
function LeadStory({
  entry,
  why,
}: Readonly<{ entry: QueueEntry; why?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const headline = entryHeadline(entry, t, locale);
  const sentence: Said | undefined = why
    ? { text: why, voice: true }
    : entrySentence(entry, t);
  const amount =
    entry.kind === "deal" ? amountOf(entry.deal, locale) : undefined;
  const titleId = useId();
  return (
    <article className="daily-lead" aria-labelledby={titleId}>
      <div className="daily-lead-top">
        <Kicker entry={entry} />
        {amount?.kind === "amount" && (
          <span className="daily-lead-amount t-num">{amount.text}</span>
        )}
      </div>
      <Heading
        size="large"
        as="h2"
        id={titleId}
        className={`daily-lead-title${headline.voice ? " t-voice-greeting" : ""}`}
        data-voice={headline.voice || undefined}
      >
        {headline.text}
      </Heading>
      {sentence && (
        <p
          className={`daily-lead-dek${sentence.voice ? " t-voice" : ""}`}
          data-voice={sentence.voice || undefined}
        >
          {why && <ProvenanceTag provenance={{ kind: "agent" }} />}{" "}
          {sentence.text}
        </p>
      )}
      <div className="daily-lead-go">
        <Button variant="primary" onClick={() => openQueue(entry.key, "focus")}>
          {openWords(entry, t)}
        </Button>
        <LeadSource entry={entry} words={words} />
      </div>
    </article>
  );
}

/** What stands in the lead's place when nothing leads. */
function QuietLead({
  data,
  pending,
}: Readonly<{ data: HomeDeals | undefined; pending: boolean }>) {
  const t = useT();
  if (pending)
    return (
      <div className="daily-lead">
        <PendingBody label={t("common.loading")} lines={2} />
      </div>
    );
  const answered = data ? everySourceAnswered(data.sections) : false;
  return (
    <article className="daily-lead daily-lead-quiet">
      <Heading
        size="large"
        as="h2"
        className="daily-lead-title t-voice-lead"
        data-voice
      >
        {answered ? t("daily.priority.quiet") : t("home.sentence.unread")}
      </Heading>
    </article>
  );
}

/** When an Up next row is due, or how long it has waited. */
function useRowWhen() {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  const words = { t, locale, zone, now };
  return (entry: QueueEntry) => {
    if (entry.kind === "lead")
      return {
        text: leadDueText(entry.lead, words),
        urgent: replyOverdue(entry.lead, now),
      };
    if (entry.kind === "deal") {
      const due = entry.deal.due;
      return {
        text: due ? whenText(due.at, due.has_time, words) : undefined,
        urgent: isUrgent(entry.deal, now),
      };
    }
    return {
      text: whenOther(entry.item, now),
      urgent: entry.item.overdue === true,
    };
  };
}

function about(entry: QueueEntry): string | undefined {
  if (entry.kind === "deal")
    return [entry.deal.company?.name, entry.deal.name]
      .filter(Boolean)
      .join(" · ");
  if (entry.kind === "lead") return entry.lead.company ?? undefined;
  return entry.item.subject?.label ?? undefined;
}

/** Up to four more entries after the lead, each a whole row that opens it. */
function UpNext({ entries }: Readonly<{ entries: readonly QueueEntry[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const when = useRowWhen();
  const titleId = useId();
  return (
    <section className="daily-next" aria-labelledby={titleId}>
      <div className="daily-next-head">
        <Heading
          size="small"
          as="h2"
          id={titleId}
          className="daily-next-title t-voice"
        >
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
      {entries.length === 0 ? (
        <p className="daily-next-empty">{t("daily.upNext.empty")}</p>
      ) : (
        <ol className="daily-next-list">
          {entries.map((entry) => {
            const headline = entryHeadline(entry, t, locale);
            const due = when(entry);
            return (
              <li key={entry.key}>
                <button
                  type="button"
                  className="daily-next-row"
                  onClick={() => openQueue(entry.key, "focus")}
                >
                  <Voiced
                    said={headline}
                    as="span"
                    className="daily-next-name"
                  />
                  <span className="daily-next-meta">
                    <span>{about(entry)}</span>
                    {due.text && (
                      <span
                        className="daily-next-due t-num"
                        data-urgent={due.urgent || undefined}
                      >
                        {due.text}
                      </span>
                    )}
                  </span>
                </button>
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}

/**
 * The lead and what follows it. The lead is the published review's first
 * obligation, or the first row of the queue's own order when no review ranks
 * the day. A partial or pending review says so under the lead.
 */
export function DailyPriority({
  data,
  front,
  pending,
}: Readonly<{
  data: HomeDeals | undefined;
  front: DailyFront;
  pending: boolean;
}>) {
  const t = useT();
  const { lead } = front;
  const review = data?.review;
  const note =
    review?.coverage === "partial"
      ? t("homeReview.partial")
      : review?.coverage === "pending"
        ? t("homeReview.pending")
        : undefined;
  return (
    <div className="daily-front">
      <div className="daily-front-lead">
        {"entry" in lead ? (
          <LeadStory
            entry={lead.entry}
            why={lead.kind === "reviewed" ? lead.why : undefined}
          />
        ) : (
          <QuietLead data={data} pending={pending} />
        )}
        {note && <p className="daily-front-note">{note}</p>}
      </div>
      <UpNext entries={front.upNext} />
    </div>
  );
}
