// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Heading } from "../../design-system/heading";
import { RecordTabs } from "../../design-system/recordtabs";
import { formatDayLong } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { NewTask } from "./brief.newtask";
import { DAILY_TABS, type DailyTab, useOpenTab } from "./daily.pages";
import { DailyPreparation } from "./daily.refresh";
import { DailyWordmark } from "./daily.wordmark";

/**
 * The nameplate and the section tabs. The left ear holds the date, whose
 * edition this is and when it was prepared; Add task stands on the right. Last
 * week is a section like the others, so the head is the same on every page.
 */
export function DailyHead({
  tab,
  firstName,
  data,
}: Readonly<{
  tab: DailyTab;
  firstName: string | null;
  /** Today's read, for the time the edition was prepared; last week has none. */
  data?: HomeDeals;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const openTab = useOpenTab();
  return (
    <header className="daily-head">
      <div className="daily-plate">
        <div className="daily-ear">
          <p className="daily-ear-date">
            {formatDayLong(new Date(now).toISOString(), locale, zone)}
          </p>
          <p className="daily-edition">
            {firstName
              ? t("daily.edition", { name: firstName })
              : t("daily.editionYours")}
          </p>
          {data && (
            <div className="daily-prepared">
              <DailyPreparation data={data} />
            </div>
          )}
        </div>
        {/* Last week keeps its own title as the page's heading. */}
        <Heading
          size="large"
          as={tab === "week" ? "div" : "h1"}
          className="daily-plate-name"
        >
          <span className="sr-only">{t("daily.name")}</span>
          <DailyWordmark />
        </Heading>
        <div className="daily-tools">
          <NewTask compact />
        </div>
      </div>
      <div className="daily-tabs">
        <RecordTabs
          align="center"
          label={t("daily.sections")}
          options={DAILY_TABS}
          value={tab}
          onChange={openTab}
          labels={{
            front: t("daily.page.front"),
            deals: t("daily.page.deals"),
            leads: t("daily.page.leads"),
            meetings: t("daily.page.meetings"),
            week: t("daily.page.week"),
          }}
        />
      </div>
    </header>
  );
}
