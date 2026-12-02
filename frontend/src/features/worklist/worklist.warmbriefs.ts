import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import type { components } from "../../api/schema";
import { meetingBriefQuery } from "../../lib/meetingbriefquery";

type WorklistItem = components["schemas"]["WorklistItem"];
type WorklistScope = components["schemas"]["Worklist"]["scope"];

// The meetings near the top of the list are the ones a rep opens next. Each
// warm costs a model call, so only these few are written ahead.
const WARMED_MEETINGS = 3;

/** The meetings, in list order, whose brief a row on the list opens. */
export function meetingsToWarm(queue: readonly WorklistItem[]): string[] {
  const out: string[] = [];
  for (const item of queue) {
    const meeting = item.move?.activity_id;
    if (item.move?.action !== "open_meeting_brief" || !meeting) continue;
    // A blocked move cannot open its brief, so warming it only spends a call.
    if (item.move.blocked_reason) continue;
    if (!out.includes(meeting)) out.push(meeting);
    if (out.length === WARMED_MEETINGS) break;
  }
  return out;
}

/**
 * Writes the briefs of the meetings near the top of the reader's own list
 * ahead of time, so opening one shows the model's brief at once. A team or
 * colleague's list is not warmed. Those meetings are not the reader's to open
 * next, and each warm costs a model call.
 */
export function useWarmMeetingBriefs(
  queue: readonly WorklistItem[],
  scope: WorklistScope,
  owner: string,
): void {
  const queryClient = useQueryClient();
  const ownList = scope === "mine" && owner === "";
  const warmed = ownList ? meetingsToWarm(queue).join(",") : "";
  useEffect(() => {
    for (const meeting of warmed.split(",").filter(Boolean)) {
      void queryClient.prefetchQuery(meetingBriefQuery(meeting));
    }
  }, [warmed, queryClient]);
}
