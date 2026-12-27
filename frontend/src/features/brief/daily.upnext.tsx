// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { ArrowRight } from "../../design-system/icons";
import { Voice } from "../../design-system/voice";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { dealHref } from "../../lib/homedealrow";
import { useOpenSource } from "../../lib/opensource";
import { taskHref } from "../../lib/taskreminders";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { ActivityExcerpt, VisibleExcerpt } from "./daily.activityexcerpt";
import { useOwnWords, YourTask } from "./daily.due";
import { dealAbout, entryAbout, useEntryWhen } from "./daily.entry";
import type { NextRow } from "./daily.model";
import { reviewEmail } from "./daily.review";
import { leadExcerpt, leadHref } from "./homeleadrow";

/** Where an Up next row's work sits, worded as the Worklist words its entry. */
function contextOf(rec: NextRow): string | undefined {
  if (rec.entry) return entryAbout(rec.entry, rec.title);
  if (rec.deal) return dealAbout(rec.deal, rec.title);
  return rec.lead?.company ?? rec.item?.subject?.label ?? undefined;
}

/** Titles past this length take two lines in the list, so only three are shown. */
const LONG_TITLE = 60;

function NextText({ rec }: Readonly<{ rec: NextRow }>) {
  const message = rec.named && leadExcerpt(rec.lead);
  const reason = rec.more && <Voice inline>{rec.more}</Voice>;
  const beside = rec.quote ?? rec.plain;
  return (
    <>
      <span className="daily-entry-name">
        {rec.named ? rec.title : <Voice inline>{rec.title}</Voice>}
      </span>
      {message ? (
        <span className="daily-next-reason">
          <VisibleExcerpt key={message} id={message} fallback={reason} />
        </span>
      ) : (
        reason && <span className="daily-next-reason">{reason}</span>
      )}
      {beside ? (
        <span className="daily-next-reason">{beside}</span>
      ) : !rec.more &&
        rec.item?.source === "task" &&
        !rec.item.why?.text &&
        !rec.worklist ? (
        <ActivityExcerpt
          id={rec.item.id}
          title={rec.title}
          className="daily-next-reason"
        />
      ) : null}
    </>
  );
}

/**
 * The reason stays with its headline even when there is no matching Worklist row.
 */
function UpNextRow({
  rec,
  when,
}: Readonly<{ rec: NextRow; when: ReturnType<typeof useEntryWhen> }>) {
  const t = useT();
  const openSource = useOpenSource();
  const own = useOwnWords()(rec);
  const due = rec.entry ? when(rec.entry) : undefined;
  const label = rec.worklist
    ? t("nav.worklist")
    : rec.action === "act"
      ? undefined
      : t("daily.review.check");
  const about = contextOf(rec);
  const context = [label, about !== rec.title && about]
    .filter(Boolean)
    .join(" · ");
  const title = (
    <>
      <NextText rec={rec} />
      <span className="daily-entry-meta">
        <span>
          {context}
          {own && context && " · "}
          {own && <YourTask />}
        </span>
        {due?.text && (
          <span
            className="daily-entry-due t-num"
            data-urgent={due.urgent || undefined}
          >
            {due.text}
          </span>
        )}
      </span>
    </>
  );
  const email = reviewEmail(rec);
  if (openSource && email)
    return (
      <button
        type="button"
        className="daily-next-row"
        aria-haspopup="dialog"
        onClick={() => openSource(email)}
      >
        {title}
      </button>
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
}: Readonly<{ rec: NextRow; children: ReactNode }>) {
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
 * none. Five short headlines fit without reasons in a wide column, three
 * otherwise, and "Show N more" opens the rest in place.
 */
export function UpNext({ recs }: Readonly<{ recs: readonly NextRow[] }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const when = useEntryWhen();
  const titleId = useId();
  const listId = useId();
  const [open, setOpen] = useState(false);
  const long = recs
    .slice(0, 5)
    .some(
      (rec) =>
        rec.more ||
        (rec.item?.source === "task" && !rec.worklist) ||
        rec.title.length > LONG_TITLE,
    );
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
        {(open ? recs : recs.slice(0, limit)).map((rec) => (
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
