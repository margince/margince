// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";

export const ROOM_BRIEF_PREFIX = ["deal-room-brief"] as const;

export function roomBriefKey(roomId: string) {
  return [...ROOM_BRIEF_PREFIX, roomId] as const;
}

export function participantsKey(roomId: string) {
  return ["deal-room-participants", roomId] as const;
}

/** The rooms one contact can enter, for every contact. */
export const ROOMS_OF_PREFIX = ["deal-rooms-of"] as const;

// Every read of "who sits where" (the room's roster and brief, and the contact
// page's room list) goes stale together when a seat changes.
export function refreshSeats(queryClient: QueryClient, roomId: string) {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: participantsKey(roomId) }),
    queryClient.invalidateQueries({ queryKey: ROOMS_OF_PREFIX }),
    queryClient.invalidateQueries({ queryKey: roomBriefKey(roomId) }),
  ]);
}
