// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { useCompanyMarksByID } from "../../components/companymarks";
import { WorkGroup } from "../../design-system/workrow";
import { floorFigure } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { WORK_KIND_LABEL } from "../../lib/workkind";
import { rowIdentity } from "../../lib/worklistrouting";
import type { WorklistView } from "../../lib/worklistviews";
import { todayGroups } from "./worklist.bands";
import { pickFor, type WorklistPicks } from "./worklist.bulkdone";
import { batchReview } from "./worklist.destinations";
import { DomainReview } from "./worklist.domainreview";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";

// What a row needs that is the same for every row on the page.
export type RowContext = Readonly<{
  owner: string;
  onOpenEmail: (activityId: string) => void;
  onView: (next: WorklistView) => void;
  picks: WorklistPicks;
}>;

type RowsProps = RowContext &
  Readonly<{
    items: readonly WorklistItem[];
    /** The group's name. Rows a tab already names go without one. */
    heading?: string;
    /** More rows of this group may load, so its count is a floor. */
    growing?: boolean;
  }>;

/** Rows in the order the server ranked them, under one heading or none. */
export function WorklistRows({
  items,
  heading,
  growing = false,
  owner,
  onOpenEmail,
  onView,
  picks,
}: RowsProps) {
  const { locale } = useLocale();
  const [domainReview, setDomainReview] = useState(false);
  const { marks: logos } = useCompanyMarksByID(items.flatMap(companyIds));
  const rows = items.map((item) => (
    <WorklistRow
      key={rowIdentity(item)}
      item={item}
      owner={owner}
      logos={logos}
      onOpenEmail={onOpenEmail}
      pick={pickFor(item, picks)}
      onReview={() => {
        const review = batchReview(item);
        if (review.kind === "domains") setDomainReview(true);
        else onView(review.view);
      }}
    />
  ));
  return (
    <>
      {/* Never folded: this is the whole list, and Select all takes each row. */}
      <WorkGroup
        heading={heading}
        count={floorFigure(
          formatNumber(items.length, locale),
          growing,
          items.length,
        )}
        open
        sticky
      >
        {rows}
      </WorkGroup>
      {domainReview && <DomainReview onClose={() => setDomainReview(false)} />}
    </>
  );
}

// The companies whose mark a row may draw: its record's, its deal's, and a
// duplicate's.
function companyIds(item: WorklistItem): string[] {
  const { subject, deal_company: company, pair, kind } = item;
  return [
    subject?.type === "company" && subject.id,
    company?.id,
    kind === "company" && pair?.left.id,
  ].filter((id): id is string => Boolean(id));
}

/**
 * Today under the server's band headings, with the mails that wait for an
 * answer as a group of their own.
 */
export function TodayRows({
  items,
  hasMore,
  rows,
}: Readonly<{
  items: readonly WorklistItem[];
  hasMore: boolean;
  rows: RowContext;
}>) {
  const t = useT();
  const groups = todayGroups(items);
  return groups.map((group, at) => (
    <WorklistRows
      // A band can open more than once, so the key counts its openings.
      key={`${group.name}:${groups.slice(0, at).filter(({ name }) => name === group.name).length}`}
      heading={t(
        group.name === "follow"
          ? WORK_KIND_LABEL.follow
          : `worklist.band.${group.name}`,
      )}
      // The queue arrives in band order, so only its last band can still grow;
      // a mail of ours can arrive with any page.
      growing={hasMore && (group.name === "follow" || at === groups.length - 1)}
      items={group.items}
      {...rows}
    />
  ));
}
