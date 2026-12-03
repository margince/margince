// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The deal's open tasks, asked about at the moment the deal closes.
//
// Closing a deal keeps its tasks open, because a task on a closed deal can
// still be real work. So the close asks, and completes them only when the
// reader picks Complete all, through the bulk change and its usual undo.

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../../api/schema";
import {
  type BulkBatch,
  type BulkChangeRequest,
  useBulkOutcome,
} from "../../../components/bulkchange";
import {
  BULK_MAX_ITEMS,
  executeBulkChange,
  previewBulkChange,
} from "../../../components/bulkchangeapi";
import { SkipReason } from "../../../components/bulkwords";
import { ChoiceList } from "../../../design-system/choicelist";
import { ErrorLine } from "../../../design-system/errorline";
import { useToast } from "../../../design-system/toast";
import { useTruncationTooltip } from "../../../design-system/tooltip";
import { taskDueZone } from "../../../format/calendarday";
import { formatNumber } from "../../../format/format";
import { formatDue } from "../../../format/format.dates";
import { useLocale, usePlural, useT } from "../../../i18n";
import { useCompanyZone } from "../../../lib/companyzone";
import { openTasksQuery, useOpenTasks } from "../../../lib/opentasks";
import { displayedSubject } from "../../../lib/systemdisplay";
import { useViewerZone } from "../../../lib/viewerzone";
import "./closetasks.css";

type Activity = components["schemas"]["Activity"];

export type CloseTasksAnswer = "complete" | "keep";

type BulkSkip = components["schemas"]["BulkSkip"];

// The listed tasks as bulk changes of at most the contract's bound each.
function completionRequests(tasks: readonly Activity[]): BulkChangeRequest[] {
  const requests: BulkChangeRequest[] = [];
  for (let at = 0; at < tasks.length; at += BULK_MAX_ITEMS) {
    requests.push({
      recordType: "worklist_item",
      verb: "complete",
      rows: tasks.slice(at, at + BULK_MAX_ITEMS).map((task) => ({
        id: task.id,
        version: task.version,
        label: displayedSubject(task) ?? task.id,
      })),
      openId: crypto.randomUUID(),
    });
  }
  return requests;
}

/**
 * Completes the tasks the dialog listed, in bulk changes of at most
 * BULK_MAX_ITEMS. Each preview mints the confirm token its execute needs above
 * ten records. One note reports them all; its Undo reverses every batch.
 *
 * The listed tasks are read again first. A win stamps every activity on the
 * deal, so the versions the dialog read are stale once the close lands. A
 * listed task no longer open is left out.
 */
function useCompleteDealTasks() {
  const t = useT();
  const toast = useToast();
  const report = useBulkOutcome();
  const client = useQueryClient();
  return async (dealId: string, tasks: readonly Activity[]) => {
    const batches: BulkBatch[] = [];
    let firstSkip: BulkSkip | undefined;
    let failed = false;
    try {
      const listed = new Set(tasks.map((task) => task.id));
      const current = await client.fetchQuery({
        ...openTasksQuery("deal", dealId),
        staleTime: 0,
      });
      const still = current.filter((task) => listed.has(task.id));
      for (const request of completionRequests(still)) {
        const preview = await previewBulkChange(request, t);
        firstSkip ??= preview.excluded[0];
        if (preview.count === 0) {
          continue;
        }
        const result = await executeBulkChange({
          request,
          confirmToken: preview.confirm_token,
          idempotencyKey: request.openId,
          t,
        });
        batches.push({ request, result });
      }
    } catch {
      failed = true;
    }
    // Batches that ran before a failure are reported too, so their Undo stays.
    if (batches.some((batch) => batch.result.changed > 0)) {
      await report(batches);
    } else if (!failed && tasks.length > 0) {
      toast.show(<NothingCompleted skip={firstSkip} />, { tone: "warning" });
    }
    if (failed) {
      // Said here because the dialog that asked is gone by now.
      toast.show(t("deals.closeTasks.failed"), { tone: "danger" });
    }
  };
}

// Why Complete all changed nothing, with the server's reason when it gave one.
function NothingCompleted({ skip }: Readonly<{ skip: BulkSkip | undefined }>) {
  const t = useT();
  return (
    <>
      {t("deals.closeTasks.noneCompleted")}
      {skip && (
        <>
          {" "}
          <SkipReason skip={skip} verb="complete" />
        </>
      )}
    </>
  );
}

