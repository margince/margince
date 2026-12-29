// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { TriangleAlert } from "../../design-system/icons";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import {
  emailPresentationKey,
  isTimelineRead,
  SCHEDULED_SENDS_KEY,
} from "../../lib/activitykeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";
import { Named, RowNote } from "./scheduledsends.parts";

/**
 * A fired message whose delivery has not begun the handover to the provider.
 * It has not left, so it can still be tried again or stopped. Once an attempt
 * began the handover the server says so, and the message reads as handed over.
 */
export function isUndelivered(send: ScheduledSend): boolean {
  return (
    send.status === "released" &&
    send.delivery_status === "in_progress" &&
    send.delivery_handover_started === false
  );
}

/**
 * The server lets the caller try this message again now. That stays true after
 * the handover started, because the next attempt first looks for a sent copy.
 * A message an agent wrote and a channel reply offer nothing.
 */
export function offersTryAgain(send: ScheduledSend): boolean {
  return send.can_retry_delivery === true;
}

/**
 * The server lets the caller stop this message: no attempt began the handover,
 * so the provider cannot hold it yet.
 */
function offersCancel(send: ScheduledSend): boolean {
  return send.can_cancel_delivery === true;
}

/**
 * A closed message that has not left: its sender stopped it, or discarded it
 * and its delivery was resumed later. There is no sent copy to open yet.
 */
export function isStoppedBeforeSending(send: ScheduledSend): boolean {
  return (
    send.delivery_status === "stopped_by_sender" ||
    (send.status === "cancelled" && send.delivery_status === "in_progress")
  );
}

/** Says the message has not left and which attempt Margince is on. */
export function UndeliveredLine({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  const { locale } = useLocale();
  const attempts = send.delivery_attempts ?? 0;
  const max = send.delivery_max_attempts;
  return (
    <RowNote icon={TriangleAlert} tone="warning">
      {attempts > 0 && max !== undefined
        ? t("sched.notSentYet", {
            attempt: formatNumber(attempts, locale),
            max: formatNumber(max, locale),
          })
        : t("sched.notSentYetFirst")}
    </RowNote>
  );
}

/**
 * Try again now, and Cancel sending behind the menu while no attempt began the
 * handover. Once the provider may hold the message, stopping it would archive a
 * sent mail. Stopping archives the saved copy, so the timelines read again.
 */
export function UndeliveredVerbs({
  send,
  subject,
}: Readonly<{ send: ScheduledSend; subject: string }>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY });
    void queryClient.invalidateQueries({
      predicate: (query) => isTimelineRead(query.queryKey),
    });
    if (send.activity_id) {
      void queryClient.invalidateQueries({
        queryKey: emailPresentationKey(send.activity_id),
      });
    }
  };
  const retry = useMutation({
    mutationFn: async ({ id }: Readonly<{ id: string }>) =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/retry-delivery", {
          params: { path: { id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.retryingNow")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: refresh,
  });
  const stop = useMutation({
    mutationFn: async ({ id }: Readonly<{ id: string }>) =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/cancel-delivery", {
          params: { path: { id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.sendingCancelled")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: refresh,
  });
  return (
    <>
      <Button
        variant="primary"
        pending={retry.isPending}
        onClick={() => retry.mutate({ id: send.id })}
      >
        <Named
          word={t("sched.retryNow")}
          name={t("sched.retryNowFor", { subject })}
        />
      </Button>
      {offersCancel(send) && (
        <OverflowMenu
          label={t("table.rowActions", { name: subject })}
          glyphs="action"
          pending={stop.isPending}
        >
          <Button
            action="cancel"
            variant="danger"
            onClick={() => stop.mutate({ id: send.id })}
          >
            <Named
              word={t("sched.cancelSending")}
              name={t("sched.cancelSendingFor", { subject })}
            />
          </Button>
        </OverflowMenu>
      )}
    </>
  );
}
