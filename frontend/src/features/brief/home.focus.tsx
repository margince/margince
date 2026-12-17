// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronLeft } from "lucide-react";
import type { ReactNode, Ref } from "react";
import type { components } from "../../api/schema";
import { DealAction } from "../../components/homedealaction";
import { useTaskUpdate } from "../../components/taskactions";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useCanWrite } from "../../lib/capability";
import {
  actionText,
  amountOf,
  colleagueNotes,
  dealSentence,
  dealStateWord,
  displayState,
  dueText,
  heldText,
  isUrgent,
  type RowWords,
  readersOwn,
  sourceText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import { itemTitle, subjectHref } from "../../lib/worklistcopy";
import { Quiet } from "./brief.deferred";
import { adviceChangeLine, useAdviceChange } from "./home.advicechange";
import { DealTasks, HomeDealDetail, SentenceMadeBy } from "./home.detail";
import { HomeDial } from "./home.dial";
import { HomeDraft } from "./home.draft";
import { HomeForecast } from "./home.forecast";
import { kindWord } from "./home.kind";
import { LeadFocus } from "./home.leadfocus";
import { NotRight } from "./home.notright";
import { useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeOutcome } from "./home.outcome";
import {
  dealTarget,
  leadTarget,
  type OutcomeTarget,
} from "./home.outcome.write";
import type { LiveEntry, Pinned } from "./home.pinned";
import { HomePinnedFocus } from "./home.pinnedfocus";
import { PrivateCheck } from "./home.privatecheck";
import type { QueueEntry } from "./home.queue";
import { DealClocks } from "./homedealclocks";

type WorklistItem = components["schemas"]["WorklistItem"];

type Props = Readonly<{
  /** The row as Home holds it now; absent when the one held has left Home. */
  queue?: readonly QueueEntry[];
  entry: QueueEntry | undefined;
  /** The call or draft the panel is on, once its row was settled elsewhere. */
  settled?: Readonly<{ pinned: Pinned; live: LiveEntry }>;
  /** Whom the outcome is recorded on, kept from the press on the number. */
  target?: OutcomeTarget;
  /** The deal whose mail is written here, as it was when the draft began. */
  mail?: HomeDealRow;
  /** Whether that mail opens drafted, or empty for the reader to write. */
  generate?: boolean;
  /** The Daily drawer: a mail starts only on this press, drafted or not. */
  onStartDraft?: (generate: boolean) => void;
  /** This row's mail has left, and Home has not answered with its next state. */
  answered: boolean;
  onDial: () => void;
  onDone: () => void;
  onSent: () => void;
  onBack: () => void;
  onOpenTask: (id: string) => void;
}>;

/**
 * The selected item: who and what, the sentence Margince wrote, its source, the
 * main action. The draft and the outcome panel keep their place under it. A
 * row settled elsewhere then changes the text above them, not what was typed.
 */
export function HomeFocus({
  queue,
  entry,
  settled,
  target,
  mail,
  generate,
  onStartDraft,
  answered,
  onDial,
  onDone,
  onSent,
  onBack,
  onOpenTask,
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
          queue={queue}
          entry={entry}
          mailed={mail !== undefined || answered}
          onDial={onDial}
          onOpenTask={onOpenTask}
          onStartDraft={onStartDraft}
        />
      )}
      {!settled && entry?.kind === "lead" && (
        <LeadFocus entry={entry} onDial={onDial} />
      )}
      {!settled && entry?.kind === "other" && (
        <OtherFocus key={entry.key} entry={entry} />
      )}
      {mail && (
        <HomeDraft
          key={`mail:${mail.id}`}
          deal={mail}
          onSent={onSent}
          generate={generate}
        />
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
        personal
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
    </div>
  );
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

/** A preview stays outside the queue and never starts a draft. */
export function HomeViewFocus({
  row,
  onBack,
  onOpenTask,
}: Readonly<{
  row: HomeDealRow;
  onBack: () => void;
  onOpenTask: (id: string) => void;
}>) {
  return (
    <div className="home-focus-body">
      <BackToQueue onBack={onBack} />
      <HomeDealDetail row={row} onOpenTask={onOpenTask} />
    </div>
  );
}

function DealEvidence({
  deal,
  words,
}: Readonly<{ deal: HomeDealRow; words: RowWords }>) {
  const sentence = dealSentence(deal, words.t);
  const source = sourceText(deal, words);
  const cited = deal.source.ref
    ? subjectHref({ subject: deal.source.ref })
    : undefined;
  return (
    <>
      {sentence && <p className="home-focus-say t-voice-lead">{sentence}</p>}
      {source && (
        <p className="home-focus-source t-caption">
          {cited ? <AppLink href={cited}>{source}</AppLink> : source}
        </p>
      )}
    </>
  );
}

type DealFocusProps = Readonly<{
  queue?: readonly QueueEntry[];
  entry: Extract<QueueEntry, { kind: "deal" }>;
  /** The mail is written under this, or has just left, so no button asks for it. */
  mailed: boolean;
  onDial: () => void;
  onOpenTask: (id: string) => void;
  onStartDraft?: (generate: boolean) => void;
}>;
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
    return <DealTasks key={deal.id} row={deal} open={onOpenTask} />;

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
          />
        }
      />
    </div>
  );
}
function DealFocus(props: DealFocusProps) {
  const { entry } = props;
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const { deal } = entry;
  const amount = amountOf(deal, locale);
  const held = heldText(deal, words);
  const due = dueText(deal, words);
  const updated = useAdviceChange(deal);
  const updatedLine = updated
    ? adviceChangeLine(deal, t, locale, zone)
    : undefined;
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={displayState(deal)}>
            {dealStateWord(deal, t)}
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
      <DealEvidence deal={deal} words={words} />
      <HomeForecast row={deal} />
      {colleagueNotes(deal, words).map((note) => (
        <p key={note.text} className="home-focus-source t-caption">
          {note.text}
        </p>
      ))}
      <SoftSignalLine row={deal} />
      <div className="home-focus-go">
        <DealStep {...props} />
        <DealClocks row={deal} />
        {held && <p className="home-row-held">{held}</p>}
        <NotRight row={deal} />
        <SentenceMadeBy row={deal} />
      </div>
    </>
  );
}

