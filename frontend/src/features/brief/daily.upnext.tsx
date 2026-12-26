// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Voice } from "../../design-system/voice";
import { useT } from "../../i18n";
import { dealHref } from "../../lib/homedealrow";
import { useOpenSource } from "../../lib/opensource";
import { taskHref } from "../../lib/taskreminders";
import { usePhoneViewport } from "../../lib/viewport";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { ActivityExcerpt, VisibleExcerpt } from "./daily.activityexcerpt";
import { DueMark, useOwnWords } from "./daily.due";
import { dealAbout, entryAbout, useEntryWhen } from "./daily.entry";
import type { NextRow } from "./daily.model";
import { reviewEmail } from "./daily.review";
import { SectionHead, ShowMore } from "./daily.section";
import { leadExcerpt, leadHref } from "./homeleadrow";

/** Where an Up next row's work sits, worded as the Worklist words its entry. */
function contextOf(rec: NextRow): string | undefined {
  if (rec.entry) return entryAbout(rec.entry, rec.title);
  if (rec.deal) return dealAbout(rec.deal, rec.title);
  return rec.lead?.company ?? rec.item?.subject?.label ?? undefined;
}

function NextText({ rec, meta }: Readonly<{ rec: NextRow; meta: ReactNode }>) {
  const message = rec.named && leadExcerpt(rec.lead);
  const reason = rec.more && (
    <span className="daily-next-reason">
      <Voice inline>{rec.more}</Voice>
    </span>
  );
  const beside = rec.quote ?? rec.plain;
  return (
    <>
      <span className="daily-entry-name">
        {rec.named || rec.worklist ? (
          rec.title
        ) : (
          <Voice inline>{rec.title}</Voice>
        )}
      </span>
      {message ? (
        <span className="daily-next-reason">
          <VisibleExcerpt key={message} id={message} fallback={reason} />
        </span>
      ) : (
        reason
      )}
      {beside ? (
        <span
          className="daily-next-reason"
          data-quote={rec.quote ? "" : undefined}
        >
          {beside}
        </span>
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
      {meta}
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
  const due = rec.entry ? when(rec.entry) : undefined;
  const label = rec.worklist
    ? t("nav.worklist")
    : rec.action === "act"
      ? undefined
      : t("daily.review.check");
  const own = useOwnWords()(rec);
  const about = contextOf(rec);
  const title = (
    <NextText
      rec={rec}
      meta={
        <span className="daily-entry-meta">
          <DueMark
            text={due?.text}
            overdue={due?.overdue}
            urgent={due?.urgent}
            own={own}
          />
          {about && about !== rec.title && <span>{about}</span>}
          {label && <span>{label}</span>}
        </span>
      }
    />
  );
  const openSource = useOpenSource();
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

/** How many show before "Show N more"; a phone starts with one fewer. */
const NEXT_SHOWN = 3;
const SHOWN_ON_PHONE = 2;
export const useNextShown = () =>
  usePhoneViewport() ? SHOWN_ON_PHONE : NEXT_SHOWN;

/**
 * The other recommendations, in the review's order; hidden when there are
 * none. "Show N more" opens the rest in place.
 */
export function UpNext({
  recs,
  summary,
}: Readonly<{
  recs: readonly NextRow[];
  /** What the review holds, in one quiet line under the list. */
  summary?: string;
}>) {
  const t = useT();
  const when = useEntryWhen();
  const titleId = useId();
  const listId = useId();
  const [open, setOpen] = useState(false);
  const limit = useNextShown();
  return (
    <section aria-labelledby={titleId}>
      <SectionHead
        id={titleId}
        title={t("daily.upNext")}
        more={
          <button
            type="button"
            className="link-button daily-arrow-link"
            onClick={() => openQueue(undefined, "focus")}
          >
            {t("home.workThrough")}
          </button>
        }
      />
      <ol className="daily-next-list" id={listId}>
        {(open ? recs : recs.slice(0, limit)).map((rec) => (
          <li key={rec.obligation}>
            <UpNextRow rec={rec} when={when} />
          </li>
        ))}
      </ol>
      <ShowMore
        hidden={recs.length - limit}
        open={open}
        controls={listId}
        onToggle={() => setOpen(!open)}
      />
      {summary && <p className="daily-front-note">{summary}</p>}
    </section>
  );
}
