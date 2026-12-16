// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Flag } from "lucide-react";
import { useState } from "react";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { dueToday } from "../../lib/homerows";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import { subjectByMargince } from "../../lib/systemdisplay";
import { itemTitle } from "../../lib/worklistcopy";
import { noticeDetail } from "../../lib/worklistreader";
import { worklistLaneTarget } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { useSectionView } from "./home.currency";
import { kindWord } from "./home.kind";
import { earliest, rowKey, useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeRow } from "./home.row";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * A row of Other work: its title, its sentence and the verbs it shares with the
 * queue drawer's panel (home.otherverbs.tsx).
 */
export function OtherRow({
  item,
  onHold,
}: Readonly<{
  item: WorklistItem;
  /** Keeps this row mounted while its write is out, so its receipt can show. */
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const due = useWhen()(item, now);
  const show = () => openQueue(rowKey(item));
  const { action, aside } = useOtherVerbs(item, show, onHold);
  const viewer = useMe(false).data?.user;
  const generated = item.source === "task" && subjectByMargince(item);
  const mail = item.source_record?.label;
  const why = item.why?.text;
  const detail =
    generated && mail?.includes("@")
      ? why?.replace(mail, mail.replace(/\s*\([^()\s]+@[^()\s]+\)/gu, ""))
      : why;
  return (
    <HomeRow
      mark="other"
      title={itemTitle(item, t, locale)}
      titleVoice={generated}
      onTitle={show}
      context={t(kindWord(item))}
      sentence={noticeDetail(item, viewer, t) ?? detail}
      due={due}
      urgent={item.overdue}
      action={action}
      aside={aside}
    />
  );
}

/**
 * The rows, and with them those whose write is still out and which the read no
 * longer lists. A row whose write has not answered stays mounted, because the
 * receipt and the Undo belong to the press that is still waiting.
 */
export function withHeld(
  rows: readonly WorklistItem[],
  held: ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>,
): WorklistItem[] {
  const shown = [...rows];
  const here = new Set(rows.map(rowKey));
  for (const [key, { item, at }] of held) {
    if (!here.has(key))
      shown.splice(Math.min(Math.max(at, 0), shown.length), 0, item);
  }
  return shown;
}

/**
 * Other work: tasks, decisions and meetings that belong to no open deal. Those
 * due today are rows, later ones fold into one line, and system problems are
 * one line that opens the Worklist on its System view. A row the reader acts on
 * leaves Home's cached read, counts included, and returns with the next read
 * if the server still lists it.
 */
export function OtherWorkSection({
  items,
  systemIssues,
  section,
  read,
}: Readonly<{
  items: readonly WorklistItem[];
  systemIssues: number;
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const when = useWhen();
  const [held, setHeld] = useState<
    ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>
  >(new Map());
  const today = items.filter(dueToday);
  const rows = withHeld(today, held);
  const later = items.filter((item) => !dueToday(item));
  const next = earliest(later);
  const view = useSectionView(section, today.length, read);
  const hold = (item: WorklistItem, on: boolean) =>
    setHeld((was) => {
      const key = rowKey(item);
      if (on === was.has(key)) return was;
      const next = new Map(was);
      if (on)
        next.set(key, { item, at: today.findIndex((i) => rowKey(i) === key) });
      else next.delete(key);
      return next;
    });
  return (
    <Panel
      title={t("home.other.title")}
      titleAction={
        <span className="t-caption home-section-meta">
          {plural("home.other.meta", today.length, {
            count: formatNumber(today.length, locale),
          })}
        </span>
      }
    >
      <SurfaceState
        state={view.state}
        emptyLabel={view.emptyLabel}
        loadingLabel={t("home.other.title")}
        detail={view.detail}
      >
        {rows.map((item) => (
          <OtherRow key={rowKey(item)} item={item} onHold={hold} />
        ))}
      </SurfaceState>
      {later.length > 0 && next && (
        <p className="home-foot">
          {plural("home.other.later", later.length, {
            count: formatNumber(later.length, locale),
            when: when(next, now) ?? "",
          })}
        </p>
      )}
      {systemIssues > 0 && (
        <div className="home-foot">
          <Flag size={14} aria-hidden="true" />
          <span>
            {plural("home.other.system", systemIssues, {
              count: formatNumber(systemIssues, locale),
            })}
          </span>
          <button
            type="button"
            className="link-button"
            onClick={() => {
              const target = worklistLaneTarget("system");
              navigate(target.route, target.params);
            }}
          >
            {t("home.other.showSystem")}
          </button>
        </div>
      )}
    </Panel>
  );
}
