import { afterAll, afterEach, beforeEach, expect, vi } from "vitest";
import { restoreClipboardStubs } from "./src/design-system/clipboard-testing";
import { disarmHoverIntent } from "./src/design-system/hoverintent-testing";
import { loadLocale } from "./src/i18n/catalogs";
import { forgetEffectiveLocale } from "./src/i18n/locale";
import { settleFirstScreen } from "./src/lib/journeymarks";
import { forgetListAddresses } from "./src/lib/listreturn";
import { removeStored, STORAGE_KEYS } from "./src/lib/storage";
import { blankCellGate } from "./src/testing/blankcells";
import { logPastTheRunner } from "./src/testing/lateconsole";
import { fetchTheNetwork } from "./src/testing/no-network";
import {
  quietEmptyListAnswers,
  takeEmptyListAnswers,
  takeUnroutedSessionProbes,
} from "./src/testing/unrouted-session";
import { ASYNC_UTIL_TIMEOUT_MS } from "./vitest.budget";

await Promise.all([loadLocale("en"), loadLocale("de"), loadLocale("vi")]);

quietEmptyListAnswers();

// A case's LocaleProvider sets the language a translator without its own locale
// reads, and a pick also stores it. Each case starts with neither.
beforeEach(() => {
  forgetEffectiveLocale();
  removeStored(STORAGE_KEYS.locale);
});

// Each case starts on an empty performance timeline, as a new page does. A
// worker has one timeline, and the vm pool runs many files in that worker.
// jsdom's `performance` keeps no timeline, so it has nothing to clear.
beforeEach(() => {
  if (typeof performance.clearMarks === "function") performance.clearMarks();
});

// A test renders one surface at a time; none waits on Home's first paint.
settleFirstScreen();

// Every waiter that states no timeout gets the one per-waiter budget
// vitest.budget.ts derives. vitest has no setting for `vi.waitFor`'s default, so
// it is wrapped here; a waiter that passes its own timeout keeps it.
const vitestWaitFor = vi.waitFor;
vi.waitFor = <T>(
  callback: () => T | Promise<T>,
  options?: Parameters<typeof vitestWaitFor>[1],
) =>
  vitestWaitFor(
    callback,
    typeof options === "number"
      ? options
      : { ...options, timeout: options?.timeout ?? ASYNC_UTIL_TIMEOUT_MS },
  );

// Node ≥23 ships its own global Web Storage: a `localStorage` getter that
// yields undefined unless the process was started with --localstorage-file.
// Because the key already exists on the Node global, vitest's populateGlobal
// keeps it instead of copying the environment's Storage onto the test global
// (only keys on vitest's own KEYS allowlist override an existing global, and
// the storage keys are not on it).
//
// UNDER HAPPY-DOM THE WINDOW *IS* THE GLOBAL, so there is no second object to
// rebind from — which is how the suite went red on Node 26 while staying green
// on the Node 22 runner, where Node's getter does not exist and happy-dom's own
// storage stands. 970 failures across 58 files, all of them "Cannot read
// properties of undefined (reading 'setItem')".
//
// So this INSTALLS one rather than borrowing it: a Storage the tests can use,
// per test file, cleared between files because each gets its own module
// instance. It is deliberately the whole surface the DOM one has, because a
// partial double fails as a puzzle rather than as a missing feature.
class TestStorage implements Storage {
  private entries = new Map<string, string>();

  get length(): number {
    return this.entries.size;
  }

  clear(): void {
    this.entries.clear();
  }

  // EVERY ARGUMENT IS COERCED, because the real Storage does. A test calling
  // setItem(1, x) and then setItem("1", y) has written one entry to a browser
  // and would have written two here, which is a double that fails as a puzzle
  // rather than as a missing feature.
  getItem(key: string): string | null {
    return this.entries.get(String(key)) ?? null;
  }

  key(index: number): string | null {
    return [...this.entries.keys()][Math.trunc(Number(index)) || 0] ?? null;
  }

  removeItem(key: string): void {
    this.entries.delete(String(key));
  }

  setItem(key: string, value: string): void {
    this.entries.set(String(key), String(value));
  }
}

