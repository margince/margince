// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import type { components } from "../api/schema";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { problemMessageOf } from "../lib/problem";
import {
  CHANNEL_LINK_KEY,
  enablePostsFrom,
  type RecordRef,
  useChannelLinkPatch,
} from "./channellink.queries";
import { ChannelOutboundPreview } from "./channeloutboundpreview";

type ChannelLink = components["schemas"]["ChannelLink"];
type ChannelLinkState = components["schemas"]["ChannelLinkState"];

export function channelNeedsConfirmation(link: ChannelLink): boolean {
  return (
    link.status === "identity_needs_review" ||
    (link.status === "active" &&
      link.provider === "dispact" &&
      link.native_identity !== true)
  );
}

// Whether a link may go to "Preview and enable posts": live, confirmed, able to
// post, and posting off. The panel's shortcut and the step a new link ends in
// both ask this, so neither offers a review the other hides.
export function offersPostingReview(state: ChannelLinkState): boolean {
  const link = state.link;
  return (
    link !== undefined &&
    state.state !== "paused" &&
    !channelNeedsConfirmation(link) &&
    link.send_crm_updates === false &&
    link.can_send_crm_updates !== false
  );
}

// The step a new link ends in. Every link starts with CRM posts off, so the
// member sees who reads the channel and what would go out before anything
// does. "Not now" leaves posts off, and the panel keeps its shortcut.
function PostingReviewAfterLink({
  record,
  channel,
  onClose,
  returnFocusTo,
}: Readonly<{
  record: RecordRef;
  channel: ChannelLink;
  onClose: () => void;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const enable = useChannelLinkPatch(record, () => {
    void qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
    toast.show(t("settings.saved"));
    onClose();
  });
  return (
    <ChannelOutboundPreview
      channel={channel}
      recordType={record.recordType}
      recordId={record.recordId}
      busy={enable.isPending}
      error={enable.error ? problemMessageOf(enable.error, t) : null}
      cancelLabel={t("channelPreview.notNow")}
      returnFocusTo={returnFocusTo}
      onClose={onClose}
      onConfirm={(preview) => enable.mutate(enablePostsFrom(preview))}
    />
  );
}

// Which new link waits on its review, held above the linking form, since that
// form unmounts as soon as the record reads as linked. Each surface that links
// passes onLinked down and draws the review it returns.
export function usePostingReviewAfterLink(
  record: RecordRef,
  state: ChannelLinkState | undefined,
  returnFocusTo?: () => HTMLElement | null,
): { onLinked: (answer: ChannelLinkState) => void; review: ReactNode } {
  const [reviewing, setReviewing] = useState<string | null>(null);
  const link = state?.link;
  const due =
    state !== undefined && link?.id === reviewing && offersPostingReview(state);
  // Posts turned on elsewhere end the wait, so a later "posts off" never
  // reopens a review nobody asked for.
  const stale = reviewing !== null && link !== undefined && !due;
  useEffect(() => {
    if (stale) setReviewing(null);
  }, [stale]);
  return {
    onLinked: (answer) => {
      if (answer.link && offersPostingReview(answer))
        setReviewing(answer.link.id);
    },
    review: due && link && (
      <PostingReviewAfterLink
        record={record}
        channel={link}
        returnFocusTo={returnFocusTo}
        onClose={() => setReviewing(null)}
      />
    ),
  };
}
