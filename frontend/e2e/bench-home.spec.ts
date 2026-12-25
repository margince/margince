import { mkdir, writeFile } from "node:fs/promises";
import { dirname } from "node:path";
import {
  expect,
  type Locator,
  type Page,
  type Request,
  test,
} from "@playwright/test";
import { HOME_DAY_TIMING } from "../src/features/brief/elementtiming";
import { de } from "../src/i18n/de";
import { type JourneyMark, journeyMarkName } from "../src/lib/journeymarks";
import type { RetainedAnswer } from "../src/testing/homeanswers.judge";
import {
  type Answer,
  budgetSamples,
  degradedReasons,
  expectationFrom,
  framesLostAfterReturn,
  HOME_READS,
  type Journey,
  longestLoss,
  outcomeOf,
  readerFrom,
  readOf,
  tally,
  type Vitals,
  type VitalsMode,
  vitalsP95,
  vitalsQuantile,
  vitalsReasons,
} from "../src/testing/homejourney.judge";
import { nearestRank } from "../src/testing/quantile";
import {
  AnswerLog,
  DAY_ROOT,
  fixedProfile,
  HOME_TOP,
  holdHomeRead,
  homeFetches,
  journeyMarks,
  probeClick,
  recordVitals,
  settledVitals,
  startJourney,
  watchScreen,
} from "./homejourney";
import { HomePhaseLog } from "./homephases";
import { refocusStaleHome } from "./homevisibility";

/**
 * R01 and R07 on a production build against a live api (`make bench-home`).
 *
 * Three journeys, each repeated SAMPLES times:
 *  - load: a full page load of Home in a signed-in browser. The app starts
 *    cold, the browser cache stays warm. Budgets: useful p95 2 s, complete
 *    p95 2.5 s, and the day and the reader's greeting on screen.
 *  - return: from Home to Contacts and back through the rail, in one
 *    document. Budget: useful again p95 200 ms, and the day never leaves the
 *    screen once it is back.
 *  - refresh: age the cache's Date.now input past its freshness window, then
 *    emit a hidden/visible transition; performance time stays native.
 *    The day's answer is held while the queue button is clicked, so every
 *    click lands during the refetch. The day stays on screen for the same
 *    reader throughout, and the button answers within 200 ms at p95.
 *
 * The times are the app's own journey marks (src/lib/journeymarks.ts). Every
 * journey is also judged by the answers the page was sent
 * (src/testing/homejourney.judge.ts). A journey whose sections answered with
 * a gap counts as degraded, never as complete. A failed or timed-out
 * journey is counted as such, never as a latency.
 *
 * A fourth case repeats full loads under a fixed CPU and network profile.
 * It judges native LCP, Home's day content paint (Element Timing), and CLS.
 * `BENCH_HOME_PROFILE=ci` limits the per-PR run to fewer vitals samples.
 */

const PROFILE = process.env.BENCH_HOME_PROFILE ?? "";
if (PROFILE !== "" && PROFILE !== "ci") {
  throw new Error(`BENCH_HOME_PROFILE=${PROFILE}: only "ci" or unset`);
}
const CI_PROFILE = PROFILE === "ci";
const SAMPLES = Number(process.env.BENCH_HOME_SAMPLES ?? (CI_PROFILE ? 5 : 20));
const EXPECTED = expectationFrom(process.env.BENCH_HOME_EXPECT ?? "work");
const LOAD_BUDGET_MS = { "home:useful": 2_000, "home:complete": 2_500 };
const RETURN_BUDGET_MS = 200;
const INTERACTION_BUDGET_MS = 200;
const DRAWER_BUDGET_MS = 100;
const JOURNEY_TIMEOUT_MS = 15_000;
const HOME_MARKS: JourneyMark[] = [
  "home:useful",
  "home:complete",
  "home:degraded",
  "home:failed",
];

