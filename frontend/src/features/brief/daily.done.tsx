// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { bundleKinds } from "../../components/marginchanges";
import { AppLink } from "../../design-system/applink";
import { Voice } from "../../design-system/voice";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { Receipt } from "../../lib/handled";
import type { HomeDone } from "../../lib/homedone";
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

export function DoneLines({ data }: Readonly<{ data: HomeDone }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const rows = changedDeals(data);
  if (!rows.length) return <p>{t("worklist.handled.hiddenRecord")}</p>;
  return (
    <ul className="daily-done-lines" aria-label={t("brief.done.dealsLabel")}>
      {rows.map(({ id, name, latest, kinds, count }) => (
        <li key={id}>
          <AppLink className="daily-done-line" href={dailyChangeHref(id)}>
            <Voice as="span" size="story">
              <span className="daily-done-parts">
                <span title={name}>{name}</span>{" "}
                <span>
                  {latest?.review?.reversed || latest?.undo?.reversed ? (
                    <>· {t("brief.changes.undone")}</>
                  ) : latest ? (
                    <ChangeWhat receipt={latest} inline />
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
          </AppLink>
        </li>
      ))}
    </ul>
  );
}
