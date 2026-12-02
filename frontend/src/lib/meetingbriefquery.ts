import { api } from "../api/client";
import { unwrap } from "./problem";

/**
 * The meeting brief read, as one query the drawer and anything that warms it
 * share. One key means a brief warmed elsewhere opens from the cache.
 *
 * `withoutModel` asks for the records-only brief, which answers at the speed
 * of the reads.
 */
export function meetingBriefQuery(
  activityId: string,
  projectId = "",
  withoutModel = false,
) {
  return {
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
