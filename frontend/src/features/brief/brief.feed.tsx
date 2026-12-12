// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useLayoutEffect, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Badge, Button, Card, PendingBody } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
import {
  type Worklist,
  type WorklistItem,
  worklistKey,
} from "../worklist/worklist.queries";
import { CaughtUp } from "./brief.caughtup";
import { Triage } from "./brief.focus";
import { identity } from "./brief.focuslink";
import { HomeListReturnScope } from "./brief.queue";
import { laneUnread, scopeWasCut } from "./brief.readings.honesty";
import { waitingRows } from "./brief.sentence";
import { HOME_DAY_TIMING } from "./elementtiming";

import "../worklist/worklist.css";
import { useViewerZone } from "../../lib/viewerzone";
import { briefMeetingOf } from "../../lib/worklistcopy";
import { pillFigure } from "../../lib/worklistcounts";
import { worklistLaneHref } from "../../lib/worklistrouting";
import "./brief.feed.css";

export function BriefFeed({
  day,
  state,
  changed,
  refreshFailed = false,
  onRetry,
  onContext,
  waiting,
  leadOnly,
  stamped,
  total,
  onPlace,
  onBriefOffered,
}: Readonly<{
  day: Worklist | undefined;
  state: SectionState;
  changed?: Readonly<{ count: number; href: string }>;
  refreshFailed?: boolean;
  onRetry?: () => void;
  onContext?: (item: WorklistItem) => void;
  /** The decisions waiting on the reader, as cards after the day's own. */
  waiting?: ReactNode;
  /** Draws the card in hand alone, as Home's top card does. */
  leadOnly?: boolean;
  /** The page already says when Margince looked, so a clear day names no time. */
  stamped?: boolean;
  /** The Worklist's count, so the Next line can say where it leads. */
  total?: string;
  /** Told where the card in hand stands in the list, counted from one. */
  onPlace?: (place: number | undefined) => void;
  /** Told which meeting's brief the card in hand offers, so nothing else does. */
  onBriefOffered?: (meetingId: string | undefined) => void;
}>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const [openEmail, setOpenEmail] = useState<string | null>(null);
  // The row in hand, by identity. The queue is re-read and answered rows
  // leave it, so an index would hand over the row that moved up. A chosen
  // row that has gone falls back to the day's first.
  const client = useQueryClient();
  const titleId = useId();
  const rows = waitingRows(day);
  const { at, choose } = useCardChoice(rows);
  const lead = rows[at];
  useTellBriefOffered(lead, state, onBriefOffered);
  useTellPlace(lead && at + 1, state, onPlace);
  const partial = Boolean(
    !day?.focus ||
      day.readings?.more_available ||
      laneUnread(day) ||
      scopeWasCut(day),
  );
  const shown =
    state !== "ready"
      ? state
      : rows.length > 0 || partial || waiting
        ? "ready"
        : "empty";
  return (
    <section
      id="brief-today"
      className="brief-first"
      aria-labelledby={titleId}
      elementtiming={HOME_DAY_TIMING}
    >
      <div className="brief-first-head">
        <Eyebrow as="h2" id={titleId}>
          {t("brief.first.title")}
        </Eyebrow>
        {changed && (
          <AppLink className="entity-link" href={changed.href}>
            <Badge>
              {plural("brief.feed.changedBadge", changed.count, {
                count: formatNumber(changed.count, locale),
              })}
            </Badge>
          </AppLink>
        )}
        <SystemBadge day={day} />
        <ShownOf
          shown={rows.length}
          total={day?.focus?.total}
          alone={leadOnly === true}
        />
      </div>
      {refreshFailed && (
        <p role="alert">
          {t("brief.feed.refreshFailed")}{" "}
          <Button variant="ghost" onClick={onRetry}>
            {t("brief.coverage.retry")}
          </Button>
        </p>
      )}
      {/* The card in hand is taller than a few lines of text, so its wait is
          drawn in the card's own frame, and the page does not jump when the
          day lands under it. */}
      {state === "loading" ? (
        <Card as="div" className="brief-triage-lead brief-triage-pending">
          <PendingBody label={t("brief.feed.loading")} lines={6} />
        </Card>
      ) : shown === "empty" && day ? (
        <CaughtUp asOf={day.as_of} untimed={stamped} />
      ) : (
        <SurfaceState
          state={shown}
          emptyLabel={t("brief.feed.caughtUp")}
          loadingLabel={t("brief.feed.loading")}
          detail={{ onRetry }}
        >
          {rows.length === 0 && partial && <p>{t("brief.feed.incomplete")}</p>}
          {lead && (
            <HomeListReturnScope>
              <Triage
                rows={rows}
                at={at}
                lead={lead}
                onChoose={choose}
                onOpenEmail={setOpenEmail}
                onContext={onContext}
                leadOnly={leadOnly}
                total={total}
              />
            </HomeListReturnScope>
          )}
        </SurfaceState>
      )}
      {state !== "loading" && waiting}
      <OpenEmailDrawer
        activityId={openEmail}
        zone={readerZone}
        onClose={() => setOpenEmail(null)}
        onReplySent={() =>
          void client.invalidateQueries({ queryKey: worklistKey })
        }
      />
    </section>
  );
}

