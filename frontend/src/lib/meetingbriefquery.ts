import { api } from "../api/client";
import { unwrap } from "./problem";

/**
 * The meeting brief read, as one query the drawer and anything that warms it
 * share. One key means a brief warmed elsewhere opens from the cache.
 *
 * `withoutModel` asks for the records-only brief, which answers at the speed
 * of the reads.
 */
// A brief stays fresh this long in the client, so one warmed from the Worklist
// opens without asking again. The server reuses the model's answer for longer.
const BRIEF_FRESH_MS = 5 * 60 * 1000;

export function meetingBriefQuery(
  activityId: string,
  projectId = "",
  withoutModel = false,
) {
  return {
    staleTime: BRIEF_FRESH_MS,
    queryKey: withoutModel
      ? ["meetingBrief", activityId, projectId, "without-model"]
      : ["meetingBrief", activityId, projectId],
    queryFn: async () =>
      unwrap(
        await api.GET("/activities/{id}/meeting-brief", {
          params: {
            path: { id: activityId },
            query: {
              ...(projectId ? { project_id: projectId } : {}),
              ...(withoutModel ? { without_model: true } : {}),
            },
          },
        }),
      ),
  };
}
