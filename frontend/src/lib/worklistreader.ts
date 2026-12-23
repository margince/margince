// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { summaryFieldsLine } from "../design-system/approvalsummary";
import { listFormat } from "../format/formatters";
import { type Locale, type Translator, translatePlural } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { summaryWords } from "./approvalpreviewfields";
import {
  actorAttribution,
  HUMAN_ACTOR_PREFIX,
  isAuditActorType,
} from "./auditactor";
import { runReasonWords } from "./automationrun";
import {
  domainQuestionHeading,
  domainQuestionReason,
  suggestionBasis,
} from "./domainquestioncopy";
import { valueFor } from "./labelfor";
import { bodyByModel } from "./systemdisplay";
import type { Viewer } from "./worklistcopy";
import type { WorklistItem } from "./worklisttypes";

// Why an approved change did not take effect, by the code the server sends
// beside its English sentence. worklistreader.test.ts reads the codes from Go.
export const EFFECT_FAILURE_WORDS: Readonly<Record<string, MessageKey>> = {
  approval_lapsed: "worklist.effectFailure.approval_lapsed",
  effect_not_run: "worklist.effectFailure.effect_not_run",
  effect_unconfirmed: "worklist.effectFailure.effect_unconfirmed",
  follow_up_failed: "worklist.effectFailure.follow_up_failed",
  window_not_widened: "worklist.effectFailure.window_not_widened",
};

/**
 * A row's supporting line where the server sent a code for it, in the reader's
 * language, since `detail` is English. An unknown code keeps `detail`.
 */
export function codedDetail(
  item: WorklistItem,
  t: Translator,
): string | undefined {
  if (item.source === "automation_run" && item.run_reason_code) {
    return runReasonWords(item.run_reason_code, t);
  }
  if (item.source === "domain_question") {
    return domainQuestionDetail(item, t) ?? item.detail;
  }
  const failure =
    item.source === "failed_approval" && item.effect_failure_code
      ? valueFor(EFFECT_FAILURE_WORDS, item.effect_failure_code, undefined)
      : undefined;
  return failure ? t(failure) : item.detail;
}

// A company question asks about the sender, says why Margince asks, and names
// the evidence behind a suggested company. Undefined for a reason code this
// client does not know, which keeps the server's sentence.
function domainQuestionDetail(
  item: WorklistItem,
  t: Translator,
): string | undefined {
  const context = item.domain_context;
  const reason = domainQuestionReason(t, item.domain_reason_code, context);
  if (!reason) return undefined;
  const suggestion = context?.suggested_company;
  return [
    domainQuestionHeading(t, item.id, context),
    reason,
    item.domain_note,
    suggestion &&
      t("worklist.domainQuestion.suggested", { name: suggestion.name }),
    suggestion && suggestionBasis(t, suggestion),
  ]
    .filter(Boolean)
    .join(" ");
}

/** Whether a model wrote the words `noticeDetail` shows: a lead's reply row carries the review's reason. */
export function detailByModel(item: WorklistItem): boolean {
  return item.source === "lead_response" || bodyByModel(item);
}

export function noticeDetail(
  item: WorklistItem,
  viewer: Viewer | undefined,
  t: Translator,
): string | undefined {
  if (
    item.source === "automation_run" ||
    item.source === "failed_approval" ||
    item.source === "domain_question"
  ) {
    return codedDetail(item, t);
  }
  if (item.summary_parts) {
    return (
      summaryFieldsLine(item.summary_parts, summaryWords(t)) ?? item.detail
    );
  }
  if (item.source !== "notice") return item.detail;
  const origin = item.notice_origin;
  if (!origin)
    return [
      item.detail,
      item.kind === "automation" ? t("home.change.unknown") : undefined,
    ]
      .filter(Boolean)
      .join(" ");
  const actor = noticeActor(origin, viewer, t);
  const change = origin.stage_change;
  const detail = change
    ? `${change.from_name || t("home.change.stageUnknown")} → ${change.to_name || t("home.change.stageUnknown")}`
    : item.detail;
  return [detail, t("home.change.by", { actor })].filter(Boolean).join(" · ");
}

function noticeActor(
  origin: NonNullable<WorklistItem["notice_origin"]>,
  viewer: Viewer | undefined,
  t: Translator,
): string {
  const kind = origin.actor_type;
  if (!isAuditActorType(kind)) return t("home.change.unidentified");
  const attribution = actorAttribution(
    {
      ...origin,
      actor_type: kind,
      actor_id:
        kind === "human" && !origin.actor_id.startsWith(HUMAN_ACTOR_PREFIX)
          ? `${HUMAN_ACTOR_PREFIX}${origin.actor_id}`
          : origin.actor_id,
    },
    viewer?.id,
  );
  const label =
    attribution.name ??
    (attribution.labelKey ? t(attribution.labelKey) : attribution.identifier);
  const qualifier =
    attribution.qualifierName ??
    (attribution.qualifierKey ? t(attribution.qualifierKey) : undefined);
  return [label, qualifier].filter(Boolean).join(" · ");
}

export function sharedResponsibility(
  item: WorklistItem,
  locale: Locale,
  t: Translator,
): string | null {
  const owner = item.owner;
  if (owner?.kind !== "shared" || !owner.users?.length) return null;
  const names = owner.users.flatMap((user) =>
    user.label?.trim() ? [user.label.trim()] : [],
  );
  if (names.length === owner.users.length) {
    return t("worklist.owner.shared", {
      names: listFormat(locale, {
        style: "long",
        type: "conjunction",
      }).format(names),
    });
  }
  return translatePlural(
    locale,
    "worklist.owner.sharedCount",
    owner.users.length,
    { count: String(owner.users.length) },
  );
}
