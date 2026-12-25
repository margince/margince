import {
  errors,
  type Page,
  type Request,
  type Response,
  type Route,
} from "@playwright/test";
import { HOME_DAY_TIMING } from "../src/features/brief/elementtiming";
import {
  JOURNEY_START,
  type JourneyMark,
  journeyMarkName,
  journeyOf,
} from "../src/lib/journeymarks";
import {
  AnswerHistory,
  type RetainedAnswer,
} from "../src/testing/homeanswers.judge";
import {
  type Answer,
  type Frame,
  type HomeRead,
  RequestLedger,
  readOf,
  type Vitals,
} from "../src/testing/homejourney.judge";

/**
 * The browser side of the Home benchmark: what the page was sent, what its
 * screen showed and when. The verdicts on all of it are plain functions in
 * src/testing/homejourney.judge.ts.
 */

const homeRead = (request: Request) =>
  readOf(new URL(request.url()), request.method());

export type HomeRequestObserver = {
  started(
    read: HomeRead,
    journey: string,
    request: Request,
    attempt: number,
  ): void;
  responded(request: Request, status: number): void;
  finished(request: Request): void;
};

/**
 * Every Home answer the page receives, filed under the journey its request
 * belongs to (RequestLedger). A late answer or a retry is never judged as
 * part of the next journey.
 */
export class AnswerLog {
  private readonly ledger = new RequestLedger();
  private readonly owners = new WeakMap<Request, string>();
  private readonly statuses = new WeakMap<Request, number>();
  private answers: { journey: string; answer: Promise<Answer> }[] = [];
  private readonly history: AnswerHistory;
  private readonly documents = new WeakMap<Request, number>();
  private readonly retained = new Map<string, readonly RetainedAnswer[]>();

  constructor(page: Page, observer?: HomeRequestObserver, reader?: string) {
    this.history = new AnswerHistory(reader, Date.now);
    page.on("request", (request) => {
      if (request.isNavigationRequest() && request.frame() === page.mainFrame())
        this.history.beginDocument();
      const read = homeRead(request);
      if (read) {
        this.documents.set(request, this.history.documentID());
        const { journey, attempt } = this.ledger.startedAttempt(read);
        this.owners.set(request, journey);
        observer?.started(read, journey, request, attempt);
      }
    });
    page.on("response", (response) => {
      const request = response.request();
      const read = homeRead(request);
      const journey = this.owners.get(request);
      if (!read || journey === undefined) return;
      this.statuses.set(request, response.status());
      observer?.responded(request, response.status());
      const answer = answerOf(read, journey, response).then((answer) => {
        const document = this.documents.get(request);
        if (document !== undefined && request.frame() === page.mainFrame())
          this.history.received(answer, document);
        return answer;
      });
      this.answers.push({ journey, answer });
    });
    const finish = (request: Request) => {
      const read = homeRead(request);
      const journey = this.owners.get(request);
      if (read && journey !== undefined) {
        this.ledger.finished(read, journey, this.statuses.get(request) ?? null);
        observer?.finished(request);
        const document = this.documents.get(request);
        if (request.failure() && document !== undefined)
          this.history.failed(read, document);
      }
    };
    page.on("requestfinished", finish);
    page.on("requestfailed", finish);
  }

  /** Files every Home request from now on under `journey`. */
  begin(journey: string): void {
    this.ledger.begin(journey);
  }

  /** Whether `journey` is done: every read in `reads` answered, none due. */
  async settled(
    journey: string,
    reads: readonly HomeRead[],
    retain = false,
  ): Promise<boolean> {
    if (this.ledger.busy(journey)) return false;
    const { answers } = await this.observed(journey, retain);
    return reads.every((read) => answers.some((a) => a.read === read));
  }

  /** The answers of `journey`, and the end of waiting for any more. */
  async close(journey: string, retain = false): Promise<Answer[]> {
    const { answers, retained } = await this.observed(journey, retain);
    this.ledger.release(journey);
    this.retained.set(journey, retained);
    this.answers = this.answers.filter((a) => a.journey !== journey);
    return answers;
  }

  retainedAnswers(journey: string): readonly RetainedAnswer[] {
    return this.retained.get(journey) ?? [];
  }

