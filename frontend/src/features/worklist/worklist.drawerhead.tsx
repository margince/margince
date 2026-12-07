// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Worklist's head inside Home's drawer. The three views are tabs, and whose
// work sits behind one button at the tab row's end. The kind of work is one menu
// over the list. The page keeps its own head (worklist.header.tsx).

import { ChevronDown } from "lucide-react";
import { SegmentedControl } from "../../design-system/atoms";
import { Popover } from "../../design-system/popover";
import { RecordTabs } from "../../design-system/recordtabs";
import { Select } from "../../design-system/select";
import { floorFigure } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { UNKNOWN_VALUE_LABEL, valueFor } from "../../lib/labelfor";
import { WORKLIST_VIEWS, type WorklistView } from "../../lib/worklistviews";
import { loadedFigure } from "./worklist.completeness";
import { OwnerPicker, useViewingName } from "./worklist.manager";
import type {
  Worklist,
  WorklistFilter,
  WorklistItem,
  WorklistScope,
} from "./worklist.queries";
import {
  VIEW_PILLS,
  type ViewPill,
  viewCount,
  viewHeadline,
} from "./worklist.views";

type DrawerHeadProps = Readonly<{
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
}>;

/** The view tabs, with whose work at their end. */
export function DrawerViewTabs(props: DrawerHeadProps) {
  const t = useT();
  const { day, view, onView } = props;
  const counts: Partial<Record<WorklistView, number>> = {};
  const floors: Partial<Record<WorklistView, boolean>> = {};
  for (const option of WORKLIST_VIEWS) {
    const figure = viewCount(day, option);
    if (figure === undefined) continue;
    counts[option] = figure.count;
    floors[option] = figure.floor;
  }
  const scopes = day.scope_options;
  // A reader who can see only their own work is offered no switch at all.
  const chooses = scopes.length > 1 || scopes.includes("team");
  return (
    <RecordTabs
      options={WORKLIST_VIEWS}
      value={view}
      onChange={onView}
      label={t("worklist.view.label")}
      labels={{
        today: t("worklist.view.today"),
        decisions: t("worklist.view.decisions"),
        system: t("worklist.view.system"),
      }}
      counts={counts}
      floors={floors}
      trailing={chooses ? <WhoseWorkButton {...props} /> : undefined}
    />
  );
}

// The two ownership dials are one question, so they share one button. The
// roster behind the picker loads when the panel opens, not with every drawer.
function WhoseWorkButton({
  day,
  scope,
  owner,
  onScope,
  onOwner,
}: DrawerHeadProps) {
  const t = useT();
  const scopes = day.scope_options;
  const viewing = useViewingName(owner, scope);
  const scopeLabels = {
    mine: t("worklist.scope.mine"),
    unassigned: t("worklist.scope.unassigned"),
    team: t("worklist.scope.team"),
    all: t("worklist.scope.all"),
  };
  return (
    <Popover
      label={
        <>
          {valueFor(scopeLabels, scope, t(UNKNOWN_VALUE_LABEL))}
          {viewing !== "" && ` · ${viewing}`}
          <ChevronDown aria-hidden="true" size={16} />
        </>
      }
      className="worklist-whose"
      variant="ghost"
      dialog
      width="wide"
      align="end"
    >
      <div className="worklist-whose-panel">
        {scopes.length > 1 && (
          <SegmentedControl
            options={scopes}
            value={scope}
            onChange={onScope}
            label={t("worklist.scope.label")}
            labels={scopeLabels}
          />
        )}
        {scopes.includes("team") && (
          <OwnerPicker owner={owner} onOwner={onOwner} scope={scope} />
        )}
      </div>
    </Popover>
  );
}

/** The kind of work in view, and how much the view holds. */
export function DrawerTypeBar({
  day,
  loaded,
  view,
  filter,
  onFilter,
}: DrawerHeadProps) {
  const t = useT();
  const { locale } = useLocale();
  const pills: readonly ViewPill[] = valueFor(VIEW_PILLS, view, []);
  const options = pills.map((value) => {
    const name =
      value === "all"
        ? t("worklist.filter.allTypes")
        : t(`worklist.filter.${value}` as const);
    const figure = loadedFigure(day, value, loaded, view);
    return {
      value,
      label:
        figure === undefined
          ? name
          : `${name} · ${floorFigure(formatNumber(figure.count, locale), figure.floor, figure.count)}`,
      faceLabel: name,
    };
  });
  return (
    <div className="worklist-typebar">
      {options.length > 0 && (
        <Select
          appearance="compact"
          className="worklist-typemenu"
          aria-label={t("worklist.filter.label")}
          options={options}
          // A link-only narrowing is no option here; the menu then reads "All
          // types" and the caption under the bar names the narrowing.
          value={pills.some((pill) => pill === filter) ? filter : "all"}
          onChange={(next) => {
            const picked = pills.find((pill) => pill === next);
            if (picked) onFilter(picked);
          }}
        />
      )}
      <p className="worklist-lead">{viewHeadline(day, view, locale, loaded)}</p>
    </div>
  );
}
