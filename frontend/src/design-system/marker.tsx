// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { hash, inksFor, type LineBox, type MarkType } from "./marker/geometry";
import { usePrefersReducedMotion } from "./motion";
import "./marker.css";

export type { MarkType };

type Stroke = Readonly<{
  key: string;
  mark: number;
  shape: string;
  pen: string;
  penWidth: number;
  length: number;
  under: boolean;
  delay: number;
  duration: number;
}>;

/** What a root marks on its own: a link or verb in running text, never a headline. */
const LINKS =
  ":is(a[href], .quiet-link, .link-button):not(.heading *, .entity-link)";
const OUTLINES: readonly MarkType[] = ["underline", "circle", "box"];
/** Longer words would wrap, and a circle or box cannot follow a wrap. */
const SHORT_LINK = 18;

// px per ms; a hand slows on a long stroke, so a duration is clamped.
const PEN_SPEED = 0.9;
const HIGHLIGHT_SPEED = 1.15;
const MIN_MS = 260;
const MAX_MS = 820;
const LINE_GAP = 60;
const MARK_GAP = 140;
/** Home opens many times a day: a root's marks share one second, and the roots
 *  that come into view together start one after another within 0.4s. */
const ROOT_SPAN = 1000;
const WAVE_STEP = 100;
const WAVE_SPAN = 400;
const PEN_EASE = "cubic-bezier(0.45, 0.05, 0.25, 1)";
// The layers are 1px boxes that overflow, so a mask needs a region of its own.
const MASK_SPAN = 20_000;

/** A phrase to mark inside a root that `useMarker` draws. */
export function Mark({
  type = "highlight",
  children,
}: Readonly<{ type?: MarkType; children: ReactNode }>) {
  return (
    <span className="marker-mark" data-mark={type}>
      {children}
    </span>
  );
}

/** A link's mark comes from its words and how many links before it in the
 *  root say the same, so a re-render or a resize never deals a new one. Two
 *  neighbours never take one shape, so a row of links reads as drawn by hand. */
function linkMark(words: string, nth: number, before: MarkType | undefined): MarkType {
  if ([...words].length > SHORT_LINK) return "underline";
  const at = hash(`${words}${nth}`) % OUTLINES.length;
  const type = OUTLINES[at] ?? "underline";
  return type === before ? (OUTLINES[(at + 1) % OUTLINES.length] ?? type) : type;
}

function ownedBy(root: HTMLElement, selector: string): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(selector)].filter(
    (mark) => mark.closest(".marker") === root,
  );
}

function dealLinkMarks(root: HTMLElement): void {
  const seen = new Map<string, number>();
  let before: MarkType | undefined;
  for (const link of ownedBy(root, LINKS)) {
    const words = (link.textContent ?? "").trim();
    const nth = seen.get(words) ?? 0;
    seen.set(words, nth + 1);
    const type = linkMark(words, nth, before);
    before = type;
    if (link.dataset.mark !== type) link.dataset.mark = type;
  }
}

function isMarkType(value: string | undefined): value is MarkType {
  return value === "highlight" || OUTLINES.some((type) => type === value);
}

/** A phrase's line boxes: one per line it wraps onto, its fragments joined. */
function linesOf(mark: HTMLElement, left: number, top: number): LineBox[] {
  const range = document.createRange();
  range.selectNodeContents(mark);
  const lines: { left: number; top: number; right: number; bottom: number }[] = [];
  for (const rect of range.getClientRects()) {
    if (rect.width <= 1) continue;
    const box = {
      left: rect.left - left,
      top: rect.top - top,
      right: rect.right - left,
      bottom: rect.bottom - top,
    };
    const line = lines.find(
      (seen) => box.top < seen.bottom - 2 && box.bottom > seen.top + 2,
    );
    if (!line) {
      lines.push(box);
      continue;
    }
    line.left = Math.min(line.left, box.left);
    line.right = Math.max(line.right, box.right);
    line.top = Math.min(line.top, box.top);
    line.bottom = Math.max(line.bottom, box.bottom);
  }
  return lines;
}

