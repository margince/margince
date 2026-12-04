// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useRef, useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import type { RecordPickerCandidate } from "../../../design-system/recordpicker";
import { unwrap } from "../../../lib/problem";

// Opening a Deal Room as a copy of another deal's room: which rooms the picker
// offers, and the welcome the copy would take.

type SearchHit = components["schemas"]["SearchResponse"]["data"][number];

// How many rooms the picker offers.
const ROOMS_TO_COPY = 10;

// readWelcome is the picked room's welcome message, "" for none, and null for
// a room that could not be read.
async function readWelcome(roomId: string): Promise<string | null> {
  const { data } = await api.GET("/deal-rooms/{id}", {
    params: { path: { id: roomId } },
  });
  return data ? (data.welcome_message ?? "") : null;
}

// CopiedWelcome is the welcome of the room picked to copy, as the rep reviews
// it. The read answers for the room it was asked for and no other.
export type CopiedWelcome = Readonly<{
  roomId: string;
  state: "reading" | "ready" | "failed";
  text: string;
}>;

// useCopiedWelcome reads the welcome of the room picked to copy. Only the
// latest read settles, even for the same room. A read that comes back after a
// newer read or pick, or a cleared pick, is dropped. So it never overwrites
// the rep's edit or a newer answer.
export function useCopiedWelcome() {
  const [welcome, setWelcome] = useState<CopiedWelcome | null>(null);
  const latest = useRef(0);
  const read = useCallback((roomId: string) => {
    const asked = ++latest.current;
    setWelcome({ roomId, state: "reading", text: "" });
    const settle = (text: string | null) => {
      if (asked !== latest.current) return;
      setWelcome(
        text === null
          ? { roomId, state: "failed", text: "" }
          : { roomId, state: "ready", text },
      );
    };
    readWelcome(roomId).then(settle, () => settle(null));
  }, []);
  const edit = useCallback(
    (text: string) =>
      setWelcome((current) => (current ? { ...current, text } : current)),
    [],
  );
  const clear = useCallback(() => {
    latest.current++;
    setWelcome(null);
  }, []);
  return { welcome, read, edit, clear };
}

// otherDealsRooms are the hits that are rooms on a deal other than dealId.
function otherDealsRooms(
  hits: SearchHit[],
  dealId: string,
): RecordPickerCandidate[] {
  return hits
    .filter((hit) => hit.type === "deal_room" && hit.deal_id !== dealId)
    .map((hit) => ({
      id: hit.id,
      name: hit.title ?? "",
      ...(hit.snippet ? { detail: hit.snippet } : {}),
    }));
}

// The rooms a reader may copy: those found by title, except this deal's own.
// The search cannot leave a deal out, so pages are read until enough remain or
// the search has none left. A cursor seen before ends the reading too.
export function useRoomsToCopy(dealId: string) {
  return useCallback(
    async (q: string): Promise<RecordPickerCandidate[]> => {
      const rooms: RecordPickerCandidate[] = [];
      const seen = new Set<string>();
      let cursor: string | undefined;
      do {
        const found = unwrap(
          await api.GET("/search", {
            params: {
              query: { q, types: ["deal_room"], limit: ROOMS_TO_COPY, cursor },
            },
          }),
        );
        rooms.push(...otherDealsRooms(found.data, dealId));
        cursor = found.page.has_more
          ? (found.page.next_cursor ?? undefined)
          : undefined;
        if (cursor && seen.has(cursor)) break;
        if (cursor) seen.add(cursor);
      } while (cursor && rooms.length < ROOMS_TO_COPY);
      return rooms.slice(0, ROOMS_TO_COPY);
    },
    [dealId],
  );
}