for (const key of ["localStorage", "sessionStorage"] as const) {
  const testGlobal: Record<string, unknown> = globalThis;
  // WORKING STORAGE IS LEFT ALONE. A DOM that provided its own — jsdom does,
  // and so does happy-dom on a runtime without Node's getter — keeps it, so
  // this repair is invisible everywhere it is not needed.
  const existing = testGlobal[key] as Storage | undefined;
  if (existing && typeof existing.setItem === "function") {
    continue;
  }
  const storage = new TestStorage();
  Object.defineProperty(globalThis, key, {
    get: () => storage,
    configurable: true,
  });
}

// A pointer arriving on a hover-intent trigger opens NOTHING in this suite.
//
// The hook settles on a real-millisecond timer and a test DOM's silent pointer
// reads as a resting hand, so an armed hook opens under any click at a moment
// machine load decides. Focus opens without the hook and is untouched. A case
// whose subject IS hover calls `armHoverIntent()`; hoverintent.inert.test.tsx
// fails if this stops.
vi.mock(import("./src/design-system/hoverintent"), async (importOriginal) => {
  const actual = await importOriginal();
  const { inertUnlessArmed } = await import(
    "./src/design-system/hoverintent-testing"
  );
  return { ...actual, useHoverIntent: inertUnlessArmed(actual.useHoverIntent) };
});
afterEach(disarmHoverIntent);

