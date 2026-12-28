// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { EmptyState } from "../../design-system/atoms";
import {
  CalendarClock,
  CircleCheck,
  History as HistoryGlyph,
  type LineIcon,
} from "../../design-system/icons";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type {
  QueueTab,
  ScheduledHistory,
  ScheduledSend,
} from "./scheduledqueue";
import {
  pickFor,
  QueueBulkBar,
  type QueueSelection,
  useQueueKeys,
} from "./scheduledsends.bulk";
import type { CheckOf } from "./scheduledsends.checks";
import { TimelineDays } from "./scheduledsends.days";
import { useFocusAfterMove } from "./scheduledsends.focus";
import { HistoryPages } from "./scheduledsends.history";
import { SendRow } from "./scheduledsends.row";
import type { useQueueWrites } from "./scheduledsends.writes";
import { type Day, groupingOf } from "./scheduledtimeline";

const EMPTY_TAB: Readonly<
  Record<QueueTab, { words: MessageKey; glyph: LineIcon }>
> = {
  upcoming: { words: "sched.empty.upcoming", glyph: CalendarClock },
  attention: { words: "sched.empty.attention", glyph: CircleCheck },
  history: { words: "sched.empty.history", glyph: HistoryGlyph },
};

type QueueWrites = ReturnType<typeof useQueueWrites>;

/** The rows of the tab in view, by day or week, under the bar of their ticks. */
export function QueueView({
  view,
  days,
  next,
  now,
  readerZone,
  picks,
  writes,
  checkOf,
  history,
  onEdit,
  onDelete,
}: Readonly<{
  view: QueueTab;
  days: readonly Day[];
  next: ScheduledSend | undefined;
  now: Date;
  readerZone: string;
  picks: QueueSelection;
  writes: Pick<
    QueueWrites,
    "movingIds" | "moveWithUndo" | "failedMove" | "arrivedId"
  >;
  checkOf: CheckOf;
  history: ScheduledHistory["query"];
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const keys = useQueueKeys(
    days.flatMap((day) => day.sends),
    picks,
  );
  const { failedMove, movingIds } = writes;
  const rowMoving = movingIds.length > 0;
  useFocusAfterMove(movingIds, picks.bulk.runIds);
  const row = (send: ScheduledSend) => (
    <SendRow
      key={send.id}
      send={send}
      readerZone={readerZone}
      now={now}
      tab={view}
      isNext={send.id === next?.id}
      movePending={
        movingIds.includes(send.id) || picks.bulk.undoingIds.includes(send.id)
      }
      moveWaiting={rowMoving || picks.bulk.running}
      arrived={send.id === writes.arrivedId}
      error={send.id === failedMove?.id ? failedMove.line : null}
      check={checkOf(send)}
      onMove={writes.moveWithUndo}
      onEdit={onEdit}
      onDelete={onDelete}
      pick={pickFor(send, picks)}
      focus={keys.focusFor(send)}
      onMoveClose={(moved) => keys.onMoveClose(send, moved)}
    />
  );
  const empty = EMPTY_TAB[view];
  const rows =
    days.length === 0 ? (
      <EmptyState glyph={empty.glyph}>{t(empty.words)}</EmptyState>
    ) : (
      <TimelineDays
        days={days}
        by={groupingOf(view)}
        now={now}
        zone={readerZone}
        renderRow={row}
      />
    );
  return (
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
        rowMoving={rowMoving}
      />
      {view === "history" ? (
        <HistoryPages query={history}>{rows}</HistoryPages>
      ) : (
        rows
      )}
    </section>
  );
}
