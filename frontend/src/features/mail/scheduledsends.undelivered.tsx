// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { emailPresentationKey, isTimelineRead } from "../../lib/activitykeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";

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
 * The server lets the caller try this message again now or stop it. A message
 * an agent wrote and a channel reply read as not sent yet, but offer neither.
 */
export function offersDeliveryVerbs(send: ScheduledSend): boolean {
  return send.can_change_delivery === true;
}

/**
 * A message its sender stopped before it left. The saved copy was archived and
 * the words are back in the sender's drafts, so there is no sent copy to open.
 */
export function isStoppedBeforeSending(send: ScheduledSend): boolean {
  return send.status === "cancelled" && send.delivery_status === "in_progress";
}

/** Says the message has not left and which attempt Margince is on. */
export function UndeliveredLine({
  send,
  className,
}: Readonly<{ send: ScheduledSend; className?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const attempts = send.delivery_attempts ?? 0;
  const max = send.delivery_max_attempts;
  return (
    <p className={className ?? "scheduledsends-held"}>
      {attempts > 0 && max !== undefined
        ? t("sched.notSentYet", {
            attempt: formatNumber(attempts, locale),
            max: formatNumber(max, locale),
          })
        : t("sched.notSentYetFirst")}
    </p>
  );
}

/**
 * Try again now and Cancel sending for a message that has not left. Both
 * answer with a sentence the server wrote when the message is already on its
 * way. Stopping archives the saved copy, so the timelines read again.
 */
export function UndeliveredVerbs({
  send,
  subject,
}: Readonly<{ send: ScheduledSend; subject: string }>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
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
    mutationFn: async () =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/retry-delivery", {
          params: { path: { id: send.id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.retryingNow")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: refresh,
  });
  const stop = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/cancel-delivery", {
          params: { path: { id: send.id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.sendingCancelled")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: refresh,
  });
  return (
    <div className="scheduledsends-verbs">
      <Button
        variant="primary"
        pending={retry.isPending}
        onClick={() => retry.mutate()}
      >
        <span aria-hidden>{t("sched.retryNow")}</span>
        <span className="sr-only">{t("sched.retryNowFor", { subject })}</span>
      </Button>
      <Button
        variant="danger"
        pending={stop.isPending}
        onClick={() => stop.mutate()}
      >
        <span aria-hidden>{t("sched.cancelSending")}</span>
        <span className="sr-only">
          {t("sched.cancelSendingFor", { subject })}
        </span>
      </Button>
    </div>
  );
}
