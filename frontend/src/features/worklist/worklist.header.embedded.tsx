// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Worklist's head as Home's drawer draws it: the three views as the
// drawer's tabs, whose work as one button at the tabs' end, and one bar over
// the queue with the work-type filter and the count of what is outstanding.

import { ListFilter } from "lucide-react";
import { createPortal } from "react-dom";
import { Select } from "../../design-system/select";
import { floorFigure } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { WorklistView } from "../../lib/worklistviews";
import { loadedFigure } from "./worklist.completeness";
import type {
  Worklist,
  WorklistFilter,
  WorklistItem,
  WorklistScope,
} from "./worklist.queries";
import { WorklistScopeMenu } from "./worklist.scopemenu";
import { VIEW_PILLS, viewHeadline, WorklistViewTabs } from "./worklist.views";
import "./worklist.embedded.css";

/**
 * The tab row and the bar. The tab row goes into `tabsSlot`, the drawer's own
 * head, so its underline meets the head's rule; with no slot (a story, a test)
 * it stands above the bar.
 */
export function EmbeddedWorklistHead({
  day,
  loaded,
  scope,
  view,
  filter,
  owner,
  onScope,
  onView,
  onFilter,
  onOwner,
  tabsSlot,
}: Readonly<{
  day: Worklist;
  loaded: readonly WorklistItem[];
  scope: WorklistScope;
  view: WorklistView;
  filter: WorklistFilter;
  owner: string;
  onScope: (next: WorklistScope) => void;
  onView: (next: WorklistView) => void;
  onFilter: (next: WorklistFilter) => void;
  onOwner: (next: string) => void;
  tabsSlot?: HTMLElement | null;
}>) {
  const { locale } = useLocale();
  const tabs = (
    <div className="worklist-viewtabs">
      <WorklistViewTabs
        day={day}
        view={view}
        onView={onView}
        trailing={
          <WorklistScopeMenu
            scopes={day.scope_options}
            scope={scope}
            owner={owner}
            onScope={onScope}
            onOwner={onOwner}
          />
        }
      />
    </div>
  );
  return (
    <>
      {tabsSlot ? createPortal(tabs, tabsSlot) : tabs}
      <div className="worklist-typebar">
        <WorkTypeSelect
          day={day}
          loaded={loaded}
          view={view}
          filter={filter}
          onFilter={onFilter}
        />
        <p className="t-caption worklist-lead">
          {viewHeadline(day, view, locale, loaded)}
        </p>
      </div>
    </>
  );
}

// The eight kinds of work as one select. Decisions and System hold one kind
// each, so there it is not drawn. A narrowing that came by link matches no
// option, so the face reads "All types" while the caption under the bar names
// the narrowing and its way out.
function WorkTypeSelect({
  day,
  loaded,
  view,
  filter,
  onFilter,
}: Readonly<{
  day: Worklist;
  loaded: readonly WorklistItem[];
  view: WorklistView;
  filter: WorklistFilter;
  onFilter: (next: WorklistFilter) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const pills = VIEW_PILLS[view];
  if (pills.length === 0) return null;
  const options = pills.map((value) => {
    const figure = loadedFigure(day, value, loaded, view);
    return {
      value,
      label: t(`worklist.filter.${value}` as const),
      faceLabel: value === "all" ? t("worklist.filter.allTypes") : undefined,
      meta:
        figure &&
        floorFigure(
          formatNumber(figure.count, locale),
          figure.floor,
          figure.count,
        ),
    };
  });
  return (
    <Select
      className="worklist-typeselect"
      appearance="compact"
      aria-label={t("worklist.filter.label")}
      icon={<ListFilter size={16} />}
      options={options}
      value={filter}
      placeholder={t("worklist.filter.allTypes")}
      onChange={(next) => {
        const picked = pills.find((value) => value === next);
        if (picked) onFilter(picked);
      }}
    />
  );
}
