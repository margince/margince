// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type RefObject,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
} from "react";
import { Checkbox } from "../../design-system/atoms";
import { coveredByDialog } from "../../design-system/dialogfocus";
import { IconAction } from "../../design-system/iconaction";
import type { ListSelection } from "../../design-system/listcolumn";
import { useRowFocus } from "../../design-system/listgrid.rowfocus";
import {
  type RowSelection,
  SelectAllControls,
  useRowSelection,
  useSelectAll,
} from "../../design-system/listselection";
import { Popover } from "../../design-system/popover";
import { SelectionBar, SelectionCount } from "../../design-system/selectionbar";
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
import { Named } from "./scheduledsends.parts";
import { MomentPanel } from "./scheduledsends.reschedule";

const sendKey = (send: ScheduledSend) => send.id;

function rowOf(id: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(`li[data-send="${id}"]`);
}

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
      className="scheduledsends-pick"
      label={selection.list.label(send)}
      labelHidden
      checked={ticked}
      onChange={() => selection.picked.onChange([send], !ticked)}
    />
  );
}

/**
 * J, K and the arrows walk every row of the tab across its days. Enter opens
 * a row's Reschedule picker and X ticks its box. A picker Enter opened hands
 * focus back to its row when it closes without a move.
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
      const trigger = rowOf(send.id)?.querySelector<HTMLButtonElement>(
        ".scheduledsends-move",
      );
      if (!trigger || trigger.disabled) return;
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
  const onMoveDismiss = (send: ScheduledSend) => {
    if (keyOpened.current !== send.id) return;
    keyOpened.current = null;
    rowOf(send.id)?.focus();
  };
  return { focusFor, onMoveDismiss };
}

function BulkReschedule({
  ticked,
  now,
  readerZone,
  pending,
  onMove,
}: Readonly<{
  ticked: readonly ScheduledSend[];
  now: Date;
  readerZone: string;
  pending: boolean;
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
  return (
    <Popover
      dialog
      variant="primary"
      disabled={pending}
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
        onChoose={(chosen) => {
          if (chosen.scheduled_at === undefined) return;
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
}: Readonly<{ selection: QueueSelection; now: Date; readerZone: string }>) {
  const t = useT();
  const bar = useRef<HTMLDivElement>(null);
  const { picked, all, bulk } = selection;
  const shown = picked.selected.size > 0;
  useClearOnEscape(bar, picked.clear);
  useFocusBackToRows(shown);
  if (!shown) return null;
  return (
    <div className="scheduledsends-bulk">
      <SelectionBar barRef={bar}>
        <IconAction
          action="dismiss"
          label={t("bulk.clearSelection")}
          onClick={picked.clear}
        />
        <SelectionCount count={picked.selected.size} />
        <BulkReschedule
          ticked={picked.selectedRows}
          now={now}
          readerZone={readerZone}
          pending={bulk.pending}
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
  useEffect(() => {
    const left = wasShown.current && !shown;
    wasShown.current = shown;
    const active = document.activeElement;
    if (!left || (active?.isConnected && active !== document.body)) return;
    document
      .querySelector<HTMLElement>(
        '.scheduledsends-view li[data-send][tabindex="0"]',
      )
      ?.focus();
  }, [shown]);
}

// Escape clears only while the reader is on this page, or nowhere at all.
// An open picker or menu, or a dialog, takes its own Escape first.
function useClearOnEscape(
  bar: RefObject<HTMLElement | null>,
  clear: RowSelection<ScheduledSend>["clear"],
) {
  const latest = useEffectEvent(clear);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const page = bar.current?.closest(".scheduledsends-page");
      const active = document.activeElement;
      if (
        event.key !== "Escape" ||
        event.defaultPrevented ||
        !page ||
        (active !== null &&
          active !== document.body &&
          !page.contains(active)) ||
        page.querySelector('[aria-expanded="true"]') ||
        coveredByDialog(page)
      ) {
        return;
      }
      latest();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [bar]);
}
