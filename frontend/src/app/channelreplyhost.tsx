// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { useWritingVerbOffered } from "../components/activitygate";
import { Button } from "../design-system/atoms";
import { ComposeModal } from "../features/mail/composedock";
import { lazy } from "../i18n/lazy";
import {
  type ChannelReplyProps,
  ChannelReplyProvider,
  type HostedComposeProps,
  type HostedComposer,
  type RelinkProps,
} from "../lib/channelreply";

// The composer loads only once one of its verbs is drawn, as the shell's other
// composer host does.
const ChannelReplyAction = lazy<ChannelReplyProps>(async () => ({
  default: (await import("../features/mail/compose")).ChannelReplyAction,
}));
const RelinkModal = lazy<RelinkProps>(async () => ({
  default: (await import("../features/mail/compose")).RelinkModal,
}));

function WaitingReply(props: ChannelReplyProps) {
  const writable = useWritingVerbOffered("draft_reply", props.contact);
  if (
    !writable ||
    props.kind !== "email" ||
    !props.prepared ||
    props.invitation ||
    props.contentWithheld ||
    props.businessReply
  )
    return null;
  return (
    <Button variant={props.prepared.filled ? "ai" : "aiQuiet"} waiting>
      {props.prepared.label}
    </Button>
  );
}

// Render functions the row calls, not components it draws, so they hold no
// hooks; the lazy verbs hold them.
const HOSTED: HostedComposer = {
  reply: (props: ChannelReplyProps) => (
    <Suspense fallback={<WaitingReply {...props} />}>
      <ChannelReplyAction {...props} />
    </Suspense>
  ),
  relink: (props: RelinkProps) => (
    <Suspense fallback={null}>
      <RelinkModal {...props} />
    </Suspense>
  ),
  // Not lazy: it only docks the composer, and the window loads itself. A wait
  // here would delay every first press, and lose it if the page goes away.
  compose: (props: HostedComposeProps) => (
    <ComposeModal {...props} kind="email" />
  ),
};

/** The composer's verbs for every surface under the shell. */
export function ChannelReplyHost({
  children,
}: Readonly<{ children: ReactNode }>) {
  return (
    <ChannelReplyProvider composer={HOSTED}>{children}</ChannelReplyProvider>
  );
}