// CSS for what runs inside the page (the frame sampler, the click probe),
// where a role query does not exist. "The day is on screen" is the first deal
// of a day with work, or the empty Deals section of a reader who has none.
// The Worklist opens from the lead's primary button; a quiet day without one
// opens it from the paper's foot.
const DAY_ON_SCREEN = EXPECTED.work
  ? "#home-deals .daily-deal"
  : "#home-deals .surfacestate-empty";
const QUEUE_BUTTON =
  ".daily-lead-go button.btn-primary, .daily-colophon-links button:last-child";
const QUEUE_OPEN = '[role="dialog"]';
const HOME_LINK = 'nav a[href="/#/home"]';

// Roles and labels for what the bench presses, in the German the browser runs
// in. A rail entry is found by its aria-label, because the agent panel inside
// the same landmark can hold a link with the same text.
const railLink = (page: Page, name: string) =>
  page
    .getByRole("navigation", { name: de["shell.railAria"] })
    .getByLabel(name, { exact: true });
const awayLink = (page: Page) => railLink(page, de["nav.contacts"]);
const homeLink = (page: Page) => railLink(page, de["nav.brief"]);
const queueButton = (page: Page, open: boolean): Locator =>
  page.locator(open ? QUEUE_OPEN : QUEUE_BUTTON).first();

type Reader = { id: string; greeting: string | null };
const phaseLogs = new WeakMap<Page, HomePhaseLog>();
test.afterEach(async ({ page }) => {
  await phaseLogs.get(page)?.close();
});

// One worker, in order, and a failed journey does not skip the next: each
// journey's numbers are worth reading whatever the one before it did.
test.describe.configure({ mode: "default" });

async function signIn(page: Page): Promise<Reader> {
  const response = await page.request.post("/v1/auth/login", {
    data: {
      email: process.env.BENCH_HOME_EMAIL ?? "admin@demo.test",
      password: process.env.BENCH_HOME_PASSWORD ?? "demo-password-123",
    },
  });
  expect(response.ok(), `sign-in answered ${response.status()}`).toBe(true);
  await finishOnboarding(page);
  const me = await page.request.get("/v1/me");
  expect(me.ok(), `reading the signed-in reader answered ${me.status()}`).toBe(
    true,
  );
  return readerFrom(await me.json());
}

// A seeded account has never walked the onboarding wizard, and the app shows
// the wizard instead of Home until its state says complete.
async function finishOnboarding(page: Page) {
  const state = await page.request.get("/v1/onboarding/state");
  if (state.ok()) return;
  expect(state.status(), "reading the onboarding state").toBe(404);
  const finished = await page.request.put("/v1/onboarding/state", {
    headers: { "Idempotency-Key": `bench-home-${Date.now()}` },
    data: {
      expected_version: 0,
      step: "complete",
      source_mode: null,
      company_draft: {},
      selected_fact_keys: [],
      voice_skipped: true,
      connect_skipped: true,
    },
  });
  expect(
    finished.ok(),
    `finishing onboarding answered ${finished.status()}`,
  ).toBe(true);
}

/** Opens a signed-in page whose first load has filled the browser cache. */
async function warmHome(
  page: Page,
): Promise<{ reader: Reader; log: AnswerLog; phases: HomePhaseLog | null }> {
  // The default buffer of 250 entries fills with the bundle's own files before
  // the home read is made.
  await page.addInitScript(() =>
    performance.setResourceTimingBufferSize(5_000),
  );
  const reader = await signIn(page);
  const phases =
    process.env.BENCH_HOME_PHASES === "off"
      ? null
      : await HomePhaseLog.install(page);
  if (phases) phaseLogs.set(page, phases);
  const log = new AnswerLog(page, phases ?? undefined, reader.id);
  await loadHome(page, log, reader, 0, phases);
  return { reader, log, phases };
}

