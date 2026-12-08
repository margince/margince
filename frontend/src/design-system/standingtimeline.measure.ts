// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useMemo, useState } from "react";
import { stopWidthPx } from "./standingtimeline.layout";

/** A caption's drawn width in pixels; `strong` for the medium weight. */
export type MeasureCaption = (text: string, strong?: boolean) => number;

// The weight the line's leads are set in (`--fontWeightMedium`).
const STRONG_WEIGHT = 500;

/**
 * Measures captions in the type the line really draws them in, read off its
 * Today word, so a label is given the room it takes and never more than the
 * canvas has. Where nothing can measure (a test DOM), it estimates by length.
 */
export function useMeasureCaption(
  canvas: RefObject<HTMLElement | null>,
): MeasureCaption {
  const [font, setFont] = useState<string>();
  useLayoutEffect(() => {
    const read = () => {
      const word = canvas.current?.querySelector(".standing-timeline-today");
      if (word) {
        const style = getComputedStyle(word);
        setFont(`${style.fontSize} ${style.fontFamily}`);
      }
    };
    read();
    // A web font that arrives later sets the words wider or narrower.
    document.fonts?.ready.then(read, read);
  }, [canvas]);
  return useMemo(() => {
    const context = font
      ? document.createElement("canvas").getContext("2d")
      : null;
    if (!context || !font) {
      return (text: string) => stopWidthPx(text.length);
    }
    return (text: string, strong = false) => {
      context.font = `${strong ? STRONG_WEIGHT : 400} ${font}`;
      return Math.ceil(context.measureText(text).width);
    };
  }, [font]);
}
