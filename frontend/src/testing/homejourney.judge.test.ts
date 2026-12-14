// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { MAX_RETRIES } from "../app/queryclient";
import { dealRow, homeDeals } from "./home.fixtures";
import {
  type Answer,
  budgetSamples,
  type DayPaint,
  dayPaint,
  degradedReasons,
  expectationFrom,
  type Frame,
  framesLostAfterReturn,
  type Journey,
  longestLoss,
  outcomeOf,
  QUERY_RETRIES,
  RequestLedger,
  readerFrom,
  readOf,
  type Shift,
  sessionWindowCls,
  tally,
  type Vitals,
  vitalsP95,
  vitalsQuantile,
  vitalsReasons,
} from "./homejourney.judge";

const READER = "reader-1";
const WORK = expectationFrom("work");
const NONE = expectationFrom("none");
const busyDay = homeDeals(
  [dealRow("a", "act_now"), dealRow("s", "suggested")],
  [],
);

function answer(over: Partial<Answer> & Pick<Answer, "read">): Answer {
  return { journey: "load-1", status: 200, body: {}, ...over };
}

/** A healthy answer for every Home read, with `over` replacing its read's. */
function healthy(...over: Answer[]): Answer[] {
  const base: Answer[] = [
    answer({ read: "deals", body: busyDay }),
    answer({ read: "me", body: { user: { id: READER } } }),
  ];
  return base.map((a) => over.find((o) => o.read === a.read) ?? a);
}

describe("expectationFrom", () => {
  it("reads work or none and refuses a word it does not know", () => {
    expect(expectationFrom("work")).toEqual({ work: true });
    expect(expectationFrom("none")).toEqual({ work: false });
    expect(() => expectationFrom("work,briefs")).toThrow(/briefs/);
    expect(() => expectationFrom("none,work")).toThrow(/none/);
  });
});

describe("readOf", () => {
  const at = (path: string) => new URL(`http://localhost${path}`);

  it("names only the reads Home's first paint makes", () => {
    expect(readOf(at("/v1/home/deals"), "GET")).toBe("deals");
    expect(readOf(at("/v1/me"), "GET")).toBe("me");
    expect(readOf(at("/v1/home/deals"), "POST")).toBe(undefined);
    expect(readOf(at("/v1/worklist?scope=mine&filter=all"), "GET")).toBe(
      undefined,
    );
    expect(readOf(at("/v1/magic"), "GET")).toBe(undefined);
    expect(readOf(at("/v1/brief"), "GET")).toBe(undefined);
  });
});

describe("degradedReasons", () => {
  it("finds nothing wrong with a whole day for the signed-in reader", () => {
    expect(degradedReasons(healthy(), WORK, READER)).toEqual([]);
  });

  it("names a read that never answered", () => {
    const answers = healthy().filter((a) => a.read !== "deals");
    expect(degradedReasons(answers, WORK, READER)).toEqual([
      "deals: no answer",
    ]);
  });

  it("names a malformed body and a missing one", () => {
    expect(
      degradedReasons(
        healthy(answer({ read: "deals", body: { deals: [] } })),
        WORK,
        READER,
      ),
    ).toEqual(["deals: answered a partial day"]);
    expect(
      degradedReasons(
        healthy(answer({ read: "deals", body: undefined })),
        WORK,
        READER,
      ),
    ).toEqual(["deals: answered 200 with no JSON body"]);
  });

  it("keeps a failed first answer against the page after a good retry", () => {
    const answers = [
      ...healthy(),
      answer({
        read: "deals",
        status: 503,
        body: { code: "service_unavailable" },
      }),
    ];
    expect(degradedReasons(answers, WORK, READER)).toEqual([
      "deals: answered 503",
    ]);
  });

  it("names a section that was not read in full", () => {
    const partial = healthy(
      answer({
        read: "deals",
        body: {
          ...busyDay,
          sections: {
            ...busyDay.sections,
            other_work: { state: "partial", failed_sources: ["tasks"] },
          },
        },
      }),
    );
    expect(degradedReasons(partial, WORK, READER)).toEqual([
      "deals: the other_work section was partial (tasks)",
    ]);
  });

  it("fails an answer whose counts do not add up to the button", () => {
    const off = healthy(
      answer({
        read: "deals",
        body: {
          ...busyDay,
          counts: {
            ...busyDay.counts,
            work_through: busyDay.counts.work_through + 1,
          },
        },
      }),
    );
    expect(degradedReasons(off, WORK, READER)).toEqual([
      "deals: the counts do not add up to the number on the Work through button",
    ]);
  });

  it("reads an empty day as degraded only for a reader who has work", () => {
    const empty = healthy(answer({ read: "deals", body: homeDeals() }));
    expect(degradedReasons(empty, WORK, READER)).toEqual([
      "deals: no rows for a reader who has work",
    ]);
    expect(degradedReasons(empty, NONE, READER)).toEqual([]);
  });

  it("names a session answered for somebody else", () => {
    const answers = healthy(
      answer({ read: "me", body: { user: { id: "reader-2" } } }),
    );
    expect(degradedReasons(answers, WORK, READER)).toEqual([
      "me: answered for another reader",
    ]);
  });
});

