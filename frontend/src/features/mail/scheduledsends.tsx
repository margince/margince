// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import {
  CalendarClock,
  CircleCheck,
  Clock,
  History as HistoryGlyph,
  type LucideIcon,
} from "lucide-react";
import { useRef, useState } from "react";
import { PageHeadAction } from "../../components/pageheadaction";
import { AppLink } from "../../design-system/applink";
import {
  Button,
  EmptyState,
  PendingBody,
  SegmentedControl,
  Skeleton,
} from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { PanelRow } from "../../design-system/panel";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { VisibilityBadge } from "../../design-system/visibility";
import { formatDateTimeAbbrev, formatNumber } from "../../format/format";
import { formatCountdown, formatSpan, useNow } from "../../format/now";
import { weekStart } from "../../format/weekstart";
import {
  type Locale,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useNoMailboxConnected } from "../../lib/connectors";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { problemMessageOf } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import "./scheduledsends.css";
import {
  type QueueTab,
  type ScheduledSend,
  sendTitle,
  useScheduledSends,
} from "./scheduledqueue";
import {
  pickFor,
  QueueBulkBar,
  useQueueKeys,
  useQueueSelection,
} from "./scheduledsends.bulk";
import { DaySurface, TimelineDays } from "./scheduledsends.days";
import { EditComposer } from "./scheduledsends.edit";
import { QueueSkewNotice } from "./scheduledsends.notices";
import { isParkedRelease } from "./scheduledsends.parked";
import { recipientLine, SendRow } from "./scheduledsends.row";
import { useQueueWrites } from "./scheduledsends.writes";
import {
  groupingOf,
  nearMoment,
  readQueue,
  timelineGroups,
} from "./scheduledtimeline";

const VIEWS = [
  "upcoming",
  "attention",
  "history",
] as const satisfies readonly QueueTab[];

const EMPTY_TAB: Readonly<
  Record<QueueTab, { words: MessageKey; glyph: LucideIcon }>
> = {
  upcoming: { words: "sched.empty.upcoming", glyph: CalendarClock },
  attention: { words: "sched.empty.attention", glyph: CircleCheck },
  history: { words: "sched.empty.history", glyph: HistoryGlyph },
};

const MINUTE_MS = 60_000;

/** The time left in whole minutes, and in seconds only within the last minute. */
function timeLeft(remaining: number, t: Translator, locale: Locale): string {
  return remaining > MINUTE_MS
    ? formatSpan(remaining, t, locale, { wholeMinutes: true })
    : formatCountdown(remaining, t, locale);
}

/** The next message and the time left, with a clock of its own so the page above it stays still. */
function NextSend({
  send,
  zone,
}: Readonly<{ send: ScheduledSend; zone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const at = send.scheduled_at;
  const coarse = useNow(30_000);
  // The seconds clock runs only near the end, where seconds are shown.
  const near = Date.parse(at) - coarse <= 1.5 * MINUTE_MS;
  const now = Math.max(coarse, useNow(near ? 1000 : 0));
  const remaining = Date.parse(at) - now;
  if (remaining <= 0) return null;
  return (
    <p className="scheduledsends-next t-caption">
      <Clock aria-hidden="true" />
      <span>
        {t("sched.next", {
          subject: sendTitle(send, t),
          when: nearMoment(at, new Date(now), zone, locale),
          countdown: timeLeft(remaining, t, locale),
        })}
      </span>
    </p>
  );
}

/** Held messages wait on the sender, so the page says so above the tabs. */
function AttentionNotice({
  count,
  onReview,
}: Readonly<{ count: number; onReview: () => void }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <Callout
      tone="warning"
      kind="standing"
      title={plural("sched.attentionTitle", count, {
        count: formatNumber(count, locale),
      })}
      actions={<Button onClick={onReview}>{t("sched.attentionReview")}</Button>}
    />
  );
}

/** Where messages will stand once there are some: blank rows on the rail. */
function GhostTimeline() {
  return (
    <ol className="scheduledsends-ghost" aria-hidden="true">
      {(["first", "second", "third"] as const).map((row) => (
        <li key={row} className="scheduledsends-ghost-row">
          <span className="scheduledsends-ghost-line" />
          <span className="scheduledsends-ghost-line" />
        </li>
      ))}
    </ol>
  );
}

// The page with nothing scheduled: how to schedule, from where a rep starts an email.
function EmptyQueue() {
  const t = useT();
  const noMailbox = useNoMailboxConnected();
  return (
    <div className="scheduledsends-empty">
      <span className="scheduledsends-empty-glyph" aria-hidden="true">
        <CalendarClock />
      </span>
      <EmptyState
        title={t("sched.empty")}
        action={
          noMailbox ? (
            <AppLink className="btn btn-primary" href="#/settings/connections">
              {t("compose.mailboxNotConnectedGoto")}
            </AppLink>
          ) : (
            <AppLink className="btn btn-primary" href="#/contacts">
              {t("sched.write")}
            </AppLink>
          )
        }
      >
        <p>{t(noMailbox ? "sched.noMailbox" : "sched.writeHow")}</p>
      </EmptyState>
      <GhostTimeline />
    </div>
  );
}

