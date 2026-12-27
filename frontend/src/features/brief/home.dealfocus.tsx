// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { DealSay } from "../../components/dealsay";
import { DealAction } from "../../components/homedealaction";
import {
  WorkDetailDue,
  WorkDetailFacts,
  WorkDetailFold,
  WorkDetailVerbs,
} from "../../components/workdetail";
import { type Translator, useT } from "../../i18n";
import {
  actionText,
  besideTheTask,
  dealWords,
  heldText,
  type RowWords,
  readersOwn,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerId } from "../../lib/session";
import { useWorkWords } from "../../lib/workrow";
import { adviceChangeLine, useAdviceChange } from "./home.advicechange";
import {
  DealHead,
  DealPaneFacts,
  dealReasons,
  SourceLine,
  sourceOnFace,
} from "./home.dealparts";
import { DealTasks } from "./home.detail";
import { HomeDial } from "./home.dial";
import { DraftStart, SoftSignalLine } from "./home.draftstart";
import { HomeTaskPane } from "./home.focus";
import { NotRight } from "./home.notright";
import { dealDue } from "./home.panedue";
import { PrivateCheck } from "./home.privatecheck";
import type { QueueEntry } from "./home.queue";
import { DealClocks } from "./homedealclocks";

type DealFocusProps = Readonly<{
  queue?: readonly QueueEntry[];
  entry: Extract<QueueEntry, { kind: "deal" }>;
  mailed: boolean;
  onDial: () => void;
  onOpenTask: (id: string) => void;
  onStartDraft?: (generate: boolean) => void;
}>;
/** The reader's own open task behind the deal, which the step draws in full. */
function ownTask(
  { deal, task: item, reviewAction }: DealFocusProps["entry"],
  viewer: string | undefined,
) {
  const action = deal.action;
  return reviewAction !== "check" &&
    action?.kind === "open_task" &&
    action.task_id &&
    !action.follow_up_move &&
    viewer &&
    item?.owner?.kind === "user" &&
    item.owner.id === viewer
    ? { id: action.task_id, item }
    : undefined;
}

function DealStep({
  queue,
  entry,
  mailed,
  onDial,
  onOpenTask,
  onStartDraft,
}: DealFocusProps) {
  const t = useT();
  const { deal } = entry;
  if (mailed) return null;
  if (entry.reviewAction === "check")
    return <PrivateCheck row={deal} queue={queue} onOpenTask={onOpenTask} />;
  if (deal.action?.kind === "create_task" && readersOwn(deal))
    return (
      <div className="home-verbs">
        <DealTasks key={deal.id} row={deal} open={onOpenTask} />
      </div>
    );

  const draftStart =
    onStartDraft && mayAct(deal, "email", t) ? onStartDraft : undefined;
  const dialled =
    deal.action?.kind === "call" && deal.contact?.call.permitted
      ? deal.contact
      : undefined;
  if (draftStart) return <DraftStart deal={deal} onStart={draftStart} />;
  return (
    <div className="home-focus-call">
      <HomeDial
        phone={dialled?.phone}
        label={actionText(deal, t)}
        record={dialled && { entityType: "contact", entityId: dialled.id }}
        onDial={onDial}
        otherwise={
          <DealAction
            row={deal}
            className="home-main"
            onOpen={() => undefined}
            onOpenTask={onOpenTask}
            draftFilled
          />
        }
      />
    </div>
  );
}
/** What the verbs cannot say themselves: both clocks, a missing permission, and what they do. */
function UnderVerbs(props: DealFocusProps & Readonly<{ words: RowWords }>) {
  const { entry, mailed, words } = props;
  const { t } = words;
  const check = entry.reviewAction === "check";
  const held = check ? undefined : heldText(entry.deal, words);
  const plans =
    !mailed &&
    !check &&
    entry.deal.action?.kind === "create_task" &&
    readersOwn(entry.deal);
  return (
    <div className="work-detail-captions t-caption">
      <DealClocks row={entry.deal} />
      {held && <p className="home-row-held">{held}</p>}
      {plans && <p>{t("home.focus.planHelp")}</p>}
    </div>
  );
}

