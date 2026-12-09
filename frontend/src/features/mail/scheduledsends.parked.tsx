// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";

/** A message that fired and whose delivery the send checks parked. */
export function isParkedRelease(send: ScheduledSend): boolean {
  return send.status === "released" && send.delivery_status === "parked";
}

/**
 * Send again and Discard for a parked message. Send again runs the same send
 * checks; the row then reads the repeat's state. Discard is confirmed by the
 * page's dialog, like Delete.
 */
export function ParkedVerbs({
  send,
  subject,
  onDiscard,
}: Readonly<{
  send: ScheduledSend;
  subject: string;
  onDiscard: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const again = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/send-again", {
          params: { path: { id: send.id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.sentAgain")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] }),
  });
  return (
    <div className="scheduledsends-verbs">
      {send.can_send_again ? (
        <Button
          variant="primary"
          pending={again.isPending}
          onClick={() => again.mutate()}
        >
          <span aria-hidden>{t("sched.sendAgain")}</span>
          <span className="sr-only">
            {t("sched.sendAgainFor", { subject })}
          </span>
        </Button>
      ) : (
        <span className="t-caption">{t("sched.sentAgainOnce")}</span>
      )}
      <Button variant="danger" onClick={() => onDiscard(send)}>
        <span aria-hidden>{t("sched.discard")}</span>
        <span className="sr-only">{t("sched.discardFor", { subject })}</span>
      </Button>
    </div>
  );
}
