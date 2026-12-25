// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { WriteRefused } from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useHideThread, useRestoreThread } from "../../lib/hiddenmail";
import { useSeatUndo } from "../../lib/seatundo";

/**
 * Hides the open email's thread as not relevant, under the visibility mark.
 *
 * The thread leaves lists, search, briefs and every AI step, and nothing is
 * deleted. The toast carries the undo, which restores the thread at once.
 * Drawn only for a reader who may change mail and a message with a thread.
 * The server must also say this reader may change the thread, and it decides
 * again on every press.
 */
export function HideMailAction({
  threadKey,
  eligible,
  onHidden,
}: Readonly<{
  threadKey?: string | null;
  eligible: boolean;
  onHidden: () => void;
}>) {
  const t = useT();
  const toast = useToast();
  const seatUndo = useSeatUndo();
  const allowed = useCanWrite("activity", "update");
  const mutation = useHideThread();
  const { restore } = useRestoreThread();
  if (!allowed || !eligible || !threadKey) {
    return null;
  }
  const hide = () =>
    mutation.mutate(
      { threadKey, restore: false },
      {
        onSuccess: () => {
          toast.show(t("hiddenMail.hidden"), {
            action: seatUndo(t("common.undo"), () => restore(threadKey)),
          });
          onHidden();
        },
      },
    );
  return (
    <div>
      <Button variant="link" pending={mutation.isPending} onClick={hide}>
        {t("hiddenMail.action")}
      </Button>
      <WriteRefused titleKey="hiddenMail.notHidden" error={mutation.error} />
    </div>
  );
}