  private async observed(journey: string, retain: boolean) {
    const answers = await this.of(journey);
    return retain
      ? this.history.fill(answers, this.ledger.reads(journey))
      : { answers, retained: [] };
  }

  private of(journey: string): Promise<Answer[]> {
    return Promise.all(
      this.answers.filter((a) => a.journey === journey).map((a) => a.answer),
    );
  }
}

async function answerOf(
  read: HomeRead,
  journey: string,
  response: Response,
): Promise<Answer> {
  const status = response.status();
  try {
    return { read, journey, status, body: await response.json() };
  } catch {
    // Judged in degradedReasons: a 200 without a body is named, never read as
    // an empty day.
    return { read, journey, status, body: undefined };
  }
}

/**
 * Holds every answer to Home's read until `release`, so a click can be
 * made while the refetch is still on the wire. The server does its work at
 * once; only the answer waits.
 */
export async function holdHomeRead(
  page: Page,
  intercepted?: (request: Request) => void,
) {
  let arrived = () => {};
  const ready = new Promise<void>((resolve) => {
    arrived = resolve;
  });
  let open = () => {};
  const opened = new Promise<void>((resolve) => {
    open = resolve;
  });
  const answering: Promise<void>[] = [];
  const matches = (url: URL) => readOf(url, "GET") === "deals";
  const hold = (route: Route) => {
    const answer = (async () => {
      if (route.request().method() !== "GET") return route.continue();
      intercepted?.(route.request());
      arrived();
      const response = await route.fetch();
      await opened;
      return route.fulfill({ response });
    })();
    answering.push(answer);
    return answer;
  };
  await page.route(matches, hold);
  return {
    ready,
    // Unrouting first would hand the held answers to the default handler.
    release: async () => {
      open();
      await Promise.all(answering);
      await page.unroute(matches, hold);
    },
  };
}

/** Opens a journey in the running document; returns when it opened. */
export function startJourney(page: Page, id: string): Promise<number> {
  return page.evaluate(
    ({ name, detail }) => performance.mark(name, { detail }).startTime,
    { name: JOURNEY_START, detail: id },
  );
}

/** The time of each mark set for journey `id` ("" for the document load). */
export async function journeyMarks(
  page: Page,
  id: string,
  marks: readonly JourneyMark[],
): Promise<Partial<Record<JourneyMark, number>>> {
  const entries = await page.evaluate(() =>
    performance.getEntriesByType("mark").map((entry) => ({
      name: entry.name,
      startTime: entry.startTime,
      detail: "detail" in entry ? entry.detail : null,
    })),
  );
  const out: Partial<Record<JourneyMark, number>> = {};
  for (const mark of marks) {
    const entry = entries.find(
      (e) => e.name === journeyMarkName(mark) && journeyOf(e) === id,
    );
    if (entry) out[mark] = entry.startTime;
  }
  return out;
}

/** The top of Home, whose dateline names the reader's edition. */
export const HOME_TOP = ".daily-head";

/**
 * Samples the screen every frame until `stop`. A moment the day left the
 * screen or showed someone else is seen, even if it lasted one frame.
 */