/** Waits until mark journey `id` has set a final Home mark; false on timeout. */
async function settledMarks(page: Page, id: string): Promise<boolean> {
  const final = async () => {
    const marks = await journeyMarks(page, id, HOME_MARKS);
    return (
      marks["home:complete"] ?? marks["home:degraded"] ?? marks["home:failed"]
    );
  };
  return expect
    .poll(final, { timeout: JOURNEY_TIMEOUT_MS })
    .toBeDefined()
    .then(
      () => true,
      () => false,
    );
}

/**
 * The answers of `journey`, once every Home read has answered and no retry of
 * it is due. On a timeout the judgement names each read that never answered.
 */
async function answersOf(
  log: AnswerLog,
  journey: string,
  retain = false,
): Promise<Answer[]> {
  await expect
    .poll(() => log.settled(journey, HOME_READS, retain), {
      timeout: JOURNEY_TIMEOUT_MS,
    })
    .toBe(true)
    .catch(() => undefined);
  return log.close(journey, retain);
}

/** Whether the day and the reader's greeting are on screen right now. */
async function screenReasons(page: Page, reader: Reader): Promise<string[]> {
  const reasons: string[] = [];
  if (!(await page.locator(DAY_ON_SCREEN).first().isVisible()))
    reasons.push("the day was not on screen");
  const glance = (await page.locator(HOME_TOP).textContent()) ?? "";
  if (reader.greeting !== null && !glance.includes(reader.greeting))
    reasons.push("the greeting did not name the reader");
  return reasons;
}

function judged(
  marks: Partial<Record<JourneyMark, number>>,
  settled: boolean,
  _answers: Answer[],
  reasons: string[],
  from: number,
): Journey {
  if (marks["home:degraded"] !== undefined)
    reasons.push("the page marked itself degraded");
  const times: Record<string, number> = {};
  for (const [mark, at] of Object.entries(marks)) {
    times[mark] = Math.round(at - from);
  }
  const reached = {
    useful: marks["home:useful"] !== undefined,
    failed: marks["home:failed"] !== undefined,
  };
  return {
    outcome: outcomeOf(reached, settled, reasons),
    times,
    reasons,
  };
}

/** One full load of Home, read back as the marks it set and what it got. */
async function loadHome(
  page: Page,
  log: AnswerLog,
  reader: Reader,
  sample: number,
  phases: HomePhaseLog | null,
  deferPhase = false,
): Promise<Journey> {
  const journey = `load-${sample}`;
  log.begin(journey);
  // A query that changes per sample forces a real document load; the same URL
  // again would be a same-document navigation that keeps the running app.
  await page.goto(`/?bench=${sample}`);
  const settled = await settledMarks(page, "");
  const answers = await answersOf(log, journey);
  const reasons = [
    ...degradedReasons(answers, EXPECTED, reader.id),
    ...(await screenReasons(page, reader)),
  ];
  const marks = await journeyMarks(page, "", HOME_MARKS);
  const result = judged(marks, settled, answers, reasons, 0);
  if (!deferPhase) await attachPhases(phases, journey, marks, result);
  return result;
}

/** From Home to Contacts and back through the rail, in the same document. */
async function returnHome(
  page: Page,
  log: AnswerLog,
  reader: Reader,
  sample: number,
  phases: HomePhaseLog | null,
): Promise<Journey> {
  const away = `away-${sample}`;
  log.begin(away);
  await awayLink(page).click();
  await expect(page.locator(DAY_ROOT)).toHaveCount(0);
  const journey = `return-${sample}`;
  log.begin(journey);
  await log.close(away);
  const opened = await startJourney(page, journey);
  const screen = await watchScreen(page, DAY_ON_SCREEN, reader.greeting);
  const probe = await probeClick(page, HOME_LINK, DAY_ON_SCREEN);
  await homeLink(page).click();
  const settled = await settledMarks(page, journey);
  const answers = await answersOf(log, journey, true);
  const { clickAt, answeredAt } = await probe.evaluate((p) => p.result());
  const frames = await screen.evaluate((s) => s.stop());
  const reasons = degradedReasons(answers, EXPECTED, reader.id);
  const lost = framesLostAfterReturn(frames);
  if (lost.length > 0)
    reasons.push(`the day left the screen for ${lost.length} frames`);
  const marks = await journeyMarks(page, journey, HOME_MARKS);
  const result = judged(marks, settled, answers, reasons, clickAt ?? opened);
  // The screen's own answer beside the marks: the first frame showing the day.
  if (clickAt !== undefined && answeredAt !== undefined)
    result.times["day on screen"] = Math.round(answeredAt - clickAt);
  await attachPhases(
    phases,
    journey,
    marks,
    result,
    clickAt ?? opened,
    "return",
    log.retainedAnswers(journey),
  );
  return result;
}

