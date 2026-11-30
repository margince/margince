import { vi } from "vitest";
import type { components } from "../../api/schema";
import type { RecordTimeline } from "../../design-system/recordtimeline";

type Activity = components["schemas"]["Activity"];

// A loaded thread over the given activities, for a card that reads one.
export function timeline(
  activities: Activity[],
  hasNextPage = false,
): RecordTimeline {
  return {
    activities,
    hasNextPage,
    isFetchingNextPage: false,
    fetchNextPage: vi.fn(),
    isPending: false,
    isSuccess: true,
    isError: false,
    refetch: vi.fn(),
  };
}