export function watchScreen(page: Page, day: string, greeting: string | null) {
  return page.evaluateHandle(
    ({ day, glance, greeting }) => {
      const frames: Frame[] = [];
      let running = true;
      const tick = (at: number) => {
        if (!running) return;
        const text = document.querySelector(glance)?.textContent ?? "";
        frames.push({
          at,
          day: document.querySelector(day) !== null,
          reader: greeting === null || text.includes(greeting),
        });
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
      return {
        stop: () => {
          running = false;
          return frames;
        },
      };
    },
    { day, glance: HOME_TOP, greeting },
  );
}

/**
 * Times the next click on `target` from the browser's own input timestamp to
 * the first frame in which `answer` matches. The input timestamp includes any
 * wait for a busy main thread.
 */
export function probeClick(page: Page, target: string, answer: string) {
  return page.evaluateHandle(
    ({ target, answer }) => {
      let clickAt: number | undefined;
      let answeredAt: number | undefined;
      const onClick = (event: Event) => {
        if (event.target instanceof Element && event.target.closest(target))
          clickAt ??= event.timeStamp;
      };
      document.addEventListener("click", onClick, { capture: true });
      const watcher = new MutationObserver(() => {
        if (clickAt === undefined || answeredAt !== undefined) return;
        if (document.querySelector(answer) === null) return;
        requestAnimationFrame((at) => {
          answeredAt ??= at;
        });
      });
      watcher.observe(document.body, {
        subtree: true,
        childList: true,
        attributes: true,
      });
      return {
        result: () => {
          watcher.disconnect();
          document.removeEventListener("click", onClick, { capture: true });
          return { clickAt, answeredAt };
        },
      };
    },
    { target, answer },
  );
}

/** The spans of the day's refetches that started at or after `from`. */
export function homeFetches(page: Page, from: number) {
  return page.evaluate(
    (from) =>
      performance
        .getEntriesByType("resource")
        .filter(
          (entry) =>
            entry.startTime >= from &&
            new URL(entry.name).pathname === "/v1/home/deals",
        )
        .map((entry) => ({
          start: entry.startTime,
          end: entry.startTime + entry.duration,
        })),
    from,
  );
}

const VITALS_KEY = "__homeVitals";
// When the day content last changed or painted, and how to read the paints
// the browser has not handed over yet.
const ACTIVITY_KEY = "__homeDayActivity";
const DRAIN_KEY = "__homeDayDrain";

/** Time the single front-page heading, including days with no selected priority. */
export const DAY_ROOT = `:is(.daily-lead-title,[data-testid="daily-strip-title"],.daily-clear-title)[elementtiming="${HOME_DAY_TIMING}"]`;

/**
 * Records, from the start of every document the page loads, each Element
 * Timing paint inside Home's day content and each layout shift.
 *
 * Chrome times a text paint only on the block that holds the text, never on a
 * marked block around it. So every element inside the day root takes the mark
 * too, before it first paints.
 */
export async function recordVitals(page: Page): Promise<void> {
  await page.addInitScript(
    ({ key, activityKey, drainKey, mark, root }) => {
      const vitals: Vitals = {
        dayPaints: [],
        shifts: [],
        roots: 0,
        lcpMs: null,
        settled: false,
      };
      Object.assign(window, { [key]: vitals });
      const touched = () => Reflect.set(window, activityKey, performance.now());
      new MutationObserver((records) => {
        for (const record of records) {
          const target =
            record.target instanceof Element
              ? record.target
              : record.target.parentElement;
          if (target?.closest(root)) touched();
          for (const node of record.addedNodes) {
            if (!(node instanceof Element)) continue;
            // React adds a whole tree at once, so the root may sit below it.
            const days = node.closest(root)
              ? [node]
              : node.querySelectorAll(root);
            for (const day of days) {
              touched();
              for (const inner of [day, ...day.querySelectorAll("*")])
                inner.setAttribute("elementtiming", mark);
            }
          }
        }
      }).observe(document, {
        childList: true,
        subtree: true,
        characterData: true,
      });
      const take = (entries: PerformanceEntryList) => {
        for (const entry of entries) {
          if (!("identifier" in entry) || entry.identifier !== mark) continue;
          const shown = "element" in entry ? entry.element : null;
          if (!(shown instanceof Element) || !shown.closest(root)) continue;
          const render = "renderTime" in entry ? entry.renderTime : 0;
          const load = "loadTime" in entry ? entry.loadTime : 0;
          const rect =
            "intersectionRect" in entry ? entry.intersectionRect : null;
          if (typeof render !== "number" || typeof load !== "number") continue;
          if (!(rect instanceof DOMRectReadOnly)) continue;
          touched();
          vitals.dayPaints.push({
            at: render || load,
            area: rect.width * rect.height,
          });
        }
      };
      const paints = new PerformanceObserver((list) => take(list.getEntries()));
      paints.observe({ type: "element", buffered: true });
      const takeLcp = (entries: PerformanceEntryList) => {
        for (const entry of entries) {
          touched();
          if (Number.isFinite(entry.startTime) && entry.startTime > 0)
            vitals.lcpMs = entry.startTime;
        }
      };
      const lcp = new PerformanceObserver((list) => takeLcp(list.getEntries()));
      if (
        PerformanceObserver.supportedEntryTypes.includes(
          "largest-contentful-paint",
        )
      )
        lcp.observe({ type: "largest-contentful-paint", buffered: true });
      Object.assign(window, {
        [drainKey]: () => {
          take(paints.takeRecords());
          takeLcp(lcp.takeRecords());
        },
      });
      new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          const value = "value" in entry ? entry.value : undefined;
          const input = "hadRecentInput" in entry && entry.hadRecentInput;
          if (typeof value !== "number") continue;
          vitals.shifts.push({
            at: entry.startTime,
            value,
            input: input === true,
          });
        }
      }).observe({ type: "layout-shift", buffered: true });
    },
    {
      key: VITALS_KEY,
      activityKey: ACTIVITY_KEY,
      drainKey: DRAIN_KEY,
      mark: HOME_DAY_TIMING,
      root: DAY_ROOT,
    },
  );
}

