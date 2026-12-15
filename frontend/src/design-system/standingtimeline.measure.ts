// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useMemo, useState } from "react";
import { stopWidthPx } from "./standingtimeline.layout";

/** A caption's drawn width in pixels; `strong` for the medium weight. */
export type MeasureCaption = (text: string, strong?: boolean) => number;

// The weight the line's leads are set in (`--fontWeightMedium`).
const STRONG_WEIGHT = 500;

/**
 * Measures captions in the type the line draws them in. It reads that type
 * off the Today word or a day name once `drawn` puts one on the canvas.
 * A label gets the room it takes, never more than the canvas has. Where
 * nothing can measure (a test DOM), it estimates by length.
 */
export function useMeasureCaption(
  canvas: RefObject<HTMLElement | null>,
  drawn: boolean,
): MeasureCaption {
  const [font, setFont] = useState<string>();
  useLayoutEffect(() => {
    if (!drawn) {
      return;
    }
    const read = () => {
      const word = canvas.current?.querySelector(
        ".standing-timeline-today, .standing-timeline-day-name",
      );
      if (word) {
        const style = getComputedStyle(word);
        setFont(`${style.fontSize} ${style.fontFamily}`);
      }
    };
    read();
    // A web font that arrives later sets the words wider or narrower.
    document.fonts?.ready.then(read, read);
  }, [canvas, drawn]);
  return useMemo(() => (font ? measureIn(font) : estimate), [font]);
}

const estimate: MeasureCaption = (text) => stopWidthPx(text.length);

function measureIn(font: string): MeasureCaption {
  const context = document.createElement("canvas").getContext("2d");
  if (!context) {
    return estimate;
  }
  return (text, strong = false) => {
    context.font = `${strong ? STRONG_WEIGHT : 400} ${font}`;
    return Math.ceil(context.measureText(text).width);
  };
}
