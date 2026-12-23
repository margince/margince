import {
  CalendarCheck,
  CalendarClock,
  CircleAlert,
  Gauge,
  Globe,
  Inbox,
  Info,
  Kanban,
  KeyRound,
  Lightbulb,
  ListTodo,
  type LucideIcon,
  MessageCircle,
  Newspaper,
  ShieldAlert,
  Stamp,
  Timer,
  Users,
  Workflow,
} from "lucide-react";
import { type MouseEvent, type ReactNode, useId, useState } from "react";
import { AppLink } from "../design-system/applink";
import { faceClass } from "../design-system/button";
import { ClampedText } from "../design-system/focuscard";
import { IconAction } from "../design-system/iconaction";
import { ProvenanceTag } from "../design-system/provenance";
import { WriteRefused } from "../design-system/querystates";
import { StatusBadge } from "../design-system/statusbadge";
import type { NotificationItem } from "../features/settings/notifications.queries";
import { formatDateTime } from "../format/format";
import { useLocale, useT } from "../i18n";
import { opensElsewhere } from "../lib/linkclick";
import {
  drawsUnread,
  type NoticeFamily,
  noticeFamily,
  noticeKindLabel,
  noticeReportsFailure,
} from "../lib/noticekind";
import { useSourceOpener } from "../lib/opensource";
import { displayedBody } from "../lib/systemdisplay";
import { useViewerZone } from "../lib/viewerzone";
import {
  noticeAction,
  noticeAssignHref,
  noticeKindAction,
  type RecordKindViews,
} from "./noticeaction";
import { noticeHeadline } from "./noticeheadline";
import { noticeWhen } from "./noticewhen";

const FAMILY_GLYPH: Readonly<Record<NoticeFamily, LucideIcon>> = {
  approval: Stamp,
  teamLink: Users,
  stageMove: Kanban,
  automation: Workflow,
  leadDeadline: Timer,
  websiteLead: Globe,
  customerChat: MessageCircle,
  booking: CalendarCheck,
  projectHealth: Gauge,
  mailCapture: Inbox,
  nudge: Lightbulb,
  dealNews: Newspaper,
  privacy: ShieldAlert,
  access: KeyRound,
  task: ListTodo,
  meeting: CalendarClock,
  system: Info,
};

// Delivery by automation does not make the original author an agent.
function agentAuthored(notice: NotificationItem): boolean {
  return notice.origin?.actor_type === "agent";
}

