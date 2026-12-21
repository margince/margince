// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useHideThread } from "../../lib/hiddenmail";

/**
 * Hides the open email's thread as not relevant, under the visibility mark.
 *
 * The thread leaves lists, search, briefs and every AI step, and nothing is
 * deleted. The toast carries the undo, which restores the thread at once.
 * Drawn only for a reader who may change mail and for a message with a thread.
 */
export function HideMailAction({
  threadKey,
  onHidden,
}: Readonly<{ threadKey?: string | null; onHidden: () => void }>) {
  const t = useT();
  const toast = useToast();
  const allowed = useCanWrite("activity", "update");
  const mutation = useHideThread();
  if (!allowed || !threadKey) {
    return null;
  }
  const hide = () =>
    mutation.mutate(
      { threadKey, restore: false },
      {
        onSuccess: () => {
          toast.show(t("hiddenMail.hidden"), {
            action: {
              kind: "undo",
              label: t("common.undo"),
              onAct: () => mutation.mutate({ threadKey, restore: true }),
            },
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
      <ErrorLine inline error={mutation.error} />
    </div>
  );
}
