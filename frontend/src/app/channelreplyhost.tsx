// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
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
const ComposeModal = lazy(async () => ({
  default: (await import("../features/mail/compose")).ComposeModal,
}));

// Render functions the row calls, not components it draws, so they hold no
// hooks; the lazy verbs hold them.
const HOSTED: HostedComposer = {
  reply: (props: ChannelReplyProps) => (
    <Suspense fallback={null}>
      <ChannelReplyAction {...props} />
    </Suspense>
  ),
  relink: (props: RelinkProps) => (
    <Suspense fallback={null}>
      <RelinkModal {...props} />
    </Suspense>
  ),
  compose: (props: HostedComposeProps) => (
    <Suspense fallback={null}>
      <ComposeModal {...props} kind="email" />
    </Suspense>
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
