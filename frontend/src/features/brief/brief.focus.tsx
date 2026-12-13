// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The focus panel's body: the day's rows as cards, the one in hand opened.
// The panel's head, states and foot are in brief.feed.tsx.

import { ArrowRight } from "lucide-react";
import { type ReactNode, useRef } from "react";
import { TaskMeta } from "../../components/taskmeta";
import {
  TaskNextStepsPending,
  useTaskNextSteps,
} from "../../components/tasknextsteps";
import { Button, Card } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { Heading } from "../../design-system/heading";
import { useLocale, useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import { taskTypeOf } from "../../lib/tasktype";
import { useFoldedViewport } from "../../lib/viewport";
import { briefContextTitle } from "../../lib/worklistcopy";
import { emailNamesRow } from "../../lib/worklistemailrow";
import type { WorklistItem } from "../worklist/worklist.queries";
import { OneRowWrite, useRowDone, WorklistRow } from "../worklist/worklist.row";
import { useListed } from "../worklist/worklist.row.captions";
import { useLeadReason } from "./brief.reason";
import { TaskCard, TaskTick, taskName } from "./brief.taskcard";

import "./brief.feed.css";
import { identity } from "./brief.focuslink";

// Characters past which Home's headline takes the next size down.
const LONG_NAME = 40;

export function Triage({
  rows,
  at,
  lead,
  onChoose,
  onOpenEmail,
  onContext,
  leadOnly = false,
}: Readonly<{
  rows: readonly WorklistItem[];
  at: number;
  lead: WorklistItem;
  onChoose: (item: WorklistItem) => void;
  onOpenEmail: (id: string) => void;
  onContext?: (item: WorklistItem) => void;
  /** Draws the card in hand alone; its "Next" line walks the rest. */
  leadOnly?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const listed = useListed();
  // A press removes the pressed button, and a finished task takes its card
  // away. Either way focus moves onto the card now in hand. A first render
  // takes no focus.
  const pressed = useRef(false);
  const held = useRef<string | null>(null);
  const takeFocus = (frame: HTMLDivElement | null) => {
    if (!frame) return;
    const key = identity(lead);
    const replaced = held.current !== null && held.current !== key;
    held.current = key;
    if (
      pressed.current ||
      (replaced && document.activeElement === document.body)
    ) {
      pressed.current = false;
      frame.focus();
    }
  };
  // A task row's id is its activity's, so the card reads the task it shows.
  const isTask = lead.source === "task";
  const taskRead = useActivity(lead.id, isTask);
  const task = taskRead.data;
  const taskPending = isTask && taskRead.isPending;
  // The type's own step is the card's one filled verb, so Done steps back.
  // A refused draft still draws its AI button, with the reason under it.
  const step = useTaskNextSteps(task, false);
  // Until the task and its contact are read, Done's weight is a guess, so its
  // place is held rather than drawn filled and then quieted.
  const weighing = taskPending || step.pending;
  const name = taskName(lead, viewer, t, locale);
  const reason = useLeadReason(
    lead,
    leadOnly,
    rows.map((row) => taskName(row, viewer, t, locale)),
  );
  // Next steps past a task without answering it; past the last it wraps.
  const nextAt = (at + 1) % rows.length;
  const next = rows.length > 1 ? rows[nextAt] : undefined;
  const nextLink = next && (
    <NextLink
      next={next}
      leadOnly={leadOnly}
      onPress={() => {
        pressed.current = true;
        onChoose(next);
      }}
    />
  );
  // Every row opens on what it asks and why it is here, first on the line.
  const details = onContext && (
    <Button
      variant="ghost"
      action="viewDetails"
      className="brief-triage-details"
      onClick={() => onContext(lead)}
    >
      {t("brief.focus.context")}
    </Button>
  );
  const placed = useDetailsPlace(details, step.others);
  // The type's step stands beside Done: it is the task's next step.
  const cardVerbs =
    task || taskPending ? (
      <>
        {taskPending && <TaskNextStepsPending />}
        {step.steps}
      </>
    ) : undefined;
  // The open card says what to do, then its chips, then the deal's figures.
  // With no line of its own from the producer, the row's ask is its line.
  const told = Boolean(briefContextTitle(lead) || lead.detail);
  // A headline past a short sentence steps down a size, so it stays a headline.
  const longName = leadOnly && name.length > LONG_NAME;
  const inbox = lead.email_summary?.display_status;
  // The chips are read after the name, so they follow it in the page too. They
  // sit in the head after a message's own title, or else under the row's title.
  const head = (
    <div className="brief-triage-lead-head">
      {emailNamesRow(lead) && (
        <div className="brief-triage-title">
          <Heading size="small" as="h3">
            {name}
          </Heading>
          {!leadOnly && nextLink}
        </div>
      )}
      <TaskMeta
        item={lead}
        link={listed}
        taskType={task && taskTypeOf(task)}
        calm={leadOnly}
        headline={name}
        visibility={inbox && t(`visibility.${inbox}`)}
      />
    </div>
  );
  // Every row of the day is a card in the server's order, and the one in hand
  // opens where it stands. An ordered list, so the order reaches a screen
  // reader as the claim it is.
  return (
    <ol className="brief-triage">
      {rows.map((item, index) =>
        index === at ? (
          <li key={identity(item)}>
            {/* Keyed by the row, so pressing another one mounts a new card and
                replays its arrival. The press is answered on the card. */}
            <div ref={takeFocus} tabIndex={-1} className="brief-triage-frame">
              <OneRowWrite item={lead}>
                <Card as="article" className={leadClass(told, longName)}>
                  <LeadTick item={lead} />
                  <div className="brief-triage-body">
                    {emailNamesRow(lead) && head}
                    <WorklistRow
                      // Personal ordering is the queue's, not the focus projection's.
                      allowPin={false}
                      item={lead}
                      position={at + 1}
                      owner=""
                      onOpenEmail={onOpenEmail}
                      onReview={() =>
                        navigate(
                          { screen: "worklist" },
                          new Map([["filter", lead.category]]),
                        )
                      }
                      context={placed.context}
                      verbs={cardVerbs}
                      reason={reason}
                      menu={placed.menu}
                      titleEnd={
                        emailNamesRow(lead) || leadOnly ? undefined : nextLink
                      }
                      titleMarks={!leadOnly}
                      underTitle={emailNamesRow(lead) ? undefined : head}
                      quiet={step.fills}
                      answerPending={weighing}
                      // The card around this row says whose it is, why it is
                      // here and where it stands in the day, each once.
                      framed
                    />
                    {leadOnly && nextLink}
                  </div>
                </Card>
              </OneRowWrite>
            </div>
          </li>
        ) : leadOnly ? null : (
          <QueuedCard
            key={identity(item)}
            item={item}
            onOpen={() => {
              pressed.current = true;
              onChoose(item);
            }}
          />
        ),
      )}
    </ol>
  );
}

// On a phone the line keeps the answer and Done; the details wait in the menu.
function useDetailsPlace(details: ReactNode, others: ReactNode) {
  const folded = useFoldedViewport();
  if (!details || !folded) return { context: details, menu: others };
  return {
    context: undefined,
    menu: (
      <>
        {details}
        {others}
      </>
    ),
  };
}

/** A card waiting behind the one in hand, with Done on its tick where offered. */
function QueuedCard({
  item,
  onOpen,
}: Readonly<{ item: WorklistItem; onOpen: () => void }>) {
  // Done from its own tick, the card leaves holding focus. The card that takes
  // its place takes it, or the one before it at the end.
  const card = useRef<HTMLLIElement>(null);
  useFocusHandoff(card, () => {
    const after = card.current?.nextElementSibling;
    const before = card.current?.previousElementSibling;
    return (
      (after ?? before)?.querySelector<HTMLElement>(
        ".brief-triage-frame, .brief-task-open",
      ) ?? null
    );
  });
  return (
    <li ref={card}>
      <TaskCard item={item} onOpen={onOpen} rowDone={useRowDone(item)} />
    </li>
  );
}

/** The tick on the card in hand, sharing the one write its row's verbs use. */
function LeadTick({ item }: Readonly<{ item: WorklistItem }>) {
  return <TaskTick item={item} rowDone={useRowDone(item)} />;
}

// The day's panel holds the card's place, so the line names only the next task.
function NextLink({
  next,
  leadOnly,
  onPress,
}: Readonly<{
  next: WorklistItem;
  leadOnly: boolean;
  onPress: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const task = taskName(next, viewer, t, locale);
  return (
    <Button
      variant="link"
      align={leadOnly ? "start" : undefined}
      className={
        leadOnly ? "brief-triage-next brief-triage-upnext" : "brief-triage-next"
      }
      onClick={onPress}
    >
      {leadOnly ? t("brief.focus.upNext", { task }) : t("brief.focus.next")}{" "}
      <ArrowRight aria-hidden />
    </Button>
  );
}

function leadClass(told: boolean, longName: boolean): string {
  return [
    "brief-triage-lead",
    told ? "" : "brief-triage-lead-asks",
    longName ? "brief-triage-lead-long" : "",
  ]
    .filter(Boolean)
    .join(" ");
}
