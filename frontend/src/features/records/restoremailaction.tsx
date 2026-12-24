// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useIsFetching } from "@tanstack/react-query";
import { useRef } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { useT } from "../../i18n";
import { showsAMessage } from "../../lib/activitykeys";
import { useCanWrite } from "../../lib/capability";
import { useRestoreThread } from "../../lib/hiddenmail";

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
  const allowed = useCanWrite("activity", "update");
  const { restore, isPending, isSuccess } = useRestoreThread({
    confirmed: t("hiddenMail.restored"),
  });
  const rereading = useIsFetching({ predicate: showsAMessage }) > 0;
  const button = useRef<HTMLButtonElement>(null);
  useFocusHandoff(button, () => rowAfterRestore(activity));
  const threadKey = activity.thread_key;
  if (!allowed || !threadKey) {
    return null;
  }
  return (
    <Button
      ref={button}
      action="restore"
      // Pending until the row is read again, so a second press cannot ask to
      // restore a thread that is already back.
      pending={isPending || (isSuccess && rereading)}
      aria-label={t("hiddenMail.restoreNamed", {
        subject: activity.subject?.trim() || t("email.noSubject"),
      })}
      onClick={() => restore(threadKey)}
    >
      {t("hiddenMail.restore")}
    </Button>
  );
}

// A restored message leaves its hidden row, or joins the visible row of its
// thread. That row is looked up once the commit that removes this row is done.
function rowAfterRestore({
  id,
  thread_key: threadKey,
}: Pick<Activity, "id" | "thread_key">): HTMLElement | null {
  const row =
    document.activeElement?.closest<HTMLElement>("li[tabindex]") ?? null;
  queueMicrotask(() => {
    if (row?.isConnected) return;
    const rowOf = (attribute: string, value: string) =>
      document.querySelector<HTMLElement>(
        `[${attribute}="${CSS.escape(value)}"]`,
      );
    // A copy of a visible mail joins that mail's row and gives up its own id.
    const moved =
      rowOf("data-entry", id) ??
      rowOf("data-holds~", id) ??
      rowOf("data-holds~", threadKey ?? "");
    moved?.focus();
  });
  return row;
}
