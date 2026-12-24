// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useIsFetching } from "@tanstack/react-query";
import { useRef } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { showsAMessage } from "../../lib/activitykeys";
import { useCanWrite } from "../../lib/capability";
import { useHideThread } from "../../lib/hiddenmail";
import { problemMessageOf } from "../../lib/problem";

type Activity = components["schemas"]["Activity"];

/**
 * Brings a hidden email's thread back from its timeline row. The row then
 * turns into an ordinary one in place and takes the focus this button held.
 */
export function RestoreMailAction({
  activity,
}: Readonly<{
  activity: Pick<Activity, "id" | "subject" | "thread_key">;
}>) {
  const t = useT();
  const toast = useToast();
  const allowed = useCanWrite("activity", "update");
  const mutation = useHideThread();
  const rereading = useIsFetching({ predicate: showsAMessage }) > 0;
  const button = useRef<HTMLButtonElement>(null);
  useFocusHandoff(button, () => rowAfterRestore(activity.id));
  const threadKey = activity.thread_key;
  if (!allowed || !threadKey) {
    return null;
  }
  const restore = async (variables: { threadKey: string; restore: true }) => {
    try {
      await mutation.mutateAsync(variables);
      toast.show(t("hiddenMail.restored"));
    } catch (error) {
      toast.show(problemMessageOf(error, t), {
        tone: "danger",
        action: {
          kind: "undo",
          label: t("common.retry"),
          onAct: () => void restore(variables),
        },
      });
    }
  };
  return (
    <Button
      ref={button}
      action="restore"
      // Pending until the row is read again, so a second press cannot ask to
      // restore a thread that is already back.
      pending={mutation.isPending || (mutation.isSuccess && rereading)}
      aria-label={t("hiddenMail.restoreNamed", {
        subject: activity.subject?.trim() || t("email.noSubject"),
      })}
      onClick={() => void restore({ threadKey, restore: true })}
    >
      {t("hiddenMail.restore")}
    </Button>
  );
}

// A message restored out of a run of hidden mail leaves that run, so its row is
// a new one. It is looked up once the commit that removes this row is done.
function rowAfterRestore(activityId: string): HTMLElement | null {
  const row =
    document.activeElement?.closest<HTMLElement>("li[tabindex]") ?? null;
  queueMicrotask(() => {
    if (row?.isConnected) return;
    const id = CSS.escape(activityId);
    const moved =
      document.querySelector<HTMLElement>(`[data-entry="${id}"]`) ??
      document.querySelector<HTMLElement>(`[data-holds~="${id}"]`);
    moved?.focus();
  });
  return row;
}
