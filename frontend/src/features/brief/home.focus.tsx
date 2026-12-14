// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import type { ReactNode, Ref } from "react";
import type { components } from "../../api/schema";
import { DealAction } from "../../components/homedealaction";
import { useTaskUpdate } from "../../components/taskactions";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { primaryPhone } from "../../format/contacturi";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useCanWrite } from "../../lib/capability";
import { contactQuery } from "../../lib/contact.queries";
import {
  actionText,
  amountOf,
  colleagueNotes,
  dueText,
  heldText,
  isUrgent,
  sourceText,
  stateWord,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import { itemTitle, subjectHref } from "../../lib/worklistcopy";
import { adviceChangeLine, useAdviceChange } from "./home.advicechange";
import { Quiet } from "./brief.deferred";
import { HomeDealDetail } from "./home.detail";
import { kindWord } from "./home.kind";
import { NotRight } from "./home.notright";
import { useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeOutcome } from "./home.outcome";
import { dealTarget, leadTarget } from "./home.outcome.write";
import type { Commitment, QueueEntry } from "./home.queue";
import { DealClocks } from "./homedealclocks";
import { LeadAction } from "./homeleadaction";
import {
  leadDueText,
  leadHref,
  leadSentence,
  leadSourceText,
  replyOverdue,
} from "./homeleadrow";
import { LeadScoreMark } from "./leadscoremark";

type WorklistItem = components["schemas"]["WorklistItem"];

type Props = Readonly<{
  entry: QueueEntry;
  onBack: () => void;
  onOpenTask: (id: string) => void;
  onOpenItem: (item: WorklistItem) => void;
}>;

/** The selected item: who and what, the sentence Margince wrote, its source, the main action. */
export function HomeFocus({ entry, onBack, onOpenTask, onOpenItem }: Props) {
  const t = useT();
  return (
    <div className="home-focus-body">
      <button
        type="button"
        className="link-button home-focus-back"
        onClick={onBack}
      >
        <ChevronLeft aria-hidden="true" />
        {t("home.drawer.queue")}
      </button>
      {entry.kind === "deal" && (
        <DealFocus entry={entry} onOpenTask={onOpenTask} />
      )}
      {entry.kind === "lead" && <LeadFocus entry={entry} />}
      {entry.kind === "other" && (
        <OtherFocus entry={entry} onOpenItem={onOpenItem} />
      )}
    </div>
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
 * A task in the drawer's panel: what it is, when it is due, who owns it, what
 * it is filed on and its note, with Done and Snooze where they are offered. It
 * is the task's own detail without its window, so a task has one view.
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
    </div>
  );
}

/** A task that is not a queue row, opened from a deal or a link: the same view, in view mode. */
export function HomeTaskViewFocus({
  activityId,
  onBack,
}: Readonly<{ activityId: string; onBack: () => void }>) {
  const t = useT();
  return (
    <div className="home-focus-body">
      <button
        type="button"
        className="link-button home-focus-back"
        onClick={onBack}
      >
        <ChevronLeft aria-hidden="true" />
        {t("home.drawer.queue")}
      </button>
      <HomeTaskPane activityId={activityId} />
    </div>
  );
}

/** A waiting or scheduled deal opened from its Home row: its read-only detail, no action. */
export function HomeViewFocus({
  row,
  onBack,
}: Readonly<{ row: HomeDealRow; onBack: () => void }>) {
  const t = useT();
  return (
    <div className="home-focus-body">
      <button
        type="button"
        className="link-button home-focus-back"
        onClick={onBack}
      >
        <ChevronLeft aria-hidden="true" />
        {t("home.drawer.queue")}
      </button>
      <HomeDealDetail row={row} />
    </div>
  );
}

function DealFocus({
  entry,
  onOpenTask,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "deal" }>;
  onOpenTask: (id: string) => void;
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
  const due = dueText(deal, words);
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
      <div className="home-focus-go">
        <div className="home-focus-call">
          <DealAction
            row={deal}
            className="home-main"
            onOpen={() => undefined}
            onOpenTask={onOpenTask}
          />
          {deal.action?.kind === "call" && deal.contact?.call.permitted && (
            <ContactNumber contactId={deal.contact.id} />
          )}
        </div>
        <DealClocks row={deal} />
        {held && <p className="home-row-held">{held}</p>}
        <NotRight row={deal} />
      </div>
      {canRecordOutcome(deal, t) && (
        <HomeOutcome key={deal.id} target={dealTarget(deal)} />
      )}
    </>
  );
}

