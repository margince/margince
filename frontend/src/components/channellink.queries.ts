// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import {
  isWindowFocused,
  subscribeToWindowFocus,
} from "../design-system/window-focus";
import { useT } from "../i18n";
import { unwrap } from "../lib/problem";
import type { MessengerProvider } from "./messenger/messenger.queries";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type ChannelLinkPatch = components["schemas"]["SetChannelVerbosityRequest"];
type ChannelDeliveryPreview = components["schemas"]["ChannelDeliveryPreview"];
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
// sends a form state older than the one it was pressed on. onLinked runs with
// the mutation, not the caller, because the form that linked unmounts as the
// record turns linked.
export function useLinkChannel(
  record: RecordRef,
  onLinked?: (answer: ChannelLinkState, body: LinkChannelRequest) => void,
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
      onLinked?.(answer, body);
      await qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
    },
  });
}

// The settings write of a linked channel: its two directions, its verbosity,
// and the posting switch the outbound preview confirms.
export function useChannelLinkPatch(onSaved: () => void) {
  const t = useT();
  return useMutation({
    mutationFn: async ({
      record,
      body,
    }: Readonly<{ record: RecordRef; body: ChannelLinkPatch }>) =>
      unwrap(
        await api.PATCH("/channel-links/{record_type}/{id}", {
          ...linkPath(record),
          body,
        }),
        t,
      ),
    onSuccess: onSaved,
  });
}

// Posts go on only for the link and version the member just previewed. A link
// changed since then is refused, so nothing posts to an audience no one saw.
export function enablePostsFrom(
  preview: ChannelDeliveryPreview,
): ChannelLinkPatch {
  return {
    send_crm_updates: true,
    expected_link_id: preview.link_id,
    expected_version: preview.version,
  };
}

// The channels the record can be linked to, read only while the dialog is
// open. The list is the bot's and changes in the chat, never in Margince, so
// every open and every return to the window reads it again.
export function useLinkableChannels(
  record: RecordRef,
  open: boolean,
  provider: MessengerProvider,
) {
  const t = useT();
  const channels = useQuery({
    queryKey: [
      CHANNEL_LINK_KEY,
      "linkable",
      provider,
      record.recordType,
      record.recordId,
    ],
    enabled: open,
    staleTime: 0,
    refetchOnWindowFocus: "always",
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
  const { refetch } = channels;
  // TanStack hears only visibilitychange, which a return from a chat app
  // beside a visible browser never fires; the window's own focus does.
  useEffect(() => {
    if (!open) return;
    let wasFocused = isWindowFocused();
    return subscribeToWindowFocus((focused) => {
      if (focused && !wasFocused) void refetch({ cancelRefetch: false });
      wasFocused = focused;
    });
  }, [open, refetch]);
  return channels;
}