/** The root's strokes in reading order, fitted into `ROOT_SPAN`. */
function strokesOf(root: HTMLElement, marks: readonly HTMLElement[]): Stroke[] {
  const frame = root.getBoundingClientRect();
  const left = frame.left + root.clientLeft;
  const top = frame.top + root.clientTop;
  const strokes: Stroke[] = [];
  let clock = 0;
  marks.forEach((mark, index) => {
    const type = mark.dataset.mark;
    if (!isMarkType(type)) return;
    const lines = linesOf(mark, left, top);
    const seed = hash(`${mark.textContent ?? ""}${index}`);
    const speed = type === "highlight" ? HIGHLIGHT_SPEED : PEN_SPEED;
    const inks = inksFor(type, lines, seed);
    inks.forEach((ink, line) => {
      const duration = Math.min(MAX_MS, Math.max(MIN_MS, ink.length / speed));
      strokes.push({ ...ink, key: `${index}-${line}`, mark: index, delay: clock, duration });
      clock += duration + (line < inks.length - 1 ? LINE_GAP : 0);
    });
    if (inks.length > 0) clock += MARK_GAP;
  });
  const fit = Math.min(1, ROOT_SPAN / Math.max(1, clock - MARK_GAP));
  return strokes.map((stroke) => ({
    ...stroke,
    delay: Math.round(stroke.delay * fit),
    duration: Math.round(stroke.duration * fit),
  }));
}

type Watched = Readonly<{ deal: () => void; measure: () => void }>;
const watched = new Map<Element, Watched>();
let resizes: ResizeObserver | undefined;

/** One observer for every root, so a resize deals every root's marks before
 *  any root reads a box, and the page lays out once. */
function watchSize(root: HTMLElement, watch: Watched): () => void {
  resizes ??= new ResizeObserver((entries) => {
    const roots = entries.flatMap((entry) => watched.get(entry.target) ?? []);
    for (const each of roots) each.deal();
    for (const each of roots) each.measure();
  });
  watched.set(root, watch);
  resizes.observe(root);
  return () => {
    watched.delete(root);
    resizes?.unobserve(root);
  };
}

let wave: { root: HTMLElement; begin: (after: number) => void }[] = [];

/** Roots that come into view in one frame draw in the page's reading order. */
function joinWave(root: HTMLElement, begin: (after: number) => void): void {
  if (wave.length === 0) {
    requestAnimationFrame(() => {
      const batch = wave.sort((a, b) =>
        a.root.compareDocumentPosition(b.root) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1,
      );
      wave = [];
      const step = Math.min(WAVE_STEP, WAVE_SPAN / batch.length);
      batch.forEach((entry, at) => entry.begin(Math.round(at * step)));
    });
  }
  wave.push({ root, begin });
}

type RootEvents = Readonly<{
  draw: (strokes: Stroke[]) => void;
  begin: (after: number) => void;
  point: (mark: number) => void;
}>;

/** Deals and measures a root whenever its size, its words or its fonts change,
 *  joins a wave when it first comes into view, and reports the mark under the
 *  pointer. Returns what stops it all. */
function watchRoot(root: HTMLElement, on: RootEvents): () => void {
  let marks: HTMLElement[] = [];
  const deal = () => dealLinkMarks(root);
  const measure = () => {
    marks = ownedBy(root, "[data-mark]");
    on.draw(strokesOf(root, marks));
  };
  const stopSize = watchSize(root, { deal, measure });
  let frame = 0;
  const again = () => {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      deal();
      measure();
    });
  };
  const changes = new MutationObserver((records) => {
    if (records.some((record) => !inLayer(record.target))) again();
  });
  changes.observe(root, { childList: true, subtree: true, characterData: true });
  document.fonts?.ready.then(again, again);
  const view = new IntersectionObserver(
    ([entry]) => {
      if (!entry?.isIntersecting) return;
      view.disconnect();
      joinWave(root, on.begin);
    },
    { rootMargin: "0px 0px -12% 0px" },
  );
  view.observe(root);
  const point = (event: PointerEvent) => {
    const over =
      event.target instanceof Element ? event.target.closest("[data-mark]") : null;
    on.point(over instanceof HTMLElement ? marks.indexOf(over) : -1);
  };
  root.addEventListener("pointerover", point);
  root.addEventListener("pointerleave", point);
  return () => {
    stopSize();
    cancelAnimationFrame(frame);
    changes.disconnect();
    view.disconnect();
    root.removeEventListener("pointerover", point);
    root.removeEventListener("pointerleave", point);
  };
}

/** Our own strokes change the root's tree too, and must not measure it again. */
function inLayer(node: Node): boolean {
  const element = node instanceof Element ? node : node.parentElement;
  return Boolean(element?.closest(".marker-layer"));
}

/** Draws, inside the root its `ref` lands on (an element with the `marker`
 *  class, `layers` its last children), a `Mark`'s highlight and a hand-drawn
 *  underline, circle or box round each link: on first view, in reading order. */
