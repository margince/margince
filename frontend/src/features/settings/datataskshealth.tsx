// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { Badge, Button, EmptyState } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { type Fact, FactList } from "../../design-system/factlist";
import { PanelBody, PanelGroupHead } from "../../design-system/panel";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { formatDateTime, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT, type Words } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCan, useCanWrite } from "../../lib/capability";
import { useHealthScope, useHealthVisible } from "../../lib/healthscope";
import { valueFor } from "../../lib/labelfor";
import { problemCodeOf, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { HealthCard } from "./healthcard";
import { HomeRepairControls } from "./homerepair";

type Progress = components["schemas"]["DataTaskProgress"];
type Control = components["schemas"]["DataTaskControl"];
type ActionNeeded = components["schemas"]["DataTaskActionNeeded"];
const queryKey = ["admin", "data-tasks"];
const statusLabels: Record<Progress["status"], MessageKey> = {
  pending: "dataTasks.status.pending",
  running: "dataTasks.status.running",
  paused: "dataTasks.status.paused",
  done: "dataTasks.status.done",
  failed: "dataTasks.status.failed",
};
const blockLabels: Record<
  NonNullable<Progress["blocked_reason"]>,
  MessageKey
> = {
  review_required: "dataTasks.blocked.review_required",
  waiting_for_worker: "dataTasks.blocked.waiting_for_worker",
  newer_release_required: "dataTasks.blocked.newer_release_required",
  paused: "dataTasks.blocked.paused",
  failed: "dataTasks.blocked.failed",
  retry_wait: "dataTasks.blocked.retry_wait",
  earlier_step: "dataTasks.blocked.earlier_step",
  missing_prerequisite: "dataTasks.blocked.missing_prerequisite",
};

function validAction(action: ActionNeeded | undefined): boolean {
  return (
    action === undefined ||
    (typeof action === "object" &&
      action !== null &&
      [action.reason, action.sentence, action.remedy].every(
        (value) => typeof value === "string",
      ) &&
      Number.isSafeInteger(action.count) &&
      action.count >= 0 &&
      Array.isArray(action.records) &&
      action.records.every(
        (record) =>
          typeof record?.type === "string" && typeof record.id === "string",
      ))
  );
}

// A done step with action needed still asks for someone, so it reads as open work.
function settled(row: Progress) {
  return row.status === "done" && row.action_needed === undefined;
}

function validProgress(row: Progress): boolean {
  return (
    row !== null &&
    typeof row === "object" &&
    typeof row.task_id === "string" &&
    typeof row.title === "string" &&
    typeof row.step === "string" &&
    typeof row.status === "string" &&
    [row.version, row.scanned, row.changed, row.batches, row.batch_limit].every(
      (value) => Number.isSafeInteger(value) && value >= 0,
    ) &&
    [
      row.run_id,
      row.first_release,
      row.blocked_by,
      row.error_sentence,
      row.error_remedy,
    ].every((value) => value === undefined || typeof value === "string") &&
    [row.estimated_at, row.next_attempt_at, row.last_progress_at].every(
      (value) =>
        value === undefined ||
        (typeof value === "string" && Number.isFinite(Date.parse(value))),
    ) &&
    (row.blocked_reason === undefined ||
      typeof row.blocked_reason === "string") &&
    typeof row.estimate_capped === "boolean" &&
    (!row.estimate_capped || row.estimate !== undefined) &&
    (row.estimate === undefined ||
      (Number.isSafeInteger(row.estimate) && row.estimate >= 0)) &&
    Array.isArray(row.missing_prerequisites) &&
    row.missing_prerequisites.every((value) => typeof value === "string") &&
    validAction(row.action_needed)
  );
}

function useDataTasks() {
  const canSee = useCan("data_task", "read");
  const scope = useHealthScope();
  const visible = useHealthVisible();
  const query = useQuery({
    queryKey: [...queryKey, scope],
    enabled: canSee && visible && scope !== undefined,
    queryFn: async ({ signal }) => {
      const result = unwrap(await api.GET("/admin/data-tasks", { signal }));
      if (!Array.isArray(result?.data) || !result.data.every(validProgress)) {
        throw new Error("Invalid data task report");
      }
      return result.data;
    },
    refetchInterval: ({ state }) =>
      state.data?.some((row) => row.status === "running") ? 2_500 : 60_000,
  });
  return { canSee, query };
}

function taskFacts(
  row: Progress,
  { t, plural, locale }: Words,
  zone: string,
): Fact[] {
  const number = (value: number) => formatNumber(value, locale);
  const date = (value: string) => formatDateTime(value, locale, zone);
  const estimate =
    row.estimate === undefined
      ? t("dataTasks.unknown")
      : row.estimate_capped
        ? plural("dataTasks.atLeast", row.estimate, {
            count: number(row.estimate),
          })
        : number(row.estimate);
  const facts: Fact[] = [
    {
      key: "scanned",
      term: t("dataTasks.scanned"),
      value: number(row.scanned),
    },
    {
      key: "changed",
      term: t("dataTasks.changed"),
      value: number(row.changed),
    },
    {
      key: "estimate",
      term: t("dataTasks.estimate"),
      value: estimate,
      note: row.estimated_at ? date(row.estimated_at) : undefined,
    },
    {
      key: "batch",
      term: t("dataTasks.batchLimit"),
      value: number(row.batch_limit),
    },
    {
      key: "batches",
      term: t("dataTasks.batches"),
      value: number(row.batches),
    },
    {
      key: "progress",
      term: t("dataTasks.lastProgress"),
      value: row.last_progress_at
        ? date(row.last_progress_at)
        : t("dataTasks.notStarted"),
    },
  ];
  if (row.next_attempt_at)
    facts.push({
      key: "retry",
      term: t("dataTasks.nextAttempt"),
      value: date(row.next_attempt_at),
    });
  if (row.review_kind === "home_attention")
    facts.push({
      key: "preserved",
      term: t("homeRepair.preserved"),
      value: number(row.scanned - row.changed),
      note: t("homeRepair.preservedNote"),
    });
  if (row.first_release)
    facts.push({
      key: "release",
      term: t("dataTasks.release"),
      value: row.first_release,
    });
  if (row.run_id)
    facts.push({ key: "run", term: t("dataTasks.run"), value: row.run_id });
  return facts;
}

function taskActions(row: Progress, canChange: boolean): Control["action"][] {
  const actions: Control["action"][] = [];
  const knownState =
    Object.hasOwn(statusLabels, row.status) &&
    (row.blocked_reason === undefined ||
      Object.hasOwn(blockLabels, row.blocked_reason));
  if (
    canChange &&
    row.version > 0 &&
    row.action_needed &&
    row.status === "done"
  )
    return ["retry"];
  if (
    canChange &&
    row.version > 0 &&
    row.status !== "done" &&
    knownState &&
    row.blocked_reason !== "newer_release_required" &&
    row.blocked_reason !== "review_required"
  ) {
    if (row.status === "pending" || row.status === "running")
      actions.push("pause");
    if (row.status === "paused") actions.push("resume");
    if (row.status === "failed") actions.push("retry");
    if (row.missing_prerequisites.length === 0) actions.push("estimate");
  }
  return actions;
}

function taskTone(row: Progress) {
  if (row.status === "failed") return "danger";
  if (row.action_needed) return "warning";
  if (row.status === "done") return "success";
  if (
    row.blocked_reason &&
    row.blocked_reason !== "retry_wait" &&
    row.blocked_reason !== "waiting_for_worker" &&
    row.blocked_reason !== "earlier_step"
  )
    return "warning";
  return "default";
}

function LeftForSomeone({ action }: Readonly<{ action: ActionNeeded }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      <p>
        {action.sentence} {action.remedy}
      </p>
      <p>
        {plural("dataTasks.actionRecords", action.count, {
          count: formatNumber(action.count, locale),
        })}
      </p>
    </>
  );
}

