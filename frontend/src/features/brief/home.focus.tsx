// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { type ReactNode, type Ref, useState } from "react";
import type { components } from "../../api/schema";
import { DealAction, dealTool } from "../../components/homedealaction";
import { LogActivityAction } from "../../components/logactivity.action";
import { useTaskUpdate } from "../../components/taskactions";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useCanWrite } from "../../lib/capability";
import {
  actionText,
  amountOf,
  colleagueNotes,
  dueText,
  heldText,
  isUrgent,
  sourceText,
  stateWord,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import { itemTitle, subjectHref } from "../../lib/worklistcopy";
import type { QueueTool } from "../../lib/worklistrouting";
import { MeetingBriefDrawer, Quiet } from "./brief.deferred";
import { adviceChangeLine, useAdviceChange } from "./home.advicechange";
import {
  HomeDealDetail,
  OpenRecordLink,
  RecordFocusSlot,
  recordLabel,
  SentenceMadeBy,
  taskFocusOf,
} from "./home.detail";
import { HomeDial } from "./home.dial";
import { HomeDraft } from "./home.draft";
import { kindWord } from "./home.kind";
import { LeadFocus } from "./home.leadfocus";
import { NotRight } from "./home.notright";
import { useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeOutcome } from "./home.outcome";
import type { OutcomeTarget } from "./home.outcome.write";
import type { LiveEntry, Pinned } from "./home.pinned";
import { HomePinnedFocus } from "./home.pinnedfocus";
import { outcomeTarget } from "./home.pinnedpanel";
import type { QueueEntry } from "./home.queue";
import { DealClocks } from "./homedealclocks";

type WorklistItem = components["schemas"]["WorklistItem"];

type Props = Readonly<{
  /** The row as Home holds it now; absent when the one held has left Home. */
  entry: QueueEntry | undefined;
  /** The call or draft the panel is on, once its row was settled elsewhere. */
  settled?: Readonly<{ pinned: Pinned; live: LiveEntry }>;
  /** Whom the outcome is recorded on, kept from the press on the number. */
  target?: OutcomeTarget;
  /** The deal whose mail is written here, as it was when the draft began. */
  mail?: HomeDealRow;
  /** This row's mail has left, and Home has not answered with its next state. */
  answered: boolean;
  onDial: () => void;
  onDone: () => void;
  onSent: () => void;
  onBack: () => void;
  onOpenTask: (id: string) => void;
  onOpenItem: (item: WorklistItem) => void;
  tool?: QueueTool;
}>;

/**
 * The selected item: who and what, the sentence Margince wrote, its source, the
 * main action. The draft and the outcome panel keep their place under it. A
 * row settled elsewhere then changes the text above them, not what was typed.
 */
export function HomeFocus({
  entry,
  settled,
  target,
  mail,
  answered,
  onDial,
  onDone,
  onSent,
  onBack,
  onOpenTask,
  onOpenItem,
  tool,
}: Props) {
  const t = useT();
  const outcome = target ?? (entry && outcomeTarget(entry, t));
  return (
    <div className="home-focus-body">
      <BackToQueue onBack={onBack} />
      {settled && (
        <HomePinnedFocus pinned={settled.pinned} live={settled.live} />
      )}
      {!settled && entry?.kind === "deal" && (
        <DealFocus
          entry={entry}
          mailed={mail !== undefined || answered}
          onDial={onDial}
          onOpenTask={onOpenTask}
          tool={tool}
        />
      )}
      {!settled && entry?.kind === "lead" && (
        <LeadFocus entry={entry} onDial={onDial} tool={tool} />
      )}
      {!settled && entry?.kind === "other" && (
        <OtherFocus entry={entry} onOpenItem={onOpenItem} />
      )}
      {mail && (
        <HomeDraft key={`mail:${mail.id}`} deal={mail} onSent={onSent} />
      )}
      {outcome && (
        <HomeOutcome
          key={`${outcome.item.kind}:${outcome.item.id}`}
          target={outcome}
          onRecorded={onDone}
        />
      )}
    </div>
  );
}

/** On a phone the queue and the item are two steps, and this goes one back. */
function BackToQueue({ onBack }: Readonly<{ onBack: () => void }>) {
  const t = useT();
  return (
    <button
      type="button"
      className="link-button home-focus-back"
      onClick={onBack}
    >
      <ChevronLeft aria-hidden="true" />
      {t("home.drawer.queue")}
    </button>
  );
}

const TaskDetailPane = lazy(
  async () => ({
    default: (await import("../worklist/taskdetailmodal")).TaskDetailPane,
  }),
  "complete",
  Quiet,
);

const Head = ({
  className,
  children,
}: Readonly<{ className?: string; children: ReactNode }>) => (
  <div className={className}>{children}</div>
);

const Body = ({
  className,
  children,
  ref,
}: Readonly<{
  className?: string;
  children: ReactNode;
  ref?: Ref<HTMLDivElement>;
}>) => (
  <div ref={ref} className={className}>
    {children}
  </div>
);

/** Dismiss for a queue task, through the same write and receipt as every other row. */
function TaskDismiss({ item }: Readonly<{ item: WorklistItem }>) {
  const { aside } = useOtherVerbs(item, () => {}, undefined, undefined, true);
  return <div className="home-task-dismiss">{aside}</div>;
}

/**
 * A task in the drawer's panel.
 * It shows what the task is, when it is due, who owns it, what it is filed on
 * and its note.
 * Done and Snooze show where they are offered.
 * It is the task's own detail without its window, so a task has one view.
 */
export function HomeTaskPane({
  activityId,
  item,
}: Readonly<{ activityId: string; item?: WorklistItem }>) {
  const update = useTaskUpdate([worklistKey, ["deal-status"], ["contact360"]]);
  const canUpdate = useCanWrite("activity", "update");
  return (
    <div className="home-task">
      <TaskDetailPane
        activityId={activityId}
        item={item}
        readOnly={
          !canUpdate || (item ? !item.actions.includes("complete") : false)
        }
        update={update}
        Head={Head}
        Body={Body}
      />
      {item && <TaskDismiss item={item} />}
      <TaskFocus item={item} />
    </div>
  );
}

function TaskFocus({ item }: Readonly<{ item?: WorklistItem }>) {
  const about = item && taskFocusOf(item);
  if (about) return <RecordFocusSlot {...about} />;
  return item?.subject ? (
    <OpenRecordLink type={item.subject.type} id={item.subject.id} />
  ) : null;
}

/** A task that is not a queue row, opened from a deal or a link: the same view, in view mode. */
export function HomeTaskViewFocus({
  activityId,
  onBack,
}: Readonly<{ activityId: string; onBack: () => void }>) {
  return (
    <div className="home-focus-body">
      <BackToQueue onBack={onBack} />
      <HomeTaskPane activityId={activityId} />
    </div>
  );
}

/** A waiting or scheduled deal opened from its Home row: its read-only detail, no action. */
export function HomeViewFocus({
  row,
  onBack,
}: Readonly<{ row: HomeDealRow; onBack: () => void }>) {
  return (
    <div className="home-focus-body">
      <BackToQueue onBack={onBack} />
      <HomeDealDetail row={row} />
    </div>
  );
}

function DealFocus({
  entry,
  mailed,
  onDial,
  onOpenTask,
  tool,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "deal" }>;
  /** The mail is written under this, or has just left, so no button asks for it. */
  mailed: boolean;
  onDial: () => void;
  onOpenTask: (id: string) => void;
  tool?: QueueTool;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const { deal } = entry;
  const amount = amountOf(deal, locale);
  const source = sourceText(deal, words);
  const cited = deal.source.ref
    ? subjectHref({ subject: deal.source.ref })
    : undefined;
  const held = heldText(deal, words);
  const dialled =
    deal.action?.kind === "call" && deal.contact?.call.permitted
      ? deal.contact
      : undefined;
  const due = dueText(deal, words);
  const tools = useDealTools(deal, tool);
  const updated = useAdviceChange(deal);
  const updatedLine = updated
    ? adviceChangeLine(deal, t, locale, zone)
    : undefined;
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={deal.state}>
            {stateWord(deal.state, t)}
          </span>
          {deal.company?.name}
          {deal.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
          {deal.unchanged_since_brief && (
            <span className="home-row-new">{t("home.row.unchanged")}</span>
          )}
        </span>
        {due && (
          <span data-urgent={isUrgent(deal, now) ? "" : undefined}>{due}</span>
        )}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          {deal.name}
        </Heading>
        {amount?.kind === "amount" && (
          <span className="home-focus-amount t-num">{amount.text}</span>
        )}
      </div>
      {updatedLine && (
        <p className="home-focus-source t-caption" role="status">
          {updatedLine}
        </p>
      )}
      <p className="home-focus-say">{deal.sentence.text}</p>
      {source && (
        <p className="home-focus-source t-caption">
          {cited ? <AppLink href={cited}>{source}</AppLink> : source}
        </p>
      )}
      {colleagueNotes(deal, words).map((note) => (
        <p key={note.text} className="home-focus-source t-caption">
          {note.text}
        </p>
      ))}
      <SoftSignalLine row={deal} />
      <dl className="home-detail-facts">
        <SentenceMadeBy row={deal} />
      </dl>
      <div className="home-focus-go">
        <div className="home-focus-call">
          {!mailed && (
            <HomeDial
              phone={dialled?.phone}
              label={actionText(deal, t)}
              record={
                dialled && { entityType: "contact", entityId: dialled.id }
              }
              onDial={onDial}
              otherwise={
                <DealAction
                  row={deal}
                  className="home-main"
                  onOpen={() => undefined}
                  onOpenTask={onOpenTask}
                  onTool={tools.open}
                />
              }
            />
          )}
        </div>
        <DealClocks row={deal} />
        {held && <p className="home-row-held">{held}</p>}
        <NotRight row={deal} />
      </div>
      <RecordFocusSlot
        kind="deal"
        id={deal.id}
        label={recordLabel(deal.company?.name, deal.name)}
      />
      {tools.view}
    </>
  );
}

function meetingOf(deal: HomeDealRow): string | undefined {
  const { kind, ref } = deal.source;
  return kind === "meeting" && ref?.type === "activity" ? ref.id : undefined;
}

/** `open` is absent where the pane cannot draw the tool, so the action keeps its link. */
function useDealTools(deal: HomeDealRow, asked: QueueTool | undefined) {
  const client = useQueryClient();
  const canPlan = useCanWrite("activity", "create");
  const meeting = meetingOf(deal);
  const own = dealTool(deal);
  const drawable =
    own === "brief" ? meeting !== undefined : own === "plan" && canPlan;
  const first = drawable && asked === own ? own : undefined;
  const [state, setState] = useState({ id: deal.id, shown: first });
  // Another deal in the same pane starts with only what its own verb asked for.
  if (state.id !== deal.id) setState({ id: deal.id, shown: first });
  const shown = state.id === deal.id ? state.shown : first;
  // Mounted from the first open on, so closing the brief plays its exit.
  const [briefed, setBriefed] = useState(shown === "brief");
  if (shown === "brief" && !briefed) setBriefed(true);
  const setShown = (next: QueueTool | undefined) =>
    setState({ id: deal.id, shown: next });
  const open = (next: QueueTool) => setShown(next);
  const view = (
    <>
      {briefed && meeting && (
        <MeetingBriefDrawer
          activityId={meeting}
          open={shown === "brief"}
          onClose={() => setShown(undefined)}
        />
      )}
      {shown === "plan" && (
        <LogActivityAction
          entityType="deal"
          entityId={deal.id}
          askedKind="task"
          openOnMount
          onClose={() => setShown(undefined)}
          onLogged={() =>
            void client.invalidateQueries({ queryKey: worklistKey })
          }
        />
      )}
    </>
  );
  return { open: drawable ? open : undefined, view };
}

/** The softer signal the buyer gave, said once and linked to its message. */
function SoftSignalLine({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const soft = row.soft_signal;
  if (!soft) return null;
  const text = t(`home.soft.${soft.kind}`);
  const href = subjectHref({ subject: soft.ref });
  return (
    <p className="home-focus-source t-caption">
      {href ? <AppLink href={href}>{text}</AppLink> : text}
    </p>
  );
}

function OtherItemFocus({
  entry,
  onOpenItem,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "other" }>;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const { item } = entry;
  const due = useWhen()(item, now);

  const { action, aside } = useOtherVerbs(
    item,
    onOpenItem,
    undefined,
    "home-main",
  );
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">{t(kindWord(item))}</span>
        {due && <span data-urgent={item.overdue ? "" : undefined}>{due}</span>}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          {itemTitle(item, t, locale)}
        </Heading>
      </div>
      {(item.detail ?? item.why?.text) && (
        <p className="home-focus-say">{item.detail ?? item.why?.text}</p>
      )}
      <div className="home-focus-go">
        {action}
        {aside}
        {item.subject && (
          <OpenRecordLink type={item.subject.type} id={item.subject.id} />
        )}
      </div>
    </>
  );
}

function OtherFocus({
  entry,
  onOpenItem,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "other" }>;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  const { item } = entry;
  return item.source === "task" ? (
    <HomeTaskPane activityId={item.id} item={item} />
  ) : (
    <OtherItemFocus entry={entry} onOpenItem={onOpenItem} />
  );
}