// The DOM stubs below need a DOM. This setup file runs for every suite, and
// most suites are node-environment; a file opts into a DOM with
// `@vitest-environment`. Unguarded, a stub throws "window is not defined" there.
if (typeof window !== "undefined") {
  // UNMOUNT what a case rendered. Testing Library arms this for itself only
  // when the runner has put `afterEach` on the global, and `globals` is off in
  // vite.config.ts — so RTL's own guard (`typeof afterEach === "function"`)
  // sees nothing and never fires. Nothing reports that: a render simply
  // outlives the case that made it, its React tree still mounted and its query
  // observers still subscribed, so the next case queries a document holding
  // every tree before it, and `notifyManager` goes on flushing renders into
  // trees no test owns — including after the file's own teardown. Calling
  // `cleanup()` per file is a habit rather than a guarantee, and the files that
  // forgot left whole screens subscribed. Registered ONCE, here, so a file
  // cannot forget; scripts/autocleanup.test.tsx fails if it stops arming.
  //
  // Imported HERE rather than at the top of the file: this setup runs for every
  // suite and most are node-environment, which would otherwise pay for
  // react-dom to register a hook with no DOM to unmount from.
  const { cleanup, configure } = await import("@testing-library/react");
  afterEach(cleanup);
  // Clear the session between tests so a saved Focus round cannot affect the next case.

  afterEach(() => window.sessionStorage.clear());
  configure({ asyncUtilTimeout: ASYNC_UTIL_TIMEOUT_MS });

  // Neither test DOM has the popover methods. A floating layer calls
  // showPopover() to reach the top layer, which a test DOM never paints, so
  // doing nothing is the faithful stand-in.
  if (!window.HTMLElement.prototype.showPopover) {
    window.HTMLElement.prototype.showPopover = () => {};
    window.HTMLElement.prototype.hidePopover = () => {};
  }
  // jsdom's own sheet hides each [popover] the no-op above never opens, and
  // outranks a plain author rule. base.css shows a mounted one, so this wins.
  const popoverShown = document.createElement("style");
  popoverShown.textContent = "[popover]{display:block !important}";
  document.head.append(popoverShown);

  // user-event wraps focus and blur once per window. Wrapped here first, its
  // wrappers are part of the shape every file must leave as it found it.
  const { patchFocus } = await import(
    "@testing-library/user-event/dist/esm/document/patchFocus.js"
  );
  patchFocus(window.HTMLElement);

  // CI's vm pool shares one DOM between a worker's files, so a prototype patch
  // a file leaves shadows the spies of every file after it.
  const prototypes = domPrototypes();
  const pristine = new Map(prototypes.map((proto) => [proto, shapeOf(proto)]));
  afterAll(() => {
    vi.restoreAllMocks();
    const leaks = prototypes.flatMap((proto) =>
      restorePrototype(proto, pristine.get(proto) ?? new Map()),
    );
    if (leaks.length > 0) {
      throw new Error(
        `this file left ${leaks.join(", ")} patched on a shared DOM prototype; ` +
          "patch it with vi.spyOn(...) and undo it with mockRestore()",
      );
    }
  });

  // The Margince Core draws its liquid on a WebGL canvas; jsdom has no GL
  // context. Returning null is the same signal a browser without WebGL gives,
  // and the Core has a REQUIRED CSS rendering of every state for exactly that
  // case (WDS-CORE-3) — so this stub is what makes the suite exercise the
  // fallback rung of the ladder rather than the shader.
  //
  // Assigned UNCONDITIONALLY, and that is the fix rather than the style choice:
  // jsdom DOES define getContext, as a method that throws "Not implemented". An
  // `if (!…)` guard therefore never fires, and every render of a screen carrying
  // the Core prints a twelve-line jsdom stack to stderr — noise that trains a
  // reader to ignore test output, which is where the next real error hides.
  //
  // Re-applied before EVERY case, not once at setup: a suite whose `afterEach`
  // calls `vi.restoreAllMocks()` (auth.test.tsx does) hands getContext back to
  // jsdom after its first case, and every later render brings the stack trace
  // back. The install at setup time covers a render that happens while a test
  // file is still being imported, before any hook has run.
  const stubCanvasContext = () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
  };

  stubCanvasContext();
  beforeEach(stubCanvasContext);

  // Every case opens at the same address, the way a new tab does.
  //
  // The address is not only a detail of the router. A list reads its search,
  // sort, filters and page size out of it (lib/urlstate.ts). So the hash one
  // case leaves behind is state the next case starts narrowed by.
  // That reads as an unrelated failure — a table with no rows, a chip already
  // chosen — and it is order-dependent, so the file passes when the case is run
  // alone. Registered here rather than per file because the leak belongs to
  // every suite that renders a list, including the ones nobody has written yet.
  //
  // Cleared to NOTHING rather than to `#/`, which is the same address but not
  // the same string: a suite proving that some path did not navigate asserts on
  // the hash it started with, and a baseline of `#/` would read as a move.
  //
  // This hook runs BEFORE a test file's own, so a suite that opens at a
  // specific address still gets it.
  beforeEach(() => {
    window.location.hash = "";
    // The entry's own state, where lib/historydepth.ts stamps how deep into
    // the app the reader is. happy-dom keeps one history for the whole file.
    // So a stamp another case left at this address is read as this case's own
    // depth. A record opened cold then steps back rather than going to its
    // list.
    window.history.replaceState(null, "");
    // The same leak, held in memory. lib/listreturn.ts remembers the address
    // each list last stood at, for one page load. A test file is one page load
    // for every case in it. So a case that narrows a list leaves the next one
    // a parent it never visited.
    forgetListAddresses();
  });
}

// The real `fetch` is never reachable from a unit test, so a query that
// outlives its stub cannot dial the dev port.
//
// Assigned at module scope, so a case's own `vi.stubGlobal("fetch", …)`
// captures this guard as the value `vi.unstubAllGlobals()` puts back.
//
// `no-network` is imported above for its capture, which reads
// `globalThis.fetch` before the line below replaces it. Loaded any later it
// captures the guard, and the cases that want a server get it back.
if (typeof fetchTheNetwork !== "function") {
  throw new Error(
    "no-network captured no fetch: this setup file imports it too late",
  );
}

globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
  const request = input instanceof Request ? input : null;
  const method = request?.method ?? init?.method ?? "GET";
  const url = request ? request.url : String(input);
  // Refused rather than resolved: an answer this file invented would let a
  // case assert against a shape its own stub never described.
  return Promise.reject(
    new Error(`no fetch stub answered ${method} ${url} in this test`),
  );
};

