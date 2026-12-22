// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Bell } from "lucide-react";
import {
  type ReactNode,
  type RefObject,
  Suspense,
  useRef,
  useState,
} from "react";
import type { useNoticeRead } from "../components/taskactions.rowwrites";
import { AppLink } from "../design-system/applink";
import { Button, EmptyState, PendingBody } from "../design-system/atoms";
import { CardBoundary } from "../design-system/cardboundary";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../design-system/drawerbands";
import { Eyebrow } from "../design-system/eyebrow";
import { FilterPills } from "../design-system/filterpills";
import { useFocusHandoff } from "../design-system/focushandoff";
import { Heading } from "../design-system/heading";
import { IconAction } from "../design-system/iconaction";
import {
  LoadMoreButton,
  QueryStates,
  WriteRefused,
} from "../design-system/querystates";
import type {
  NotificationItem,
  useMarkAllNoticesRead,
  useNotifications,
} from "../features/settings/notifications.queries";
import { formatNumber } from "../format/format";
import { useNow } from "../format/now";
import { useLocale, usePlural, useT } from "../i18n";
import { lazy } from "../i18n/lazy";
import { isExtensionEntityKind } from "../lib/entity";
import { drawsUnread } from "../lib/noticekind";
import { useRecordKindDirectory } from "../lib/recordkinds";
import { routeHash } from "../lib/router";
import { settingsHref } from "../lib/settingsrouting";
import { useViewerZone } from "../lib/viewerzone";
import type { RecordKindViews } from "./noticeaction";
import { NOTICE_DAYS, noticeDay } from "./noticewhen";

const NoticeRow = lazy(
  async () => ({
    default: (await import("./notificationrow")).NoticeRow,
  }),
  "complete",
  CardBoundary,
);

type CentreView = "unread" | "all";

const SETTINGS_HREF = routeHash(settingsHref("notifications"));
const NOW_TICK_MS = 60_000;

/**
 * The centre's head, list and foot, in the bands of its frame. That frame is a
 * popover under the strip, or a drawer `Modal`: a full-screen sheet on a phone.
 */
export function NotificationCentre({
  frame,
  query,
  unread,
  settleAll,
  settle,
  heading,
  headingId,
  onActivate,
}: Readonly<{
  frame: "popover" | "sheet";
  query: ReturnType<typeof useNotifications>;
  unread: number;
  settleAll: ReturnType<typeof useMarkAllNoticesRead>;
  settle: ReturnType<typeof useNoticeRead>;
  heading: RefObject<HTMLHeadingElement | null>;
  headingId: string;
  /** Dismiss the centre, for a row or link that leaves it. */
  onActivate: () => void;
}>) {
  const t = useT();
  // Unread is where a reader starts while anything waits. The start is held
  // from the first answer, so settling the last one does not switch views.
  const startView: CentreView = unread > 0 ? "unread" : "all";
  const [chosen, setChosen] = useState<CentreView | null>(
    query.data === undefined ? null : startView,
  );
  if (chosen === null && query.data !== undefined) {
    setChosen(startView);
  }
  const view = chosen ?? startView;
  const tools = (
    <div className="notifbell-tools">
      <FilterPills
        label={t("notifications.filter.label")}
        value={view}
        onChange={setChosen}
        pills={[
          {
            value: "unread",
            label: t("notifications.unread"),
            // No "0", as the bell draws none: the pill stays so the head
            // holds still while the reader clears the last notice.
            count: unread > 0 ? unread : undefined,
          },
          { value: "all", label: t("notifications.filter.all") },
        ]}
      />
      <IconAction
        action="settings"
        label={t("notifications.settings")}
        href={SETTINGS_HREF}
        onClick={onActivate}
      />
    </div>
  );
  const body = (
    <CentreBody
      query={query}
      unread={unread}
      view={view}
      onShowAll={() => setChosen("all")}
      settleAll={settleAll}
      settle={settle}
      onActivate={onActivate}
    />
  );
  // Offered only while something waits: with nothing unread it writes nothing.
  const foot =
    unread > 0 ? (
      <MarkAllRead settleAll={settleAll} heading={heading} />
    ) : null;
  const sheet = frame === "sheet";
  const Head = sheet ? DrawerHead : "div";
  const Body = sheet ? DrawerBody : "div";
  const Foot = sheet ? DrawerFoot : "div";
  return (
    <>
      <Head className="notifbell-head">
        <Heading
          size="medium"
          as="h2"
          id={headingId}
          ref={heading}
          tabIndex={-1}
          className="notifbell-title"
        >
          {t("notifications.centre")}
        </Heading>
        {tools}
      </Head>
      <Body className="notifbell-scroll">{body}</Body>
      {foot && <Foot className="notifbell-foot">{foot}</Foot>}
    </>
  );
}

function MarkAllRead({
  settleAll,
  heading,
}: Readonly<{
  settleAll: ReturnType<typeof useMarkAllNoticesRead>;
  heading: RefObject<HTMLHeadingElement | null>;
}>) {
  const t = useT();
  const button = useRef<HTMLButtonElement>(null);
  useFocusHandoff(button, () => heading.current);
  return (
    <Button
      ref={button}
      className="notifbell-markall"
      pending={settleAll.isPending}
      onClick={() => settleAll.mutate()}
    >
      {/* No number: the server settles more than this panel shows. */}
      {t("notifications.markAllRead")}
    </Button>
  );
}

