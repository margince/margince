// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { SheetSection } from "../../design-system/sheetsection";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { useSectionView } from "./home.currency";
import { OtherStory } from "./home.dailystory";
import { earliest, rowKey, useWhen } from "./home.otherdue";
import { isNotice } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The work the side column briefs: what is due today and is no story, and what comes later. */
export function tasksForSheet(
  data: HomeDeals,
  stories: ReadonlySet<string>,
): Readonly<{ today: WorklistItem[]; later: WorklistItem[] }> {
  const work = data.other_work.filter((item) => !isNotice(item));
  return {
    today: work.filter((item) => dueToday(item) && !stories.has(rowKey(item))),
    later: work.filter((item) => !dueToday(item)),
  };
}

/**
 * Your tasks: tasks, decisions and meetings that belong to no open deal. Each
 * one due today is a brief; later ones fold into one line.
 */
export function OtherWorkSection({
  today,
  later,
  section,
  read,
}: Readonly<{
  today: readonly WorklistItem[];
  later: readonly WorklistItem[];
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const when = useWhen();
  const next = earliest(later);
  const view = useSectionView(section, today.length, read);
  return (
    <SheetSection title={t("home.other.title")}>
      {view.state !== "empty" && (
        <SurfaceState
          state={view.state}
          emptyLabel={view.emptyLabel}
          loadingLabel={t("home.other.title")}
          detail={view.detail}
        >
          {today.map((item) => (
            <OtherStory key={rowKey(item)} item={item} size="brief" />
          ))}
        </SurfaceState>
      )}
      {later.length > 0 && next && (
        <p className="home-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: when(next, now) ?? "",
          })}
        </p>
      )}
    </SheetSection>
  );
}