// A case that left `GET /me` unrouted FAILS, rather than warning into the log.
//
// The stub cannot guess a session, so it refuses one — and a refused session
// reads as a malformed one: every capability hook fails closed and the surface
// draws its denied branch. Which branch a case then asserts against depends on
// whether that query settled first, so the case passes alone and fails under
// load, on a different name each run (#3483). Failing here makes the branch a
// case runs against its own choice again.
//
// Registered for every environment, not just jsdom: the stub is reachable from
// any suite that imports it, and a guard that skips where it thinks the defect
// cannot be is how a census stops seeing its subject.
//
// The guessed routes are cleared before each case. They print only for a
// failing case, after every afterEach, so a throwing hook cannot leak them.
beforeEach(({ onTestFailed }) => {
  takeEmptyListAnswers();
  onTestFailed(() => {
    const answered = takeEmptyListAnswers();
    if (answered.length === 0) return;
    console.error(
      `the fetch stub answered ${answered.join(", ")} with an empty list because no route was given; if the failure reads a body that is not a list, route it.`,
    );
  });
});

// Read AFTER the case rather than watched during it, because the probe can fire
// from a render the case kicked off and never awaited — which is exactly the
// case that would otherwise pass.
afterEach(() => {
  const unrouted = takeUnroutedSessionProbes();
  if (unrouted > 0) {
    throw new Error(
      `this case left GET /me unrouted (${unrouted} probe(s)): the fetch stub refused a session ` +
        "it cannot guess, so every capability hook failed closed and the surface drew its denied " +
        "branch. Route it — '\"GET /me\": meRoute({ … })' with the grants the case is about — or, " +
        "if the denied branch is the point, take the count with takeUnroutedSessionProbes() to say so.",
    );
  }
});

// A list cell that drew a blank FAILS its case.
const blankCells = blankCellGate();
const consoleError = console.error;
console.error = (...args: unknown[]) => {
  blankCells.hear(args);
  consoleError(...args);
};
afterEach(() => blankCells.settle());

// Work a case started and never awaited may still log after its last assertion.
// A worker that closes with that line on the wire fails the whole shard, every
// test green. So a file yields once for that work to log in the open, then
// writes whatever it logs later to stderr itself. Only the vm pool gives each
// file its own console; a thread's console serves the files after this one.
afterAll(async () => {
  await new Promise<void>((resolve) => setTimeout(resolve, 25));
  // A thread runs many files on one console, so each file hands it back. In one
  // hook with the lines below: `afterAll` hooks run last to first, so one of
  // its own would put the runner's `console.error` back over them.
  console.error = consoleError;
  if (process.env.VITEST_VM_POOL === "1") {
    logPastTheRunner(
      console,
      expect.getState().testPath ?? "a test file",
      process.stderr,
    );
  }
});

// A stubbed clipboard belongs to the case that installed it.
//
// `stubClipboard` replaces `navigator.clipboard` outright, and a case that
// fails an assertion never reaches a restore of its own — so the stub stands
// for every later case in the file, which reads as a run of unrelated failures
// with the real one first and unremarkable. Registered here rather than per
// file because the leak belongs to every suite that stubs, including the ones
// nobody has written yet, and AFTER the probe check above so that under
// vitest's stacked hook order the navigator is handed back even when that
// check is the thing that throws.
afterEach(restoreClipboardStubs);

