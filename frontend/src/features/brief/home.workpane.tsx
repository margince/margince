// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { useSettledValue } from "../../design-system/debouncedsearch";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { drawerDeals } from "./home.drawerread";
import { HomeFocus, HomeTaskViewFocus, HomeViewFocus } from "./home.focus";
import { everySourceAnswered } from "./home.model";
import { HomeNothingDue } from "./home.nothingdue";
import { liveEntry, type Pinned, requestOf } from "./home.pinned";
import type { PinnedPanel } from "./home.pinnedpanel";
import { nextCommitment, type QueueEntry } from "./home.queue";
import { HomeWorkNext } from "./home.worknext";

/** The panel beside the queue: a viewed task or deal, else the row to work on. */
export function FocusPane({
  instead,
  viewed,
  viewedTask,
  selected,
  panel,
  held,
  onSent,
  data,
  staleSince,
  queue,
  now,
  onBack,
  onOpenTask,
  onStartDraft,
}: Readonly<{
  /** What the panel says in place of a row, when the host has more to say. */
  instead?: ReactNode;
  panel: PinnedPanel;
  held: Pinned | null;
  onSent: () => void;
  viewed: HomeDealRow | undefined;
  viewedTask: string | undefined;
  onOpenTask: (id: string) => void;
  selected: QueueEntry | undefined;
  data: HomeDeals | undefined;
  /** When data was last read, once a later refresh failed. */
  staleSince?: number | undefined;
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  /** The Daily drawer's own start of a mail; without it a mail row drafts on selection. */
  onStartDraft?: (generate: boolean) => void;
}>) {
  // Rows passed with the arrow keys ask the model for nothing.
  const mailReady = useSettledValue(held?.key) === held?.key;
  if (instead) return instead;
  if (viewedTask) {
    return <HomeTaskViewFocus activityId={viewedTask} onBack={onBack} />;
  }
  if (viewed)
    return (
      <HomeViewFocus row={viewed} onBack={onBack} onOpenTask={onOpenTask} />
    );
  return (
    <WorkPane
      selected={selected}
      panel={panel}
      held={held}
      mailReady={mailReady}
      onSent={onSent}
      data={data}
      staleSince={staleSince}
      queue={queue}
      now={now}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onStartDraft={onStartDraft}
    />
  );
}

type WorkProps = Readonly<{
  panel: PinnedPanel;
  onSent: () => void;
  held: Pinned | null;
  onOpenTask: (id: string) => void;
  selected: QueueEntry | undefined;
  data: HomeDeals | undefined;
  staleSince?: number | undefined;
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  onStartDraft?: (generate: boolean) => void;
}>;

/** What a held panel has to say about its row: nothing while the request still stands. */
function settledOf(data: HomeDeals | undefined, held: Pinned | null) {
  if (!held || !data) return undefined;
  const live = liveEntry(data, held.key);
  return live && requestOf(live) === held.request
    ? undefined
    : { pinned: held, live };
}

/** The row to work on: the one the panel is held on, else the selected one. */
function WorkPane({
  selected,
  panel,
  held,
  mailReady,
  onSent,
  data,
  staleSince,
  queue,
  now,
  onBack,
  onOpenTask,
  onStartDraft,
}: WorkProps & Readonly<{ mailReady: boolean }>) {
  const live = held ? liveEntry(data, held.key) : undefined;
  const entry = held ? live : selected;
  if (!entry && !held) {
    return (
      <>
        <HomeNothingDue
          failed={data?.deals.find((row) => row.source.delivery_issue)?.name}
          staleSince={staleSince}
          next={nextCommitment(data, queue, now)}
          answered={
            !!data &&
            everySourceAnswered(data.sections) &&
            !data.deals.some((row) => row.assessment_pending)
          }
        />
        {queue.length === 0 && <HomeWorkNext items={data?.work_next} />}
      </>
    );
  }
  return (
    <HomeFocus
      queue={
        entry?.kind === "deal" && entry.reviewAction === "check"
          ? drawerDeals(data, queue)
          : queue
      }
      entry={entry}
      settled={settledOf(data, held)}
      target={held && !panel.mail ? held.target : undefined}
      mail={held && mailReady ? panel.mail : undefined}
      generate={panel.generates}
      onStartDraft={onStartDraft}
      answered={entry !== undefined && panel.isAnswered(entry)}
      onDial={() => {
        if (entry && entry.kind !== "other") panel.startCall(entry);
      }}
      onDone={panel.leave}
      onSent={onSent}
      onBack={onBack}
      onOpenTask={onOpenTask}
    />
  );
}