describe("readerFrom", () => {
  it("names the reader and the name Home greets them by", () => {
    expect(
      readerFrom({ user: { id: READER, display_name: "Demo Admin" } }),
    ).toEqual({ id: READER, greeting: "Demo" });
    expect(() => readerFrom({ user: {} })).toThrow(/no user id/);
  });
});

describe("frames", () => {
  const frame = (at: number, shown: boolean, reader = true): Frame => ({
    at,
    day: shown,
    reader,
  });

  it("measures the longest stretch without the day or its reader", () => {
    expect(longestLoss([frame(0, true), frame(16, true)])).toBe(0);
    expect(
      longestLoss([
        frame(0, true),
        frame(16, false),
        frame(32, true, false),
        frame(48, false),
        frame(64, true),
      ]),
    ).toBe(32);
  });

  it("counts losses only after the day came back", () => {
    expect(
      framesLostAfterReturn([
        frame(0, false),
        frame(16, true),
        frame(32, true),
      ]),
    ).toEqual([]);
    expect(
      framesLostAfterReturn([frame(0, true), frame(16, false)]),
    ).toHaveLength(1);
    expect(framesLostAfterReturn([frame(0, false)])).toHaveLength(1);
  });
});

describe("outcomes and budgets", () => {
  const journey = (outcome: Journey["outcome"], useful?: number): Journey => ({
    outcome,
    times: useful === undefined ? {} : { useful },
    reasons: outcome === "complete" ? [] : ["deals: answered 503"],
  });

  it("never reads a journey with gaps as complete", () => {
    const marks = { useful: true, failed: false };
    expect(outcomeOf(marks, true, [])).toBe("complete");
    expect(outcomeOf(marks, true, ["magic: no answer"])).toBe("degraded");
    expect(outcomeOf(marks, false, [])).toBe("useful");
    expect(outcomeOf({ useful: false, failed: false }, false, [])).toBe(
      "timed out",
    );
    expect(outcomeOf({ useful: true, failed: true }, true, [])).toBe("failed");
  });

  it("counts a degraded or unreached journey as never against a budget", () => {
    expect(
      budgetSamples(
        [journey("complete", 30), journey("degraded", 20), journey("complete")],
        "useful",
      ),
    ).toEqual([30, Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]);
  });

  it("tallies outcomes and reasons", () => {
    const { outcomes, reasons } = tally([
      journey("complete", 1),
      journey("degraded", 1),
      journey("degraded", 1),
    ]);
    expect([...outcomes]).toEqual([
      ["complete", 1],
      ["degraded", 2],
    ]);
    expect([...reasons]).toEqual([["deals: answered 503", 2]]);
  });
});

describe("RequestLedger", () => {
  it("is the query client's retry count", () => {
    expect(QUERY_RETRIES).toBe(MAX_RETRIES);
  });

  it("charges a retry to the journey of the request it repeats", () => {
    const ledger = new RequestLedger();
    ledger.begin("refresh-1");
    const first = ledger.started("deals");
    ledger.finished("deals", first, 503);
    expect(ledger.busy("refresh-1")).toBe(true);
    ledger.begin("refresh-2");
    const retry = ledger.started("deals");
    expect(retry).toBe("refresh-1");
    ledger.finished("deals", retry, 200);
    expect(ledger.busy("refresh-1")).toBe(false);
    expect(ledger.started("deals")).toBe("refresh-2");
  });

  it("stops waiting once the client has spent its retries", () => {
    const ledger = new RequestLedger();
    ledger.begin("load-1");
    for (let attempt = 0; attempt <= QUERY_RETRIES; attempt++) {
      ledger.finished("deals", ledger.started("deals"), 500);
    }
    expect(ledger.busy("load-1")).toBe(false);
  });

  it("expects no retry after a refusal or a lost connection", () => {
    const ledger = new RequestLedger();
    ledger.begin("load-1");
    ledger.finished("deals", ledger.started("deals"), 404);
    ledger.finished("me", ledger.started("me"), null);
    expect(ledger.busy("load-1")).toBe(false);
  });

  it("gives up on a retry that never came when released", () => {
    const ledger = new RequestLedger();
    ledger.begin("load-1");
    ledger.finished("deals", ledger.started("deals"), 501);
    ledger.release("load-1");
    expect(ledger.busy("load-1")).toBe(false);
  });
});