async function attachPhases(
  phases: HomePhaseLog | null,
  journey: string,
  marks: Partial<Record<JourneyMark, number>>,
  result: Journey,
  anchorMs = 0,
  kind: "load" | "return" | "refresh" = "load",
  retainedAnswers: readonly RetainedAnswer[] = [],
  cacheAgeAdvancedMs = 0,
) {
  if (!phases) return;
  const measured = await phases.snapshot(journey, {
    marks,
    anchorMs,
    kind,
    outcome: result.outcome,
    reasons: result.reasons,
    times: result.times,
    retainedAnswers,
    cacheAgeAdvancedMs,
  });
  const artifactPath = test.info().outputPath(`home-phases-${journey}.json`);
  await mkdir(dirname(artifactPath), { recursive: true });
  await writeFile(artifactPath, JSON.stringify(measured, null, 2));
  await test.info().attach(`home-phases-${journey}`, {
    path: artifactPath,
    contentType: "application/json",
  });
}

/**
 * Opening the queue drawer reads nothing: it works from the day Home already
 * holds. Its first frame follows the press within DRAWER_BUDGET_MS.
 */
async function drawerOpening(page: Page, journey: string, requests: string[]) {
  const reasons: string[] = [];
  const reads = requests.filter((r) => /^GET \/(home\/deals|worklist)/.test(r));
  if (reads.length > 0)
    reasons.push(`opening the drawer read ${reads.join(", ")}`);
  // The drawer records its first frame in requestAnimationFrame. Visibility
  // alone can be observed before the browser reaches that frame.
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  const marks = await journeyMarks(page, journey, [
    "home:drawer-press",
    "home:drawer",
  ]);
  const press = marks["home:drawer-press"];
  const shown = marks["home:drawer"];
  if (press === undefined || shown === undefined) {
    reasons.push("the drawer marks are missing");
    return { reasons };
  }
  const ms = Math.round(shown - press);
  if (ms > DRAWER_BUDGET_MS)
    reasons.push(`the drawer took ${ms} ms, over ${DRAWER_BUDGET_MS} ms`);
  return { ms, reasons };
}

/**
 * The window regains focus, so Home's live reads refetch. The day's answer is
 * held until the queue button has answered a click.
 */
