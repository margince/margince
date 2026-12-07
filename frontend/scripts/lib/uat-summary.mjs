// The report a pull request job prints for one fe-uat run: what the diff
// reached, how many stories have a play, what failed and where the time went.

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

// A run that reached no story passes, and says it judged nothing.
const verdictOf = (manifest, stories) => {
  if (!manifest.pass) return "fail";
  if (manifest.skipped) return "skipped, diff too wide";
  return stories.length === 0 ? "skipped, no story reached" : "pass";
};

export function summaryOf(manifest) {
  const stories = Array.isArray(manifest.stories) ? manifest.stories : [];
  const reach = Object.values(manifest.fanOut ?? {});
  const storyFiles = new Set(reach.flat()).size;
  // A capture that threw has no screenshot: it never rendered.
  const threw = stories.filter((story) => story.png === null).length;
  const withPlay = stories.filter((story) => story.hasPlay === true).length;
  const failed = stories.filter((story) => !story.pass);
  const lines = [
    `### Story plays: ${verdictOf(manifest, stories)}`,
    "",
    manifest.skipped
      ? `${reach.length} changed file(s) reach ${storyFiles} story file(s) and ${manifest.skipped.stories} stories: skipped, none captured.`
      : `${reach.length} changed file(s) reach ${storyFiles} story file(s) and ${stories.length} stories: ${stories.length - threw} captured, ${threw} threw before a capture, ${withPlay} have a play.`,
    `Build ${seconds(manifest.seconds?.build)}, render ${seconds(manifest.seconds?.capture)} on ${manifest.workers ?? 0} worker(s).`,
  ];
  if (manifest.skipped) {
    const { stories: reached, limit } = manifest.skipped;
    lines.push(
      "",
      `The diff reaches ${reached} stories, above the limit of ${limit} that fits this job's time. No play ran; the daily every-story job renders them.`,
    );
  }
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
      "Story files the diff reached that rendered no story",
      (manifest.unrendered ?? []).map((path) => `- \`${path}\``),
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
