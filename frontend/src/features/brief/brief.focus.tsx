// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The focus panel's body: the day's rows as cards, the one in hand opened.
// The panel's head, states and foot are in brief.feed.tsx.

import { ArrowRight } from "lucide-react";
import { useRef } from "react";
import {
  TaskNextSteps,
  TaskNextStepsPending,
} from "../../components/tasknextsteps";
import { Button, Card } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { IconAction } from "../../design-system/iconaction";
import { useLocale, useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import { briefContextTitle } from "../../lib/worklistcopy";
import { useWriteTo } from "../../lib/writeto";
import type { WorklistItem } from "../worklist/worklist.queries";
import { OneRowWrite, useRowDone, WorklistRow } from "../worklist/worklist.row";
import { useListed } from "../worklist/worklist.row.captions";
import { TaskCard, TaskMeta, TaskTick, taskName } from "./brief.taskcard";

import "./brief.feed.css";
import { identity } from "./brief.focuslink";

export function Triage({
  rows,
  at,
  lead,
  onChoose,
  onOpenEmail,
  onContext,
}: Readonly<{
  rows: readonly WorklistItem[];
  at: number;
  lead: WorklistItem;
  onChoose: (item: WorklistItem) => void;
  onOpenEmail: (id: string) => void;
  onContext?: (item: WorklistItem) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const listed = useListed();
  const writeTo = useWriteTo();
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
  // The drafted mail is the card's one filled verb, so Done steps back. A
  // refused draft still draws its AI button, with the reason under it.
  const target = task?.email_target;
  const drafts = Boolean(target && (writeTo || target.refusal));
  // Next steps past a task without answering it; past the last it wraps.
  const next = rows.length > 1 ? rows[(at + 1) % rows.length] : undefined;
  const cardVerbs =
    onContext || task || taskPending || next ? (
      <>
        {/* The drafted mail stands beside Done, ahead of the way to read
            more: it is the task's next step, the details are about it. */}
        {taskPending && <TaskNextStepsPending />}
        {task && <TaskNextSteps task={task} offerOpen={false} />}
        {/* Every row opens on what it asks and why it is here. */}
        {onContext && (
          <Button
            variant="ghost"
            className="brief-triage-details"
            onClick={() => onContext(lead)}
          >
            {t("brief.focus.context")}
          </Button>
        )}
        {/* A glyph at the end of the bar: it moves through the day rather than
            answering this card, so it takes no word from the card's verbs. */}
        {next && (
          <span className="brief-triage-next">
            <IconAction
              variant="ghost"
              label={t("brief.focus.next")}
              icon={<ArrowRight aria-hidden />}
              onClick={() => {
                pressed.current = true;
                onChoose(next);
              }}
            />
          </span>
        )}
      </>
    ) : undefined;
  // The open card says what to do, then its chips, then the deal's figures.
  // With no line of its own from the producer, the row's ask is its line.
  const told = Boolean(briefContextTitle(lead) || lead.detail);
  const inbox = lead.email_summary?.display_status;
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
                <Card
                  as="article"
                  className={
                    told
                      ? "brief-triage-lead"
                      : "brief-triage-lead brief-triage-lead-asks"
                  }
                >
                  <LeadTick item={lead} />
                  <div className="brief-triage-body">
                    <div className="brief-triage-lead-head">
                      {lead.email_summary && (
                        <Heading size="small" as="h3">
                          {taskName(lead, viewer, t, locale)}
                        </Heading>
                      )}
                      <TaskMeta item={lead} link={listed} />
                      {inbox && (
                        <p className="t-caption brief-triage-facts">
                          {t(`visibility.${inbox}`)}
                        </p>
                      )}
                    </div>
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
                      context={cardVerbs}
                      quiet={drafts}
                      // The card around this row says whose it is, why it is
                      // here and where it stands in the day, each once.
                      framed
                    />
                  </div>
                </Card>
              </OneRowWrite>
            </div>
          </li>
        ) : (
          <li key={identity(item)}>
            <QueuedCard
              item={item}
              onOpen={() => {
                pressed.current = true;
                onChoose(item);
              }}
            />
          </li>
        ),
      )}
    </ol>
  );
}

/** A card waiting behind the one in hand, with Done on its tick where offered. */
function QueuedCard({
  item,
  onOpen,
}: Readonly<{ item: WorklistItem; onOpen: () => void }>) {
  return <TaskCard item={item} onOpen={onOpen} rowDone={useRowDone(item)} />;
}

/** The tick on the card in hand, sharing the one write its row's verbs use. */
function LeadTick({ item }: Readonly<{ item: WorklistItem }>) {
  return <TaskTick item={item} rowDone={useRowDone(item)} />;
}