async function refreshHome(
  page: Page,
  log: AnswerLog,
  reader: Reader,
  sample: number,
  phases: HomePhaseLog | null,
): Promise<Journey> {
  const journey = `refresh-${sample}`;
  log.begin(journey);
  const opened = await startJourney(page, journey);
  const screen = await watchScreen(page, DAY_ON_SCREEN, reader.greeting);
  const probe = await probeClick(page, QUEUE_BUTTON, QUEUE_OPEN);
  const held = await holdHomeRead(page, phases?.intercept);
  let cacheAgeAdvancedMs = 0;
  let drawer: { ms?: number; reasons: string[] } = { reasons: [] };
  try {
    const refetch = page.waitForRequest(
      (request) => readOf(new URL(request.url()), request.method()) === "deals",
      { timeout: JOURNEY_TIMEOUT_MS },
    );
    cacheAgeAdvancedMs = await refocusStaleHome(page);
    await refetch;
    await held.ready;
    const opening: string[] = [];
    const onRequest = (request: Request) => {
      opening.push(`${request.method()} ${new URL(request.url()).pathname}`);
    };
    page.on("request", onRequest);
    await queueButton(page, false).click();
    await expect(queueButton(page, true)).toBeVisible();
    await expect(
      page.locator(".home-queue, .home-focus").first(),
    ).toBeVisible();
    page.off("request", onRequest);
    drawer = await drawerOpening(page, journey, opening);
  } finally {
    await held.release();
  }
  const answers = await answersOf(log, journey);
  const { clickAt, answeredAt } = await probe.evaluate((p) => p.result());
  const frames = await screen.evaluate((s) => s.stop());
  const fetches = await homeFetches(page, opened);
  // The open queue covers the button, so it closes the way a reader closes it.
  await page.keyboard.press("Escape");
  // Reopening during the exit animation reuses the previous mount and mark.
  await expect(page.locator(".home-queue, .home-focus")).toHaveCount(0);
  await expect(queueButton(page, false)).toBeVisible();
  const reasons = degradedReasons(answers, EXPECTED, reader.id);
  const gap = longestLoss(frames);
  if (frames.some((frame) => !frame.day || !frame.reader))
    reasons.push(`the day or its reader left the screen for ${gap} ms`);
  const during =
    clickAt !== undefined &&
    fetches.some((f) => f.start <= clickAt && clickAt <= f.end);
  if (!during) reasons.push("the click did not land during the refetch");
  reasons.push(...drawer.reasons);
  const times: Record<string, number> = { "retained gap": gap };
  if (clickAt !== undefined && answeredAt !== undefined)
    times.interaction = Math.round(answeredAt - clickAt);
  if (drawer.ms !== undefined) times.drawer = drawer.ms;
  const result: Journey = {
    outcome: reasons.length > 0 ? "degraded" : "complete",
    times,
    reasons,
  };
  const marks = await journeyMarks(page, journey, HOME_MARKS);
  await attachPhases(
    phases,
    journey,
    marks,
    result,
    opened,
    "refresh",
    [],
    cacheAgeAdvancedMs,
  );
  return result;
}

function report(kind: string, journeys: readonly Journey[]) {
  const label = `bench-home: ${kind.padEnd(7)}`;
  const metrics = new Set(journeys.flatMap((j) => Object.keys(j.times)));
  for (const metric of metrics) {
    const times = journeys.flatMap((j) =>
      j.times[metric] === undefined ? [] : [j.times[metric]],
    );
    console.log(
      `${label} ${metric.padEnd(14)} p50 ${nearestRank(times, 0.5)} ms  p95 ${nearestRank(times, 0.95)} ms  over ${times.length}`,
    );
  }
  const { outcomes, reasons } = tally(journeys);
  console.log(
    `${label} ${[...outcomes].map(([o, n]) => `${n} ${o}`).join(", ")}`,
  );
  for (const [reason, count] of reasons)
    console.log(`${label} ${count}× ${reason}`);
}

function p95(journeys: readonly Journey[], metric: string): number {
  return nearestRank(budgetSamples(journeys, metric), 0.95);
}

/** The judging mode `make home-budget` passes in MARGINCE_HOME_BUDGET_MODE. */
function vitalsMode(): VitalsMode {
  const raw = process.env.MARGINCE_HOME_BUDGET_MODE ?? "absolute";
  if (raw !== "absolute" && raw !== "relative")
    throw new Error(
      `MARGINCE_HOME_BUDGET_MODE=${raw} is neither absolute nor relative`,
    );
  return raw;
}

function expectAllComplete(kind: string, journeys: readonly Journey[]) {
  const unhealthy = journeys.filter((j) => j.outcome !== "complete");
  expect(
    unhealthy.map((j) => `${j.outcome}: ${j.reasons.join("; ")}`),
    `${kind} journeys that were not complete`,
  ).toEqual([]);
}

