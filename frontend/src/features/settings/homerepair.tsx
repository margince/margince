// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { Button, Modal } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { FilterPills } from "../../design-system/filterpills";
import { Heading } from "../../design-system/heading";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useActivity } from "../../lib/activityread";
import { useApproval } from "../../lib/approvalread";
import { useCanWrite } from "../../lib/capability";
import { unwrap } from "../../lib/problem";
import { useReviewActions } from "../../lib/reviewactions";
import { useViewerZone } from "../../lib/viewerzone";
import { DealSinceField, RepairDeal } from "./homerepair.deal";

type Review = components["schemas"]["HomeRepairReview"];
type Task = components["schemas"]["HomeRepairTask"];
type RepairSource = NonNullable<Task["source"]>;
const actionLabels: Record<Task["action"], MessageKey> = {
  reclassify_message: "homeRepair.reclassify",
  supersede_suggestion: "homeRepair.supersede",
  withdraw_proposal: "homeRepair.withdraw",
  archive_automatic_reminder: "homeRepair.archive",
  normalize_automatic_task: "homeRepair.normalize",
  human_review: "homeRepair.keepReview",
  leave_current: "homeRepair.keepCurrent",
  revalidate_settlement: "homeRepair.revalidate",
  apply_deal_corrections: "homeRepair.correctDeal",
};
export const HOME_REPAIR_REASON_LABELS: Record<string, MessageKey> = {
  deal_corrections_ready: "homeRepair.reason.dealCorrectionsReady",
  deal_verdict_current: "homeRepair.reason.dealCurrent",
  deal_switched_off: "homeRepair.reason.dealSwitchedOff",
  deal_no_evidence: "homeRepair.reason.dealNoEvidence",
  deal_money_or_stage_left_to_owner: "homeRepair.reason.dealOwnerOnly",
  classification_not_attempted: "homeRepair.reason.classificationNotAttempted",
  classification_declined: "homeRepair.reason.classificationDeclined",
  classification_uncertain: "homeRepair.reason.classificationUncertain",
  human_changed_or_provenance_missing:
    "homeRepair.reason.classificationAdopted",
  classification_context_withheld: "homeRepair.reason.classificationWithheld",
  classification_evidence_incomplete:
    "homeRepair.reason.classificationIncomplete",
  classification_current: "homeRepair.reason.classificationCurrent",
  classification_changed: "homeRepair.reason.classificationChanged",
  company_has_deal: "homeRepair.reason.dealExists",
  suggestion_source_changed: "homeRepair.reason.dealSource",
  buyer_no_longer_verified: "homeRepair.reason.buyer",
  human_adoption_not_excluded: "homeRepair.reason.adopted",
  source_rule_not_verified: "homeRepair.reason.unverified",
  source_or_task_unavailable: "homeRepair.reason.unavailable",
  task_changed_since_listed: "homeRepair.reason.taskChanged",
  source_no_longer_current: "homeRepair.reason.noLongerCurrent",
  legacy_source_reference: "homeRepair.reason.restoreSource",
  generated_notification_date: "homeRepair.reason.generatedDate",
  legacy_source_and_generated_date: "homeRepair.reason.restoreSourceAndDate",
  source_unavailable: "homeRepair.reason.unavailable",
  historical_without_current_deadline: "homeRepair.reason.historical",
  historical_proposed: "homeRepair.reason.lateProposed",
  before_mailbox_history_baseline: "homeRepair.reason.baseline",
  meeting_cancelled: "homeRepair.reason.cancelled",
  request_past_waiting_horizon: "homeRepair.reason.requestAge",
  continuing_engagement: "homeRepair.reason.engagement",
  ending_is_not_account_wide: "homeRepair.reason.workstream",
  lifecycle_evidence_changed: "homeRepair.reason.evidenceChanged",
  duplicate_pending_proposal: "homeRepair.reason.duplicate",
  later_context_not_read: "homeRepair.reason.contextUnread",
  source_text_incomplete: "homeRepair.reason.sourceIncomplete",
  source_text_unassessed: "homeRepair.reason.sourceUnassessed",
  later_context_not_assessed: "homeRepair.reason.contextUnassessed",
  source_time_unknown: "homeRepair.reason.timeUnknown",
  source_time_contradicted: "homeRepair.reason.timeContradicted",
  meeting_not_yet_held: "homeRepair.reason.meetingPending",
  current_work: "homeRepair.reason.current",
  settlement_revalidate: "homeRepair.reason.settlementRevalidate",
  settlement_provenance_unknown: "homeRepair.reason.settlementProvenance",
  settlement_human_work: "homeRepair.reason.settlementHuman",
  settlement_past_horizon: "homeRepair.reason.settlementPastHorizon",
  settlement_no_usable_answers: "homeRepair.reason.settlementNoAnswers",
  settlement_revalidation_pending: "homeRepair.reason.settlementPending",
  settlement_unavailable: "homeRepair.reason.settlementUnavailable",
  settlement_changed_since_listed: "homeRepair.reason.settlementChanged",
};

