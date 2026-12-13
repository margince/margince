// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListChecks } from "lucide-react";
import { Fragment, type ReactNode } from "react";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { useJumpTo } from "../../design-system/jumpbar";
import {
  formatDayLong,
  formatNumber,
  formatTimeOfDay,
  hourInZone,
} from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { NewTask } from "./brief.newtask";
import { openQueue } from "./brief.queue";
import { HOME_DAY_TIMING } from "./elementtiming";
import { greetingText } from "./home.greeting";
import { everySourceAnswered, sentenceCounts } from "./home.model";

/** The ids the count sentence jumps to. */
export const HOME_DEALS_ID = "home-deals";
export const HOME_OTHER_ID = "home-other";

function Jump({ to, children }: Readonly<{ to: string; children: ReactNode }>) {
  const jump = useJumpTo();
  return (
    <button type="button" className="home-count-jump" onClick={() => jump(to)}>
      {children}
    </button>
  );
}

/** "Felix at Peltier": the person and the company of the one suggested call. */
function suggestedCall(
  deals: readonly HomeDealRow[],
  t: ReturnType<typeof useT>,
): string | undefined {
  const row = deals.find((deal) => deal.state === "suggested");
  if (!row) return undefined;
  const person = row.contact?.name.split(" ")[0] ?? row.name;
  return row.company?.name
    ? t("home.sentence.suggestsOne", {
        name: person,
        company: row.company.name,
      })
    : t("home.sentence.suggestsOneAlone", { name: person });
}

/**
 * The count sentence. Each count jumps to its section. Obligations (deals that
 * need the reader, other things due today) and suggestions are counted apart,
 * and a section that could not be read never turns into "all clear".
 */
export function CountSentence({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { deals, others, suggested } = sentenceCounts(data.counts);
  const parts: ReactNode[] = [];
  if (deals > 0) {
    parts.push(
      <Jump key="deals" to={HOME_DEALS_ID}>
        {plural("home.sentence.deals", deals, {
          count: formatNumber(deals, locale),
        })}
      </Jump>,
    );
  }
  if (others > 0) {
    parts.push(
      <Jump key="others" to={HOME_OTHER_ID}>
        {plural("home.sentence.others", others, {
          count: formatNumber(others, locale),
        })}
      </Jump>,
    );
  }
  const joined = listFormat(locale, { type: "conjunction" }).formatToParts(
    parts.map((_, index) => String(index)),
  );
  const rest = suggested > 0 ? suggestedCall(data.deals, t) : undefined;
  const none = parts.length === 0;
  return (
    <>
      {none ? (
        t(
          suggested > 0
            ? "home.sentence.nothingDue"
            : everySourceAnswered(data.sections)
              ? "home.sentence.allClear"
              : "home.sentence.unread",
        )
      ) : (
        <>
          {joined.map((part, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the list is fixed by position
            <Fragment key={index}>
              {part.type === "element" ? parts[Number(part.value)] : part.value}
            </Fragment>
          ))}
          .
        </>
      )}{" "}
      {suggested > 0 &&
        (suggested === 1 && rest ? (
          <Jump to={HOME_DEALS_ID}>{rest}</Jump>
        ) : (
          <Jump to={HOME_DEALS_ID}>
            {plural("home.sentence.suggests", suggested, {
              count: formatNumber(suggested, locale),
            })}
          </Jump>
        ))}
    </>
  );
}

/**
 * The top of Home: when it was prepared, the greeting, the count sentence, and
 * the one button that opens the Worklist.
 */
export function HomeTop({
  data,
  firstName,
  dials,
}: Readonly<{
  data: HomeDeals | undefined;
  firstName: string | null;
  dials: ReactNode;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const at = new Date(now);
  const prepared = data?.brief_generated_at;
  const fresh = data?.counts.new_since_brief ?? 0;
  const total = data?.counts.work_through ?? 0;
  return (
    <header className="home-top">
      <div>
        <p className="home-meta">
          <span>{formatDayLong(at.toISOString(), locale, zone)}</span>
          {prepared && (
            <span>
              {t("home.meta.prepared", {
                time: formatTimeOfDay(prepared, locale, zone),
              })}
              {fresh > 0 &&
                ` · ${plural("home.meta.newSince", fresh, { count: formatNumber(fresh, locale) })}`}
            </span>
          )}
          {dials}
        </p>
        <Heading size="large" as="h1" className="home-hello">
          {greetingText(firstName, hourInZone(at, zone), t)}
        </Heading>
        {data && (
          <p
            className="home-count"
            id="brief-today"
            elementtiming={HOME_DAY_TIMING}
          >
            <CountSentence data={data} />
          </p>
        )}
      </div>
      <div className="home-tools">
        <NewTask />
        {total > 0 && (
          <Button variant="primary" onClick={openQueue}>
            <ListChecks aria-hidden="true" />
            {plural("home.workThrough", total, {
              count: formatNumber(total, locale),
            })}
          </Button>
        )}
      </div>
    </header>
  );
}