function CentreBody({
  query,
  unread,
  view,
  onShowAll,
  settleAll,
  settle,
  onActivate,
}: Readonly<{
  query: ReturnType<typeof useNotifications>;
  unread: number;
  view: CentreView;
  onShowAll: () => void;
  settleAll: ReturnType<typeof useMarkAllNoticesRead>;
  settle: ReturnType<typeof useNoticeRead>;
  onActivate: () => void;
}>) {
  const t = useT();
  const rows = query.data?.pages.flatMap((page) => page.items) ?? [];
  const unreadRows = rows.filter(drawsUnread);
  const kept = useKeptUnread(rows);
  const shown = view === "unread" ? kept : rows;
  // Read once for the panel, and only when a row is about a unit's own record.
  const kindViews = useRecordKindDirectory(
    rows.some((row) => isExtensionEntityKind(row.target?.type ?? "")),
  ).data?.data;
  return (
    <>
      <WriteRefused
        titleKey="notifications.markAllFailed"
        error={settleAll.isError ? settleAll.error : null}
      />
      <QueryStates
        query={query}
        pendingLabel={t("notifications.centre")}
        pendingLines={6}
        failedLabel={t("notifications.loadFailed")}
      >
        {rows.length === 0 ? (
          <EmptyState
            glyph={Bell}
            action={
              <AppLink
                className="btn btn-link"
                href={SETTINGS_HREF}
                onClick={onActivate}
              >
                {t("notifications.settings")}
              </AppLink>
            }
          >
            {t("notifications.empty")}
          </EmptyState>
        ) : (
          <>
            <Suspense
              fallback={
                <PendingBody label={t("notifications.centre")} lines={6} />
              }
            >
              <DayGroups
                rows={shown}
                kindViews={kindViews}
                settle={settle}
                onActivate={onActivate}
              />
            </Suspense>
            {view === "unread" ? (
              <UnreadEnd
                query={query}
                unread={unread}
                unreadShown={unreadRows.length}
                older={rows.length - kept.length}
                onShowAll={onShowAll}
              />
            ) : (
              <LoadMoreButton query={query} />
            )}
          </>
        )}
      </QueryStates>
    </>
  );
}

// A row read while the panel is open stays in the unread set until it closes.
// So it does not jump out from under the pointer.
function useKeptUnread(
  rows: readonly NotificationItem[],
): readonly NotificationItem[] {
  const [seen, setSeen] = useState<ReadonlySet<string>>(() => new Set());
  const fresh = rows.filter((row) => drawsUnread(row) && !seen.has(row.id));
  if (fresh.length > 0) {
    setSeen(new Set([...seen, ...fresh.map((row) => row.id)]));
  }
  return rows.filter((row) => drawsUnread(row) || seen.has(row.id));
}

function DayGroups({
  rows,
  kindViews,
  settle,
  onActivate,
}: Readonly<{
  rows: readonly NotificationItem[];
  kindViews: RecordKindViews | undefined;
  settle: ReturnType<typeof useNoticeRead>;
  onActivate: () => void;
}>) {
  const t = useT();
  const zone = useViewerZone();
  const now = new Date(useNow(NOW_TICK_MS));
  const groups = NOTICE_DAYS.map((day) => ({
    day,
    rows: rows.filter((row) => noticeDay(row.created_at, now, zone) === day),
  })).filter((group) => group.rows.length > 0);
  return groups.map((group) => (
    <section key={group.day} className="notifbell-day">
      <Eyebrow as="h3" size="xxsmall" className="notifbell-dayhead">
        {t(`notifications.day.${group.day}`)}
      </Eyebrow>
      <ul className="notifbell-list">
        {group.rows.map((notice) => (
          <NoticeRow
            key={notice.id}
            notice={notice}
            now={now}
            onSettle={settle.mutate}
            onActivate={onActivate}
            kindViews={kindViews}
            settling={settle.isPending && settle.variables === notice.id}
            settleError={
              settle.isError && settle.variables === notice.id
                ? settle.error
                : undefined
            }
          />
        ))}
      </ul>
    </section>
  ));
}

// Under the unread set, more unread further back is paged in. Once all of it is
// here, the list ends with the way into the rest.
function UnreadEnd({
  query,
  unread,
  unreadShown,
  older,
  onShowAll,
}: Readonly<{
  query: ReturnType<typeof useNotifications>;
  unread: number;
  unreadShown: number;
  older: number;
  onShowAll: () => void;
}>): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (unreadShown < unread && query.hasNextPage) {
    return <LoadMoreButton query={query} />;
  }
  const more =
    older > 0 || query.hasNextPage ? (
      <Button variant="link" onClick={onShowAll}>
        {query.hasNextPage
          ? t("notifications.showOlder")
          : plural("notifications.showOlderCount", older, {
              count: formatNumber(older, locale),
            })}
      </Button>
    ) : null;
  if (unread > 0 && more === null) {
    return null;
  }
  return (
    <p className="notifbell-end t-sub">
      {unread === 0 && <span>{t("notifications.upToDate")}</span>}
      {more}
    </p>
  );
}
