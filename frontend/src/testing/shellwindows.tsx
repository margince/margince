// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { ChannelReplyHost } from "../app/channelreplyhost";
import { WindowHost } from "../app/windowhost";
import { WorklistHost } from "../app/worklisthost";

/** Serves the composer, the hosted windows and the Worklist's views, as App does. */
export function ShellWindows({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <ChannelReplyHost>
      <WindowHost>
        <WorklistHost>{children}</WorklistHost>
      </WindowHost>
    </ChannelReplyHost>
  );
}