function TaskRow({ row }: Readonly<{ row: Progress }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const canChange = useCanWrite("data_task", "update");
  const client = useQueryClient();
  const mutation = useMutation({
    mutationFn: async (body: Control) =>
      unwrap(await api.POST("/admin/data-tasks/control", { body })),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: ["system-health"] });
      return client.invalidateQueries({ queryKey });
    },
  });
  const actions = taskActions(row, canChange);
  return (
    <SettingRow
      label={
        <>
          {t("dataTasks.step", { step: row.step })}{" "}
          <Badge tone={taskTone(row)}>
            {t(
              row.action_needed && row.status === "done"
                ? "dataTasks.status.doneWithAction"
                : valueFor(statusLabels, row.status, "dataTasks.unknownState"),
            )}
          </Badge>
        </>
      }
      description={
        <>
          {row.blocked_reason && (
            <p>
              {t(
                valueFor(
                  blockLabels,
                  row.blocked_reason,
                  "dataTasks.unknownState",
                ),
              )}
            </p>
          )}
          {row.blocked_by && (
            <p>{t("dataTasks.blockedBy", { name: row.blocked_by })}</p>
          )}
          {row.missing_prerequisites.length > 0 && (
            <p>
              {t("dataTasks.prerequisites", {
                names: row.missing_prerequisites.join(", "),
              })}
            </p>
          )}
          {row.action_needed && <LeftForSomeone action={row.action_needed} />}
          {row.error_sentence && (
            <ErrorLine standing>
              {row.error_sentence} {row.error_remedy}
            </ErrorLine>
          )}
        </>
      }
      layout="stack"
      control={
        <>
          <FactList facts={taskFacts(row, { t, plural, locale }, readerZone)} />
          {row.review_kind === "home_attention" && (
            <HomeRepairControls
              version={row.version}
              canActivate={
                canChange &&
                (row.blocked_reason === "review_required" ||
                  row.status === "done" ||
                  row.status === "paused" ||
                  row.status === "failed")
              }
            />
          )}
          {actions.length > 0 && (
            <ActionRow>
              {actions.map((action) => (
                <Button
                  key={action === "estimate" ? "estimate" : "state"}
                  variant="ghost"
                  pending={
                    mutation.isPending && mutation.variables?.action === action
                  }
                  disabled={mutation.isPending}
                  onClick={() =>
                    mutation.mutate({
                      task_id: row.task_id,
                      step: row.step,
                      version: row.version,
                      action,
                    })
                  }
                >
                  {t(`dataTasks.action.${action}`)}
                </Button>
              ))}
            </ActionRow>
          )}
          <ErrorLine
            error={
              problemCodeOf(mutation.error) === "conflict" &&
              mutation.variables?.version !== row.version
                ? null
                : mutation.error
            }
          />
        </>
      }
    />
  );
}

