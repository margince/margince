// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { onTestFinished } from "vitest";

function captureOf(options?: boolean | EventListenerOptions): boolean {
  return typeof options === "boolean" ? options : options?.capture === true;
}

/**
 * A font set that tracks its listeners as EventTarget keys them, by type,
 * callback and capture, so a test sees one left behind. It refuses `once` and
 * `signal`, which EventTarget removes on its own and this count would miss.
 */
export class FontSetStandIn extends EventTarget {
  readonly #registered = new Map<
    EventListenerOrEventListenerObject,
    Set<string>
  >();

  listeners(): number {
    let count = 0;
    for (const keys of this.#registered.values()) count += keys.size;
    return count;
  }

  override addEventListener(
    type: string,
    callback: EventListenerOrEventListenerObject | null,
    options?: boolean | AddEventListenerOptions,
  ) {
    if (typeof options === "object" && (options.once || options.signal)) {
      throw new Error(
        "FontSetStandIn does not track a once or signal listener; remove it by hand",
      );
    }
    super.addEventListener(type, callback, options);
    if (callback === null) return;
    const keys = this.#registered.get(callback) ?? new Set<string>();
    keys.add(`${type} ${captureOf(options)}`);
    this.#registered.set(callback, keys);
  }

  override removeEventListener(
    type: string,
    callback: EventListenerOrEventListenerObject | null,
    options?: boolean | EventListenerOptions,
  ) {
    super.removeEventListener(type, callback, options);
    if (callback === null) return;
    this.#registered.get(callback)?.delete(`${type} ${captureOf(options)}`);
  }
}

/**
 * Puts a font set on the document for this test, standing in for the browser's
 * font loading. It holds `faces`. `land` lands a face; `listening` counts who
 * still hears one.
 */
export function stubFontSet(faces: readonly unknown[] = []) {
  const fonts = Object.assign(new FontSetStandIn(), {
    [Symbol.iterator]: () => faces.values(),
  });
  Object.defineProperty(document, "fonts", {
    configurable: true,
    value: fonts,
  });
  onTestFinished(() => {
    Reflect.deleteProperty(document, "fonts");
  });
  return {
    land: () => fonts.dispatchEvent(new Event("loadingdone")),
    listening: () => fonts.listeners(),
  };
}
