// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import type { components } from "../api/schema";
import { Button, Skeleton } from "../design-system/atoms";
import { linkVerb } from "../design-system/callaction";
import { ErrorLine } from "../design-system/errorline";
import { useActionGlyph } from "../design-system/menurows";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { useActivity } from "../lib/activityread";
import { useThreadAudience } from "../lib/audienceservice";
import { useDealDecline } from "../lib/dealdecline.queries";
import { useDeal } from "../lib/dealread";
import { ENTITY } from "../lib/entity";
import { hideHomeRows } from "../lib/homerows";
import { useMemberName } from "../lib/membernames";
import { routeHash } from "../lib/router";
import { refetchAfterDone } from "../lib/taskwritefollowup";
import { worklistKey } from "../lib/workkeys";
import "./tasknextsteps.css";

type Activity = components["schemas"]["Activity"];

export const HOLDER_REVIEW = "holder_review";

/** The deal a held-conversation question is filed on. */
export function heldDealId(task: Activity): string | undefined {
  return task.links?.find((link) => link.entity_type === "deal")?.entity_id;
}

/**
 * The three answers to "who may read this conversation on this deal". Each
 * covers every mail of the conversation and closes the task. Share and Keep
 * private are the same write as the choice on the email itself. Not about this
 * deal needs the right to change the deal, so it is left out without it.
 */
export function HeldConversationAnswers({
  task,
}: Readonly<{ task: Activity }>) {
  const dealId = heldDealId(task);
  return dealId ? <Answers task={task} dealId={dealId} /> : null;
}

function Answers({
  task,
  dealId,
}: Readonly<{ task: Activity; dealId: string }>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const source = useActivity(task.source_activity_id ?? undefined);
  const deal = useDeal(dealId);
  const offered = task.held_conversation_answers ?? [];
  const owner = useMemberName(deal.data?.owner_id).data;
  const mailId = source.data?.id;
  const threadKey = source.data?.thread_key ?? null;
  const closed = async () => {
    void hideHomeRows(queryClient, [{ source: "task", id: task.id }]);
    await refetchAfterDone(queryClient, [worklistKey], task.id);
  };
  const audience = useThreadAudience({
    invalidate: () => [["activity", task.id]],
    onSettled: async ({ outcome }) => {
      await closed();
      const stillClosed = outcome?.shared === false && outcome.held_by_others;
      toast.show(
        t(stillClosed ? "task.held.stillClosed" : "task.held.answered"),
      );
    },
  });
  const decline = useDealDecline(async () => {
    await closed();
    toast.show(t("task.held.declined"));
  });
  const busy = audience.isPending || decline.isPending;
  if (source.isPending) {
    return (
      <div className="task-next-pending">
        <Skeleton width="6rem" height="var(--controlHeight)" />
      </div>
    );
  }
  const reason = t("task.held.reason", {
    owner: owner ?? t("task.held.ownerFallback"),
  });
  return (
    <>
      {offered.includes("share") && threadKey !== null && (
        <Button
          variant="primary"
          disabled={busy}
          pending={audience.isPending && audience.variables?.share === true}
          onClick={() => audience.mutate({ threadKey, share: true })}
        >
          {t("task.held.share")}
        </Button>
      )}
      {offered.includes("not_about_deal") && mailId && (
        <Button
          disabled={busy}
          pending={decline.isPending}
          onClick={() =>
            decline.mutate({
              activityId: mailId,
              dealId,
              conversation: true,
            })
          }
        >
          {t("task.held.notThisDeal")}
        </Button>
      )}
      {offered.includes("keep_private") && threadKey !== null && (
        <Button
          disabled={busy}
          pending={audience.isPending && audience.variables?.share === false}
          onClick={() => audience.mutate({ threadKey, share: false })}
        >
          {t("task.held.keepPrivate")}
        </Button>
      )}
      <p className="t-caption task-next-reason">{reason}</p>
      {(audience.error ?? decline.error) && (
        <ErrorLine error={audience.error ?? decline.error} />
      )}
    </>
  );
}

/** Open the deal the conversation is filed on, as a line of the task's menu. */
export function HeldConversationOpenDeal({
  task,
}: Readonly<{ task: Activity }>) {
  const t = useT();
  const glyph = useActionGlyph("open");
  const dealId = heldDealId(task);
  return dealId
    ? linkVerb(
        routeHash(ENTITY.deal.route(dealId)),
        glyph,
        t("task.next.reviewDeal"),
      )
    : null;
}

/** What the task shows in place of the type's step: the answers, and Open deal in its menu. */
export function heldConversationParts(task: Activity) {
  return {
    steps: <HeldConversationAnswers task={task} />,
    others: <HeldConversationOpenDeal task={task} />,
  };
}