function TaskGroups({
  rows,
  onFocusTask,
}: Readonly<{ rows: Progress[]; onFocusTask?: (task: string) => void }>) {
  return Array.from(new Set(rows.map((row) => row.task_id))).map((task) => {
    const steps = rows.filter((row) => row.task_id === task);
    return (
      <div key={task} onFocusCapture={() => onFocusTask?.(task)}>
        <PanelGroupHead title={steps[0]?.title ?? task} level="h3" />
        <PanelBody>
          <SettingList>
            {steps.map((row) => (
              <TaskRow key={`${row.task_id}/${row.step}`} row={row} />
            ))}
          </SettingList>
        </PanelBody>
      </div>
    );
  });
}

export function DataTasksHealthCard() {
  const t = useT();
  const { canSee, query } = useDataTasks();
  return (
    <HealthCard
      title={t("dataTasks.title")}
      sub={t("dataTasks.sub")}
      withheld={t("dataTasks.withheld")}
      canSee={canSee}
      query={query}
    >
      {(rows) => <TaskSections rows={rows} />}
    </HealthCard>
  );
}

// Go owns whether work needs intervention; this display mirror only separates
// manual work nobody has started from required progress. The worker stores a
// task at version 1 when it registers it, and an approval always raises that.
function optional(row: Progress) {
  return (
    row.version <= 1 &&
    row.status !== "done" &&
    row.blocked_reason === "review_required"
  );
}

function taskStepKey(row: Progress) {
  return JSON.stringify([row.task_id, row.step]);
}

function TaskSections({ rows }: Readonly<{ rows: Progress[] }>) {
  const t = useT();
  const [kept, setKept] = useState(
    () =>
      new Set(
        rows.filter((row) => !settled(row) && !optional(row)).map(taskStepKey),
      ),
  );
  const keep = (task: string) =>
    setKept(
      (previous) =>
        new Set([
          ...previous,
          ...rows
            .filter((row) => row.task_id === task && !settled(row))
            .map(taskStepKey),
        ]),
    );

  const active = rows.filter(
    (row) => (!settled(row) || kept.has(taskStepKey(row))) && !optional(row),
  );
  const finished = rows.filter(
    (row) => settled(row) && !kept.has(taskStepKey(row)),
  );
  const manual = rows.filter(optional);
  return rows.length === 0 ? (
    <PanelBody>
      <EmptyState>{t("dataTasks.empty")}</EmptyState>
    </PanelBody>
  ) : (
    <>
      {active.length ? (
        <TaskGroups rows={active} onFocusTask={keep} />
      ) : (
        <PanelBody>
          <p>{t("health.noPendingUpdates")}</p>
        </PanelBody>
      )}
      {manual.length > 0 && (
        <PanelBody>
          <Disclosure summary={t("health.optionalMaintenance")}>
            <TaskGroups rows={manual} />
          </Disclosure>
        </PanelBody>
      )}
      {finished.length > 0 && (
        <PanelBody>
          <Disclosure summary={t("health.completedUpdates")}>
            <TaskGroups rows={finished} />
          </Disclosure>
        </PanelBody>
      )}
    </>
  );
}
