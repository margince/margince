// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useState } from "react";
import { useT } from "../../i18n";
import { useHostedCompose } from "../../lib/channelreply";
import { dealSentenceByMargince } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerId } from "../../lib/session";
import type { Said } from "../../lib/writtenby";
import { mayAct } from "./home.dealfocus";
import {
  holdCall,
  type Pinned,
  pinnedAt,
  releaseCall,
  requestOf,
  useHeldCall,
} from "./home.pinned";
import type { QueueEntry } from "./home.queue";
import { leadSaid } from "./homeleadrow";

const markOf = (entry: Extract<QueueEntry, { kind: "deal" | "lead" }>) =>
  `${entry.key}:${requestOf(entry)}`;

const dealWords = (deal: HomeDealRow): Said => ({
  text: deal.sentence.text,
  voice: dealSentenceByMargince(deal),
});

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
    (Pinned & Readonly<{ deal: HomeDealRow; generate: boolean }>) | null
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
    /** Whether the mail opens on a drafted text, or empty for the reader to write. */
    generates: draft?.generate ?? true,
    isAnswered,
    startCall: (entry: Extract<QueueEntry, { kind: "deal" | "lead" }>) => {
      const said =
        entry.kind === "deal" ? dealWords(entry.deal) : leadSaid(entry.lead, t);
      holdCall(seat, pinnedAt(entry, said));
    },
    /**
     * A mail row in the panel is a draft from then on. Called while rendering,
     * or on the reader's press, which says whether to draft the text or not.
     */
    startDraft: (entry: QueueEntry, generate = true) => {
      if (
        draft === null &&
        composes &&
        entry.kind === "deal" &&
        entry.reviewAction !== "check" &&
        mayAct(entry.deal, "email", t) &&
        !isAnswered(entry)
      ) {
        setDraft({
          ...pinnedAt(entry, dealWords(entry.deal)),
          deal: entry.deal,
          generate,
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
