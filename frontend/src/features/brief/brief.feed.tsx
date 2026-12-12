// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useLayoutEffect, useState } from "react";
import { lazyWhenAsked } from "../../components/lazywhenasked";
import { Button, Card, PendingBody, Skeleton } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { Eyebrow } from "../../design-system/eyebrow";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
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
import "./brief.feed.css";

// The email drawer's code loads the first time a mail is opened.
const OpenEmailDrawer = lazyWhenAsked(
  async () => ({
    default: (await import("../mail/openemaildrawer")).OpenEmailDrawer,
  }),
  (props) => Boolean(props.activityId),
);

export function BriefFeed({
  day,
  state,
  refreshFailed = false,
  onRetry,
  onContext,
  waiting,
  leadOnly,
  stamped,
  onLead,
  onBriefOffered,
}: Readonly<{
  day: Worklist | undefined;
  state: SectionState;
  refreshFailed?: boolean;
  onRetry?: () => void;
  onContext?: (item: WorklistItem) => void;
  /** The decisions waiting on the reader, as cards after the day's own. */
  waiting?: ReactNode;
  /** Draws the card in hand alone, as Home's top card does. */
  leadOnly?: boolean;
  /** The page already says when Margince looked, so a clear day names no time. */
  stamped?: boolean;
  /** Told which card is in hand, for the day's rail. */
  onLead?: (lead: WorklistItem | undefined) => void;
  /** Told which meeting's brief the card in hand offers, so nothing else does. */
  onBriefOffered?: (meetingId: string | undefined) => void;
}>) {
  const readerZone = useViewerZone();
  const t = useT();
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
  useTellLead(lead, state, onLead);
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
      <FeedBody
        day={day}
        shown={shown}
        home={leadOnly === true}
        // A failed refresh leaves an older list, which names its own time.
        stamped={stamped && !refreshFailed}
        incomplete={rows.length === 0 && partial}
        onRetry={onRetry}
      >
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
            />
          </HomeListReturnScope>
        )}
      </FeedBody>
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
 * The panel's body in each state. The card in hand is taller than a few lines
 * of text. Its wait is drawn in the card's own frame, so the page does not jump
 * when the day lands under it.
 */
function FeedBody({
  day,
  shown,
  home,
  stamped,
  incomplete,
  onRetry,
  children,
}: Readonly<{
  day: Worklist | undefined;
  shown: SectionState;
  /** Home's top card: its own wait, and a failure said once under the greeting. */
  home: boolean;
  stamped?: boolean;
  incomplete: boolean;
  onRetry?: () => void;
  children: ReactNode;
}>) {
  const t = useT();
  if (shown === "loading" && home) return <LeadPending />;
  if (shown === "loading")
    return (
      <Card as="div" className="brief-triage-lead brief-triage-pending">
        <PendingBody label={t("brief.feed.loading")} lines={6} />
      </Card>
    );
  if (shown === "failed" && home)
    return (
      <Callout
        tone="warning"
        kind="event"
        title={t("brief.feed.unread")}
        actions={
          <Button variant="ghost" onClick={onRetry}>
            {t("state.retry")}
          </Button>
        }
      >
        {t("brief.feed.unreadRest")}
      </Callout>
    );
  if (shown === "empty" && day)
    return <CaughtUp asOf={day.as_of} untimed={stamped} />;
  return (
    <SurfaceState
      state={shown}
      emptyLabel={t("brief.feed.caughtUp")}
      loadingLabel={t("brief.feed.loading")}
      detail={{ onRetry }}
    >
      {incomplete && <p>{t("brief.feed.incomplete")}</p>}
      {children}
    </SurfaceState>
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

// The card in hand itself, so the rail finds it in whatever day it holds.
function useTellLead(
  lead: WorklistItem | undefined,
  state: SectionState,
  tell: ((lead: WorklistItem | undefined) => void) | undefined,
) {
  const shown = state === "loading" ? undefined : lead;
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

// The card in hand's own shapes while the day is read. A two-line headline, its
// chips, its reason and its verbs keep the card from growing much as it lands.
function LeadPending() {
  const t = useT();
  return (
    <>
      <PendingBody label={t("brief.feed.loading")} lines={0} />
      <div className="brief-lead-pending-shapes" aria-hidden="true">
        <div className="brief-lead-pending-head">
          <Skeleton width="80%" height="var(--leadHeadlineLine)" />
          <Skeleton width="55%" height="var(--leadHeadlineLine)" />
        </div>
        <div className="brief-lead-pending-row">
          <Skeleton width="6rem" height="var(--space-6)" />
          <Skeleton width="9rem" height="var(--space-6)" />
        </div>
        <Skeleton width="70%" />
        <div className="brief-lead-pending-row brief-lead-pending-verbs">
          <Skeleton width="100%" height="var(--controlHeight)" />
          <Skeleton width="6rem" height="var(--controlHeight)" />
          <Skeleton
            width="var(--controlHeight)"
            height="var(--controlHeight)"
          />
        </div>
        <Skeleton width="40%" />
      </div>
    </>
  );
}
