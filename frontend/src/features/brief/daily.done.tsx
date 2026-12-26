// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { api } from "../../api/client";
import { bundleKinds } from "../../components/marginchanges";
import { ReceiptVerbs } from "../../components/receiptverbs";
import { AppLink } from "../../design-system/applink";
import { ArrowRight, ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatDateTime, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { Receipt } from "../../lib/handled";
import type { HomeDone } from "../../lib/homedone";
import { homeDoneKey } from "../../lib/homedone";
import { unwrap } from "../../lib/problem";
import { isOpenReceipt } from "../../lib/receiptstate";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport } from "../../lib/viewport";
import { worklistHistoryHref } from "../../lib/worklistrouting";
import { ChangeRow, ChangeWhat, changeWhen } from "./brief.doneforyou.change";
import { dailyChangeHref } from "./daily.pages";
import { SectionHead, ShowMore } from "./daily.section";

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
    <section aria-labelledby={title}>
      <SectionHead
        id={title}
        title={t("brief.done.title")}
        more={
          <AppLink className="daily-arrow-link" href={worklistHistoryHref()}>
            {t("brief.done.history")}
          </AppLink>
        }
      />
      {children}
    </section>
  );
}

// A group names its records once it is opened. The history holds every record.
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

const undone = (receipt: Receipt | undefined) =>
  !!(receipt?.review?.reversed || receipt?.undo?.reversed);

function ChangeLabel({
  receipt,
  group,
}: Readonly<{ receipt: Receipt; group: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  if (undone(receipt)) return t("brief.changes.undone");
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
  return <ChangeWhat receipt={receipt} inline />;
}

/** A group's records can be named in place when the line counts each of them once. */
const nameable = (receipt: Receipt | undefined) => {
  const line = receipt?.completed_change;
  return (
    !!line?.count &&
    line.count > 1 &&
    !line.count_is_floor &&
    line.count <= 10 &&
    line.receipt_ids?.length === line.count &&
    !undone(receipt)
  );
};

/** How many changed deals show before "Show N more"; a phone starts with one fewer. */
const SHOWN = 3;
const SHOWN_ON_PHONE = 2;

/** Each deal Margince changed: what moved, its Undo, and behind it why. */
export function DoneLines({ data }: Readonly<{ data: HomeDone }>) {
  const t = useT();
  const listId = useId();
  const [openId, setOpenId] = useState<string>();
  const [whole, setWhole] = useState(false);
  const limit = usePhoneViewport() ? SHOWN_ON_PHONE : SHOWN;
  const rows = changedDeals(data);
  if (!rows.length)
    return <p className="daily-foot">{t("worklist.handled.hiddenRecord")}</p>;
  return (
    <>
      <ul
        className="daily-done-lines"
        id={listId}
        aria-label={t("brief.done.dealsLabel")}
      >
        {(whole ? rows : rows.slice(0, limit)).map((row) => (
          <DoneLine
            key={row.id}
            row={row}
            data={data}
            open={openId === row.id}
            onToggle={() => setOpenId(openId === row.id ? undefined : row.id)}
          />
        ))}
      </ul>
      <ShowMore
        hidden={rows.length - limit}
        open={whole}
        controls={listId}
        onToggle={() => setWhole(!whole)}
      />
    </>
  );
}

function DoneLine({
  row,
  data,
  open,
  onToggle,
}: Readonly<{
  row: ChangedDeal;
  data: HomeDone;
  open: boolean;
  onToggle: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const bodyId = useId();
  const { name, latest, kinds, count } = row;
  const group = (latest?.completed_change?.count ?? 1) > 1;
  return (
    <li className="daily-done-line" data-open={open || undefined}>
      <button
        type="button"
        className="daily-done-name"
        aria-expanded={open}
        aria-controls={open ? bodyId : undefined}
        onClick={onToggle}
      >
        {name}
      </button>
      {latest && (
        <time
          className="daily-done-when t-num"
          dateTime={latest.occurred_at}
          title={formatDateTime(latest.occurred_at, locale, zone)}
        >
          {changeWhen(latest.occurred_at, data.as_of, locale, zone)}
        </time>
      )}
      {open ? (
        <ChevronUp aria-hidden="true" />
      ) : (
        <ChevronDown aria-hidden="true" />
      )}
      <div className="daily-done-what">
        <span>
          {group && !undone(latest) && <>{t("brief.done.group")}, </>}
          {latest ? (
            <ChangeLabel receipt={latest} group={group} />
          ) : (
            bundleKinds(kinds, t)
          )}
          {count > 1 && (
            <>
              ,{" "}
              {plural("daily.done.more", count - 1, {
                count: formatNumber(count - 1, locale),
              })}
            </>
          )}
        </span>
        {!open && !group && latest && isOpenReceipt(latest) && (
          <ReceiptVerbs receipt={latest} />
        )}
      </div>
      {open && <DoneBody id={bodyId} row={row} data={data} group={group} />}
    </li>
  );
}

/** The change in full with its reason and Undo, or the records of a group, and the way to all of them. */
function DoneBody({
  id,
  row,
  data,
  group,
}: Readonly<{
  id: string;
  row: ChangedDeal;
  data: HomeDone;
  group: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const { latest, count } = row;
  const inHistory = group && count === 1;
  return (
    <div className="daily-done-body" id={id}>
      {latest && !group && (
        <ol className="brief-done-changes">
          <ChangeRow receipt={latest} asOf={data.as_of} showHeadline={false} />
        </ol>
      )}
      {latest && nameable(latest) && (
        <GroupNames receipt={latest} since={data.since} />
      )}
      <AppLink
        className="daily-arrow-link"
        href={inHistory ? worklistHistoryHref() : dailyChangeHref(row.id)}
      >
        {inHistory
          ? t("brief.done.history")
          : plural("brief.done.viewChanges", count, {
              count: formatNumber(count, locale),
            })}
        <ArrowRight aria-hidden="true" />
      </AppLink>
    </div>
  );
}

function GroupNames({
  receipt,
  since,
}: Readonly<{ receipt: Receipt; since: string }>) {
  const names = useChangedNames({ line: receipt.completed_change, since });
  return names && <ChangedNames names={names} />;
}
