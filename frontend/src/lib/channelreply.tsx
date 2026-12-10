// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import type { components } from "../api/schema";
import type { RelinkKind } from "./recordtargets";

/**
 * What a surface outside mail hands the composer's Reply on a chat message.
 * The shell hosts the Reply (`app/channelreplyhost.tsx`), so such a surface
 * offers it without importing the composer.
 */
export type ChannelReplyProps = Readonly<{
  activityId: string;
  kind: components["schemas"]["Activity"]["kind"];
  channelProvider?: string;
  entityType: RelinkKind;
  entityId: string;
  contactId?: string;
  businessReply?: components["schemas"]["ActivityBusinessReply"];
  onSent?: () => void;
}>;

export type ChannelReply = (props: ChannelReplyProps) => ReactNode;

const ChannelReplyContext = createContext<ChannelReply | null>(null);

/** The hosted Reply, or null where no shell hosts one. */
export function useChannelReply(): ChannelReply | null {
  return useContext(ChannelReplyContext);
}

export function ChannelReplyProvider({
  reply,
  children,
}: Readonly<{ reply: ChannelReply; children: ReactNode }>) {
  return (
    <ChannelReplyContext.Provider value={reply}>
      {children}
    </ChannelReplyContext.Provider>
  );
}
