// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ClipboardCheck } from "lucide-react";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { linkVerb } from "../design-system/callaction";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { useChannelReply } from "../lib/channelreply";
import { intentAbout } from "../lib/compose.intent";
import { ENTITY } from "../lib/entity";
import { valueFor } from "../lib/labelfor";
import { type Route, routeHash } from "../lib/router";
import { taskTypeOf } from "../lib/tasktype";
import { useWriteTo } from "../lib/writeto";
import { mostSpecificFirst } from "./recordlinks";

type Activity = components["schemas"]["Activity"];

// The source system of the task the overnight review files on a quiet deal.
const OVERNIGHT_REVIEW = "overnight-reconcile";

export function isOvernightFollowUp(task: Activity): boolean {
  return (
    task.source_system === OVERNIGHT_REVIEW && taskTypeOf(task) === "review"
  );
}

export function FollowUpDraft({ task }: Readonly<{ task: Activity }>) {
  const t = useT();
  const channelReply = useChannelReply();
  const writeTo = useWriteTo();
  const deal = task.links?.find((link) => link.entity_type === "deal");
  const mail = task.follow_up_mail_id;
  const label = t("worklist.verb.draft_follow_up_now");
  const intent = intentAbout(t("task.next.draftIntent"), task.subject);
  if (!deal) return null;
  if (mail && channelReply) {
    return channelReply({
      activityId: mail,
      kind: "email",
      entityType: "deal",
      entityId: deal.entity_id,
      prepared: { label, intent },
    });
  }
  if (!writeTo) return null;
  return (
    <Button
      variant="ai"
      onClick={() =>
        writeTo({
          entityType: "deal",
          entityId: deal.entity_id,
          draftIntent: intent,
        })
      }
    >
      {label}
    </Button>
  );
}

const REVIEW_VERBS: Readonly<
  Record<components["schemas"]["ActivityLink"]["entity_type"], MessageKey>
> = {
  lead: "task.next.reviewLead",
  deal: "task.next.reviewDeal",
  project: "task.next.reviewProject",
  contact: "task.next.reviewContact",
  company: "task.next.reviewCompany",
};

export type ReviewRecord = Readonly<{ verb: MessageKey; route: Route }>;

/** The most specific record the task is filed on, the one to check. */
export function reviewRecord(task: Activity): ReviewRecord | undefined {
  const record = mostSpecificFirst(task.links ?? [])[0];
  if (!record) return undefined;
  const verb = valueFor(REVIEW_VERBS, record.entity_type, undefined);
  const entity = valueFor(ENTITY, record.entity_type, undefined);
  return verb && entity
    ? { verb, route: entity.route(record.entity_id) }
    : undefined;
}

export function ReviewStep({ record }: Readonly<{ record: ReviewRecord }>) {
  const t = useT();
  return linkVerb(
    routeHash(record.route),
    <ClipboardCheck aria-hidden="true" />,
    t(record.verb),
    undefined,
    "btn btn-primary",
  );
}