/** The task drawn in the deal's pane, unless a mail or a call holds the pane. */
const paneTask = (
  { entry, mailed }: Pick<DealFocusProps, "entry" | "mailed">,
  viewer: string | undefined,
) => (mailed ? undefined : ownTask(entry, viewer));

/**
 * The deal down to its verbs: the record, why now, and the one step. A task of
 * the reader's own brings its verbs, so that pane carries its facts too.
 */
export function DealFocus(props: DealFocusProps) {
  const { entry } = props;
  const words = useWorkWords();
  const viewer = useViewerId();
  const { deal } = entry;
  const updated = useAdviceChange(deal);
  const updatedLine = updated
    ? adviceChangeLine(deal, words.t, words.locale, words.zone)
    : undefined;
  const due = dealDue(deal, words);
  const check = entry.reviewAction === "check";
  const head = (
    <>
      <DealHead deal={deal} check={check} />
      {updatedLine && (
        <p className="home-focus-note t-caption" role="status">
          {updatedLine}
        </p>
      )}
    </>
  );
  const task = paneTask(props, viewer);
  if (task)
    return (
      <HomeTaskPane
        activityId={task.id}
        entry={{
          kind: "other",
          key: entry.key,
          item: task.item,
          at: entry.at,
        }}
        look={{
          record: {
            head,
            ids: [deal.id, deal.company?.id].filter((id) => id !== undefined),
          },
          ...(due && {
            when: {
              text: due.text,
              urgent: due.late,
              at: task.item.due_at ?? null,
            },
          }),
          meta: deal.soft_signal && <SoftSignalLine row={deal} />,
          beside: <NotRight row={deal} />,
          under: <UnderVerbs {...props} words={words} />,
          facts: (own) => <DealPaneFacts deal={deal} words={words} own={own} />,
          reasons: <TaskReasons deal={deal} words={words} task={task.id} />,
        }}
      />
    );
  const onFace = sourceOnFace(deal, words.t);
  return (
    <>
      {head}
      <DealSay
        words={dealWords(deal, words.t, words.locale)}
        label={due && <WorkDetailDue due={due} />}
        meta={
          (onFace || deal.soft_signal) && (
            <>
              {onFace && <SourceLine deal={deal} words={words} />}
              <SoftSignalLine row={deal} />
            </>
          )
        }
      />
      {check && <DealStep {...props} />}
      <WorkDetailVerbs>
        {!check && <DealStep {...props} />}
        <NotRight row={deal} />
      </WorkDetailVerbs>
      <UnderVerbs {...props} words={words} />
    </>
  );
}

/** The deal's facts and its fold, under whatever work the pane holds open. */
export function DealMore(props: Pick<DealFocusProps, "entry" | "mailed">) {
  const words = useWorkWords();
  const viewer = useViewerId();
  const { deal } = props.entry;
  if (paneTask(props, viewer)) return null;
  const reasons = dealReasons(deal, words, !sourceOnFace(deal, words.t));
  return (
    <>
      <WorkDetailFacts>
        <DealPaneFacts deal={deal} words={words} />
      </WorkDetailFacts>
      {reasons && <WorkDetailFold>{reasons}</WorkDetailFold>}
    </>
  );
}

/** What the deal's row says besides its task. The task's own footnote dates it and names its holder. */
function TaskReasons({
  deal,
  words,
  task,
}: Readonly<{ deal: HomeDealRow; words: RowWords; task: string }>): ReactNode {
  const cites = deal.source.ref?.id === task;
  const row = cites ? besideTheTask(deal) : deal;
  return (
    <>
      {row && <DealSay words={dealWords(row, words.t, words.locale)} />}
      {dealReasons(deal, words, !cites, !cites)}
    </>
  );
}

/** Whether the row asks this reader for the action, and it is drawn. */
export function mayAct(
  deal: HomeDealRow,
  kind: "call" | "email",
  t: Translator,
): boolean {
  return (
    deal.action?.kind === kind &&
    deal.reader_role !== "viewer" &&
    actionText(deal, t) !== undefined
  );
}
