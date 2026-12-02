import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import type { components } from "../../api/schema";
import { meetingBriefQuery } from "../../lib/meetingbriefquery";

type WorklistItem = components["schemas"]["WorklistItem"];

// The meetings near the top of the list are the ones a rep opens next. Each
// warm costs a model call, so only these few are written ahead.
const WARMED_MEETINGS = 3;

// A warmed brief stays fresh this long, so opening it does not ask again.
const WARM_FOR_MS = 5 * 60 * 1000;

/** The meetings, in list order, whose brief a row on the list opens. */
export function meetingsToWarm(queue: readonly WorklistItem[]): string[] {
  const out: string[] = [];
  for (const item of queue) {
    const meeting = item.move?.activity_id;
    if (item.move?.action !== "open_meeting_brief" || !meeting) continue;
    if (!out.includes(meeting)) out.push(meeting);
    if (out.length === WARMED_MEETINGS) break;
  }
  return out;
}

/**
 * Writes the briefs of the meetings near the top of the list ahead of time,
 * so opening one from the list shows the model's brief at once.
 */
export function useWarmMeetingBriefs(queue: readonly WorklistItem[]): void {
  const queryClient = useQueryClient();
  const warmed = meetingsToWarm(queue).join(",");
  useEffect(() => {
    for (const meeting of warmed.split(",").filter(Boolean)) {
      void queryClient.prefetchQuery({
        ...meetingBriefQuery(meeting),
        staleTime: WARM_FOR_MS,
      });
    }
  }, [warmed, queryClient]);
}
