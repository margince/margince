// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { useT } from "../i18n";
import { unwrap } from "../lib/problem";
import type { MessengerProvider } from "./messenger/messenger.queries";

type ChannelInvites = components["schemas"]["ChannelInvites"];
type LinkableChannel = components["schemas"]["LinkableChannel"];
type LinkChannelRequest = components["schemas"]["LinkChannelRequest"];
type RecordType = components["schemas"]["ChannelLinkRecordType"];

export type RecordRef = Readonly<{ recordType: RecordType; recordId: string }>;

// A deal and its project can share a link, so a change invalidates both reads.
export const CHANNEL_LINK_KEY = "channel-link";

export function linkPath({ recordType, recordId }: RecordRef) {
  return { params: { path: { record_type: recordType, id: recordId } } };
}

// The link verb both ways in: create posts no channel name, existing posts the
// one the reader typed. Each caller passes the whole request, so a click never
// sends a form state older than the one it was pressed on.
export function useLinkChannel(
  record: RecordRef,
  onCreated?: (invites: ChannelInvites | null) => void,
) {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: LinkChannelRequest) =>
      unwrap(
        await api.POST("/channel-links/{record_type}/{id}", {
          ...linkPath(record),
          body,
        }),
        t,
      ),
    onSuccess: async (answer, body) => {
      if (body.mode === "create") onCreated?.(answer.invites ?? null);
      await qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
    },
  });
}

// The channels the record can be linked to. It is read only while the dialog
// is open, because the list is the bot's and changes in the chat.
export function useLinkableChannels(
  record: RecordRef,
  open: boolean,
  provider: MessengerProvider,
) {
  const t = useT();
  return useQuery({
    queryKey: [
      CHANNEL_LINK_KEY,
      "linkable",
      provider,
      record.recordType,
      record.recordId,
    ],
    enabled: open,
    queryFn: async (): Promise<LinkableChannel[]> =>
      unwrap(
        await api.GET("/channel-links/{record_type}/{id}/channels", {
          params: {
            path: { record_type: record.recordType, id: record.recordId },
            query: { provider },
          },
        }),
        t,
      ).channels,
  });
}
