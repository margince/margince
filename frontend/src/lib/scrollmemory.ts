import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { watchAddress } from "./router";

// Where the reader was on the page they just left.
//
// The document itself never scrolls here — `.app` is exactly one viewport tall
// and the content COLUMN scrolls — and that column is the same element on every
// route. So the shell has always had to reset it, or the offset one page was
// left at carried straight into the next. What it did was reset to the top on
// EVERY address change, Back and Forward included: the reader who scrolled a
// long list, opened a record and came back was returned to the list and not to
// their place in it, which is half of what Back is for.
//
// One page can have more than one of these. A full-height screen gives its own
// element the overflow and the page column then never moves at all — on the
// companies list the rows are 8800px inside a 400px box while the column that
// surrounds it is exactly its own height. Each such element is a LANE, named by
// its caller, and a lane is remembered separately: restoring a list's rows into
// the page column would scroll the wrong box by the right amount.
//
// Memory is per page LOAD, deliberately. A reload has no place to return to —
// the rows are being fetched again — and pretending otherwise would jump a
// reader into a list that is still arriving.

/**
 * The history entry the reader is on: a counter, behind a token for THIS load.
 *
 * The browser gives an entry no identity of its own, so one is stamped into
 * `history.state` the first time each entry is seen. The counter alone is not
 * enough, because `history.state` OUTLIVES the page it was written on while the
 * offsets below do not: after a reload the counter restarts at 1 and the entries
 * visited before it still carry `e1`, `e2` and so on. The first entry stamped
 * after that reload answers to a name an older entry already holds, and a
 * reader's place in one list is then restored onto another.
 *
 * The token is what an id is unique WITHIN, so it is minted per load and again
 * whenever the offsets are dropped — the two have the same lifetime, and that is
 * the whole invariant.
 */
let stamped = 0;
let loadToken = newLoadToken();

function newLoadToken(): string {
  // Only has to differ from the tokens of loads whose entries are still in this
  // history, so a short unique suffix is enough and needs no clock.
  //
  // `crypto` rather than `Math.random`: nothing here is a secret — the token
  // names a page load to itself — but a scanner cannot tell that from the call,
  // and neither can the next reader. The API that is always safe to have read is
  // the one to use, and there is no fallback because every runtime this ships to
  // has it (browsers since 2021, and jsdom through Node's own webcrypto).
  return globalThis.crypto.randomUUID().slice(0, 8);
}

const ENTRY_KEY = "marginceEntry";

/** Narrowed rather than asserted: `history.state` is whatever was put there. */
function asRecord(state: unknown): Readonly<Record<string, unknown>> | null {
  return typeof state === "object" && state !== null
    ? Object.fromEntries(Object.entries(state))
    : null;
}

function entryOf(state: unknown): string | undefined {
  const carried = asRecord(state)?.[ENTRY_KEY];
  return typeof carried === "string" ? carried : undefined;
}

/**
 * This history entry's id, stamping one if the entry has none.
 *
 * `replaceState` rather than a push: naming the entry the reader is already on
 * must not create another one, and it fires no `hashchange`, so nothing
 * downstream mistakes the stamp for a navigation.
 */
export function historyEntryId(): string {
  const existing = entryOf(globalThis.history.state);
  if (existing) {
    return existing;
  }
  stamped += 1;
  const id = `${loadToken}-e${stamped}`;
  const carried = asRecord(globalThis.history.state);
  const state = carried ? { ...carried, [ENTRY_KEY]: id } : { [ENTRY_KEY]: id };
  globalThis.history.replaceState(state, "");
  return id;
}

/** The id of the history entry the browser is on, re-rendering on each move. */
export function useHistoryEntryId(): string {
  return useSyncExternalStore(watchAddress, historyEntryId, () => "");
}

/**
 * Forget every remembered offset and fold. For tests, which share one document.
 *
 * The load token goes with them: dropping the offsets is what a reload does, and
 * the ids minted after it must not answer to entries stamped before it.
 */
export function forgetScrollMemory(): void {
  offsets.clear();
  folds.clear();
  placeKept = false;
  stamped = 0;
  loadToken = newLoadToken();
}

const offsets = new Map<string, number>();

// An offset holds only over the content height it was read at. So a fold above
// the content is remembered with it, by a `place` that names the entry.
const folds = new Map<string, boolean>();

/** Whether the fold at `place` was left open, or `undefined` for a new place. */
export function foldLeftAt(place: string): boolean | undefined {
  return folds.get(place);
}

/** Remember the fold at `place` as open or shut. */
export function keepFoldAt(place: string, open: boolean): void {
  folds.set(place, open);
}

function arrivalOffset(place: string, sameView: boolean): number | null {
  const remembered = offsets.get(place);
  if (remembered !== undefined) {
    return remembered;
  }
  return sameView ? null : 0;
}

let placeKept = false;

/**
 * Keep the page's place across the next move to another view of the same
 * record. A record's tab strip calls it on a press; any other move opens the
 * new view at its top.
 */
export function keepPlaceOnNextMove(): void {
  placeKept = true;
}