test("load: Home becomes useful and complete within R01", async ({ page }) => {
  test.skip(CI_PROFILE, "the ci profile runs the vitals load alone");
  const { reader, log, phases } = await warmHome(page);
  const loads: Journey[] = [];
  for (let i = 1; i <= SAMPLES; i++) {
    loads.push(await loadHome(page, log, reader, i, phases));
  }
  report("load", loads);
  // The last load's api requests, so a slow mark names the request it waited on.
  const requests = await page.evaluate(() =>
    performance
      .getEntriesByType("resource")
      .filter((entry) => new URL(entry.name).pathname.startsWith("/v1/"))
      .map((entry) => ({
        path: new URL(entry.name).pathname,
        from: Math.round(entry.startTime),
        to: Math.round(entry.startTime + entry.duration),
      }))
      .sort((a, b) => a.from - b.from),
  );
  for (const request of requests) {
    console.log(
      `bench-home: request ${String(request.from).padStart(5)} → ${String(request.to).padStart(5)} ms  ${request.path}`,
    );
  }
  expectAllComplete("load", loads);
  for (const [mark, budget] of Object.entries(LOAD_BUDGET_MS)) {
    expect(p95(loads, mark), `${mark} p95`).toBeLessThanOrEqual(budget);
  }
});

test("return: Home is useful again within 200 ms and keeps its day", async ({
  page,
}) => {
  test.skip(CI_PROFILE, "the ci profile runs the vitals load alone");
  const { reader, log, phases } = await warmHome(page);
  const returns: Journey[] = [];
  for (let i = 1; i <= SAMPLES; i++) {
    returns.push(await returnHome(page, log, reader, i, phases));
  }
  report("return", returns);
  expectAllComplete("return", returns);
  for (const metric of ["home:useful", "day on screen"]) {
    expect(p95(returns, metric), `${metric} again p95`).toBeLessThanOrEqual(
      RETURN_BUDGET_MS,
    );
  }
});

test("cold drawer: the first press opens the day within 100 ms", async ({
  page,
}) => {
  test.skip(CI_PROFILE, "the ci profile runs the vitals load alone");
  test.skip(!EXPECTED.work, "an empty day shows no button to open the queue");
  await signIn(page);
  await page.goto("/", { waitUntil: "commit" });
  await queueButton(page, false).click();
  await expect(page.locator(".home-queue, .home-focus").first()).toBeVisible();
  const first = await drawerOpening(page, "", []);
  console.log("First Worklist open (ms)", first.ms);
  expect(first.reasons).toEqual([]);
});

test("refresh: the day stays for its reader and the queue answers within 200 ms", async ({
  page,
}) => {
  test.skip(CI_PROFILE, "the ci profile runs the vitals load alone");
  const { reader, log, phases } = await warmHome(page);
  const refreshes: Journey[] = [];
  for (let i = 1; i <= SAMPLES; i++) {
    refreshes.push(await refreshHome(page, log, reader, i, phases));
  }
  report("refresh", refreshes);
  expectAllComplete("refresh", refreshes);
  expect(
    p95(refreshes, "interaction"),
    "interaction during refresh p95",
  ).toBeLessThanOrEqual(INTERACTION_BUDGET_MS);
});

