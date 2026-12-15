// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useState } from "react";
import { type Translator, useT } from "../../i18n";
import { useHostedCompose } from "../../lib/channelreply";
import { actionText } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerId } from "../../lib/session";
import {
  dealTarget,
  leadTarget,
  type OutcomeTarget,
} from "./home.outcome.write";
import {
  holdCall,
  type Pinned,
  pinnedAt,
  releaseCall,
  requestOf,
  useHeldCall,
} from "./home.pinned";
import type { QueueEntry } from "./home.queue";
import { leadSentence } from "./homeleadrow";

const markOf = (entry: Extract<QueueEntry, { kind: "deal" | "lead" }>) =>
  `${entry.key}:${requestOf(entry)}`;

/**
 * What the panel is held on: the call the seller dialled, else the mail it
 * shows. A dialled call goes first, because its buyer is on the line.
 */
export function usePinnedPanel(asked: string | null, view: string) {
  const t = useT();
  const seat = useViewerId();
  const composes = useHostedCompose() !== null;
  const call = useHeldCall(asked);
  const [draft, setDraft] = useState<
    (Pinned & Readonly<{ deal: HomeDealRow }>) | null
  >(null);
  // Another tab lists other rows, so the seller has left this one.
  const [drawnView, setDrawnView] = useState(view);
  if (drawnView !== view) {
    setDrawnView(view);
    setDraft(null);
  }
  // The requests whose mail has left. Home may show one until it is read again.
  const [answered, setAnswered] = useState<readonly string[]>([]);
  const isAnswered = (entry: QueueEntry) =>
    entry.kind === "deal" && answered.includes(markOf(entry));
  const leave = useCallback(() => {
    setDraft(null);
    releaseCall(seat);
  }, [seat]);
  return {
    pinned: call ?? (draft as Pinned | null),
    /** The deal whose mail the panel writes, as it was when the draft began. */
    mail: call ? undefined : draft?.deal,
    isAnswered,
    startCall: (entry: Extract<QueueEntry, { kind: "deal" | "lead" }>) => {
      const said =
        entry.kind === "deal"
          ? entry.deal.sentence.text
          : leadSentence(entry.lead, t);
      holdCall(seat, pinnedAt(entry, said));
    },
    /** Called while rendering: a mail row in the panel is a draft from then on. */
    startDraft: (entry: QueueEntry) => {
      if (
        draft === null &&
        composes &&
        entry.kind === "deal" &&
        mayAct(entry.deal, "email", t) &&
        !isAnswered(entry)
      ) {
        setDraft({
          ...pinnedAt(entry, entry.deal.sentence.text),
          deal: entry.deal,
        });
      }
    },
    sent: () => {
      if (!draft) return;
      const mark = `${draft.key}:${draft.request}`;
      setAnswered((before) => [...before, mark]);
      // The send may end once the seller is on another row's draft.
      setDraft((now) =>
        now && `${now.key}:${now.request}` === mark ? null : now,
      );
    },
    leaveDraft: () => setDraft(null),
    leave,
  };
}

export type PinnedPanel = ReturnType<typeof usePinnedPanel>;

/**
 * The outcome panel is for a call the reader may make. The call action is
 * drawn, and the deal is the reader's or its task is.
 */
export function outcomeTarget(
  entry: QueueEntry,
  t: Translator,
): OutcomeTarget | undefined {
  if (entry.kind === "lead") {
    const { lead } = entry;
    return lead.action.kind === "call" && !lead.unassigned
      ? leadTarget(lead)
      : undefined;
  }
  return entry.kind === "deal" && mayAct(entry.deal, "call", t)
    ? dealTarget(entry.deal)
    : undefined;
}

/** Whether the row asks this reader for the action, and it is drawn. */
export function mayAct(
  deal: HomeDealRow,
  kind: "call" | "email",
  t: Translator,
): boolean {
  return (
    deal.action?.kind === kind &&
    deal.reader_role !== "viewer" &&
    actionText(deal, t) !== undefined
  );
}
