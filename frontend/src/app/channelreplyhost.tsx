// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { lazy } from "../i18n/lazy";
import {
  type ChannelReplyProps,
  ChannelReplyProvider,
} from "../lib/channelreply";

// The composer loads only once a Reply is drawn, as the shell's other
// composer host does.
const ChannelReplyAction = lazy<ChannelReplyProps>(async () => ({
  default: (await import("../features/mail/compose")).ChannelReplyAction,
}));

// A render function the row calls, not a component it draws, so it holds no
// hooks; the lazy Reply holds them.
function hostedReply(props: ChannelReplyProps) {
  return (
    <Suspense fallback={null}>
      <ChannelReplyAction {...props} />
    </Suspense>
  );
}

/** The composer's Reply for every surface under the shell. */
export function ChannelReplyHost({
  children,
}: Readonly<{ children: ReactNode }>) {
  return (
    <ChannelReplyProvider reply={hostedReply}>{children}</ChannelReplyProvider>
  );
}