// The calendar-drift lane: run the whole suite as if it were N days from now.
//
// A test must not depend on the real clock. The half of that rule a grep can
// hold is small — "an absolute date in a file that never pins the clock" matches
// most of this suite's fixtures, nearly all of them harmless — because a date
// only misleads when the COMPONENT compares it to now to decide a state, and
// nothing static separates those from the dates a component merely formats. So
// the check is a second RUN: shift the clock, require the same verdict.
//
// Only the no-argument Date and Date.now move. Timers stay real, because a
// suite-wide vi.useFakeTimers would change what every async test is waiting for
// and report its own breakage as calendar drift. A test that pins its own clock
// overrides this and is unaffected, which is correct: it is already immune to
// what this looks for.
//
// `make fe-clock-drift` runs it; docs/reference/make-targets.md says why it runs
// daily on main rather than on a pull request.
const skewRequest = process.env.FE_CLOCK_SKEW_DAYS ?? "";
if (skewRequest !== "") {
  const days = Number(skewRequest);
  // A gate that cannot arm must FAIL, not run the ordinary suite and report
  // green. Number("") is 0 and Number("later") is NaN, so a typo or a stray
  // quote would otherwise shift no clock at all — and a lane that silently
  // checks nothing is the same colour as one that checked everything, which is
  // the confusion this lane was built to remove.
  if (!Number.isFinite(days) || days === 0) {
    throw new Error(
      `FE_CLOCK_SKEW_DAYS=${skewRequest} is not a non-zero number of days: the clock-drift lane ` +
        "would run the ordinary suite and report green over a check that never happened",
    );
  }
  const skewMs = days * 24 * 60 * 60 * 1000;
  const RealDate = globalThis.Date;
  class SkewedDate extends RealDate {
    // ConstructorParameters names only Date's last overload, which never has
    // zero arguments; the no-argument form is the one this lane moves.
    constructor(...args: [] | ConstructorParameters<typeof Date>) {
      if (args.length === 0) {
        super(vi.getRealSystemTime() + skewMs);
        return;
      }
      super(...args);
    }
    static now(): number {
      return vi.getRealSystemTime() + skewMs;
    }
  }
  globalThis.Date = SkewedDate as DateConstructor;
  // The instrument proves itself before any test runs. Everything this lane
  // reports rests on the clock actually having moved, and that is one
  // assignment away from being true of nothing.
  const shifted = Date.now() - vi.getRealSystemTime();
  if (Math.abs(shifted - skewMs) > 1000) {
    throw new Error(
      `the clock-drift skew did not take: Date.now() is ${shifted}ms ahead, want ${skewMs}ms`,
    );
  }
}

/** Every DOM class prototype the test window exposes. Not `instanceof
 * EventTarget`: that global stays Node's, which no DOM node inherits from. */
function domPrototypes(): object[] {
  const domEventTarget: object = Object.getPrototypeOf(Node.prototype);
  const found = new Set<object>([domEventTarget, Range.prototype]);
  const testGlobal: Record<string, unknown> = globalThis;
  for (const name of Object.getOwnPropertyNames(globalThis)) {
    const value = /^[A-Z]/.test(name) ? testGlobal[name] : null;
    const proto: unknown = typeof value === "function" ? value.prototype : null;
    if (
      typeof proto === "object" &&
      proto !== null &&
      Object.prototype.isPrototypeOf.call(domEventTarget, proto)
    ) {
      found.add(proto);
    }
  }
  return [...found];
}

type Shape = ReadonlyMap<PropertyKey, PropertyDescriptor>;

/** Every own key of a prototype, symbols included, with its descriptor. */
function shapeOf(proto: object): Shape {
  return new Map(
    Reflect.ownKeys(proto).flatMap(
      (key): [PropertyKey, PropertyDescriptor][] => {
        const descriptor = Reflect.getOwnPropertyDescriptor(proto, key);
        return descriptor ? [[key, descriptor]] : [];
      },
    ),
  );
}

/** Puts back each key a file added or replaced, and names it. */
function restorePrototype(proto: object, before: Shape): string[] {
  const made: unknown = Reflect.get(proto, "constructor");
  const owner = typeof made === "function" ? made.name : "a DOM class";
  const leaks: string[] = [];
  const now = shapeOf(proto);
  for (const key of new Set([...before.keys(), ...now.keys()])) {
    const was = before.get(key);
    const is = now.get(key);
    if (was && is && sameDescriptor(was, is)) continue;
    const named = typeof key === "symbol" ? `[${String(key)}]` : `.${key}`;
    leaks.push(`${owner}.prototype${named}`);
    if (was) {
      Object.defineProperty(proto, key, was);
    } else {
      Reflect.deleteProperty(proto, key);
    }
  }
  return leaks;
}

function sameDescriptor(a: PropertyDescriptor, b: PropertyDescriptor): boolean {
  return (
    a.value === b.value &&
    a.get === b.get &&
    a.set === b.set &&
    a.writable === b.writable &&
    a.enumerable === b.enumerable &&
    a.configurable === b.configurable
  );
}
