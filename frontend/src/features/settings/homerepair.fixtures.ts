// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

const reviewedTaskID = "00000000-0000-0000-0000-000000000001";

export const repairReview: components["schemas"]["HomeRepairReview"] = {
  as_of: "2026-04-01T12:00:00Z",
  digest: "a".repeat(64),
  rule_version: "test",
  limit: 2,
  counts: {
    reclassify: 0,
    archive: 1,
    withdraw: 0,
    supersede: 0,
    review: 1,
    keep: 0,
  },
  tasks: [
    {
      id: reviewedTaskID,
      version: 1,
      action: "archive_automatic_reminder",
      reason: "historical_without_current_deadline",
    },
    {
      id: "00000000-0000-0000-0000-000000000002",
      version: 2,
      action: "human_review",
      reason: "human_adoption_not_excluded",
    },
  ],
};

export const proposalRepairReview: components["schemas"]["HomeRepairReview"] = {
  ...repairReview,
  limit: 1,
  counts: {
    reclassify: 0,
    archive: 0,
    withdraw: 1,
    supersede: 0,
    review: 0,
    keep: 0,
  },
  tasks: [
    {
      id: reviewedTaskID,
      source: "approval",
      snapshot: "b".repeat(64),
      version: 0,
      action: "withdraw_proposal",
      reason: "duplicate_pending_proposal",
    },
  ],
};

export const suggestionRepairReview: components["schemas"]["HomeRepairReview"] =
  {
    ...repairReview,
    limit: 1,
    counts: {
      reclassify: 0,
      archive: 0,
      withdraw: 0,
      supersede: 1,
      review: 0,
      keep: 0,
    },
    tasks: [
      {
        id: "01a0e9f1-0000-7000-8000-000000000001",
        source: "suggestion",
        version: 1,
        action: "supersede_suggestion",
        reason: "buyer_no_longer_verified",
      },
    ],
  };

export const classificationRepairReview: components["schemas"]["HomeRepairReview"] =
  {
    ...repairReview,
    limit: 1,
    preview_token: "r".repeat(43),
    counts: {
      reclassify: 1,
      archive: 0,
      withdraw: 0,
      supersede: 0,
      review: 0,
      keep: 0,
    },
    tasks: [
      {
        id: reviewedTaskID,
        source: "verdict",
        version: 1,
        snapshot: "c".repeat(64),
        action: "reclassify_message",
        reason: "classification_changed",
        before_verdict: "asks_us",
        after_verdict: "informs_us",
      },
    ],
  };

export const settlementRepairReview: components["schemas"]["HomeRepairReview"] =
  {
    ...repairReview,
    limit: 2,
    counts: {
      reclassify: 0,
      archive: 0,
      withdraw: 0,
      supersede: 0,
      review: 0,
      keep: 1,
      revalidate: 1,
    },
    tasks: [
      {
        id: reviewedTaskID,
        source: "settlement",
        version: 3,
        snapshot: "d".repeat(64),
        action: "revalidate_settlement",
        reason: "settlement_revalidate",
      },
      {
        id: "0192aaaa-0000-7000-8000-00000000beef",
        source: "settlement",
        version: 2,
        snapshot: "e".repeat(64),
        action: "leave_current",
        reason: "settlement_human_work",
      },
    ],
  };

export const provenanceRepairReview: components["schemas"]["HomeRepairReview"] =
  {
    ...repairReview,
    requires_action_review: true,
    limit: 1,
    counts: { ...repairReview.counts, archive: 0, review: 0, normalize: 1 },
    tasks: [
      {
        id: reviewedTaskID,
        version: 1,
        action: "normalize_automatic_task",
        reason: "legacy_source_and_generated_date",
      },
    ],
  };

export const dealRepairReview: components["schemas"]["HomeRepairReview"] = {
  ...repairReview,
  requires_action_review: true,
  limit: 1,
  preview_token: "q".repeat(43),
  configuration: { name: "core", version: "1a2b3c4d" },
  counts: {
    reclassify: 0,
    archive: 0,
    withdraw: 0,
    supersede: 0,
    review: 0,
    keep: 0,
    correct: 1,
  },
  tasks: [
    {
      id: "0192bbbb-0000-7000-8000-00000000d001",
      source: "deal",
      version: 4,
      snapshot: "f".repeat(64),
      plan: "{}",
      action: "apply_deal_corrections",
      reason: "deal_corrections_ready",
      corrections: [
        { correction: "deal_close_date", value: "2026-06-30", applies: true },
        { correction: "deal_probability", value: "60", applies: true },
        { correction: "deal_amount", value: "45000 EUR", applies: false },
        { correction: "stage_move", value: "stage-id", applies: false },
      ],
    },
  ],
};

// A reply or label review names its results in wire fields of its own.
export function resultRepairReview(
  source: "reply" | "label",
  before: string,
  after: string,
): components["schemas"]["HomeRepairReview"] {
  const results =
    source === "reply"
      ? { before_reply: before, after_reply: after }
      : { before_label: before, after_label: after };
  return {
    ...classificationRepairReview,
    tasks: classificationRepairReview.tasks.map((task) => ({
      ...task,
      source,
      before_verdict: undefined,
      after_verdict: undefined,
      ...results,
    })),
  };
}
