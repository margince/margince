import { greetingNameOf } from "../format/greetingname";
import type { HomeDeals } from "../lib/homedeals";

// The Home benchmark's verdicts (e2e/bench-home.spec.ts), kept apart from the
// browser so each one is a plain function a unit test can ask. The marks say
// when the screen thought it was done; these say whether it was.

/**
 * The reads Home's first paint draws from: the one read of its rows, counts
 * and meetings. `me` is judged too: whose page it is. "Done for you" and the
 * payments card load after first paint and are not part of this journey.
 */
export const HOME_READS = ["deals"] as const;
export type HomeRead = (typeof HOME_READS)[number] | "me";

export type Answer = {
  read: HomeRead;
  journey: string;
  status: number;
  body: unknown;
};

/**
 * What the reader's data holds, from `BENCH_HOME_EXPECT`. `work`: the day has
 * rows. `none`: the reader's day is legitimately empty.
 */
export type Expectation = { work: boolean };

export function expectationFrom(spelled: string): Expectation {
  const words = new Set(spelled.split(",").map((word) => word.trim()));
  for (const word of words) {
    if (!["work", "none"].includes(word)) {
      throw new Error(`BENCH_HOME_EXPECT names "${word}"; use work or none`);
    }
  }
  if (words.has("none") && words.size > 1) {
    throw new Error("BENCH_HOME_EXPECT cannot name none beside anything else");
  }
  return { work: words.has("work") };
}

