import { type ReactNode, type RefObject, useEffect, useRef } from "react";
import { isTextEntry } from "../lib/keyguard";
import { scrolls } from "./scrollregion";
import "./savebar.css";

// The unsaved draft of a whole settings page, pinned to the foot of the view so
// the one Save for several sections is reachable from whichever section the
// reader edited last.
export function SaveBar({
  label,
  children,
}: Readonly<{ label: string; children: ReactNode }>) {
  const bar = useRef<HTMLElement>(null);
  useFocusClearOf(bar);
  return (
    <section ref={bar} className="save-bar" aria-label={label}>
      {children}
    </section>
  );
}

// The air left between a focused field and the bar, its focus ring included.
const FIELD_ROOM_PX = 8;

function scrollerOf(element: HTMLElement): Element {
  for (let box = element.parentElement; box; box = box.parentElement) {
    if (scrolls(box)) return box;
  }
  return document.scrollingElement ?? document.documentElement;
}

// The focused control with its label and error. A pressed button is left out:
// only a control that shows its focus is one the reader is working in.
function focusedField(scroller: Element, bar: HTMLElement): Element | null {
  const control = document.activeElement;
  if (
    !control?.matches(":focus-visible") ||
    !scroller.contains(control) ||
    bar.contains(control)
  ) {
    return null;
  }
  return control.closest(".field") ?? control;
}

const SCROLL_KEYS = new Set([
  "ArrowUp",
  "ArrowDown",
  "PageUp",
  "PageDown",
  "Home",
  "End",
]);

// Whether a key scrolls the page. In a text field it moves the caret, and a
// control that used it has prevented the scroll.
function scrollsPage(event: KeyboardEvent): boolean {
  const { key, target } = event;
  if (event.defaultPrevented || isTextEntry(target)) return false;
  if (key !== " ") return SCROLL_KEYS.has(key);
  return !(
    target instanceof Element && target.matches("button, input, summary")
  );
}

/**
 * Scrolls the focused field out from under the pinned bar. It answers a bar that
 * appears or grows, a field that grows an error, and focus that moves under it.
 */
function useFocusClearOf(barRef: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const bar = barRef.current;
    if (!bar) return;
    const scroller = scrollerOf(bar);
    // While pressed, a scroll would move the target off the pointer, so it is owed.
    let pressed = false;
    let owed = false;
    // The reader scrolled since they last typed or moved focus; that place is theirs.
    let readerScrolled = false;
    const clear = () => {
      if (pressed) {
        owed = true;
        return;
      }
      const field = focusedField(scroller, bar)?.getBoundingClientRect();
      const view = scroller.getBoundingClientRect();
      if (readerScrolled || !field || field.top > view.bottom) return;
      const covered =
        field.bottom + FIELD_ROOM_PX - bar.getBoundingClientRect().top;
      const roomAbove = field.top - Math.max(view.top, 0);
      const by = Math.min(covered, roomAbove);
      if (by > 0) scroller.scrollTop += by;
    };
    // An observer reports each new target once, in the next frame.
    const sizes = new ResizeObserver(clear);
    const watch = () => {
      sizes.disconnect();
      sizes.observe(bar);
      const field = focusedField(scroller, bar);
      if (field) sizes.observe(field);
    };
    const engage = () => {
      readerScrolled = false;
      watch();
    };
    const type = () => {
      pressed = false;
      engage();
    };
    const press = () => {
      pressed = true;
      owed = false;
    };
    const release = () => {
      pressed = false;
      if (owed) watch();
      owed = false;
    };
    // The browser takes a touch over to pan, and sends no pointerup.
    const pan = () => {
      pressed = false;
      readerScrolled = true;
    };
    const wheel = () => {
      readerScrolled = true;
    };
    // A press on a scrollbar may never report its release, so a key ends it.
    const key = (event: KeyboardEvent) => {
      if (scrollsPage(event)) readerScrolled = true;
      release();
    };
    watch();
    // The bar rises into place, so where it first stands is not where it stays.
    const listening = new AbortController();
    const heard = { signal: listening.signal, passive: true };
    bar.addEventListener("animationend", clear, heard);
    document.addEventListener("focusin", engage, heard);
    // Not keydown: touch keyboards and IMEs type without a usable one.
    document.addEventListener("input", type, heard);
    document.addEventListener("pointerdown", press, heard);
    document.addEventListener("pointerup", release, heard);
    document.addEventListener("pointercancel", pan, heard);
    document.addEventListener("wheel", wheel, heard);
    document.addEventListener("keydown", key, heard);
    return () => {
      sizes.disconnect();
      listening.abort();
    };
  }, [barRef]);
}