/** Cancel `keepPlaceOnNextMove`, for a press that moved no address. */
export function dropKeptPlace(): void {
  placeKept = false;
}

function takeKeptPlace(): boolean {
  const kept = placeKept;
  dropKeptPlace();
  return kept;
}

/** What a reader does to take a scroll position into their own hands. */
export const READER_GESTURES = [
  "wheel",
  "touchstart",
  "keydown",
  "pointerdown",
] as const;

/** The offset each element is being sought to, while a seek is live. */
const sought = new Map<HTMLElement, number>();

/**
 * Puts `element` at `top`, and again as its content grows, until the offset
 * lands or the reader takes over. Returns what stops it sooner.
 */
// A body still arriving is too short for `top`, and the clamp outlasts its
// growth. Gestures mark the reader, since a retry fires scroll events too.
export function seekScrollTop(
  element: HTMLElement,
  top: number,
  {
    onLanded,
    stillOurs = () => true,
  }: Readonly<{ onLanded?: () => void; stillOurs?: () => boolean }> = {},
): () => void {
  let growth: MutationObserver | null = null;
  let resize: ResizeObserver | null = null;
  let seeking = true;
  const stop = () => {
    seeking = false;
    if (sought.get(element) === top) sought.delete(element);
    growth?.disconnect();
    resize?.disconnect();
    for (const gesture of READER_GESTURES) {
      element.removeEventListener(gesture, stop);
    }
  };
  const attempt = () => {
    if (!seeking) return;
    if (!stillOurs()) {
      stop();
      return;
    }
    element.scrollTop = top;
    // Within a pixel: an offset is fractional where the device pixel ratio is
    // not whole, and an exact test never lands.
    if (Math.abs(element.scrollTop - top) < 1) {
      stop();
      onLanded?.();
    }
  };
  attempt();
  if (!seeking) return stop;
  sought.set(element, top);
  for (const gesture of READER_GESTURES) {
    element.addEventListener(gesture, stop, { passive: true });
  }
  // The pane's own box does not grow with its content, so its children are
  // watched too. One grows when an image inside it loads, and no node moves.
  if (typeof ResizeObserver === "function") {
    const observer = new ResizeObserver(attempt);
    observer.observe(element);
    for (const child of element.children) observer.observe(child);
    resize = observer;
  }
  if (typeof MutationObserver === "function") {
    growth = new MutationObserver((changes) => {
      for (const change of changes) {
        for (const added of change.addedNodes) {
          if (added instanceof Element && added.parentElement === element) {
            resize?.observe(added);
          }
        }
      }
      attempt();
    });
    growth.observe(element, { childList: true, subtree: true });
  }
  return stop;
}

/**
 * Keep `columnRef` at the offset this history entry was left at.
 *
 * The trigger is a move to another entry, Back and Forward included, once
 * `address`, the page on screen, follows it. On the way OUT the current offset
 * is recorded against the entry being left; on the way IN a recorded one is
 * restored. A new entry with the same `view` as the one left keeps the offset
 * it arrives with, when `keepPlaceOnNextMove` asked for it. Anything else
 * opens at the top: a page nobody has visited has no place to return to.
 *
 * The restore is RETRIED while the column grows. A list restores its rows a
 * moment after the address arrives, so the first attempt lands against a column
 * that is still short and the browser clamps it — which is how a restore
 * silently becomes a scroll to somewhere near the top. Retrying until the
 * offset is actually reachable is what makes it land, and a reader who scrolls
 * in the meantime is left alone: their scroll is the answer to where they want
 * to be.
 *
 * `span: "load"` keys the lane by name alone, for a surface the reader returns
 * to through a NEW entry — the Worklist drawer reopened by a record's way back.
 */
