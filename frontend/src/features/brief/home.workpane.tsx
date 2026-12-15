// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useSettledValue } from "../../design-system/debouncedsearch";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import type { AskedTool } from "./home.drawer";
import { HomeFocus, HomeTaskViewFocus, HomeViewFocus } from "./home.focus";
import { everySourceAnswered } from "./home.model";
import { HomeNothingDue } from "./home.nothingdue";
import { liveEntry, type Pinned, requestOf } from "./home.pinned";
import type { PinnedPanel } from "./home.pinnedpanel";
import { nextCommitment, type QueueEntry } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The panel beside the queue: a viewed task or deal, else the row to work on. */
export function FocusPane({
  viewed,
  viewedTask,
  selected,
  panel,
  held,
  onSent,
  data,
  queue,
  now,
  onBack,
  onOpenTask,
  onOpenItem,
  tool,
}: Readonly<{
  panel: PinnedPanel;
  held: Pinned | null;
  onSent: () => void;
  /** The tool a Home verb asked to open, on the item it names. */
  tool?: AskedTool | null;
  viewed: HomeDealRow | undefined;
  viewedTask: string | undefined;
  onOpenTask: (id: string) => void;
  selected: QueueEntry | undefined;
  data: HomeDeals | undefined;
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  // Rows passed with the arrow keys ask the model for nothing.
  const mailReady = useSettledValue(held?.key) === held?.key;
  if (viewedTask) {
    return <HomeTaskViewFocus activityId={viewedTask} onBack={onBack} />;
  }
  if (viewed) return <HomeViewFocus row={viewed} onBack={onBack} />;
  return (
    <WorkPane
      selected={selected}
      panel={panel}
      held={held}
      mailReady={mailReady}
      onSent={onSent}
      data={data}
      queue={queue}
      now={now}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onOpenItem={onOpenItem}
      tool={tool}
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
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  onOpenItem: (item: WorklistItem) => void;
  tool?: AskedTool | null;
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
  queue,
  now,
  onBack,
  onOpenTask,
  onOpenItem,
  tool,
}: WorkProps & Readonly<{ mailReady: boolean }>) {
  const live = held ? liveEntry(data, held.key) : undefined;
  const entry = held ? live : selected;
  if (!entry && !held) {
    return (
      <HomeNothingDue
        next={nextCommitment(data, queue, now)}
        answered={data ? everySourceAnswered(data.sections) : false}
      />
    );
  }
  return (
    <HomeFocus
      entry={entry}
      settled={settledOf(data, held)}
      target={held && !panel.mail ? held.target : undefined}
      mail={held && mailReady ? panel.mail : undefined}
      answered={entry !== undefined && panel.isAnswered(entry)}
      onDial={() => {
        if (entry && entry.kind !== "other") panel.startCall(entry);
      }}
      onDone={panel.leave}
      onSent={onSent}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onOpenItem={onOpenItem}
      tool={entry && tool?.key === entry.key ? tool.tool : undefined}
    />
  );
}
