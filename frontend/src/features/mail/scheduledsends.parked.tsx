// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { SCHEDULED_SENDS_KEY } from "../../lib/activitykeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";
import { Named } from "./scheduledsends.parts";

/** A message that fired and whose delivery the send checks parked. */
export function isParkedRelease(send: ScheduledSend): boolean {
  return send.status === "released" && send.delivery_status === "parked";
}

/** Send again runs the same send checks; Discard, behind the row's menu, is
 *  confirmed by the page's dialog, like Delete. */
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
    mutationFn: async ({ id }: Readonly<{ id: string }>) =>
      unwrap(
        await api.POST("/scheduled-sends/{id}/send-again", {
          params: { path: { id } },
        }),
        t,
      ),
    onSuccess: () => toast.show(t("sched.sentAgain")),
    onError: (error) => toast.show(problemMessageOf(error, t)),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY }),
  });
  return (
    <>
      {send.can_send_again && (
        <Button
          variant="primary"
          pending={again.isPending}
          onClick={() => again.mutate({ id: send.id })}
        >
          <Named
            word={t("sched.sendAgain")}
            name={t("sched.sendAgainFor", { subject })}
          />
        </Button>
      )}
      <OverflowMenu
        label={t("table.rowActions", { name: subject })}
        glyphs="action"
      >
        <Button
          action="delete"
          variant="danger"
          aria-haspopup="dialog"
          onClick={() => onDiscard(send)}
        >
          <Named
            word={t("sched.discard")}
            name={t("sched.discardFor", { subject })}
          />
        </Button>
      </OverflowMenu>
    </>
  );
}