/**
 * Before a mail exists: whom it goes to, and the two ways to begin it. Only
 * "Draft email" asks the model for a text; "Write it myself" opens it empty.
 */
function DraftStart({
  deal,
  onStart,
}: Readonly<{ deal: HomeDealRow; onStart: (generate: boolean) => void }>) {
  const t = useT();
  const name = deal.contact?.name;
  return (
    <div className="home-draft-start">
      {name && (
        <p className="home-draft-to t-caption">
          {t("daily.draft.to", { name })}
        </p>
      )}
      <div className="home-draft-go">
        <Button variant="primary" onClick={() => onStart(true)}>
          {t("daily.draft.start")}
        </Button>
        <Button variant="ghost" onClick={() => onStart(false)}>
          {t("daily.draft.self")}
        </Button>
      </div>
    </div>
  );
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

/**
 * The outcome panel is for a call the reader may make. The call action is
 * drawn, and the deal is the reader's or its task is.
 */
function outcomeTarget(
  entry: QueueEntry,
  t: Translator,
): OutcomeTarget | undefined {
  if (entry.kind === "lead") {
    const { lead } = entry;
    return lead.action.kind === "call" && !lead.unassigned
      ? leadTarget(lead)
      : undefined;
  }
  return entry.kind === "deal" &&
    entry.reviewAction !== "check" &&
    mayAct(entry.deal, "call", t)
    ? dealTarget(entry.deal)
    : undefined;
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

const WorklistDetailPane = lazy(
  async () => ({
    default: (await import("../worklist/taskdetailmodal")).WorklistDetailPane,
  }),
  "complete",
  Quiet,
);

function OtherItemFocus({
  entry,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "other" }>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const { item } = entry;
  const due = useWhen()(item, now);

  const { aside } = useOtherVerbs(item, () => {});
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
      <WorklistDetailPane item={item} />
      <div className="home-focus-go">{aside}</div>
    </>
  );
}

function OtherFocus({
  entry,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "other" }>;
}>) {
  const { item } = entry;
  return item.source === "task" ? (
    <HomeTaskPane activityId={item.id} item={item} />
  ) : (
    <OtherItemFocus entry={entry} />
  );
}