/** What the current document has painted and shifted so far. */
export async function readVitals(page: Page): Promise<Vitals> {
  const vitals: Vitals | null = await page.evaluate(
    ({ key, drainKey, root }) => {
      const drain: unknown = Reflect.get(window, drainKey);
      if (typeof drain === "function") drain();
      const stored: Vitals | undefined = Reflect.get(window, key);
      return stored
        ? { ...stored, roots: document.querySelectorAll(root).length }
        : null;
    },
    { key: VITALS_KEY, drainKey: DRAIN_KEY, root: DAY_ROOT },
  );
  if (vitals === null) {
    throw new Error(
      "the page holds no vitals: call recordVitals before it loads",
    );
  }
  return vitals;
}

// A block of the day drawn longer than this after its last change, and after
// Home's final mark, is not timed.
const DAY_QUIET_MS = 1_000;
const FINAL_MARKS: JourneyMark[] = [
  "home:complete",
  "home:degraded",
  "home:failed",
];

/**
 * The vitals once Home has set its final mark and its day content has been
 * still for DAY_QUIET_MS since then. The bound is `timeout`; a load that never
 * settles is judged on what it painted.
 */
export async function settledVitals(
  page: Page,
  timeout: number,
): Promise<Vitals> {
  await page
    .waitForFunction(
      ({ activityKey, finals, quiet, key }) => {
        const done = finals.flatMap((name) =>
          performance.getEntriesByName(name, "mark").map((m) => m.startTime),
        );
        if (done.length === 0) return false;
        if (
          document
            .getAnimations()
            .some(
              (animation) =>
                animation.playState === "running" &&
                animation.effect !== null &&
                Number.isFinite(
                  Number(animation.effect.getComputedTiming().endTime),
                ),
            )
        )
          return false;
        const changed = Number(Reflect.get(window, activityKey) ?? 0);
        if (performance.now() - Math.max(changed, ...done) < quiet)
          return false;
        const stored: Vitals | undefined = Reflect.get(window, key);
        if (stored) stored.settled = true;
        return true;
      },
      {
        activityKey: ACTIVITY_KEY,
        key: VITALS_KEY,
        finals: FINAL_MARKS.map(journeyMarkName),
        quiet: DAY_QUIET_MS,
      },
      { timeout },
    )
    // A load that never settles is the judge's to fail, not an error here.
    .catch((error: unknown) => {
      if (!(error instanceof errors.TimeoutError)) throw error;
    });
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => resolve())),
  );
  return readVitals(page);
}

/**
 * The fixed profile the vitals budgets hold on: a desktop CPU slowed twofold,
 * and a 40 ms, 10 Mbit/s link. Fixed, so two runs measure the same machine.
 */
export async function fixedProfile(page: Page): Promise<void> {
  const session = await page.context().newCDPSession(page);
  await session.send("Emulation.setCPUThrottlingRate", { rate: 2 });
  await session.send("Network.enable");
  await session.send("Network.emulateNetworkConditions", {
    offline: false,
    latency: 40,
    downloadThroughput: (10 * 1024 * 1024) / 8,
    uploadThroughput: (5 * 1024 * 1024) / 8,
  });
}