test("vitals: native LCP, day paint and CLS stay in budget on a fixed profile", async ({
  page,
}) => {
  await recordVitals(page);
  const { reader, log, phases } = await warmHome(page);
  await fixedProfile(page);
  const loads: Journey[] = [];
  const vitals: Vitals[] = [];
  for (let i = 1; i <= SAMPLES; i++) {
    loads.push(await loadHome(page, log, reader, i, phases, true));
    vitals.push(await settledVitals(page, JOURNEY_TIMEOUT_MS));
    await attachPhases(
      phases,
      `load-${i}`,
      await journeyMarks(page, "", HOME_MARKS),
      loads[loads.length - 1],
    );
  }
  report("vitals", loads);
  const p95 = vitalsP95(vitals);
  const p50 = vitalsQuantile(vitals, 0.5);
  // One line the home-budget script copies into the job summary and compares.
  console.log(
    `bench-home: vitals lcp_p95_ms=${Math.round(p95.lcpMs)} day_paint_p50_ms=${Math.round(p50.dayPaintMs)} day_paint_p95_ms=${Math.round(p95.dayPaintMs)} cls_p95=${p95.cls.toFixed(3)} samples=${vitals.length}`,
  );
  expectAllComplete("vitals", loads);
  expect(vitalsReasons(vitals, vitalsMode()), "the vitals budget").toEqual([]);
});

/**
 * The vitals check against pages built to break it or keep it. A recorder or
 * a judge that sees too little or too much fails one of them. They need no
 * api: each page is served here.
 */
