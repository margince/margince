// How the every-story render splits across runners, and how the shards' own
// manifests add back up to one verdict on every story.

import { createHash } from "node:crypto";
import { partition } from "./partition.ts";
import { stable } from "./stable.mjs";
import { ALL_STORIES_FLAG } from "./uat-scope.mjs";

export const SHARD_FLAG = "--shard";

// A diff run's scope already fits one runner, so only --all-stories splits.
export function shardFor(argv) {
  const at = argv.indexOf(SHARD_FLAG);
  const joined = argv.find((arg) => arg.startsWith(`${SHARD_FLAG}=`));
  if (at === -1 && joined === undefined) return null;
  const value = joined?.slice(SHARD_FLAG.length + 1) ?? argv[at + 1] ?? "";
  const match = /^([1-9]\d*)\/([1-9]\d*)$/.exec(value);
  if (!match || Number(match[1]) > Number(match[2])) {
    throw new Error(`${SHARD_FLAG} takes i/n with 1 <= i <= n, got "${value}"`);
  }
  if (!argv.includes(ALL_STORIES_FLAG)) {
    throw new Error(`${SHARD_FLAG} splits only an ${ALL_STORIES_FLAG} run`);
  }
  return { index: Number(match[1]), count: Number(match[2]) };
}

function digestOf(ids) {
  return createHash("sha256")
    .update([...ids].sort(stable).join("\n"))
    .digest("hex");
}

// The whole set a shard was cut from. Shards that agree on it split one index.
export function censusOf(stories) {
  return {
    total: stories.length,
    digest: digestOf(stories.map((story) => story.id)),
  };
}

// No story has a measured cost yet, so each weighs the same and the counts
// differ by at most one.
export function storiesOfShard(stories, shard) {
  if (shard === null) return stories;
  const slices = partition(
    new Map(stories.map((story) => [story.id, 1])),
    shard.count,
  );
  const mine = new Set(slices[shard.index - 1]);
  return stories.filter((story) => mine.has(story.id));
}

// A manifest cut short reads as one with no stories, never as a TypeError.
// A record with no id is no story; recordProblems names it.
const isStory = (story) => typeof story?.id === "string" && story.id.length > 0;
const storiesOf = (m) =>
  (Array.isArray(m.stories) ? m.stories : []).filter(isStory);

// A manifest the shard set has no place for, or a record that names no story,
// would otherwise drop out of the census without a word.
function recordProblems(manifests, count) {
  const problems = [];
  for (const m of manifests) {
    const index = m.shard?.index;
    if (count && !(Number.isInteger(index) && index >= 1 && index <= count)) {
      problems.push(`shard ${index}/${count} is outside the shard set`);
    }
    if (Array.isArray(m.stories) && !m.stories.every(isStory)) {
      problems.push(`shard ${index}/${count} left a story record with no id`);
    }
  }
  return problems;
}

function partitionProblems(manifests) {
  const count = manifests[0].shard?.count;
  const census = manifests[0].census;
  const problems = manifests
    .filter((m) => !Array.isArray(m.stories))
    .map(
      (m) =>
        `shard ${m.shard?.index}/${m.shard?.count} left a manifest with no story list`,
    );
  if (manifests.some((m) => m.shard?.count !== count || !count)) {
    problems.push("the shards do not agree on how many shards there are");
  } else if (!Number.isInteger(count) || count < 1) {
    problems.push(`the shard count ${count} is not a whole number of shards`);
  }
  if (manifests.some((m) => !census || m.census?.digest !== census.digest)) {
    problems.push("the shards split different story indexes");
  }
  problems.push(...recordProblems(manifests, count));
  for (let index = 1; index <= (count ?? 0); index++) {
    const held = manifests.filter((m) => m.shard?.index === index);
    if (held.length !== 1) {
      problems.push(`shard ${index}/${count} left ${held.length} manifests`);
    } else if (storiesOf(held[0]).length === 0) {
      problems.push(`shard ${index}/${count} rendered no story`);
    }
  }
  const ids = manifests.flatMap((m) => storiesOf(m).map((story) => story.id));
  const seen = new Set();
  const twice = ids.filter((id) => seen.has(id) || !seen.add(id));
  if (twice.length)
    problems.push(`rendered in two shards: ${twice.join(", ")}`);
  // The digest covers the count too: a doubled or a missing id changes it.
  if (census && digestOf(ids) !== census.digest) {
    problems.push(
      `the shards rendered ${ids.length} stories that are not the ${census.total} the build registers`,
    );
  }
  return problems;
}

// A shard that ran short, or shards that missed a story between them, fail
// the whole: a smaller census must never read as a clean one.
export function shardsVerdict(manifests) {
  if (manifests.length === 0) {
    return { problems: ["no shard left a manifest"], failed: [] };
  }
  const problems = partitionProblems(manifests);
  for (const m of manifests.filter((m) => m.pass !== true)) {
    problems.push(
      `shard ${m.shard?.index}/${m.shard?.count} failed its own verdict`,
    );
  }
  const failed = manifests.flatMap((m) =>
    storiesOf(m).filter((story) => story.pass !== true),
  );
  return { problems, failed };
}
