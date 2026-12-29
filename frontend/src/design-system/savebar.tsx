import { type ReactNode, type RefObject, useEffect, useRef } from "react";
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
    const { overflowY } = getComputedStyle(box);
    if (overflowY === "auto" || overflowY === "scroll") return box;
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

/**
 * Scrolls the focused field out from under the pinned bar: when the bar appears
 * or grows, when the field grows an error, and when focus moves under it.
 */
function useFocusClearOf(barRef: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const bar = barRef.current;
    if (!bar) return;
    const scroller = scrollerOf(bar);
    let pressed = false;
    const clear = () => {
      const field = focusedField(scroller, bar)?.getBoundingClientRect();
      const view = scroller.getBoundingClientRect();
      if (pressed || !field || field.top > view.bottom) return;
      const covered =
        field.bottom + FIELD_ROOM_PX - bar.getBoundingClientRect().top;
      const roomAbove = field.top - Math.max(view.top, 0);
      scroller.scrollTop += Math.max(0, Math.min(covered, roomAbove));
    };
    // An observer reports each new target once, in the next frame.
    const sizes = new ResizeObserver(clear);
    const watch = () => {
      sizes.disconnect();
      sizes.observe(bar);
      const field = focusedField(scroller, bar);
      if (field) sizes.observe(field);
    };
    // A scroll between press and release would move the target off the pointer.
    const press = () => {
      pressed = true;
    };
    const release = () => {
      pressed = false;
      watch();
    };
    watch();
    // The bar rises into place, so where it first stands is not where it stays.
    bar.addEventListener("animationend", clear);
    document.addEventListener("focusin", watch);
    document.addEventListener("pointerdown", press);
    document.addEventListener("pointerup", release);
    document.addEventListener("pointercancel", release);
    return () => {
      sizes.disconnect();
      bar.removeEventListener("animationend", clear);
      document.removeEventListener("focusin", watch);
      document.removeEventListener("pointerdown", press);
      document.removeEventListener("pointerup", release);
      document.removeEventListener("pointercancel", release);
    };
  }, [barRef]);
}