/**
 * The buyer's number as text beside the call control, to read out or copy where
 * the computer has no phone app. A phone dials from the control, so the number
 * is not drawn there (home.drawer.css).
 */
function ContactNumber({ contactId }: Readonly<{ contactId: string }>) {
  const { data } = useQuery(contactQuery(contactId));
  const number = primaryPhone(data?.phones)?.phone;
  if (!number) return null;
  return <span className="home-focus-number t-num">{number}</span>;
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

function LeadFocus({
  entry,
}: Readonly<{ entry: Extract<QueueEntry, { kind: "lead" }> }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const { lead } = entry;
  const due = leadDueText(lead, { t, locale, zone, now });
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          {lead.company}
          {lead.unassigned && (
            <span className="home-row-new">{t("home.lead.unassigned")}</span>
          )}
          {lead.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
        </span>
        {due && (
          <span data-urgent={replyOverdue(lead, now) ? "" : undefined}>
            {due}
          </span>
        )}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          {lead.name}
        </Heading>
        <LeadScoreMark score={lead.score} />
      </div>
      <p className="home-focus-say">{leadSentence(lead, t)}</p>
      <p className="home-focus-source t-caption">
        <AppLink href={leadHref(lead)}>{leadSourceText(lead, t)}</AppLink>
      </p>
      <div className="home-focus-go">
        <LeadAction row={lead} className="home-main" />
      </div>
      {lead.action.kind === "call" && !lead.unassigned && (
        <HomeOutcome key={lead.id} target={leadTarget(lead)} />
      )}
    </>
  );
}

/**
 * The outcome panel is for a call the reader may make. The call action is
 * drawn, and the deal is the reader's or its task is.
 */
function canRecordOutcome(deal: HomeDealRow, t: Translator): boolean {
  return (
    deal.action?.kind === "call" &&
    deal.reader_role !== "viewer" &&
    actionText(deal, t) !== undefined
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

type Words = Parameters<typeof whenText>[2];

/** The title and the time of the next commitment. */
export function commitmentWords(
  next: Commitment,
  words: Words,
  whenOther: (item: WorklistItem, now: number) => string | undefined,
): Readonly<{ title: string; when: string }> {
  const { deal, item, lead } = next;
  if (lead) {
    const attempt = lead.next_attempt;
    return {
      title: lead.name,
      when: attempt?.at ? whenText(attempt.at, attempt.has_time, words) : "",
    };
  }
  if (next.folded) {
    return {
      title: words.t("home.leads.title"),
      when: whenText(next.folded, true, words),
    };
  }
  if (deal) {
    const due = deal.due;
    return {
      title: deal.name,
      when: due ? whenText(due.at, due.has_time, words) : "",
    };
  }
  if (!item) return { title: "", when: "" };
  return {
    title: itemTitle(item, words.t, words.locale),
    when: whenOther(item, words.now) ?? "",
  };
}

/** An empty queue says what comes next, and says "all clear" only when every source answered. */
export function HomeNothingDue({
  next,
  answered,
}: Readonly<{ next: Commitment | undefined; answered: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  const words = next
    ? commitmentWords(next, { t, locale, zone, now }, whenOther)
    : null;
  return (
    <div className="home-focus-empty">
      <Heading size="large" as="h2">
        {answered && !next
          ? t("home.drawer.allClear")
          : t("home.drawer.nothingNow")}
      </Heading>
      {words && (
        <p className="home-focus-say">{t("home.drawer.next", words)}</p>
      )}
      {!answered && (
        <p className="home-focus-say">{t("home.sentence.unread")}</p>
      )}
    </div>
  );
}
