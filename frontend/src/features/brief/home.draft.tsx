// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useThreadProject } from "../../lib/activityfiling";
import { useHostedCompose } from "../../lib/channelreply";
import type { HomeDealRow } from "../../lib/homedeals";
import { homeWithAnswered, patchHome } from "../../lib/homerows";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import { rememberOutcome } from "./home.outcomelog";

/** The message the row cites, when the mail would answer one. */
function citedMessage(deal: HomeDealRow): string | undefined {
  const { kind, ref } = deal.source;
  const answers = kind === "request" || kind === "exchange";
  return answers && ref?.type === "activity" ? ref.id : undefined;
}

/**
 * The mail of a row whose action is an email: the shell's composer, drawn in
 * the panel and drafted from the row's own sentence. A row that cites an email
 * answers it; any other starts a conversation with the deal's contact.
 */
export function HomeDraft({
  deal,
  onSent,
  generate = true,
}: Readonly<{
  deal: HomeDealRow;
  onSent: () => void;
  /** Draft the text on open; false opens an empty mail for the reader to write. */
  generate?: boolean;
}>) {
  const t = useT();
  const compose = useHostedCompose();
  const cited = citedMessage(deal);
  const anchor = useThreadProject(cited);
  const sent = useSentMail(deal, onSent);
  if (!compose) return null;
  // Without the message there is no telling whom the mail answers.
  if (anchor.failed) {
    return (
      <ErrorLine
        actions={
          <Button variant="link" onClick={anchor.retry}>
            {t("common.retry")}
          </Button>
        }
      >
        {t("compose.threadFailed")}
      </ErrorLine>
    );
  }
  if (!anchor.settled) return null;
  const answering = anchor.activity?.kind === "email" ? cited : undefined;
  return compose({
    entityType: "deal",
    entityId: deal.id,
    contactId: deal.contact?.id,
    activityId: answering,
    intent: deal.sentence.text,
    draftOnOpen: generate,
    pane: {
      title: t("home.draft.title"),
      send: answering ? t("home.draft.sendReply") : t("compose.send"),
    },
    open: true,
    onClose: () => {},
    onSent: sent,
  });
}

/**
 * What a sent mail does to the day. The list gets a "Sent" line and the row
 * leaves the queue at once. Home is then read again, which brings the deal back
 * as waiting, or with its next request. A scheduled mail has not left, so it is
 * not called sent.
 */
function useSentMail(deal: HomeDealRow, onSent: () => void) {
  const client = useQueryClient();
  const seat = useViewerId();
  const zone = useViewerZone();
  return (how: "sent" | "scheduled") => {
    if (how === "sent") {
      rememberOutcome(seat, zone, {
        call_id: crypto.randomUUID(),
        item_kind: "deal",
        item_id: deal.id,
        item_name: deal.name,
        outcome: "sent",
        at: new Date().toISOString(),
      });
    }
    onSent();
    void patchHome(client, (home) => homeWithAnswered(home, deal.id)).then(() =>
      client.invalidateQueries({ queryKey: worklistKey }),
    );
  };
}
