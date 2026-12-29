// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef, useState } from "react";
import { Checkbox } from "../../design-system/atoms";
import { focusDropped } from "../../design-system/focushandoff";
import { IconAction } from "../../design-system/iconaction";
import type { ListSelection } from "../../design-system/listcolumn";
import { useRowFocus } from "../../design-system/listgrid.rowfocus";
import {
  SelectAllControls,
  useClearOnEscape,
  useRowSelection,
  useSelectAll,
} from "../../design-system/listselection";
import { Popover } from "../../design-system/popover";
import { takesPress } from "../../design-system/pressable";
import { SelectionBar, SelectionCount } from "../../design-system/selectionbar";
import { stable } from "../../format/collate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useMomentChoice } from "./scheduledmoment";
import {
  offersReschedule,
  type QueueTab,
  type ScheduledSend,
  sendTitle,
} from "./scheduledqueue";
import { sharedZone, useBulkMove } from "./scheduledsends.bulkmove";
import {
  queueStop,
  rescheduleTriggerOf,
  rowOf,
  useLastActByPointer,
} from "./scheduledsends.focus";
import { Named } from "./scheduledsends.parts";
import { MomentPanel } from "./scheduledsends.reschedule";

const sendKey = (send: ScheduledSend) => send.id;
const idsOf = (sends: readonly ScheduledSend[]) =>
  sends.map(sendKey).sort(stable).join(" ");

/**
 * The ticks on the tab in view. Only a row that offers Reschedule takes one,
 * and History offers none.
 */
export function useQueueSelection(
  shown: readonly ScheduledSend[],
  view: QueueTab,
  readerZone: string,
) {
  const t = useT();
  const movable = view === "history" ? [] : shown.filter(offersReschedule);
  const picked = useRowSelection({ rows: movable, keyOf: sendKey });
  const list: ListSelection<ScheduledSend> = {
    selected: picked.selected,
    onChange: picked.onChange,
    limit: picked.limit,
    label: (send) => t("bulk.selectRow", { name: sendTitle(send, t) }),
    bar: null,
  };
  const all = useSelectAll({
    rows: movable,
    pageRows: movable,
    rowKey: sendKey,
    selection: list,
    hasMore: false,
    failed: false,
  });
  const bulk = useBulkMove(readerZone, (moved) =>
    picked.onChange(moved, false),
  );
  return { picked, list, all, bulk, offered: movable.length > 0 };
}

export type QueueSelection = ReturnType<typeof useQueueSelection>;

export function pickFor(send: ScheduledSend, selection: QueueSelection) {
  if (!selection.offered || !offersReschedule(send)) return undefined;
  return <SendPick send={send} selection={selection} />;
}

function SendPick({
  send,
  selection,
}: Readonly<{ send: ScheduledSend; selection: QueueSelection }>) {
  const ticked = selection.picked.selected.has(send.id);
  return (
    <Checkbox
      label={selection.list.label(send)}
      labelHidden
      checked={ticked}
      onChange={() => selection.picked.onChange([send], !ticked)}
    />
  );
}

/**
 * J, K and the arrows walk every row of the tab across its days. Enter opens
 * a row's Reschedule picker and X ticks its box.
 */
export function useQueueKeys(
  rows: readonly ScheduledSend[],
  selection: QueueSelection,
) {
  const keyOpened = useRef<string | null>(null);
  const focusFor = useRowFocus<ScheduledSend, HTMLLIElement>({
    rows,
    rowKey: sendKey,
    onOpen: (send) => {
      const trigger = rescheduleTriggerOf(send.id);
      if (!trigger || !takesPress(trigger)) {
        return;
      }
      keyOpened.current = send.id;
      trigger.click();
    },
    onSelect: (send) => {
      if (!selection.offered || !offersReschedule(send)) return;
      const ticked = selection.picked.selected.has(send.id);
      selection.picked.onChange([send], !ticked);
    },
    fromPage: true,
  });
  const onMoveClose = (send: ScheduledSend, moved: boolean) => {
    if (keyOpened.current !== send.id) return;
    keyOpened.current = null;
    if (!moved) rowOf(send.id)?.focus();
  };
  return { focusFor, onMoveClose };
}

function BulkReschedule({
  ticked,
  now,
  readerZone,
  pending,
  waiting,
  onMove,
}: Readonly<{
  ticked: readonly ScheduledSend[];
  now: Date;
  readerZone: string;
  pending: boolean;
  waiting: boolean;
  onMove: QueueSelection["bulk"]["move"];
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  // The messages as they stood when the picker opened: a save moves those versions.
  const [opened, setOpened] = useState<readonly ScheduledSend[]>([]);
  const { zone, mixed } = sharedZone(opened, readerZone);
  const choice = useMomentChoice(zone, now);
  // A tick changed while the picker was open closes it, so a save never moves
  // a row the reader took out. A list read in another order changes nothing.
  const stale = idsOf(opened) !== idsOf(ticked);
  if (open && stale) setOpen(false);
  return (
    <Popover
      dialog
      variant="primary"
      pending={pending}
      waiting={waiting}
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setOpened(ticked);
          choice.setDay("");
          choice.setTime("");
        }
        setOpen(next);
      }}
      width="wide"
      label={
        <Named
          word={t("sched.move")}
          name={plural("sched.bulkMoveFor", ticked.length, {
            count: formatNumber(ticked.length, locale),
          })}
        />
      }
    >
      {mixed && (
        <p className="t-caption scheduledsends-bulkzone">
          {t("sched.bulkZoneMixed")}
        </p>
      )}
      <MomentPanel
        now={now}
        zone={zone}
        choice={choice}
        pending={pending}
        waiting={waiting}
        onChoose={(chosen) => {
          if (chosen.scheduled_at === undefined || stale) return;
          onMove(opened, chosen);
          setOpen(false);
        }}
      />
    </Popover>
  );
}

/** Over the day list while anything is ticked. Escape clears as ✕ does. */
export function QueueBulkBar({
  selection,
  now,
  readerZone,
  rowMoving,
}: Readonly<{
  selection: QueueSelection;
  now: Date;
  readerZone: string;
  /** One message's own move or undo is running. */
  rowMoving: boolean;
}>) {
  const t = useT();
  const bar = useRef<HTMLDivElement>(null);
  const { picked, all, bulk } = selection;
  const shown = picked.selected.size > 0;
  useClearOnEscape(
    bar,
    all.clear,
    ".scheduledsends-page",
    '[aria-expanded="true"]',
  );
  useFocusBackToRows(shown);
  if (!shown) return null;
  return (
    <div className="scheduledsends-bulk">
      <SelectionBar barRef={bar}>
        <IconAction
          action="dismiss"
          label={t("bulk.clearSelection")}
          onClick={all.clear}
        />
        <SelectionCount count={picked.selected.size} />
        <BulkReschedule
          ticked={picked.selectedRows}
          now={now}
          readerZone={readerZone}
          pending={bulk.moving}
          waiting={rowMoving || bulk.running}
          onMove={bulk.move}
        />
        <SelectAllControls all={all} />
      </SelectionBar>
    </div>
  );
}

// The bar leaves with the last tick, and takes the focused control with it.
function useFocusBackToRows(shown: boolean) {
  const wasShown = useRef(shown);
  const byPointer = useLastActByPointer();
  useEffect(() => {
    const left = wasShown.current && !shown;
    wasShown.current = shown;
    if (left && focusDropped()) {
      queueStop()?.focus({ preventScroll: byPointer.current });
    }
  }, [shown, byPointer]);
}
