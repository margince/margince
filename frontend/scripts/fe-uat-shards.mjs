// Usage: node frontend/scripts/fe-uat-shards.mjs <directory>
// One every-story verdict out of the manifests that the shards of
// `make fe-uat ARGS="--all-stories --shard i/n"` left in <directory>.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { shardsVerdict } from "./lib/uat-shards.mjs";

const directory = process.argv[2];
if (!directory) {
  console.error("usage: node frontend/scripts/fe-uat-shards.mjs <directory>");
  process.exit(2);
}
// A missing directory is a run whose shards uploaded nothing: zero manifests.
const names = existsSync(directory)
  ? readdirSync(directory, { recursive: true }).filter((name) =>
      name.endsWith(".json"),
    )
  : [];
const manifests = [];
const unreadable = [];
for (const name of names) {
  try {
    const manifest = JSON.parse(readFileSync(join(directory, name), "utf8"));
    if (
      typeof manifest !== "object" ||
      manifest === null ||
      Array.isArray(manifest)
    ) {
      throw new Error("it holds no JSON object");
    }
    manifests.push(manifest);
  } catch (error) {
    unreadable.push(`${name} is no readable manifest: ${error.message}`);
  }
}

const verdict = shardsVerdict(manifests);
const { failed } = verdict;
const problems = [...unreadable, ...verdict.problems];
for (const story of failed) {
  console.log(`✗ ${story.id} — ${(story.errors ?? []).join("; ")}`);
}
for (const problem of problems)
  console.error(`fe-uat shards FAIL — ${problem}`);
if (problems.length > 0 || failed.length > 0) process.exit(1);
const total = manifests[0].census.total;
console.log(
  `fe-uat shards OK — ${total} stories over ${manifests.length} shards, each rendered once and clean`,
);
