// How many stories a diff run may render before it skips instead. Kept out of
// the gate so the rule can be asserted.

export function storyLimit(override) {
  if (override === undefined || override === "") return null;
  const limit = /^[1-9]\d*$/.test(override) ? Number(override) : NaN;
  if (!Number.isSafeInteger(limit)) {
    throw new Error(
      `FE_UAT_MAX_STORIES must be a positive integer, got "${override}"`,
    );
  }
  return limit;
}

// Only a diff run is cut short: an every-story run is the daily job's, and it
// splits into shards instead.
export function skipFor({ scope, stories, limit }) {
  if (scope !== "diff" || limit === null || stories <= limit) return null;
  return { stories, limit };
}
