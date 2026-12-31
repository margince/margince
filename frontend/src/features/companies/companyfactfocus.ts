// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect, useRef } from "react";
import { focusDropped } from "../../design-system/focushandoff";
import type { CompanyFact } from "./companyfactparts";

/**
 * Where focus goes once an act has taken the control that held it. `arm` runs
 * at the press, while the acted fact still has neighbours to land on.
 */
export function useFocusLanding(
  anchor: RefObject<HTMLElement | null>,
  working: boolean,
) {
  const landing = useRef<readonly string[]>(null);
  useEffect(() => {
    if (!landing.current || working) return;
    if (!focusDropped()) {
      const active = document.activeElement;
      // A panel or dialog that is still closing hands its focus back first.
      if (chapterOf(anchor.current)?.contains(active)) landing.current = null;
      return;
    }
    const ids = landing.current;
    landing.current = null;
    const target = ids
      .map((id) => factElement(anchor.current, id))
      .find((element) => element !== undefined);
    if (target) target.focus();
    else chapterOf(anchor.current)?.focus({ preventScroll: true });
  });
  return (facts: readonly CompanyFact[], fate: "stays" | "leaves") => {
    const acted = new Set(facts.map((fact) => fact.id));
    const drawn = [...drawnFacts(anchor.current)].map(
      (element) => element.dataset.fact ?? "",
    );
    const last = drawn.findLastIndex((id) => acted.has(id));
    const others = [
      ...drawn.slice(last + 1),
      ...drawn.slice(0, Math.max(last, 0)).reverse(),
    ].filter((id) => !acted.has(id));
    const self = facts.length === 1 && fate === "stays" ? [...acted] : [];
    landing.current = [...self, ...others];
  };
}

function chapterOf(anchor: HTMLElement | null) {
  return anchor?.closest<HTMLElement>(".chapter");
}

function drawnFacts(anchor: HTMLElement | null) {
  return chapterOf(anchor)?.querySelectorAll<HTMLElement>("[data-fact]") ?? [];
}

/** The part of a drawn fact that takes focus: its row, or its chip. */
export function factElement(
  anchor: HTMLElement | null,
  id: string,
): HTMLElement | undefined {
  const drawn = [...drawnFacts(anchor)].find(
    (element) => element.dataset.fact === id,
  );
  return drawn?.hasAttribute("tabindex")
    ? drawn
    : (drawn?.querySelector<HTMLElement>("button") ?? undefined);
}