function RepairTask({ task }: Readonly<{ task: Task }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const activity = useActivity(task.id);
  const actions = useReviewActions();
  const [open, setOpen] = useState(false);
  return (
    <>
      <RepairItemRow
        task={task}
        label={activity.data?.subject || t("homeRepair.unnamed")}
        disabled={!activity.data || !actions}
        onInspect={() => setOpen(true)}
      />
      {open && actions && (
        <actions.OpenActivityDrawer
          activityId={task.id}
          zone={readerZone}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function RepairItemRow({
  task,
  label,
  disabled,
  onInspect,
}: Readonly<{
  task: Task;
  label: string;
  disabled: boolean;
  onInspect: () => void;
}>) {
  const t = useT();
  return (
    <SettingRow
      label={label}
      description={
        task.before_verdict &&
        task.after_verdict &&
        task.before_verdict !== task.after_verdict
          ? t("homeRepair.classificationChange", {
              before: t(verdictLabel(task.before_verdict)),
              after: t(verdictLabel(task.after_verdict)),
            })
          : t(
              HOME_REPAIR_REASON_LABELS[task.reason] ??
                "homeRepair.reason.unverified",
            )
      }
      control={
        <Button variant="ghost" disabled={disabled} onClick={onInspect}>
          {t("homeRepair.inspect")}
        </Button>
      }
      value={t(actionLabels[task.action] ?? "homeRepair.keepReview")}
    />
  );
}

function RepairApproval({ task }: Readonly<{ task: Task }>) {
  const t = useT();
  const actions = useReviewActions();
  const [open, setOpen] = useState(false);
  const detail = useApproval(task.id);
  return (
    <>
      <RepairItemRow
        task={task}
        label={detail.data?.summary || t("homeRepair.unnamed")}
        disabled={!detail.data || !actions}
        onInspect={() => setOpen(true)}
      />
      {actions && (
        <actions.ApprovalDetailModal
          approvalId={task.id}
          open={open}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function RepairSuggestion({ task }: Readonly<{ task: Task }>) {
  const t = useT();
  const heading = useId();
  const [open, setOpen] = useState(false);
  const actions = useReviewActions();
  if (!actions)
    return (
      <RepairItemRow
        task={task}
        label={t("homeRepair.unnamed")}
        disabled
        onInspect={() => setOpen(true)}
      />
    );
  return (
    <actions.DealSuggestionReader id={task.id}>
      {({ suggestion, label, error }) => (
        <>
          <RepairItemRow
            task={task}
            label={label || t("homeRepair.unnamed")}
            disabled={!suggestion}
            onInspect={() => setOpen(true)}
          />
          <ErrorLine error={error} />
          {open && suggestion && (
            <Modal
              open
              onClose={() => setOpen(false)}
              labelledBy={heading}
              intent="form"
            >
              <Heading size="large" id={heading} className="modal-title">
                {label}
              </Heading>
              <actions.DealSuggestionCard suggestion={suggestion} />
            </Modal>
          )}
        </>
      )}
    </actions.DealSuggestionReader>
  );
}

export function HomeRepairControls({
  version,
  canActivate,
}: Readonly<{ version: number; canActivate: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const client = useQueryClient();
  const plural = usePlural();
  const mayRetireSuggestions = useCanWrite("deal", "create");
  const mayReclassify = useCanWrite("activity", "update");
  const mayArchiveTasks = useCanWrite("activity", "delete");
  const [source, setSource] = useState<RepairSource>("task");
  const [since, setSince] = useState("");
  const preview = useMutation({
    mutationFn: async ({
      after,
      source,
    }: {
      after?: string;
      source: RepairSource;
    }) =>
      unwrap(
        await api.POST("/admin/home-repair/preview", {
          body: {
            limit: 25,
            after,
            source,
            // A deal review reads only mail from the chosen day on.
            ...(source === "deal" && { occurred_from: `${since}T00:00:00Z` }),
          },
        }),
      ),
  });
  const activate = useMutation({
    mutationFn: async (review: Review) =>
      unwrap(
        await api.POST("/admin/home-repair/activate", {
          body: {
            version,
            review,
            reviewed_actions: review.requires_action_review
              ? review.tasks
                  .filter((task) => Object.hasOwn(actionLabels, task.action))
                  .map((task) => task.action)
              : undefined,
          },
        }),
      ),
    onSuccess: async () => {
      preview.reset();
      await client.invalidateQueries({ queryKey: ["admin", "data-tasks"] });
    },
  });
  const review =
    preview.variables?.source === source ? preview.data : undefined;
  const sourcePermission = {
    task: mayApplyTaskCorrections(review, mayArchiveTasks, mayReclassify),
    approval: true,
    suggestion: mayRetireSuggestions,
    verdict: mayReclassify,
    reply: mayReclassify,
    label: mayReclassify,
    settlement: mayReclassify,
    deal: mayReclassify,
  }[source];
  const changeCount = review
    ? [
        review.counts.archive,
        review.counts.withdraw,
        review.counts.supersede,
        review.counts.reclassify,
        review.counts.revalidate,
        review.counts.normalize,
        review.counts.correct,
      ].reduce<number>((total, count) => total + (count ?? 0), 0)
    : 0;
  return (
    <>
      <p>{t("homeRepair.explain")}</p>
      <FilterPills
        value={source}
        pills={[
          { value: "task", label: t("homeRepair.tasks") },
          { value: "approval", label: t("homeRepair.proposals") },
          { value: "suggestion", label: t("homeRepair.suggestions") },
          { value: "verdict", label: t("homeRepair.classifications") },
          { value: "settlement", label: t("homeRepair.settlements") },
          { value: "deal", label: t("homeRepair.deals") },
        ]}
        label={t("homeRepair.kind")}
        onChange={(next) => {
          setSource(next);
          preview.reset();
          activate.reset();
        }}
      />
      {source === "deal" && (
        <DealSinceField value={since} onChange={setSince} />
      )}
      {version < 1 && <p>{t("dataTasks.blocked.waiting_for_worker")}</p>}
      <ActionRow>
        <Button
          variant="ghost"
          pending={preview.isPending}
          disabled={activate.isPending || (source === "deal" && !since)}
          onClick={() => {
            activate.reset();
            preview.mutate({ source });
          }}
        >
          {t("homeRepair.preview")}
        </Button>
        {review && review.tasks.length === 25 && (
          <Button
            variant="ghost"
            disabled={preview.isPending || activate.isPending}
            onClick={() => {
              activate.reset();
              preview.mutate({ source, after: review.tasks.at(-1)?.id });
            }}
          >
            {t("homeRepair.next")}
          </Button>
        )}
      </ActionRow>
      <ErrorLine error={preview.error || activate.error} />
      {review && (
        <>
          <p>
            {t("homeRepair.summary", {
              reclassify: formatNumber(review.counts.reclassify ?? 0, locale),
              archive: formatNumber(review.counts.archive, locale),
              withdraw: formatNumber(review.counts.withdraw, locale),
              supersede: formatNumber(review.counts.supersede ?? 0, locale),
              review: formatNumber(review.counts.review, locale),
              keep: formatNumber(review.counts.keep, locale),
            })}
          </p>
          <RepairCountLine
            count={review.counts.revalidate}
            label="homeRepair.revalidateSummary"
          />
          <RepairCountLine
            count={review.counts.normalize}
            label="homeRepair.normalizeSummary"
          />
          {review.configuration && (
            <p>{t("homeRepair.configuration", review.configuration)}</p>
          )}
          <SettingList>
            {review.tasks.map((task) =>
              task.source === "suggestion" ? (
                <RepairSuggestion key={task.id} task={task} />
              ) : task.source === "approval" ? (
                <RepairApproval key={task.id} task={task} />
              ) : task.source === "deal" ? (
                <RepairDeal
                  key={task.id}
                  task={task}
                  reason={t(
                    HOME_REPAIR_REASON_LABELS[task.reason] ??
                      "homeRepair.reason.unverified",
                  )}
                  action={t(
                    actionLabels[task.action] ?? "homeRepair.keepReview",
                  )}
                />
              ) : (
                <RepairTask key={task.id} task={task} />
              ),
            )}
          </SettingList>
          {canActivate && !sourcePermission && (
            <p>
              {t(permissionLabel(source, (review.counts.normalize ?? 0) > 0))}
            </p>
          )}
          {canActivate && sourcePermission && changeCount > 0 && (
            <ActionRow>
              <Button
                pending={activate.isPending}
                disabled={preview.isPending || version < 1}
                onClick={() => activate.mutate(review)}
              >
                {plural("homeRepair.apply", changeCount, {
                  count: formatNumber(changeCount, locale),
                })}
              </Button>
            </ActionRow>
          )}
        </>
      )}
      {activate.isSuccess && (
        <span className="sr-only" role="status">
          {t("homeRepair.started")}
        </span>
      )}
    </>
  );
}

// How many older answered requests the run asks to judge again; nothing when none.
function RepairCountLine({
  count,
  label,
}: Readonly<{
  count?: number;
  label: "homeRepair.revalidateSummary" | "homeRepair.normalizeSummary";
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (!count) {
    return null;
  }
  return (
    <p>
      {plural(label, count, {
        count: formatNumber(count, locale),
      })}
    </p>
  );
}

function verdictLabel(verdict: string) {
  if (verdict === "asks_us") return "homeRepair.asks";
  if (verdict === "informs_us") return "homeRepair.informs";
  return "homeRepair.reason.unverified";
}

function permissionLabel(source: string, normalizing = false): MessageKey {
  if (source === "task" && normalizing)
    return "homeRepair.taskCorrectionPermission";
  if (
    source === "verdict" ||
    source === "reply" ||
    source === "label" ||
    source === "settlement" ||
    source === "deal"
  )
    return "homeRepair.classificationPermission";
  if (source === "task") return "homeRepair.taskPermission";
  return "homeRepair.suggestionPermission";
}

function mayApplyTaskCorrections(
  review: Review | undefined,
  mayArchive: boolean,
  mayNormalize: boolean,
): boolean {
  if (!review) return true;
  return (
    (!review.counts.archive || mayArchive) &&
    (!review.counts.normalize || mayNormalize)
  );
}
