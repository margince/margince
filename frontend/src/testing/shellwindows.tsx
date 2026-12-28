// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { ChannelReplyHost } from "../app/channelreplyhost";
import { WindowHost } from "../app/windowhost";

/** Serves a part the composer, the task window and the email drawer, as App does. */
export function ShellWindows({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <ChannelReplyHost>
      <WindowHost>{children}</WindowHost>
    </ChannelReplyHost>
  );
}
