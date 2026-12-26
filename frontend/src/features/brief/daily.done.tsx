// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { api } from "../../api/client";
import { bundleKinds } from "../../components/marginchanges";
import { AppLink } from "../../design-system/applink";
import { Voice } from "../../design-system/voice";
import { formatDateTime, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { Receipt } from "../../lib/handled";
import type { HomeDone } from "../../lib/homedone";
import { homeDoneKey } from "../../lib/homedone";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistHistoryHref } from "../../lib/worklistrouting";
import { ChangeWhat } from "./brief.doneforyou.change";
import { dailyChangeHref } from "./daily.pages";
import { SectionHead } from "./daily.section";

type ChangedDeal = {
  id: string;
  name: string;
  latest?: Receipt;
  kinds: readonly string[];
  count: number;
};

function changedDeals(data: HomeDone) {
  const rows = new Map<string, ChangedDeal>();
  for (const deal of data.deals) {
    rows.set(deal.deal_id, {
      id: deal.deal_id,
      name: deal.deal_name,
      latest: deal.receipts[0],
      kinds: deal.kinds,
      count: deal.receipts.length + deal.unloaded,
    });
  }
  for (const receipt of data.other_deal_changes ?? []) {
    const subject = receipt.subject;
    if (!subject?.label || subject.type !== "deal") continue;
    const row = rows.get(subject.id);
    if (!row) {
      rows.set(subject.id, {
        id: subject.id,
        name: subject.label,
        latest: receipt,
        kinds: [],
        count: 1,
      });
      continue;
    }
    row.count++;
    if (
      !row.latest ||
      Date.parse(receipt.occurred_at) > Date.parse(row.latest.occurred_at)
    ) {
      row.latest = receipt;
    }
  }
  return [...rows.values()];
}

export function DailyDone({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  const title = useId();
  return (
    <section className="daily-done" aria-labelledby={title}>
      <SectionHead
        id={title}
        title={t("brief.done.title")}
        more={
          <AppLink className="daily-foot" href={worklistHistoryHref()}>
            {t("brief.done.history")}
          </AppLink>
        }
      />
      {children}
    </section>
  );
}

// Only the first group gets an inline preview. The history holds every record.
function useChangedNames({
  line,
  since,
}: Readonly<{
  line: Receipt["completed_change"];
  since: string;
}>) {
  const seat = useViewerId();
  const id = line?.id ?? "";
  const records = useQuery({
    queryKey: [...homeDoneKey, seat, "records", id, since, line?.receipt_ids],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/magic/lines/{id}/records", {
          params: { path: { id }, query: { since, limit: 10 } },
          signal,
        }),
      ),
    enabled: !!seat && !!id,
    retry: false,
    gcTime: 0,
  });
  if (!line || !seat || records.isError || !records.data) return null;
  const ids = new Set(line.receipt_ids);
  const names = new Map<string, { name: string; count: number }>();
  for (const { entity, receipt_id } of records.data.data) {
    if (
      receipt_id &&
      ids.has(receipt_id) &&
      entity.type === "deal" &&
      entity.label
    ) {
      ids.delete(receipt_id);
      names.set(entity.id, {
        name: entity.label,
        count: 1 + (names.get(entity.id)?.count ?? 0),
      });
    }
  }
  return names.size && !ids.size ? names : null;
}
function ChangedNames({
  names,
}: Readonly<{ names: ReadonlyMap<string, { name: string; count: number }> }>) {
  const { locale } = useLocale();
  return (
    <ul className="daily-done-records">
      {[...names].map(([id, { name, count }]) => (
        <li key={id}>
          <span>{name}</span>
          <span className="t-num"> ×{formatNumber(count, locale)}</span>
        </li>
      ))}
    </ul>
  );
}

function ChangeLabel({
  receipt,
  group,
}: Readonly<{ receipt: Receipt; group: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  if (receipt.review?.reversed || receipt.undo?.reversed)
    return <>· {t("brief.changes.undone")}</>;
  const line = receipt.completed_change;
  if (
    group &&
    line?.summary.key === "magic.action.create_assignment" &&
    line.count &&
    !line.count_is_floor
  )
    return plural("brief.done.assignments", line.count, {
      count: formatNumber(line.count, locale),
    });
  return <ChangeWhat receipt={receipt} inline={!group} />;
}
export function DoneLines({ data }: Readonly<{ data: HomeDone }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const zone = useViewerZone();
  const rows = changedDeals(data);
  const preview = rows.find(({ latest }) => {
    const line = latest?.completed_change;
    return (
      line?.count &&
      line.count > 1 &&
      !line.count_is_floor &&
      line.count <= 10 &&
      line.receipt_ids?.length === line.count &&
      !latest?.review?.reversed &&
      !latest?.undo?.reversed
    );
  })?.latest;
  const names = useChangedNames({
    line: preview?.completed_change,
    since: data.since,
  });
  if (!rows.length) return <p>{t("worklist.handled.hiddenRecord")}</p>;
  return (
    <ul className="daily-done-lines" aria-label={t("brief.done.dealsLabel")}>
      {rows.map(({ id, name, latest, kinds, count }) => {
        const group = (latest?.completed_change?.count ?? 1) > 1;
        return (
          <li key={id}>
            <AppLink
              className="daily-done-line"
              href={
                group && count === 1
                  ? worklistHistoryHref()
                  : dailyChangeHref(id)
              }
            >
              <Voice inline>
                <span className="daily-done-parts">
                  {(latest !== preview || !names || count > 1) && (
                    <>
                      <span>{name}</span>
                      {group &&
                        !latest?.review?.reversed &&
                        !latest?.undo?.reversed && (
                          <span> · {t("brief.done.group")} · </span>
                        )}
                    </>
                  )}{" "}
                  <span>
                    {latest ? (
                      <ChangeLabel receipt={latest} group={group} />
                    ) : (
                      <>· {bundleKinds(kinds, t)}</>
                    )}
                  </span>{" "}
                  {count > 1 && (
                    <span>
                      {plural("lists.changes.more", count - 1, {
                        count: formatNumber(count - 1, locale),
                      })}
                    </span>
                  )}
                </span>
              </Voice>
              {latest && (
                <time className="daily-foot" dateTime={latest.occurred_at}>
                  {formatDateTime(latest.occurred_at, locale, zone)}
                </time>
              )}
            </AppLink>
            {latest === preview && names && <ChangedNames names={names} />}
          </li>
        );
      })}
    </ul>
  );
}
