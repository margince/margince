// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronLeft } from "lucide-react";
import type { ReactNode, Ref } from "react";
import type { components } from "../../api/schema";
import { useTaskUpdate } from "../../components/taskactions";
import type { TaskHomeLook } from "../../components/taskdetail.home";
import { WorkText } from "../../components/worktext";
import { type Translator, useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useCanWrite } from "../../lib/capability";
import { type HomeDealRow, useHomeDeals } from "../../lib/homedeals";
import { worklistKey } from "../../lib/workkeys";
import { Quiet } from "./brief.deferred";
import { useEntryWhen } from "./daily.entry";
import { entryHeadline } from "./daily.model";
import { DealFocus, DealMore, mayAct } from "./home.dealfocus";
import { HomeDealDetail } from "./home.detail";
import { HomeDraft } from "./home.draft";
import { LeadFocus, LeadMore } from "./home.leadfocus";
import { OtherItemFocus } from "./home.otherfocus";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeOutcome } from "./home.outcome";
import {
  dealTarget,
  leadTarget,
  type OutcomeTarget,
} from "./home.outcome.write";
import type { LiveEntry, Pinned } from "./home.pinned";
import { HomePinnedFocus } from "./home.pinnedfocus";
import { type QueueEntry, taskContactMode } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];

type Props = Readonly<{
  queue?: readonly QueueEntry[];
  entry: QueueEntry | undefined;
  settled?: Readonly<{ pinned: Pinned; live: LiveEntry }>;
  target?: OutcomeTarget;
  mail?: HomeDealRow;
  generate?: boolean;
  onStartDraft?: (generate: boolean) => void;
  answered: boolean;
  onDial: () => void;
  onDone: () => void;
  onSent: () => void;
  onBack: () => void;
  onOpenTask: (id: string) => void;
}>;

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
  const mailed = mail !== undefined || answered;
  return (
    <div className="home-focus-body work-detail">
      <BackToQueue onBack={onBack} />
      {settled && (
        <HomePinnedFocus pinned={settled.pinned} live={settled.live} />
      )}
      {!settled && entry?.kind === "deal" && (
        <DealFocus
          queue={queue}
          entry={entry}
          mailed={mailed}
          onDial={onDial}
          onOpenTask={onOpenTask}
          onStartDraft={onStartDraft}
        />
      )}
      {!settled && entry?.kind === "lead" && (
        <LeadFocus entry={entry} onDial={onDial} />
      )}
      {!settled &&
        entry?.kind === "other" &&
        (entry.item.source === "task" ? (
          <HomeTaskPane
            key={entry.key}
            activityId={entry.item.id}
            entry={entry}
          />
        ) : (
          <OtherItemFocus key={entry.key} entry={entry} />
        ))}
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
      {!settled && entry?.kind === "deal" && (
        <DealMore entry={entry} mailed={mailed} />
      )}
      {!settled && entry?.kind === "lead" && <LeadMore entry={entry} />}
    </div>
  );
}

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

/** The task panes' chunk, loaded on the first open. */
export const loadTaskPanes = () => import("../worklist/taskdetailmodal");

const TaskDetailPane = lazy(
  async () => ({ default: (await loadTaskPanes()).TaskDetailPane }),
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

function TaskDismiss({ item }: Readonly<{ item: WorklistItem }>) {
  return useOtherVerbs(item, () => {}, undefined, undefined, true).aside;
}

/** The record the list names the task by, and its company, so both stand before the task is read. */
function listedRecord({
  subject,
  contact,
  deal_company: dealCompany,
}: WorklistItem): Pick<TaskHomeLook, "subject" | "company"> {
  const named = subject?.label && subject.type !== "activity";
  const record =
    !named && contact?.label
      ? { type: "contact" as const, id: contact.id, label: contact.label }
      : subject;
  const employer = contact?.employer && {
    id: contact.employer.company_id,
    name: contact.employer.company_name,
  };
  const company = dealCompany ?? employer;
  return {
    subject: record,
    company: company && company.id !== record?.id ? company : undefined,
  };
}

export function HomeTaskPane({
  activityId,
  entry,
  look,
}: Readonly<{
  activityId: string;
  entry?: Extract<QueueEntry, { kind: "other" }>;
  /** What the pane of the task's own deal adds to the task. */
  look?: TaskHomeLook;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const when = useEntryWhen();
  const { data } = useHomeDeals();
  const update = useTaskUpdate([worklistKey, ["deal-status"], ["contact360"]]);
  const canUpdate = useCanWrite("activity", "update");
  const item = entry?.item;
  // The queue's own words for the row, so the list and the detail read alike.
  const home: TaskHomeLook = {
    ...(entry && {
      title: (
        <WorkText
          item={entry.item}
          text={entryHeadline(entry, t, locale).text}
        />
      ),
      when: when(entry),
      ...listedRecord(entry.item),
    }),
    ...look,
    beside: (
      <>
        {look?.beside}
        {item && <TaskDismiss item={item} />}
      </>
    ),
  };
  return (
    <div className="work-detail">
      <TaskDetailPane
        personal
        contactMode={taskContactMode(data, activityId)}
        activityId={activityId}
        item={item}
        readOnly={
          !canUpdate || (item ? !item.actions.includes("complete") : false)
        }
        update={update}
        Head={Head}
        Body={Body}
        home={home}
      />
    </div>
  );
}

export function HomeTaskViewFocus({
  activityId,
  onBack,
}: Readonly<{ activityId: string; onBack: () => void }>) {
  return (
    <div className="home-focus-body work-detail">
      <BackToQueue onBack={onBack} />
      <HomeTaskPane activityId={activityId} />
    </div>
  );
}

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
    <div className="home-focus-body work-detail">
      <BackToQueue onBack={onBack} />
      <HomeDealDetail row={row} onOpenTask={onOpenTask} />
    </div>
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
