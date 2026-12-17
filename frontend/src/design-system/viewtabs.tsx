// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowUpRight, ChevronDown } from "lucide-react";
import { useRef } from "react";
import { useT } from "../i18n";
import { AppLink } from "./applink";
import { Button, OverflowMenu } from "./atoms";
import type { ListView } from "./listsurface.dials";
import { clippedClass, useClippedEdges } from "./scrollregion";
import "./listtable.css";

// The saved views drawn as tabs; the rest wait behind Views.
const SAVED_TABS_SHOWN = 4;

/**
 * The view tabs: the one way a page offers other views of itself, beside its
 * name. Where the head is too narrow they scroll sideways with no bar, and an
 * end that hides tabs fades, as a record's tab strip does. Saved views past the
 * first few go behind Views, and the one in use is always a tab.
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
  const t = useT();
  const rail = useRef<HTMLFieldSetElement>(null);
  const edges = useClippedEdges(rail);
  const indexed = views.map((view, index) => ({ view, index }));
  const saved = indexed.filter(({ view }) => view.saved);
  const tucked = saved
    .slice(SAVED_TABS_SHOWN)
    .filter(({ index }) => index !== activeView);
  const shown = indexed.filter((tab) => !tucked.includes(tab));
  return (
    <fieldset
      className={clippedClass("lt-views segmented", edges)}
      ref={rail}
      aria-label={label}
    >
      {shown.map(({ view, index }) =>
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
      {tucked.length > 0 && (
        <OverflowMenu
          label={t("list.moreViews")}
          text={t("list.moreViews")}
          face="button"
          glyphs="none"
          icon={<ChevronDown aria-hidden="true" className="lt-caret" />}
        >
          {tucked.map(({ view, index }) => (
            <Button
              key={view.id ?? view.label}
              onClick={() => onViewChange?.(index)}
            >
              {view.label}
            </Button>
          ))}
        </OverflowMenu>
      )}
    </fieldset>
  );
}