export function NoticeRow({
  notice,
  onSettle,
  onActivate,
  settling,
  settleError,
  kindViews,
  now,
}: Readonly<{
  notice: NotificationItem;
  // The views the units declared, for a notice about a unit's own record.
  kindViews?: RecordKindViews;
  onSettle: (id: string) => void;
  // Following the row dismisses the panel covering its destination.
  onActivate: () => void;
  settling: boolean;
  // This row's own refused settle, said under it.
  settleError?: unknown;
  now: Date;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const subjectId = useId();
  const unread = drawsUnread(notice);
  const unsettled = notice.read_at === undefined;
  const justRead = useJustRead(unsettled);
  const family = noticeFamily(notice.kind, notice.origin);
  const failed = noticeReportsFailure(notice.kind);
  const agent = agentAuthored(notice);
  const { headline, detail, replacesBody } = noticeHeadline(notice, t);
  const body = replacesBody ? undefined : displayedBody(notice);
  const classes = [
    "notifrow",
    unread && "notifrow-unread",
    agent && "notifrow-agent",
    justRead && "notifrow-justread",
  ].filter(Boolean);
  return (
    <li className={classes.join(" ")} data-family={family}>
      {unread && <span className="notifrow-dot" aria-hidden="true" />}
      <NoticeMark notice={notice} family={family} failed={failed} />
      <div className="notifrow-main">
        {unread && <span className="sr-only">{t("notifications.unread")}</span>}
        <NoticeDoor
          notice={notice}
          kindViews={kindViews}
          subjectId={subjectId}
          onOpen={() => {
            if (unsettled) onSettle(notice.id);
            onActivate();
          }}
        >
          {headline}
        </NoticeDoor>
        {detail !== undefined && (
          <p className="notifrow-detail t-sub">{detail}</p>
        )}
        {body && <ClampedText text={body} className="notifrow-body t-sub" />}
        <HandOutChoices
          notice={notice}
          onOpen={() => {
            onSettle(notice.id);
            onActivate();
          }}
        />
        <p className="notifrow-meta t-caption">
          <time
            dateTime={notice.created_at}
            title={formatDateTime(notice.created_at, locale, zone)}
          >
            {noticeWhen(notice.created_at, now, locale, zone)}
          </time>
          <span>{t(noticeKindLabel(notice.kind, notice.origin))}</span>
        </p>
        {agent && (
          <span className="notifrow-tags">
            <ProvenanceTag
              provenance={{
                kind: "agent",
                agent: notice.origin?.actor_name,
                forName: notice.origin?.on_behalf_of_name,
              }}
            />
          </span>
        )}
        <WriteRefused
          titleKey="notifications.markReadFailed"
          error={settleError}
        />
      </div>
      {(failed || unsettled) && (
        <div className="notifrow-aside">
          {unsettled && (
            <IconAction
              action="markRead"
              label={t("notifications.markRead")}
              describedBy={subjectId}
              pending={settling}
              onClick={() => onSettle(notice.id)}
            />
          )}
          {failed && (
            <StatusBadge kind="failure" label={t("notifications.failed")} />
          )}
        </div>
      )}
    </li>
  );
}

// Both choices of a website lead, in the mail's order and words. The row's own
// link opens the record too; this names it beside the second choice.
function HandOutChoices({
  notice,
  onOpen,
}: Readonly<{ notice: NotificationItem; onOpen: () => void }>) {
  const t = useT();
  const open = noticeAction(notice.target);
  const assign = noticeAssignHref(notice);
  if (!open || !assign) return null;
  const follow = (event: MouseEvent<HTMLAnchorElement>) => {
    if (!opensElsewhere(event)) onOpen();
  };
  return (
    <span className="notifrow-choices">
      <AppLink
        className={`btn ${faceClass("primary")}`}
        href={open.href}
        onClick={follow}
      >
        {t(open.label)}
      </AppLink>
      <AppLink
        className={`btn ${faceClass("ghost")}`}
        href={assign}
        onClick={follow}
      >
        {t("record.assign.action")}
      </AppLink>
    </span>
  );
}

// True once the row turns read while on screen. That row lights once; no row
// lights on a plain render.
function useJustRead(unsettled: boolean): boolean {
  const [seen, setSeen] = useState(unsettled);
  const [justRead, setJustRead] = useState(false);
  if (seen !== unsettled) {
    setSeen(unsettled);
    setJustRead(!unsettled);
  }
  return justRead;
}

function NoticeMark({
  notice,
  family,
  failed,
}: Readonly<{
  notice: NotificationItem;
  family: NoticeFamily;
  failed: boolean;
}>) {
  const Glyph = failed ? CircleAlert : FAMILY_GLYPH[family];
  return (
    <span
      className="notifrow-mark"
      data-tone={failed ? "danger" : agentAuthored(notice) ? "ai" : undefined}
      aria-hidden="true"
    >
      <Glyph />
    </span>
  );
}

/**
 * The row's one way in, stretched over the row so the whole row is the door.
 * A link for a page, a press for a note that opens in its drawer, else words.
 */
function NoticeDoor({
  notice,
  kindViews,
  subjectId,
  onOpen,
  children,
}: Readonly<{
  notice: NotificationItem;
  kindViews?: RecordKindViews;
  subjectId: string;
  onOpen: () => void;
  children: ReactNode;
}>) {
  const t = useT();
  const verbId = useId();
  const action =
    noticeAction(notice.target, kindViews) ??
    noticeKindAction(notice.kind, notice.target);
  const sourceOpener = useSourceOpener();
  const openActivity =
    notice.target?.type === "activity"
      ? sourceOpener({ id: notice.target.id, kind: "note" })
      : undefined;
  const words = (
    <span id={subjectId} className="notifrow-subject">
      {children}
    </span>
  );
  const verb = (label: string) => (
    <span id={verbId} className="sr-only">
      {label}
    </span>
  );
  if (action) {
    return (
      <>
        <AppLink
          className="notifrow-door"
          href={action.href}
          aria-describedby={verbId}
          onClick={(event) => {
            // Reading in a new tab does not settle the notice in this one.
            if (!opensElsewhere(event)) onOpen();
          }}
        >
          {words}
        </AppLink>
        {verb(t(action.label))}
      </>
    );
  }
  if (openActivity) {
    return (
      <>
        <button
          type="button"
          className="notifrow-door"
          aria-describedby={verbId}
          onClick={() => {
            onOpen();
            openActivity();
          }}
        >
          {words}
        </button>
        {verb(t("tasks.openSource"))}
      </>
    );
  }
  return <span className="notifrow-door notifrow-door-inert">{words}</span>;
}

import "./notificationbell.css";
