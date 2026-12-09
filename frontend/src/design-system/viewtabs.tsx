// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowUpRight } from "lucide-react";
import { useRef } from "react";
import { AppLink } from "./applink";
import type { ListView } from "./listsurface.dials";
import { clippedClass, useClippedEdges } from "./scrollregion";
import "./listtable.css";

/**
 * The view tabs: the one way a page offers other views of itself, beside its
 * name. Where the head is too narrow they scroll sideways with no bar, and an
 * end that hides tabs fades, as a record's tab strip does.
 */
export function ViewTabs({
  views,
  activeView,
  onViewChange,
  label,
}: Readonly<{
  views: readonly ListView[];
  activeView: number;
  onViewChange?: (index: number) => void;
  /** Names the set for a screen reader where the page's name does not. */
  label?: string;
}>) {
  const rail = useRef<HTMLFieldSetElement>(null);
  const edges = useClippedEdges(rail);
  return (
    <fieldset
      className={clippedClass("lt-views", edges)}
      ref={rail}
      aria-label={label}
    >
      {views.map((view, index) =>
        view.link ? (
          <AppLink
            key={view.id ?? view.label}
            className="lt-vtab lt-vtab-link"
            href={view.link.href}
            aria-label={view.link.name}
          >
            {view.label}
            <ArrowUpRight strokeWidth={1.5} aria-hidden="true" />
          </AppLink>
        ) : (
          <button
            type="button"
            key={view.id ?? view.label}
            className={`lt-vtab${index === activeView ? " on" : ""}`}
            aria-pressed={index === activeView}
            onClick={() => onViewChange?.(index)}
          >
            {view.label}
          </button>
        ),
      )}
    </fieldset>
  );
}