/** The first read, in the page's own shape: the tabs, a day, and its rows on the rail. */
function QueueLoading() {
  const t = useT();
  return (
    <div className="scheduledsends-page scheduledsends-loading">
      <PendingBody label={t("sched.loading")} lines={0} />
      <Skeleton width="20rem" height="var(--controlHeight)" />
      <div className="scheduledsends-day" aria-hidden="true">
        <Skeleton width="10rem" />
        <DaySurface>
          {(["first", "second", "third"] as const).map((row) => (
            <li key={row}>
              <PanelRow className="scheduledsends-send">
                <span className="scheduledsends-rail" />
                <Skeleton width="2.5rem" />
                <span className="scheduledsends-head">
                  <Skeleton width="60%" />
                </span>
                <span className="scheduledsends-caption">
                  <Skeleton width="35%" />
                </span>
              </PanelRow>
            </li>
          ))}
        </DaySurface>
      </div>
    </div>
  );
}

type RemovalCopy = Readonly<{
  title: MessageKey;
  confirm: MessageKey;
  body: MessageKey;
}>;

const DELETE_COPY: RemovalCopy = {
  title: "sched.deleteTitle",
  confirm: "sched.deleteConfirm",
  body: "sched.deleteBody",
};

// A parked message is discarded rather than deleted: it already fired, and
// it stays in History as not sent.
const DISCARD_COPY: RemovalCopy = {
  title: "sched.discardTitle",
  confirm: "sched.discardConfirm",
  body: "sched.discardBody",
};

// The provider may already hold an unconfirmed message, so its History entry
// cannot say it was not sent.
const DISCARD_UNCONFIRMED_COPY: RemovalCopy = {
  ...DISCARD_COPY,
  body: "sched.discardBodyUnconfirmed",
};

function removalCopy(send: ScheduledSend | null): RemovalCopy {
  if (!send || !isParkedRelease(send)) return DELETE_COPY;
  return deliveryUnconfirmed(send.delivery_reason_code)
    ? DISCARD_UNCONFIRMED_COPY
    : DISCARD_COPY;
}