export function useScrollMemory(
  columnRef: React.RefObject<HTMLElement | null>,
  address: string,
  {
    lane = "page",
    span = "entry",
    view,
  }: Readonly<{
    lane?: string;
    span?: "entry" | "load";
    view?: string;
  }> = {},
): void {
  // Recomputed per address rather than read in the effect, so the id belongs to
  // the entry being LEFT when the cleanup runs — by then `history.state` is
  // already the next entry's.
  const [entry, setEntry] = useState(() => ({
    id: historyEntryId(),
    sameView: false,
  }));
  const viewLeft = useRef(view);
  const seeking = useRef(false);
  const current = useHistoryEntryId();
  const addressShown = useRef(address);
  // A change of address or of entry is the TRIGGER, and `history.state` is where
  // the answer lives. Keying the memory on the address instead would key it on
  // the URL, which a screen rewrites in place whenever a reader turns a dial.
  // biome-ignore lint/correctness/useExhaustiveDependencies: `current` is a trigger-only dep
  useEffect(() => {
    // A page held on screen past a move is not the new entry's page.
    const held =
      address === addressShown.current && address !== globalThis.location.hash;
    addressShown.current = address;
    if (held) {
      return;
    }
    const id = historyEntryId();
    const kept = view !== undefined && takeKeptPlace();
    const sameView = kept && view === viewLeft.current;
    viewLeft.current = view;
    setEntry((shown) => (shown.id === id ? shown : { id, sameView }));
  }, [address, view, current]);

  // The element this lane scrolls, as a value the effect below can depend on.
  //
  // A ref cannot be one: it is filled in after the render that returns it, and
  // an effect keyed on the ref OBJECT never re-runs when the element inside it
  // appears or is replaced. That is not a corner case — a screen that opens on a
  // board and draws its table only when the address asks for one has no rows at
  // all on the first commit, so the effect ran once against nothing and never
  // again. It cost that screen its scroll memory entirely, and intermittently,
  // because whether the table is there on the first commit is a matter of timing.
  //
  // No dependency list, so this runs after EVERY render and asks one identity
  // question. Setting state only when the answer changed is what keeps that from
  // being a loop.
  const [scroller, setScroller] = useState<HTMLElement | null>(null);
  useEffect(() => {
    if (columnRef.current !== scroller) {
      setScroller(columnRef.current);
    }
  });

  useEffect(() => {
    if (!scroller) {
      return;
    }
    const place = span === "load" ? `load:${lane}` : `${entry.id}:${lane}`;
    const target = arrivalOffset(place, entry.sameView);
    let stopSeeking = () => {};
    if (target === null) {
      offsets.set(place, sought.get(scroller) ?? scroller.scrollTop);
    } else {
      seeking.current = true;
      stopSeeking = seekScrollTop(scroller, target, {
        // Landed, so the restore is over. From here the element belongs to the
        // reader again and what it holds is worth remembering.
        onLanded: () => {
          seeking.current = false;
          offsets.set(place, scroller.scrollTop);
        },
        // Not ours to write to once the reader has moved on: the element may
        // now belong to the surface that replaced this one.
        stillOurs: () => {
          const ours = historyEntryId() === entry.id;
          seeking.current &&= ours;
          return ours;
        },
      });
    }

    const takeOver = () => {
      // The reader owns the position now, so stop aiming at the old one. What
      // they are looking at IS the answer from here, so it is written down at
      // once rather than waiting for a scroll event to carry it: a gesture that
      // only relinquished left a window with nothing remembered at all, and a
      // list torn down inside that window came back at its first row.
      seeking.current = false;
      offsets.set(place, scroller.scrollTop);
    };
    for (const gesture of READER_GESTURES) {
      scroller.addEventListener(gesture, takeOver, { passive: true });
    }

    // The ONE writer of this lane's offset. There are two moments worth
    // recording — every scroll, and the teardown — and each has the same three
    // ways of being wrong. Spelled twice, the teardown had none of the guards
    // and undid what the scrolls had got right.
    const remember = () => {
      // A restore still in flight: what the element holds is a clamp on the way
      // to the offset already remembered, not a place anyone chose.
      if (seeking.current) {
        return;
      }
      // And only while the reader is still ON this entry. A surface that goes
      // hands its DOM node to whatever renders in its place, and React reuses it
      // rather than building another: opening a record from a list puts the
      // record's OWN table in the element the list was scrolling, still carrying
      // this listener. The record then scrolls its table to the top on arrival,
      // as every table does, and that zero was filed under the list's entry —
      // a reader who had scrolled a long way down came back to the first row.
      // The element is no longer ours to read, whatever it still reports.
      if (historyEntryId() !== entry.id) {
        return;
      }
      // Gone from the document, where every measurement answers zero. React
      // detaches the DOM before a passive cleanup runs when the subtree
      // unmounts, which is exactly what opening a record does to a list.
      if (!scroller.isConnected) {
        return;
      }
      // A seek still under way, such as a tab strip holding its place, is where
      // the reader is headed. The clamp on the way there is not their choice.
      const headed = sought.get(scroller);
      if (headed !== undefined) {
        offsets.set(place, headed);
        return;
      }
      const bottom = scroller.scrollHeight - scroller.clientHeight;
      const remembered = offsets.get(place);
      if (remembered !== undefined && remembered > bottom) {
        // The range can no longer HOLD the offset already remembered, so
        // whatever the element reports is the browser clamping rather than a
        // choice. This is what leaving a list looks like from in here: opening a
        // record unmounts the rows, a list 8600px tall collapses to 575 with the
        // element still in the document, and both the scroll events for the
        // collapse and the teardown that follows report the clamp. Either one
        // replaced the reader's own offset a moment before Back came to ask for
        // it. Testing for a pin to the very BOTTOM was not enough: the collapse
        // arrives in steps, and a step landing short of the new bottom looks
        // like a choice.
        //
        // A reader who takes hold clears the remembered offset, so this never
        // stands between them and a list they have deliberately narrowed.
        return;
      }
      offsets.set(place, scroller.scrollTop);
    };
    scroller.addEventListener("scroll", remember, { passive: true });

    return () => {
      stopSeeking();
      seeking.current = false;
      scroller.removeEventListener("scroll", remember);
      for (const gesture of READER_GESTURES) {
        scroller.removeEventListener(gesture, takeOver);
      }
      // For the case this hook moves to another ENTRY while the element stays:
      // the offset belongs to the entry being left, and nothing else will write
      // it. Every guard that matters is inside `remember`.
      remember();
    };
  }, [scroller, entry, lane, span]);
}
