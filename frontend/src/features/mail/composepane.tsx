// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { useT } from "../../i18n";
import { useMailsOut } from "../../lib/mailsending";
import type { ComposePane } from "./composeprops";
import "./composepane.css";

/** The composer inside its opener's panel: the same fields and foot, no window. */
export function ComposePaneFrame({
  title,
  children,
}: Readonly<{ title: string; children: ReactNode }>) {
  const titleId = useId();
  return (
    <section className="compose-pane" aria-labelledby={titleId}>
      <Heading size="small" as="h3" id={titleId} className="compose-pane-title">
        {title}
      </Heading>
      {children}
    </section>
  );
}

/** Puts the cursor behind the last word of the draft. */
export function EditDraft({
  bodyId,
  disabled,
}: Readonly<{ bodyId: string; disabled: boolean }>) {
  const t = useT();
  const edit = () => {
    const body = document.getElementById(bodyId);
    if (!body) return;
    body.focus();
    const end = document.createRange();
    end.selectNodeContents(body);
    end.collapse(false);
    const selection = window.getSelection();
    selection?.removeAllRanges();
    selection?.addRange(end);
  };
  return (
    <Button variant="ghost" disabled={disabled} onClick={edit}>
      {t("compose.editDraft")}
    </Button>
  );
}

/**
 * What holds the words and the Send. A panel drawn again while the first
 * one's send is still open holds its own Send and its words until that is known.
 */
export function useSendHolds(
  entityId: string,
  bodyId: string,
  pane: ComposePane | undefined,
  review: Readonly<{ sending: boolean; pending: boolean }>,
) {
  const mails = useMailsOut();
  const out = pane && mails.get(entityId);
  const away = out !== undefined;
  return {
    sendPending: review.sending || away,
    locked: review.pending || away,
    /** What the foot draws in a panel. */
    foot: pane && { send: pane.send, bodyId, checking: out === "checking" },
  };
}