export function useMarker(): Readonly<{
  ref: (root: HTMLElement | null) => void;
  layers: ReactNode;
}> {
  const [element, setElement] = useState<HTMLElement | null>(null);
  const [strokes, setStrokes] = useState<readonly Stroke[]>([]);
  const [after, setAfter] = useState<number>();
  const [armed, setArmed] = useState(false);
  const [hot, setHot] = useState(-1);
  const reduced = usePrefersReducedMotion();
  const masks = useId().replaceAll(/[^\w-]/g, "");

  useEffect(() => {
    // Without the observers (an old engine, a test DOM) a link keeps its hairline.
    if (
      !element ||
      typeof IntersectionObserver === "undefined" ||
      typeof ResizeObserver === "undefined"
    )
      return;
    return watchRoot(element, { draw: setStrokes, begin: setAfter, point: setHot });
  }, [element]);

  // Armed on the frame after the hidden pen has painted, so the draw always runs.
  const seen = reduced || after !== undefined;
  useEffect(() => {
    if (!seen || armed) return;
    let second = 0;
    const first = requestAnimationFrame(() => {
      second = requestAnimationFrame(() => setArmed(true));
    });
    return () => {
      cancelAnimationFrame(first);
      cancelAnimationFrame(second);
    };
  }, [seen, armed]);

  const start = reduced ? 0 : (after ?? 0);
  useLandings(element, strokes, armed, reduced ? undefined : start);
  const layer = (under: boolean) => (
    <MarkerLayer
      under={under}
      strokes={strokes}
      masks={masks}
      hot={hot}
      start={start}
      armed={armed}
      moving={armed && !reduced}
    />
  );
  return {
    ref: setElement,
    layers: (
      <>
        {layer(true)}
        {layer(false)}
      </>
    ),
  };
}

/** One layer of strokes: the highlights under the words, or the pen over them.
 *  Each ink shows through a mask whose pen path travels as its dash runs out. */
function MarkerLayer({
  under,
  strokes,
  masks,
  hot,
  start,
  armed,
  moving,
}: Readonly<{
  under: boolean;
  strokes: readonly Stroke[];
  masks: string;
  hot: number;
  start: number;
  armed: boolean;
  moving: boolean;
}>) {
  return (
    <svg
      aria-hidden="true"
      className="marker-layer"
      data-under={under ? "" : undefined}
      width="1"
      height="1"
    >
      {strokes
        .filter((stroke) => stroke.under === under)
        .map((stroke) => {
          const id = `${masks}-${stroke.key}`;
          const travel = `stroke-dashoffset ${stroke.duration}ms ${PEN_EASE} ${stroke.delay + start}ms`;
          return (
            <g key={stroke.key}>
              <mask
                id={id}
                maskUnits="userSpaceOnUse"
                x={-MASK_SPAN / 2}
                y={-MASK_SPAN / 2}
                width={MASK_SPAN}
                height={MASK_SPAN}
              >
                <path
                  d={stroke.pen}
                  fill="none"
                  stroke="white"
                  strokeDasharray={stroke.length + 1}
                  strokeDashoffset={armed ? 0 : stroke.length + 1}
                  strokeLinecap={under ? "butt" : "round"}
                  strokeLinejoin="round"
                  strokeWidth={stroke.penWidth}
                  style={{ transition: moving ? travel : "none" }}
                />
              </mask>
              <path
                className="marker-ink"
                d={stroke.shape}
                mask={`url(#${id})`}
                data-hot={stroke.mark === hot ? "" : undefined}
              />
            </g>
          );
        })}
    </svg>
  );
}

/** Each link drops its hairline as its own mark lands; a link that arrives
 *  after the first draw has its mark at once, so it drops the hairline at once. */
function useLandings(
  root: HTMLElement | null,
  strokes: readonly Stroke[],
  armed: boolean,
  start: number | undefined,
): void {
  const landed = useRef(new WeakSet<HTMLElement>());
  const first = useRef(true);
  useEffect(() => {
    if (!armed || !root) return;
    const timed = first.current && start !== undefined;
    first.current = false;
    ownedBy(root, "[data-mark]").forEach((mark, index) => {
      if (landed.current.has(mark)) return;
      landed.current.add(mark);
      const last = strokes.filter((stroke) => stroke.mark === index).at(-1);
      const land = timed && last ? start + last.delay + last.duration : 0;
      mark.style.setProperty("--mark-land", `${land}ms`);
      mark.dataset.markLanded = "";
    });
  }, [root, strokes, armed, start]);
}
