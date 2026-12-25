// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { WriteRefused } from "../../design-system/querystates";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { hideRuleMessage } from "../../lib/capturevalue";
import {
  HIDE_RULE_MAX,
  useHideLaterMail,
  useRemoveHideRule,
} from "../../lib/hiderules";
import { problemMessageOf } from "../../lib/problem";

type EmailPresentation = components["schemas"]["EmailPresentation"];

/**
 * The sender a rule of this reader would match, or null where a rule does
 * nothing. `thread_contribution` says the mail came in through the reader's own
 * mailbox, and a rule reaches no other.
 */
function ruledSender({
  access,
  summary,
  from,
}: Pick<EmailPresentation, "access" | "summary" | "from">): string | null {
  const own = access.can_change && access.change_mode === "thread_contribution";
  if (!own || summary.direction !== "inbound") return null;
  return from[0]?.address || null;
}

/**
 * Makes a standing rule for the open email's sender. The open thread stays, as
 * a rule reaches mail that arrives later.
 */
export function HideLaterMailAction({
  presentation,
}: Readonly<{
  presentation: Pick<EmailPresentation, "access" | "summary" | "from">;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const toast = useToast();
  const place = useRef<HTMLDivElement>(null);
  const allowed = useCanWrite("activity", "update");
  const hide = useHideLaterMail();
  const undo = useRemoveHideRule({
    onSuccess: () => toast.show(t("hideRules.removed")),
    onError: (error) =>
      toast.show(problemMessageOf(error, t), { tone: "danger", sticky: true }),
  });
  const sender = ruledSender(presentation);
  if (!allowed || sender === null) return null;
  const refusal = (error: Error) =>
    hideRuleMessage(error, "sender", t, formatNumber(HIDE_RULE_MAX, locale));
  // Awaited: callbacks passed to `mutate()` are dropped once the drawer closes.
  const press = async () => {
    try {
      const made = await hide.mutateAsync(sender);
      toast.show(
        t("hideRules.senderInPlace", { name: sender }),
        made
          ? { action: undoAction(t("common.undo"), () => undo.mutate(made)) }
          : undefined,
      );
    } catch (error) {
      // Under the button while it stands, and in a toast once the drawer closed.
      if (place.current === null && error instanceof Error)
        toast.show(refusal(error), { tone: "danger", sticky: true });
    }
  };
  return (
    <div ref={place}>
      <Button
        variant="link"
        pending={hide.isPending}
        onClick={() => void press()}
      >
        {t("hideRules.senderAction")}
      </Button>
      {hide.isError && (
        <WriteRefused
          titleKey="hideRules.notAdded"
          message={refusal(hide.error)}
        />
      )}
    </div>
  );
}
