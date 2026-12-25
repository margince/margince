// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useAssignableUserOptions } from "../../components/assigneepicker";
import { DealSay } from "../../components/dealsay";
import { LogActivityAction } from "../../components/logactivity.action";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { FactLine } from "../../design-system/factline";
import { Heading } from "../../design-system/heading";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import {
  colleagueNotes,
  dealHref,
  dealSentence,
  dealStateWord,
  dealWords,
  displayState,
  dueText,
  readersOwn,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { homeDealsKey } from "../../lib/homedeals";
import { useOpenTasks } from "../../lib/opentasks";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { conciseDealName } from "./daily.pipeline";
import { checkLabel, colleague } from "./home.check";
import { HomeForecast } from "./home.forecast";
import { notRightNote } from "./home.notright";

function taskDraft(
  row: HomeDealRow,
  check: string | undefined,
  question: string | undefined,
) {
  const suggested =
    row.sentence.made_by === "model" ? row.sentence.text.trim() : "";
  const who = check && colleague(row);
  if (who && check && question)
    return {
      subject: [check, conciseDealName(row.name)].join(" · "),
      body: question,
      assigneeId: who.id,
      taskType: "review" as const,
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

export function HomeDealDetail({
  row,
  onOpenTask,
}: Readonly<{ row: HomeDealRow; onOpenTask?: (id: string) => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(0);
  const words = { t, locale, zone, now };
  const facts = sourceFacts(row, words);
  const source = facts.length > 0 && <FactLine facts={facts} />;
  const due = dueText(row, words);
  const notes = colleagueNotes(row, words);
  const refused = notRightNote(row, t);
  const cited = row.source.ref
    ? subjectHref({ subject: row.source.ref })
    : undefined;
  return (
    <div className="home-detail">
      <div className="home-detail-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={displayState(row)}>
            {dealStateWord(row, t)}
          </span>
          {row.company?.name}
        </span>
      </div>
      <DealSay
        words={dealWords(row, t)}
        label={
          <Heading size="large" as="h2" tabIndex={-1}>
            {row.name}
          </Heading>
        }
      />
      <HomeForecast row={row} />
      {refused && <p className="home-held-note">{refused}</p>}
      <div className="home-verbs">
        <AppLink className="btn btn-primary" href={dealHref(row)}>
          {t("compose.why.openDeal")}
        </AppLink>
        {onOpenTask && readersOwn(row) && (
          <DealTasks key={row.id} row={row} open={onOpenTask} />
        )}
      </div>
      <dl className="home-detail-facts">
        {due && (
          <>
            <dt>{t("home.detail.next")}</dt>
            <dd>{due}</dd>
          </>
        )}
        {source && (
          <>
            <dt>{t("home.detail.source")}</dt>
            <dd>{cited ? <AppLink href={cited}>{source}</AppLink> : source}</dd>
          </>
        )}
        {notes.length > 0 && (
          <>
            <dt>{t("home.detail.colleagues")}</dt>
            {notes.map((note) => (
              <dd key={note.text}>{note.text}</dd>
            ))}
          </>
        )}
      </dl>
      <SentenceMadeBy row={row} />
    </div>
  );
}

/** Who wrote the row's sentence and when, as the last fact of a detail list. */
export function SentenceMadeBy({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (
    !row.sentence.text ||
    !dealSentence(row, t) ||
    (row.source.email_excerpt && row.sentence.made_by === "rule") ||
    (row.source.task_title &&
      !row.pause_ends_at &&
      row.sentence.made_by === "rule")
  )
    return null;
  return (
    <Disclosure className="home-evidence" summary={t("home.detail.madeBy")}>
      {row.mail_coverage_partial && (
        <p className="t-caption">{t("home.detail.mailScope")}</p>
      )}
      <p className="t-caption">
        {t(
          row.sentence.made_by === "model"
            ? "home.detail.madeByModel"
            : "home.detail.madeByRule",
          { when: formatDateTime(row.sentence.made_at, locale, zone) },
        )}
      </p>
    </Disclosure>
  );
}
