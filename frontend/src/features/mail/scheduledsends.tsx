// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { EmptyState, SegmentedControl } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatCountdown, useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useMailboxConnected } from "../../lib/connectors";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { problemMessageOf } from "../../lib/problem";
import "./scheduledsends.css";
import { useViewerZone } from "../../lib/viewerzone";
// The queue behind "send later", and the reason it has to exist: a rep who can
// schedule a message must be able to reach it again. Without this page the
// endpoints, the store and the fire path all existed and nothing in the client
// called them, so "send later" was a one-way door — the message a rep scheduled
// by mistake went out.
//
// It is the SENDER's own list, not the workspace's (ADR-0104/A155): an unsent
// body and its blind-copy list are not workspace-readable the way a sent
// activity is, and the server lists only what the caller scheduled. So there is
// no owner column here and no sharing affordance — the page is one contact's.
import {
  type QueueTab,
  type ScheduledSend,
  useScheduledSends,
} from "./scheduledqueue";
import { TimelineDays } from "./scheduledsends.days";
import { EditComposer } from "./scheduledsends.edit";
import { QueueSkewNotice } from "./scheduledsends.notices";
import { isParkedRelease } from "./scheduledsends.parked";
import { SendRow } from "./scheduledsends.row";
import { useQueueWrites } from "./scheduledsends.writes";
import { dayGroups, readQueue } from "./scheduledtimeline";

/** The reader's cut through the queue: one tab at a time. */
const VIEWS = [
  "upcoming",
  "attention",
  "history",
] as const satisfies readonly QueueTab[];

type View = QueueTab;

/** The countdown to the next message, with a clock of its own so the page above it stays still. */
function NextSend({ at }: Readonly<{ at: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(1000);
  const remaining = Date.parse(at) - now;
  if (remaining <= 0) return null;
  return (
    <p className="scheduledsends-next t-caption">
      {t("sched.next", { countdown: formatCountdown(remaining, t, locale) })}
    </p>
  );
}

/** The tab the reader chooses, with its row count, and the clock to the next send. */
function QueueToolbar({
  view,
  onView,
  counts,
  nextAt,
}: Readonly<{
  view: View;
  onView: (view: View) => void;
  counts: Readonly<Record<QueueTab, number>>;
  nextAt: string | undefined;
}>) {
  const t = useT();
  return (
    <div className="scheduledsends-toolbar">
      <SegmentedControl
        label={t("sched.view")}
        options={VIEWS}
        value={view}
        onChange={onView}
        labels={{
          upcoming: t("sched.view.upcoming"),
          attention: t("sched.view.attention"),
          history: t("sched.view.history"),
        }}
        counts={counts}
        marks={{ attention: counts.attention > 0 }}
      />
      {nextAt && <NextSend at={nextAt} />}
    </div>
  );
}

// One line for the whole page. With a mailbox to send from it also offers the
// way to start, which is the contact the message goes to.
function EmptyQueue() {
  const t = useT();
  if (!useMailboxConnected()) {
    return <EmptyState>{t("sched.empty")}</EmptyState>;
  }
  return (
    <EmptyState
      title={t("sched.empty")}
      action={
        <AppLink className="btn btn-primary" href="#/contacts">
          {t("sched.write")}
        </AppLink>
      }
    >
      {t("sched.writeHow")}
    </EmptyState>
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

export function ScheduledSendsScreen() {
  const t = useT();
  // A moment a rep chose is a personal one, so the page reads in the viewer's
  // own zone unless the send names another (see Moment).
  const readerZone = useViewerZone();
  const [deleting, setDeleting] = useState<ScheduledSend | null>(null);
  const removal = removalCopy(deleting);
  const [editing, setEditing] = useState<ScheduledSend | null>(null);
  const [view, setView] = useState<View>("upcoming");
  // Re-read each minute so "today" and the presets stay true on a page left open.
  const now = new Date(useNow(60_000));

  const query = useScheduledSends();
  const queryClient = useQueryClient();

  const { move, remove, moveWithUndo, skew, writeError } = useQueueWrites(
    readerZone,
    () => setDeleting(null),
  );

  const { upcoming, attention, history, next, counts } = readQueue(
    query.data ?? [],
  );
  const days = dayGroups(upcoming, readerZone);
  const nextId = next?.id;
  const nextAt = next?.scheduled_at;

  const row = (send: ScheduledSend, timeOnly: boolean) => (
    <SendRow
      key={send.id}
      send={send}
      readerZone={readerZone}
      now={now}
      timeOnly={timeOnly}
      isNext={send.id === nextId}
      movePending={move.isPending}
      onMove={(input) => moveWithUndo(input, send)}
      onEdit={setEditing}
      onDelete={setDeleting}
    />
  );

  return (
    // No h1 of its own: the shell's PageTitle names this page and prints its
    // subtitle, and a second h1 would leave two page titles.
    <div className="wrap">
      {skew && (
        <QueueSkewNotice message={skew} onReload={() => void query.refetch()} />
      )}
      <WriteRefused titleKey="sched.writeFailed" message={writeError} />
      {/* A refresh that failed keeps the queue it had: the minute's poll must
          not swap the rows for an error. Only a first read failing is one. */}
      <QueryStates
        query={{
          isPending: query.isPending,
          isError: query.isLoadingError,
          error: query.error,
          refetch: query.refetch,
        }}
        pendingLabel={t("nav.scheduled")}
      >
        {query.data && query.data.length === 0 ? (
          <EmptyQueue />
        ) : (
          query.data && (
            <div className="arrive-stack">
              <QueueToolbar
                view={view}
                onView={setView}
                counts={counts}
                nextAt={nextAt}
              />
              {view === "upcoming" && (
                <section aria-label={t("sched.view.upcoming")}>
                  <SurfaceState
                    loadingLabel={t("sched.view.upcoming")}
                    state={days.length === 0 ? "empty" : "ready"}
                    emptyLabel={t("sched.empty.upcoming")}
                  >
                    <TimelineDays
                      days={days}
                      now={now}
                      zone={readerZone}
                      renderRow={(send) => row(send, true)}
                    />
                  </SurfaceState>
                </section>
              )}
              {view === "attention" && (
                <section aria-label={t("sched.view.attention")}>
                  <SurfaceState
                    loadingLabel={t("sched.view.attention")}
                    state={attention.length === 0 ? "empty" : "ready"}
                    emptyLabel={t("sched.empty.attention")}
                  >
                    <ol className="scheduledsends-list">
                      {attention.map((send) => row(send, false))}
                    </ol>
                  </SurfaceState>
                </section>
              )}
              {view === "history" && (
                <section aria-label={t("sched.view.history")}>
                  <SurfaceState
                    loadingLabel={t("sched.view.history")}
                    state={history.length === 0 ? "empty" : "ready"}
                    emptyLabel={t("sched.empty.history")}
                  >
                    <ol className="scheduledsends-list">
                      {history.map((send) => row(send, false))}
                    </ol>
                  </SurfaceState>
                </section>
              )}
            </div>
          )
        )}
      </QueryStates>
      <EditComposer
        send={editing}
        onClose={() => setEditing(null)}
        onReplaced={() => {
          void queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
        }}
      />
      {/* Deleting is confirmed and rescheduling is not, and the difference is what
          each one costs to undo: a moved message can be moved back, while a
          deleted one is gone and has to be written again from nothing — the
          approval it carried does not survive it. */}
      <ConfirmModal
        open={deleting !== null}
        onClose={() => setDeleting(null)}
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
        <p>{t(removal.body)}</p>
      </ConfirmModal>
    </div>
  );
}
