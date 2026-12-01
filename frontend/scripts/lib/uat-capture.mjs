// How fe-uat.mjs captures one story on a page: render it, read what Storybook
// reported, screenshot it, and judge it.
import { join, relative } from "node:path";
import { SETTLED_EVENTS, storyErrors } from "./story-outcome.mjs";
import {
  EXPECTED_ERROR_TAG,
  hasPlayOf,
  PAINTED,
  paintCensus,
  renderPhase,
  storyOutcome,
  unroutedHints,
  viewportFor,
} from "./uat-page.mjs";

export async function captureStory(
  page,
  { port, story, outDir, theme, repoRoot },
) {
  const started = performance.now();
  const errors = [];
  const pageErrors = [];
  const consoleErrors = [];
  page.removeAllListeners("pageerror");
  page.removeAllListeners("console");
  page.on("pageerror", (e) => pageErrors.push(String(e)));
  // React reports an error a boundary caught through console.error, so a story
  // of that boundary needs the tag to pass. The tag names the one story it
  // excuses, and a play() that throws still fails it.
  const tags = story.tags ?? [];
  const expectsConsoleError = tags.includes(EXPECTED_ERROR_TAG);
  // Set before navigating: a resize after first paint measures a reflow rather
  // than the layout the story is about.
  await page.setViewportSize(viewportFor(tags));
  const warnings = [];
  page.on("console", (m) => {
    if (m.type() === "error") consoleErrors.push(m.text());
    if (m.type() === "warning") warnings.push(m.text());
  });

  await page.goto(
    `http://localhost:${port}/iframe.html?id=${story.id}&viewMode=story&globals=theme:${theme}`,
    {
      waitUntil: "networkidle",
    },
  );
  // A play() whose query rejects reports after the root has painted. So the
  // verdict waits for Storybook's own end of render, not for paint or a delay.
  let settled = true;
  try {
    await page.waitForFunction(
      (events) => {
        const channel = globalThis.__STORYBOOK_ADDONS_CHANNEL__;
        return events.some((event) => channel?.last(event) !== undefined);
      },
      SETTLED_EVENTS,
      { timeout: 30_000 },
    );
  } catch {
    settled = false;
    errors.push(
      `Storybook never reported the story rendered within the render deadline (phase: ${await renderPhase(page)})`,
    );
  }
  const outcome = settled ? await storyOutcome(page) : null;
  const hasPlay = await hasPlayOf(page);
  let rendered = true;
  try {
    // Large histories can still be rendering after the network is idle.
    // Keep a finite visibility deadline separate from network settling.
    await page.waitForSelector(PAINTED, { timeout: 30_000 });
  } catch {
    rendered = false;
    errors.push(
      `the story painted neither a visible #storybook-root child nor an open dialog within the render deadline — ${await paintCensus(page)}`,
    );
  }
  // Effects a story starts on mount, a mocked query resolving say, can still
  // paint after Storybook reports the render done.
  await page.waitForTimeout(250);
  const png = join(outDir, `${story.id}.png`);
  await page.screenshot({ path: png });
  const expectedTheme = await page.evaluate(
    (requested) =>
      globalThis.__STORYBOOK_PREVIEW__?.currentRender?.story?.storyGlobals
        ?.theme ?? requested,
    theme,
  );
  const drawnTheme = await page.getAttribute("html", "data-theme");
  if (drawnTheme !== expectedTheme) {
    errors.push(`theme is ${drawnTheme}, expected ${expectedTheme}`);
  }
  errors.unshift(
    ...storyErrors({ pageErrors, consoleErrors, expectsConsoleError, outcome }),
  );
  const pass = rendered && errors.length === 0;
  if (!pass) errors.push(...unroutedHints(warnings));
  console.log(pass ? `✓ ${story.id}` : `✗ ${story.id} — ${errors.join("; ")}`);
  return {
    id: story.id,
    pass,
    png: relative(repoRoot, png),
    theme: drawnTheme,
    expectedTheme,
    hasPlay,
    ms: Math.round(performance.now() - started),
    errors,
  };
}
