// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createElement, type ReactNode } from "react";

/** One render of a counted part, named by the text a reader would find it by. */
export type CountedRender = Readonly<{ part: string; label: string }>;

const log: CountedRender[] = [];

/**
 * Wraps a component so each render its parent causes is logged, then renders it as is.
 * A re-render from the component's own state or context skips the wrapper and is not logged.
 */
export function countedPart<P extends object>(
  part: string,
  Real: (props: P) => ReactNode,
  labelOf: (props: P) => string,
) {
  function Counted(props: P) {
    log.push({ part, label: labelOf(props) });
    return createElement(Real, props);
  }
  Counted.displayName = `Counted(${part})`;
  return Counted;
}

/** The renders logged since the counter started or last restarted. */
export function renderCounter() {
  let from = log.length;
  return {
    restart: () => {
      from = log.length;
    },
    count: (part: string, label?: string) =>
      log
        .slice(from)
        .filter(
          (rendered) =>
            rendered.part === part &&
            (label === undefined || rendered.label === label),
        ).length,
  };
}