/** The Home read a request makes, or undefined for any other request. */
export function readOf(url: URL, method: string): HomeRead | undefined {
  if (method !== "GET") return undefined;
  switch (url.pathname) {
    case "/v1/home/deals":
      return "deals";
    case "/v1/me":
      return "me";
    default:
      return undefined;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function field(body: unknown, key: string): unknown {
  return isRecord(body) ? body[key] : undefined;
}

function list(body: unknown, key: string): unknown[] {
  const value = field(body, key);
  return Array.isArray(value) ? value : [];
}

// Checks the fields Home reads to draw. A gap there makes the answer partial
// for this page; the rest of the contract is the api's own tests'.
function isHomeDeals(body: unknown): body is HomeDeals {
  return (
    isRecord(body) &&
    Array.isArray(body.deals) &&
    Array.isArray(body.other_work) &&
    Array.isArray(body.meetings) &&
    isRecord(body.counts) &&
    isRecord(body.sections) &&
    isRecord(body.header)
  );
}

/** The signed-in reader `/v1/me` names, and the name Home greets them by. */
export function readerFrom(body: unknown): {
  id: string;
  greeting: string | null;
} {
  const user = field(body, "user");
  const id = readerIdFrom(body);
  if (id === undefined) throw new Error("/v1/me named no user id");
  const text = (key: string) => {
    const value = field(user, key);
    return typeof value === "string" ? value : null;
  };
  return {
    id,
    greeting: greetingNameOf({
      greeting_name: text("greeting_name"),
      display_name: text("display_name"),
    }),
  };
}

export function readerIdFrom(body: unknown): string | undefined {
  const id = field(field(body, "user"), "id");
  return typeof id === "string" ? id : undefined;
}

/**
 * Why the answers do not make a healthy Home for `reader`, or [] when they do.
 * Every answer counts, a retry included: a later good answer does not erase a
 * failed one, because the reader saw the page in between.
 */
export function degradedReasons(
  answers: readonly Answer[],
  expected: Expectation,
  reader: string,
): string[] {
  const reasons: string[] = [];
  for (const read of [...HOME_READS, "me" as const]) {
    if (!answers.some((answer) => answer.read === read)) {
      reasons.push(`${read}: no answer`);
    }
  }
  for (const answer of answers) {
    reasons.push(...answerReasons(answer, expected, reader));
  }
  return reasons;
}

function answerReasons(
  { read, status, body }: Answer,
  expected: Expectation,
  reader: string,
): string[] {
  if (status !== 200) return [`${read}: answered ${status}`];
  if (body === undefined) return [`${read}: answered 200 with no JSON body`];
  switch (read) {
    case "deals":
      return dealsReasons(body, expected);
    case "me":
      return field(field(body, "user"), "id") === reader
        ? []
        : ["me: answered for another reader"];
  }
}

/**
 * The gaps in Home's one answer. A section was not read in full, counts do not
 * add up to the button, or a reader who has work has no rows.
 */
export function dealsReasons(body: unknown, expected: Expectation): string[] {
  if (!isHomeDeals(body)) return ["deals: answered a partial day"];
  const reasons: string[] = [];
  for (const [name, section] of Object.entries(body.sections)) {
    if (section.state !== "loaded") {
      const sources = (section.failed_sources ?? []).join(", ");
      reasons.push(
        `deals: the ${name} section was ${section.state}${sources ? ` (${sources})` : ""}`,
      );
    }
  }
  const {
    deals_need_you,
    leads_need_you,
    suggested,
    other_things,
    work_through,
  } = body.counts;
  if (
    deals_need_you + leads_need_you + suggested + other_things !==
    work_through
  ) {
    reasons.push(
      "deals: the counts do not add up to the number on the Work through button",
    );
  }
  if (
    expected.work &&
    list(body, "deals").length + list(body, "other_work").length === 0
  ) {
    reasons.push("deals: no rows for a reader who has work");
  }
  return reasons;
}

/** One animation frame: whether the day was on screen, greeting its reader. */
export type Frame = { at: number; day: boolean; reader: boolean };

const lostFrame = (frame: Frame) => !frame.day || !frame.reader;

/** The longest stretch, in ms, of frames that lost the day or its reader. */
export function longestLoss(frames: readonly Frame[]): number {
  let longest = 0;
  let lostSince: number | undefined;
  for (const frame of frames) {
    if (lostFrame(frame)) lostSince ??= frame.at;
    else lostSince = undefined;
    if (lostSince !== undefined)
      longest = Math.max(longest, frame.at - lostSince);
  }
  return Math.round(longest);
}

/**
 * Frames that lost the day or its reader after it first came back; every
 * frame when it never came back at all.
 */
export function framesLostAfterReturn(frames: readonly Frame[]): Frame[] {
  const back = frames.findIndex((frame) => !lostFrame(frame));
  if (back < 0) return [...frames];
  return frames.slice(back).filter(lostFrame);
}

export type Outcome =
  | "complete"
  | "degraded"
  | "useful"
  | "failed"
  | "timed out";

export type Journey = {
  outcome: Outcome;
  times: Record<string, number>;
  reasons: string[];
};

/**
 * A journey's outcome from what the page marked and what it was sent. A page
 * that marked itself complete is still degraded when its answers have gaps.
 */
export function outcomeOf(
  marks: { useful: boolean; failed: boolean },
  settled: boolean,
  reasons: readonly string[],
): Outcome {
  if (marks.failed) return "failed";
  if (!settled) return marks.useful ? "useful" : "timed out";
  return reasons.length > 0 ? "degraded" : "complete";
}

/**
 * The samples of `metric` a budget is judged on, one per journey. A journey
 * that was not complete or never reached it counts as infinite, so a degraded
 * journey can only push a quantile up.
 */
export function budgetSamples(
  journeys: readonly Journey[],
  metric: string,
): number[] {
  return journeys.map((journey) =>
    journey.outcome === "complete"
      ? (journey.times[metric] ?? Number.POSITIVE_INFINITY)
      : Number.POSITIVE_INFINITY,
  );
}

/** How many journeys ended each way, and how often each reason was given. */
export function tally(journeys: readonly Journey[]): {
  outcomes: Map<Outcome, number>;
  reasons: Map<string, number>;
} {
  const outcomes = new Map<Outcome, number>();
  const reasons = new Map<string, number>();
  for (const journey of journeys) {
    outcomes.set(journey.outcome, (outcomes.get(journey.outcome) ?? 0) + 1);
    for (const reason of journey.reasons)
      reasons.set(reason, (reasons.get(reason) ?? 0) + 1);
  }
  return { outcomes, reasons };
}

/** The query client's retries after a server error (app/queryclient.ts). */
export const QUERY_RETRIES = 2;

/**
 * Which journey each Home request belongs to. A request belongs to the
 * journey open when it started, and a retry to the journey of the request it
 * repeats. A retry that lands after the next journey opened is never charged
 * to it. A journey is busy while a request of it is on the wire or a
 * retry of it is still due.
 */
export class RequestLedger {
  private current = "";
  private onWire = new Map<string, number>();
  private retries = new Map<HomeRead, { journey: string; attempts: number }>();
  private requested = new Map<string, Set<HomeRead>>();

  begin(journey: string): void {
    this.current = journey;
  }

  /** Records a request for `read` and returns the journey it belongs to. */
  started(read: HomeRead): string {
    return this.startedAttempt(read).journey;
  }

  startedAttempt(read: HomeRead): { journey: string; attempt: number } {
    const due = this.retries.get(read);
    if (due) due.attempts++;
    const journey = due?.journey ?? this.current;
    const reads = this.requested.get(journey) ?? new Set<HomeRead>();
    reads.add(read);
    this.requested.set(journey, reads);
    this.onWire.set(journey, (this.onWire.get(journey) ?? 0) + 1);
    return { journey, attempt: due?.attempts ?? 1 };
  }

  /** Records its end: `status` is null when no response came at all. */
  finished(read: HomeRead, journey: string, status: number | null): void {
    this.onWire.set(journey, (this.onWire.get(journey) ?? 1) - 1);
    // The client retries a server error and nothing else (FE-PARAM-2).
    if (status === null || status < 500) {
      this.retries.delete(read);
      return;
    }
    const due = this.retries.get(read) ?? { journey, attempts: 1 };
    if (due.attempts > QUERY_RETRIES) this.retries.delete(read);
    else this.retries.set(read, due);
  }

  busy(journey: string): boolean {
    if ((this.onWire.get(journey) ?? 0) > 0) return true;
    return [...this.retries.values()].some((due) => due.journey === journey);
  }

  reads(journey: string): readonly HomeRead[] {
    return [...(this.requested.get(journey) ?? [])];
  }

  /**
   * Gives up on retries of `journey` that never came. The client does not
   * retry every server error (a 501 is final), so a wait for one is bounded.
   */
  release(journey: string): void {
    this.requested.delete(journey);
    for (const [read, due] of this.retries) {
      if (due.journey === journey) this.retries.delete(read);
    }
  }
}

export type { DayPaint, Shift, Vitals, VitalsMode } from "./homevitals.judge";
export {
  dayPaint,
  sessionWindowCls,
  VITALS_BUDGET,
  vitalsP95,
  vitalsQuantile,
  vitalsReasons,
} from "./homevitals.judge";
