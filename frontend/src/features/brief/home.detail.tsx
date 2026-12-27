// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useAssignableUserOptions } from "../../components/assigneepicker";
import { DealSay } from "../../components/dealsay";
import { LogActivityAction } from "../../components/logactivity.action";
import {
  WorkDetailDue,
  WorkDetailFacts,
  WorkDetailFold,
  WorkDetailVerbs,
} from "../../components/workdetail";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import { dealHref, dealWords, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { homeDealsKey } from "../../lib/homedeals";
import { useOpenTasks } from "../../lib/opentasks";
import { reviewCopy } from "../../lib/reviewcopy";
import { useViewerId } from "../../lib/session";
import { useWorkWords } from "../../lib/workrow";
import { conciseDealName } from "./daily.pipeline";
import { checkLabel, colleague } from "./home.check";
import {
  DealHead,
  DealPaneFacts,
  dealReasons,
  SourceLine,
  sourceOnFace,
} from "./home.dealparts";
import { notRightNote } from "./home.notright";
import { dealDue } from "./home.panedue";

function taskDraft(
  row: HomeDealRow,
  check: string | undefined,
  question: string | undefined,
) {
  const suggested =
    row.sentence.made_by === "model"
      ? (reviewCopy(row.sentence.text, undefined, row.company?.name) ?? "")
      : "";
  const who = check && colleague(row);
  if (who && check && question)
    return {
      subject: [check, conciseDealName(row.name)].join(" · "),
      body: question,
      assigneeId: who.id,
      taskType: "review" as const,
      ...(!row.due && { day: "" }),
    };
  const [headline, ...details] = suggested.split("\n");
  return suggested
    ? {
        subject: headline && headline.length <= 120 ? headline : row.name,
        body:
          headline && headline.length <= 120
            ? details.join("\n").trim()
            : suggested,
        aiAssisted: true,
        taskType: "review" as const,
        ...(!row.due && { day: "" }),
      }
    : undefined;
}

export function DealTasks({
  row,
  check = false,
  question,
  open,
}: Readonly<{
  row: HomeDealRow;
  check?: boolean;
  question?: string;
  open: (id: string) => void;
}>) {
  const id = row.id;
  const viewer = useViewerId();
  const t = useT();
  const client = useQueryClient();
  const canRead = useCan("activity", "read");
  const canAdd = useCanWrite("activity", "create");
  const recipient = check ? colleague(row) : undefined;
  const { options } = useAssignableUserOptions(!!recipient && canAdd);
  const tasks = useOpenTasks("deal", canRead ? id : null);
  // A cached answer waits for this mount's first read, so a task added
  // elsewhere never shows Add task. A later read keeps an open form mounted.
  if (!canRead || !tasks.isSuccess) return null;
  if (tasks.isFetching && !tasks.isFetchedAfterMount) return null;
  const canPlan =
    canAdd &&
    (check
      ? !!question &&
        recipient &&
        recipient.id !== viewer &&
        options.some((option) => option.value === recipient.id) &&
        !tasks.data.some(
          (task) => task.assignee_id === recipient.id && task.body === question,
        )
      : tasks.data.length === 0);
  return (
    <>
      {tasks.data.map((task) => {
        const label = `${t("deal360.openTask")} · ${task.subject}`;
        return (
          <Button
            key={task.id}
            className="home-task-open"
            title={label}
            onClick={() => open(task.id)}
          >
            <span>{label}</span>
          </Button>
        );
      })}
      {canPlan && check && (
        <small>{t("activity.audience.workspaceHint")}</small>
      )}
      {canPlan && (
        <LogActivityAction
          initialDraft={taskDraft(
            row,
            check ? checkLabel(row, t) : undefined,
            question,
          )}
          about={row.name}
          entityType="deal"
          entityId={id}
          askedKind="task"
          onLogged={() => {
            client.invalidateQueries({ queryKey: homeDealsKey });
            client.invalidateQueries({ queryKey: ["deal-status", id] });
            client.invalidateQueries({ queryKey: ["activities", "deal", id] });
          }}
        />
      )}
    </>
  );
}

/** A deal to read rather than to work on: one that waits, or a colleague's. */
export function HomeDealDetail({
  row,
  onOpenTask,
}: Readonly<{ row: HomeDealRow; onOpenTask?: (id: string) => void }>) {
  const t = useT();
  const words = useWorkWords();
  const due = dealDue(row, words);
  const refused = notRightNote(row, t);
  const onFace = sourceOnFace(row, t);
  const reasons = dealReasons(row, words, !onFace, false);
  return (
    <div className="work-detail">
      <DealHead deal={row} />
      <DealSay
        words={dealWords(row, t, words.locale)}
        label={due && <WorkDetailDue due={due} />}
        meta={onFace && <SourceLine deal={row} words={words} />}
      />
      {refused && <p className="home-held-note">{refused}</p>}
      <WorkDetailVerbs>
        <AppLink className="btn btn-primary" href={dealHref(row)}>
          {t("compose.why.openDeal")}
        </AppLink>
        {onOpenTask && readersOwn(row) && (
          <DealTasks key={row.id} row={row} open={onOpenTask} />
        )}
      </WorkDetailVerbs>
      <WorkDetailFacts>
        <DealPaneFacts deal={row} words={words} />
      </WorkDetailFacts>
      {reasons && <WorkDetailFold>{reasons}</WorkDetailFold>}
    </div>
  );
}