test.describe("vitals: pages built to break or keep the budget", () => {
  const PAGE = "http://vitals.test/";
  const TEXT = "Pipeline review for the week ahead. ".repeat(40);
  const BLOCK = `<p style="font-size:40px;margin:0">${TEXT}</p>`;
  const SECTION = `<section class="daily-lead-title" elementtiming="${HOME_DAY_TIMING}">`;
  const DAY = `${SECTION}<p>Today</p></section>`;
  // `complete()` sets Home's final mark, where the bench starts to settle.
  const COMPLETE = `<script>
    const complete = () => performance.mark(${JSON.stringify(journeyMarkName("home:complete"))});
  </script>`;

  async function vitalsOf(page: Page, body: string): Promise<string[]> {
    await recordVitals(page);
    await page.route(PAGE, (route) =>
      route.fulfill({ contentType: "text/html", body: COMPLETE + body }),
    );
    await page.goto(PAGE);
    return vitalsReasons([await settledVitals(page, 10_000)]);
  }

  test("a larger block drawn in the day content after 1.5 s fails", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<main>${DAY}</main><script>
        setTimeout(() => {
          document.querySelector("section").insertAdjacentHTML("beforeend", ${JSON.stringify(BLOCK)});
          complete();
        }, 1500);
      </script>`,
    );
    expect(reasons).toEqual([
      expect.stringMatching(/^day paint p95 \d+ ms is over 1000 ms$/),
      expect.stringMatching(/^LCP p95 \d+ ms is over 1000 ms$/),
    ]);
  });

  test("a larger block drawn in the day content after Home's final mark still counts", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<main>${DAY}</main><script>
        setTimeout(complete, 300);
        setTimeout(() => document.querySelector("section").insertAdjacentHTML("beforeend", ${JSON.stringify(BLOCK)}), 1200);
      </script>`,
    );
    expect(reasons).toEqual([
      expect.stringMatching(/^day paint p95 \d+ ms is over 1000 ms$/),
      expect.stringMatching(/^LCP p95 \d+ ms is over 1000 ms$/),
    ]);
  });

  test("day content mounted inside a larger tree is timed", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<main></main><script>
        document.querySelector("main").innerHTML = ${JSON.stringify(`<div>${DAY}</div>`)};
        complete();
      </script>`,
    );
    expect(reasons).toEqual([]);
  });

  // Instrumentation keeps the page's own motion and records its actual paint.
  test("a finite entrance animation keeps its natural paint timing", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<style>
        @keyframes arrive { from { opacity: 0; } }
        main > * { animation: arrive 1500ms ease-out 100ms backwards; }
      </style><main><div>${DAY}</div></main><script>complete();</script>`,
    );
    expect(
      await page
        .locator("main > div")
        .evaluate((element) => getComputedStyle(element).animationName),
    ).toBe("arrive");
    expect(reasons).toContainEqual(
      expect.stringMatching(
        /^(load 1: LCP was not measured|LCP p95 \d+ ms is over 1000 ms)$/,
      ),
    );
    expect(reasons).toContainEqual(
      expect.stringMatching(/^day paint p95 \d+ ms is over 1000 ms$/),
    );
  });

  test("a visible rise keeps its motion and paints on time", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `${COMPLETE}<style>
        @keyframes rise { from { transform: translateY(8px); } }
        main > * { animation: rise 180ms ease-out 100ms both; }
      </style><main><div>${DAY}</div></main><script>complete();</script>`,
    );
    expect(
      await page
        .locator("main > div")
        .evaluate((element) => getComputedStyle(element).animationName),
    ).toBe("rise");
    expect(reasons).toEqual([]);
  });

  test("a load with no final milestone cannot pass as a fast load", async ({
    page,
  }) => {
    await recordVitals(page);
    await page.route(PAGE, (route) =>
      route.fulfill({ contentType: "text/html", body: `<main>${DAY}</main>` }),
    );
    await page.goto(PAGE);
    const sample = await settledVitals(page, 1500);
    expect(sample.settled).toBe(false);
    expect(vitalsReasons([sample])).toContain("load 1: Home did not settle");
  });

  test("a layout shift of 0.2 or more fails CLS", async ({ page }) => {
    const reasons = await vitalsOf(
      page,
      `<main><div id="top"></div>${DAY}${BLOCK}</main><script>
        setTimeout(() => { document.getElementById("top").style.height = "400px"; complete(); }, 300);
      </script>`,
    );
    expect(reasons).toEqual([
      expect.stringMatching(/^CLS p95 0\.\d+ is over 0\.1$/),
    ]);
  });

  test("a load whose day content never paints fails rather than passes", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<main>${SECTION}</section>${BLOCK}</main><script>complete();</script>`,
    );
    expect(reasons).toEqual(["load 1: Home's day content never painted"]);
  });

  test("a marked block outside the day root does not count", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<main>${SECTION}</section></main>
      <aside><p elementtiming="${HOME_DAY_TIMING}">Not the day</p></aside>
      <script>complete();</script>`,
    );
    expect(reasons).toEqual(["load 1: Home's day content never painted"]);
  });

  for (const [title, hook] of [
    ["quiet band's", 'data-testid="daily-strip-title"'],
    ["clear day's", 'class="daily-clear-title"'],
  ]) {
    test(`the ${title} heading counts on a day without a lead`, async ({
      page,
    }) => {
      const reasons = await vitalsOf(
        page,
        `<main><h2 ${hook} elementtiming="${HOME_DAY_TIMING}">Today</h2></main><script>complete();</script>`,
      );
      expect(reasons).toEqual([]);
    });
  }

  test("a page with two day roots fails", async ({ page }) => {
    const reasons = await vitalsOf(
      page,
      `<main>${DAY}${DAY}</main><script>complete();</script>`,
    );
    expect(reasons).toEqual(["load 1: Home has 2 day roots, not one"]);
  });

  // The shell's block lands late, larger than all of the day. The day's last
  // small paint comes after it, so the load settles only once both are drawn.
  test("a larger, later shell paint counts for LCP while the day stays fast", async ({
    page,
  }) => {
    const reasons = await vitalsOf(
      page,
      `<header id="shell"></header><main>${DAY}</main><script>
        const day = (html) => document.querySelector("section").insertAdjacentHTML("beforeend", html);
        setTimeout(() => day("<p>The rest of the day, and more of it</p>"), 300);
        setTimeout(() => { document.getElementById("shell").innerHTML = ${JSON.stringify(BLOCK)}; }, 1100);
        setTimeout(() => { day("<p>.</p>"); complete(); }, 1300);
      </script>`,
    );
    expect(reasons).toEqual([
      expect.stringMatching(/^LCP p95 \d+ ms is over 1000 ms$/),
    ]);
  });
});