/** Which message the confirm is about: its subject, first recipient and moment. */
function RemovalSubject({
  send,
  zone,
}: Readonly<{ send: ScheduledSend; zone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const when = formatDateTimeAbbrev(send.scheduled_at, locale, zone);
  return (
    <p className="scheduledsends-confirm-what">
      <strong>{sendTitle(send, t)}</strong>
      <span className="t-caption">
        {/* A channel reply's line already says where it goes, with no "To" to add. */}
        {send.channel_provider
          ? t("sched.confirmChannel", { when })
          : t("sched.confirmTo", {
              recipient: recipientLine(send, t, locale),
              when,
            })}
      </span>
    </p>
  );
}

/** The row's own menu, where focus goes back once its delete is closed. */
function rowMenuTrigger(
  send: ScheduledSend | null,
  t: Translator,
): HTMLElement | null {
  if (!send) return null;
  const label = t("table.rowActions", { name: sendTitle(send, t) });
  const row = document.querySelector(`[data-send="${send.id}"]`);
  return (
    [...(row?.querySelectorAll("button") ?? [])].find(
      (button) => button.getAttribute("aria-label") === label,
    ) ?? null
  );
}

// The queue behind "send later": without it, "send later" is a one-way door.
// It lists only what the caller scheduled, since an unsent body
// is not workspace-readable, so it has no owner column and no sharing control.
export function ScheduledSendsScreen() {
  const t = useT();
  const { locale } = useLocale();
  // A moment a rep chose is a personal one, so the page reads in the viewer's
  // own zone unless the send names another.
  const readerZone = useViewerZone();
  const [deleting, setDeleting] = useState<ScheduledSend | null>(null);
  const removal = removalCopy(deleting);
  const [editing, setEditing] = useState<ScheduledSend | null>(null);
  const [view, setView] = useState<QueueTab>("upcoming");
  // Re-read each minute so "today" and the presets stay true on a page left open.
  const now = new Date(useNow(60_000));

  const query = useScheduledSends();
  const queryClient = useQueryClient();

  const {
    move,
    remove,
    moveWithUndo,
    skew,
    failedMove,
    writeError,
    arrivedId,
    forget,
  } = useQueueWrites(readerZone, () => setDeleting(null));
  const tabsRef = useRef<HTMLDivElement>(null);

  const queue = readQueue(query.data ?? []);
  const rows: Record<QueueTab, readonly ScheduledSend[]> = queue;
  const shown = rows[view];
  const days = timelineGroups(shown, readerZone, view, weekStart(locale));
  const picks = useQueueSelection(shown, view, readerZone);
  const keys = useQueueKeys(
    days.flatMap((day) => day.sends),
    picks,
  );
  // A failed move, an arrival and the ticks belong to the rows in view; another tab drops them.
  const showView = (next: QueueTab) => {
    forget();
    picks.picked.clear();
    setView(next);
  };
  const failedInView =
    failedMove !== undefined && shown.some((send) => send.id === failedMove.id);

  const row = (send: ScheduledSend) => (
    <SendRow
      key={send.id}
      send={send}
      readerZone={readerZone}
      now={now}
      tab={view}
      isNext={send.id === queue.next?.id}
      movePending={move.isPending || picks.bulk.pending}
      arrived={send.id === arrivedId}
      error={send.id === failedMove?.id ? failedMove.error : null}
      onMove={(input) => moveWithUndo(input, send)}
      onEdit={setEditing}
      onDelete={setDeleting}
      pick={pickFor(send, picks)}
      focus={keys.focusFor(send)}
      onMoveClose={(moved) => keys.onMoveClose(send, moved)}
    />
  );

  const empty = EMPTY_TAB[view];
  return (
    // No h1 of its own: the shell's PageTitle names this page and prints its
    // subtitle, and a second h1 would leave two page titles.
    <div className="wrap narrow">
      {skew && (
        <QueueSkewNotice message={skew} onReload={() => void query.refetch()} />
      )}
      {!failedInView && (
        <WriteRefused titleKey="sched.writeFailed" message={writeError} />
      )}
      {query.isPending ? (
        <QueueLoading />
      ) : (
        // A refresh that failed keeps the queue it had: only a first read failing is one.
        <QueryStates
          query={{
            isPending: false,
            isError: query.isLoadingError,
            error: query.error,
            refetch: query.refetch,
          }}
          pendingLabel={t("sched.loading")}
        >
          {queue.counts.upcoming +
            queue.counts.attention +
            queue.counts.history ===
          0 ? (
            <EmptyQueue />
          ) : (
            <div className="scheduledsends-page">
              <PageHeadAction>
                <span className="scheduledsends-scope">
                  <VisibilityBadge state="private" />
                </span>
              </PageHeadAction>
              {queue.counts.attention > 0 && view !== "attention" && (
                <AttentionNotice
                  count={queue.counts.attention}
                  onReview={() => {
                    showView("attention");
                    // The callout leaves with the press, so focus lands on the tab it opened.
                    tabsRef.current
                      ?.querySelectorAll("button")
                      [VIEWS.indexOf("attention")]?.focus();
                  }}
                />
              )}
              <div className="scheduledsends-tabs" ref={tabsRef}>
                <SegmentedControl
                  label={t("sched.view")}
                  options={VIEWS}
                  value={view}
                  onChange={showView}
                  labels={{
                    upcoming: t("sched.view.upcoming"),
                    attention: t("sched.view.attention"),
                    history: t("sched.view.history"),
                  }}
                  counts={queue.counts}
                  marks={{ attention: queue.counts.attention > 0 }}
                />
                {view === "upcoming" && queue.next && (
                  <NextSend send={queue.next} zone={readerZone} />
                )}
              </div>
              <section
                className={
                  picks.offered
                    ? "scheduledsends-view scheduledsends-view-picks"
                    : "scheduledsends-view"
                }
                aria-label={t(`sched.view.${view}`)}
              >
                <QueueBulkBar
                  selection={picks}
                  now={now}
                  readerZone={readerZone}
                />
                {days.length === 0 ? (
                  <EmptyState glyph={empty.glyph}>{t(empty.words)}</EmptyState>
                ) : (
                  <TimelineDays
                    days={days}
                    by={groupingOf(view)}
                    now={now}
                    zone={readerZone}
                    renderRow={row}
                  />
                )}
              </section>
            </div>
          )}
        </QueryStates>
      )}
      <EditComposer
        send={editing}
        onClose={() => setEditing(null)}
        onDelete={(send) => {
          setEditing(null);
          setDeleting(send);
        }}
        onReload={() => {
          setEditing(null);
          void query.refetch();
        }}
        onReplaced={() => {
          void queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
        }}
      />
      {/* Deleting is confirmed and rescheduling is not: a moved message can be
          moved back, while a deleted one has to be written again. */}
      <ConfirmModal
        open={deleting !== null}
        onClose={() => {
          remove.reset();
          setDeleting(null);
        }}
        returnFocusTo={() => rowMenuTrigger(deleting, t)}
        title={t(removal.title)}
        confirmLabel={t(removal.confirm)}
        confirmVariant="danger"
        pending={remove.isPending}
        error={remove.isError ? problemMessageOf(remove.error, t) : null}
        onConfirm={() => {
          if (deleting) {
            remove.mutate({ id: deleting.id });
          }
        }}
      >
        {deleting && <RemovalSubject send={deleting} zone={readerZone} />}
        <p>{t(removal.body)}</p>
      </ConfirmModal>
    </div>
  );
}