/**
 * How many of the day's cards are drawn, said only when the day holds more.
 * The Worklist switch carries the whole count.
 */
function ShownOf({
  shown,
  total,
  alone,
}: Readonly<{
  shown: number;
  total: number | undefined;
  /** One card is drawn, and its "Next" line walks the rest: no count to state. */
  alone: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (alone || shown === 0 || total === undefined || total <= shown)
    return null;
  return (
    <span className="t-caption t-num brief-first-count">
      {t("brief.first.shownOf", {
        shown: formatNumber(shown, locale),
        total: formatNumber(total, locale),
      })}
    </span>
  );
}

// Before paint, so a second way into the same brief never shows.
function useTellBriefOffered(
  lead: WorklistItem | undefined,
  state: SectionState,
  tell: ((meetingId: string | undefined) => void) | undefined,
) {
  const offered =
    lead && state !== "loading" ? briefMeetingOf(lead) : undefined;
  useLayoutEffect(() => tell?.(offered), [offered, tell]);
}

// Where the card in hand stands, counted from one, for the day's rail.
function useTellPlace(
  place: number | undefined,
  state: SectionState,
  tell: ((place: number | undefined) => void) | undefined,
) {
  const shown = state === "loading" ? undefined : place;
  useLayoutEffect(() => tell?.(shown), [shown, tell]);
}

function useCardChoice(rows: readonly WorklistItem[]) {
  const [choice, setChoice] = useState<{ key: string | null; at: number }>({
    key: null,
    at: 0,
  });
  const found = rows.findIndex((item) => identity(item) === choice.key);
  const at =
    found >= 0 ? found : Math.max(0, Math.min(choice.at, rows.length - 1));
  if (at !== choice.at) setChoice({ ...choice, at });
  return {
    at,
    choose: (item: WorklistItem) =>
      setChoice({ key: identity(item), at: Math.max(0, rows.indexOf(item)) }),
  };
}

// Stopped sources and automations take no card. The badge counts every row of
// the System view it opens, so a bounce that holds a card is counted there too.
function SystemBadge({ day }: Readonly<{ day: Worklist | undefined }>) {
  const { locale } = useLocale();
  const plural = usePlural();
  const figure = day && pillFigure(day, "all", "system");
  if (!figure || figure.count === 0) return null;
  const count = `${formatNumber(figure.count, locale)}${figure.floor ? "+" : ""}`;
  return (
    <AppLink className="entity-link" href={worklistLaneHref("system")}>
      <Badge>{plural("brief.agenda.system", figure.count, { count })}</Badge>
    </AppLink>
  );
}