describe("Home's browser vitals", () => {
  const paint = (at: number, area = 100) => ({ at, area });
  const shift = (at: number, value: number, input = false) => ({
    at,
    value,
    input,
  });
  const load = (
    dayPaints: DayPaint[],
    shifts: Shift[] = [],
    roots = 1,
  ): Vitals => ({ dayPaints, shifts, roots, lcpMs: 300, settled: true });

  it("keeps LCP separate from the day paint and rejects a missing reading", () => {
    expect(vitalsReasons([{ ...load([paint(100)]), lcpMs: 1001 }])).toEqual([
      "LCP p95 1001 ms is over 1000 ms",
    ]);
    for (const lcpMs of [null, -1, 0, Number.NaN, Number.POSITIVE_INFINITY])
      expect(vitalsReasons([{ ...load([paint(100)]), lcpMs }])).toEqual([
        "load 1: LCP was not measured",
      ]);
    expect(vitalsReasons([{ ...load([paint(100)]), settled: false }])).toEqual([
      "load 1: Home did not settle",
    ]);
    expect(vitalsReasons([{ ...load([paint(100)]), lcpMs: 1000 }])).toEqual([]);
  });

  it("takes the day content's largest paint, however early or late", () => {
    expect(dayPaint([paint(100, 50), paint(1_500, 5_000)])?.at).toBe(1_500);
    expect(dayPaint([paint(100, 5_000), paint(900, 10)])?.at).toBe(100);
  });

  it("takes the earliest of equally large paints", () => {
    expect(dayPaint([paint(200), paint(700)])?.at).toBe(200);
  });

  it("fails a load whose day content never painted, and a run with no load", () => {
    expect(vitalsReasons([load([]), load([paint(300)])])).toEqual([
      "load 1: Home's day content never painted",
    ]);
    expect(vitalsReasons([])).toEqual(["no load was measured"]);
  });

  it("fails a load with no day root or with two", () => {
    expect(vitalsReasons([load([paint(300)], [], 0)])).toEqual([
      "load 1: Home has 0 day roots, not one",
    ]);
    expect(vitalsReasons([load([paint(300)], [], 2)])).toEqual([
      "load 1: Home has 2 day roots, not one",
    ]);
  });

  it("passes a day paint p95 of exactly the budget and fails one past it", () => {
    expect(vitalsReasons([load([paint(1_000)])])).toEqual([]);
    expect(vitalsReasons([load([paint(1_001)])])).toEqual([
      "day paint p95 1001 ms is over 1000 ms",
    ]);
  });

  it("judges the run's p95, not its best load", () => {
    const loads = [
      ...Array.from({ length: 18 }, () => load([paint(400)])),
      load([paint(1_500)]),
      load([paint(1_600)]),
    ];
    expect(vitalsP95(loads).dayPaintMs).toBe(1_500);
    expect(vitalsReasons(loads)).toEqual([
      "day paint p95 1500 ms is over 1000 ms",
    ]);
  });

  it("in relative mode leaves speed to the comparison but still fails an unmeasured load", () => {
    const slow = [load([paint(5_000)], [shift(0, 0.5)])];
    expect(vitalsReasons(slow, "relative")).toEqual([]);
    expect(vitalsReasons([load([])], "relative")).toEqual([
      "load 1: Home's day content never painted",
    ]);
    expect(vitalsReasons([], "relative")).toEqual(["no load was measured"]);
  });

  it("takes the median day paint for the comparison", () => {
    const loads = [400, 500, 900, 1_200, 3_000].map((at) => load([paint(at)]));
    expect(vitalsQuantile(loads, 0.5).dayPaintMs).toBe(900);
  });

  it("sums shifts within one session window and keeps the worst window", () => {
    const shifts = [shift(0, 0.04), shift(500, 0.04), shift(3_000, 0.05)];
    expect(sessionWindowCls(shifts)).toBeCloseTo(0.08);
  });

  it("closes a session window at five seconds even without a gap", () => {
    const steady = [0, 900, 1_800, 2_700, 3_600, 4_500, 5_400].map((at) =>
      shift(at, 0.02),
    );
    expect(sessionWindowCls(steady)).toBeCloseTo(0.12);
  });

  it("ignores a shift that input caused", () => {
    expect(sessionWindowCls([shift(0, 0.3, true)])).toBe(0);
  });

  it("fails a run whose CLS p95 is past 0.1", () => {
    const shifts = [shift(0, 0.06), shift(200, 0.06)];
    expect(vitalsReasons([load([paint(300)], shifts)])).toEqual([
      "CLS p95 0.120 is over 0.1",
    ]);
  });
});
