// The report a pull request job prints for one fe-uat run: what the diff
// reached, how many stories ran a play, what failed and where the time went.

const SLOWEST = 5;

const seconds = (value) => `${(value ?? 0).toFixed(1)} s`;
// A page error carries its stack; the manifest keeps it, and the report needs
// only the message.
const firstLine = (text) => String(text).split("\n")[0];

// Slowest first, so the list names what a wider diff would pay for most.
export function slowestStories(stories, count = SLOWEST) {
  return stories
    .filter((story) => typeof story.ms === "number")
    .sort((a, b) => b.ms - a.ms || a.id.localeCompare(b.id))
    .slice(0, count);
}

const listed = (heading, items) =>
  items.length === 0 ? [] : ["", `**${heading}**`, "", ...items];

export function summaryOf(manifest) {
  const stories = Array.isArray(manifest.stories) ? manifest.stories : [];
  const reach = Object.values(manifest.fanOut ?? {});
  const storyFiles = new Set(reach.flat()).size;
  const played = stories.filter((story) => story.played === true).length;
  const failed = stories.filter((story) => !story.pass);
  const lines = [
    `### Story plays: ${manifest.pass ? "pass" : "fail"}`,
    "",
    `${reach.length} changed file(s) reach ${storyFiles} story file(s): ${stories.length} stories rendered, ${played} of them ran a play.`,
    `Build ${seconds(manifest.seconds?.build)}, render ${seconds(manifest.seconds?.capture)} on ${manifest.workers ?? 0} worker(s).`,
  ];
  if (manifest.heldToDiff) {
    lines.push(
      "",
      "The diff changes shared Storybook configuration, which reaches every story. This run kept to what the diff imports; the daily every-story job renders the rest.",
    );
  }
  return [
    ...lines,
    ...listed(
      "Failed",
      failed.map(
        (story) =>
          `- \`${story.id}\`: ${firstLine(story.errors?.[0] ?? "no error recorded")}`,
      ),
    ),
    ...listed(
      "Story files the build did not register",
      (manifest.unresolved ?? []).map((path) => `- \`${path}\``),
    ),
    ...listed(
      "Changed components no story renders",
      (manifest.missing ?? []).map(({ component }) => `- \`${component}\``),
    ),
    ...listed(
      "Slowest",
      slowestStories(stories).map(
        (story) => `- \`${story.id}\`: ${seconds(story.ms / 1000)}`,
      ),
    ),
  ].join("\n");
}
