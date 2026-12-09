// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { FilterBar } from "../../design-system/filterbar";
import { SlotFill } from "../../design-system/portalslot";
import { useT } from "../../i18n";
import { AnalyticsViewsSlot } from "./analytics.headverbs";

/**
 * An Overview view's head. Its views stand beside the page's name. Whose
 * records, which period and View stand right above the figures they change.
 */
export function OverviewHead({
  switcher,
  dials,
  view,
  caption,
}: Readonly<{
  switcher: ReactNode;
  // Scope and period, in that order: the two a reader turns most.
  dials: ReactNode;
  view: ReactNode;
  caption?: ReactNode;
}>) {
  const t = useT();
  return (
    <>
      {switcher != null && (
        <SlotFill slot={AnalyticsViewsSlot} className="analytics-views-inline">
          {switcher}
        </SlotFill>
      )}
      <div className="analytics-dials">
        <FilterBar label={t("analytics.filters")} quiet labels="inside">
          {dials}
        </FilterBar>
        {view}
        {caption != null && (
          <p className="analytics-asof t-caption" role="status">
            {caption}
          </p>
        )}
      </div>
    </>
  );
}
