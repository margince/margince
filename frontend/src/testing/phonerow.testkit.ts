// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { screen } from "@testing-library/react";
import { vi } from "vitest";
import { type PhoneRow, phoneRow } from "./phonerow";

/** A window `width` pixels wide, as every `max-width` query the app asks reads it. */
export function stubWindowWidth(width: number): void {
  resizableWindow(width);
}

/** A window whose width a case changes, telling each `max-width` query that listens. */
export function resizableWindow(initial: number) {
  let width = initial;
  const listeners = new Set<() => void>();
  vi.stubGlobal("matchMedia", (query: string) => {
    const max = Number(/max-width:\s*(\d+)px/.exec(query)?.[1] ?? 0);
    return {
      get matches() {
        return width <= max;
      },
      media: query,
      addEventListener: (_: string, listen: () => void) =>
        listeners.add(listen),
      removeEventListener: (_: string, listen: () => void) =>
        listeners.delete(listen),
    };
  });
  return {
    resize(next: number) {
      width = next;
      for (const listen of listeners) listen();
    },
  };
}

/** The rendered list row that names `name`, once it shows. */
export async function phoneRowOf(name: string): Promise<PhoneRow> {
  return phoneRow(await screen.findByText(name));
}
