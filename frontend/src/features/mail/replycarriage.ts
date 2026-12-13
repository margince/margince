// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useProviderCarriage,
  useProviderLabel,
} from "../../lib/channelproviders";
import { type CarriageViolation, carriageViolations } from "./carriage";
import type { ChosenFile } from "./composeattachments";

/**
 * The provider a channel reply goes out on: the answered message's own, however
 * the composer was opened, else the transport the reader picked. None for mail.
 */
export function replyProvider(
  isChannelReply: boolean,
  anchor: Readonly<{ channel_provider?: string | null }> | undefined,
  channel: Readonly<{ id: string }> | undefined,
): string | undefined {
  if (!isChannelReply) return undefined;
  return anchor?.channel_provider ?? channel?.id;
}

export type ReplyCarriage = Readonly<{
  blocks: readonly CarriageViolation[];
  takesFiles: boolean;
  channel?: string;
}>;

/**
 * Where this message breaks its channel's published carriage bounds, and
 * whether the channel takes files at all. Mail and an unnamed provider get no
 * blocks. The dispatcher's `carriageRefusal` decides; this warns before Send.
 * A channel reply offers files only once the directory says its channel takes
 * them. A read still out or refused shows no paperclip, whose file would park.
 */
export function useReplyCarriage(
  isChannelReply: boolean,
  provider: string | undefined,
  files: readonly ChosenFile[],
  body: string,
  enabled = true,
): ReplyCarriage {
  // Mail names no provider, so it reads no directory.
  const reads = enabled && provider !== undefined;
  const carriageFor = useProviderCarriage(reads);
  const labelFor = useProviderLabel(reads);
  const carriage = provider ? carriageFor(provider) : undefined;
  return {
    blocks: carriage ? carriageViolations(carriage, files, body) : [],
    takesFiles: isChannelReply ? carriage?.carries === true : true,
    channel: provider ? labelFor(provider) : undefined,
  };
}