/**
 * The question as the confirm dialog holds it: the tasks listed, the reader's
 * answer, and the tasks that answer completes once the close lands.
 *
 * Confirm waits while any page of the read is pending, so a fast press cannot
 * skip the question. A failed read does not block the close; it keeps every
 * task open and says so.
 */
export function useCloseTasks(dealId: string | null) {
  const t = useT();
  const [answer, setAnswer] = useState<CloseTasksAnswer | "">("");
  const read = useOpenTasks("deal", dealId);
  const listed = read.data ?? [];
  const complete = useCompleteDealTasks();
  return {
    listed,
    answer,
    setAnswer,
    readError: read.error,
    /** Why Confirm waits: the read is still out, or listed tasks lack an answer. */
    refusal: closeRefusal(dealId !== null && read.isPending, listed, answer, t),
    /** What Complete all completes: the tasks the reader saw, not a fresh read. */
    chosen: answer === "complete" ? listed : [],
    complete,
    reset: () => setAnswer(""),
  };
}

function closeRefusal(
  reading: boolean,
  listed: readonly Activity[],
  answer: CloseTasksAnswer | "",
  t: ReturnType<typeof useT>,
): string | undefined {
  if (reading) {
    return t("deals.closeTasks.loading");
  }
  return listed.length > 0 && answer === ""
    ? t("deals.closeTasks.choose")
    : undefined;
}

/** The question itself: the deal's open tasks, and Complete all or Keep. */
export function CloseTasksQuestion({
  state,
}: Readonly<{ state: ReturnType<typeof useCloseTasks> }>) {
  const { listed: tasks, answer, setAnswer: onAnswer, readError } = state;
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (readError) {
    return (
      <>
        <ErrorLine error={readError} />
        <p className="t-caption">{t("deals.closeTasks.readFailed")}</p>
      </>
    );
  }
  if (tasks.length === 0) {
    return null;
  }
  const count = { count: formatNumber(tasks.length, locale) };
  return (
    <ChoiceList<CloseTasksAnswer>
      legend={plural("deals.closeTasks.legend", tasks.length, count)}
      detail={<CloseTasksPreview tasks={tasks} />}
      value={answer}
      onChange={onAnswer}
      choices={[
        {
          value: "complete",
          label: t("deals.closeTasks.complete"),
          description: t("deals.closeTasks.completeHint"),
        },
        {
          value: "keep",
          label: t("deals.closeTasks.keep"),
          description: t("deals.closeTasks.keepHint"),
        },
      ]}
    />
  );
}

// Past this many, the rest are counted rather than listed.
const PREVIEW_ROWS = 5;

// Each open task with its due day, so the reader knows what Complete all ends.
function CloseTasksPreview({
  tasks,
}: Readonly<{ tasks: readonly Activity[] }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const companyZone = useCompanyZone();
  const hidden = tasks.length - PREVIEW_ROWS;
  return (
    <div className="closetasks-preview">
      {/* Unnamed: a name on the list would replace the task rows in the
          description every answer reads out. */}
      <ul>
        {tasks.slice(0, PREVIEW_ROWS).map((task) => (
          <CloseTaskRow
            key={task.id}
            task={task}
            zone={taskDueZone(task.due_has_time, readerZone, companyZone)}
          />
        ))}
      </ul>
      {hidden > 0 && (
        <p className="t-caption">
          {plural("deals.closeTasks.more", hidden, {
            count: formatNumber(hidden, locale),
          })}
        </p>
      )}
    </div>
  );
}

// One task: its subject on one line, the full text in a tip when clipped.
function CloseTaskRow({
  task,
  zone,
}: Readonly<{ task: Activity; zone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const subject = displayedSubject(task) ?? t("deals.closeTasks.untitled");
  const { ref, trigger, tip } = useTruncationTooltip<HTMLSpanElement>(subject);
  return (
    <li>
      <span className="closetasks-subject" ref={ref} {...trigger}>
        {subject}
        {tip}
      </span>
      <span className="t-caption">
        {task.due_at
          ? t("co.next.due", {
              when: formatDue(
                task.due_at,
                task.due_has_time,
                locale,
                zone,
                task.due_intent,
              ),
            })
          : t("co.next.undated")}
      </span>
    </li>
  );
}
