// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { EmailReference } from "../../design-system/emailreference";
import { Heading } from "../../design-system/heading";
import { ArrowRight } from "../../design-system/icons";
import { formatDayMonth } from "../../format/format.dates";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { waitingMessageHref } from "../../lib/worklistrouting";
import { ShowMore } from "./daily.section";
import { sentFiles } from "./daily.sentfiles";
import {
  headline,
  type Known,
  newestFirst,
  stagesOf,
  useMilestoneRecord,
  viewWord,
} from "./daily.win";
import { useHomeSectionVisible } from "./home.sections";

/** How many rows each look back lists before "Show more". */
const MOVED_ROWS = 3;

function LookBack({
  eyebrow,
  title,
  rows,
}: Readonly<{ eyebrow: string; title: string; rows: readonly ReactNode[] }>) {
  const titleId = useId();
  const listId = useId();
  const [open, setOpen] = useState(false);
  if (!rows.length) return null;
  return (
    <section className="daily-moved" aria-labelledby={titleId}>
      <p className="daily-moved-eyebrow">{eyebrow}</p>
      <Heading
        size="medium"
        as="h3"
        id={titleId}
        className="daily-moved-title t-editorial"
      >
        {title}
      </Heading>
      <ul id={listId}>{open ? rows : rows.slice(0, MOVED_ROWS)}</ul>
      <ShowMore
        hidden={rows.length - MOVED_ROWS}
        open={open}
        controls={listId}
        onToggle={() => setOpen(!open)}
      />
    </section>
  );
}

/** The look back beside the deals: what the reader moved forward, and what they sent that waits for an answer. */
export function DailyMoved({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <>
      <LookBack
        eyebrow={t("daily.moved.eyebrow")}
        title={t("daily.moved.title")}
        rows={newestFirst(data?.progress ?? []).map((milestone) => (
          <MovedRow
            key={milestone.event_id}
            milestone={milestone}
            data={data}
          />
        ))}
      />
      <LookBack
        eyebrow={t("daily.moved.work")}
        title={t("daily.moved.awaiting")}
        rows={sentFiles(data, locale, zone).map(([id, file]) => (
          <li key={id}>
            <p className="daily-moved-when t-num">
              {[file.date, file.recipient].filter(Boolean).join(" · ")}
            </p>
            <p className="daily-moved-line">
              <EmailReference subject={file.subject} />
              <span className="daily-moved-kind">{t("daily.moved.sent")}</span>
            </p>
            <AppLink className="daily-arrow-link" href={waitingMessageHref(id)}>
              {t("daily.moved.mail")}
              <ArrowRight aria-hidden="true" />
            </AppLink>
          </li>
        ))}
      />
    </>
  );
}

/** The look back on its own, for a front page whose extension hides the deals it stands beside. */
export function DailyMovedAlone({
  data,
}: Readonly<{ data: HomeDeals | undefined }>) {
  return useHomeSectionVisible("pipeline") ? null : <DailyMoved data={data} />;
}

function MovedRow({
  milestone,
  data,
}: Readonly<{
  milestone: Known;
  data: HomeDeals | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const record = useMilestoneRecord(milestone, data);
  const said = headline(milestone, record.name, t);
  return (
    <li>
      <p className="daily-moved-when t-num">
        {[formatDayMonth(milestone.occurred_at, locale, zone), record.amount]
          .filter(Boolean)
          .join(" · ")}
      </p>
      <p className="daily-moved-line">
        <b>{said.name}</b>
        <span className="daily-moved-kind">
          {milestone.kind === "advanced"
            ? (stagesOf(milestone, t) ?? t(milestone.words.kind))
            : t(milestone.words.kind)}
        </span>
      </p>
      {record.href && (
        <AppLink className="daily-arrow-link" href={record.href}>
          {viewWord(milestone, t)}
          <ArrowRight aria-hidden="true" />
        </AppLink>
      )}
    </li>
  );
}
