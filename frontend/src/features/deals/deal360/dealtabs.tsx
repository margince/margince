// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import type { components } from "../../../api/schema";
import { RecordTabs } from "../../../design-system/recordtabs";
import type { RecordTimeline } from "../../../design-system/recordtimeline";
import { useT } from "../../../i18n";
import { DEAL_TABS, type DealTab } from "../../../lib/dealtab";
import type { useDealCoverage } from "../../../lib/usedealcoverage";
import { useDealTabCounts } from "./dealtabcounts";
import "./deal360.css";

type Deal = components["schemas"]["Deal"];

// The tabs this deal offers. The server refuses the legal reviews and the
// coverage of an archived deal, so those tabs are left out there. A reader
// who had one open lands on the overview.
export function tabsOf(deal: Deal, legalReview: boolean): readonly DealTab[] {
  const live = !deal.archived_at;
  return DEAL_TABS.filter((each) => {
    if (each === "legal") {
      return legalReview && live;
    }
    return each !== "contacts" || live;
  });
}

export function DealTabs({
  deal,
  legalReview,
  thread,
  coverage,
  value,
  onChange,
  focusAfterOpen,
  onFocused,
}: Readonly<{
  deal: Deal;
  legalReview: boolean;
  // The page's own thread read, so History is counted off the rows it holds.
  thread: RecordTimeline;
  coverage: ReturnType<typeof useDealCoverage>;
  value: DealTab;
  onChange: (next: DealTab) => void;
  // The tab a door in the page's body asked for. The door unmounted with its
  // tab, so focus moves to the strip's open tab once that tab is drawn.
  focusAfterOpen?: DealTab;
  onFocused: () => void;
}>) {
  const t = useT();
  const counts = useDealTabCounts(deal, legalReview, thread, coverage);
  const strip = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (focusAfterOpen !== value) {
      return;
    }
    strip.current
      ?.querySelector<HTMLElement>('button[aria-pressed="true"]')
      ?.focus();
    onFocused();
  }, [focusAfterOpen, value, onFocused]);
  return (
    <div ref={strip} className="deal-tabs-focus">
      <RecordTabs
        options={tabsOf(deal, legalReview)}
        value={value}
        onChange={onChange}
        keepPlace
        counts={counts}
        labels={{
          overview: t("tab.overview"),
          contacts: t("tab.contacts"),
          room: t("tab.dealRoom"),
          files: t("tab.documents"),
          legal: t("legalReview.tab"),
          history: t("tab.history"),
        }}
      />
    </div>
  );
}
