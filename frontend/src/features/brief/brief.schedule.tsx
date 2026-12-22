// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { MeetingOthers } from "../../components/meetingothers";
import { RecordMarkChip } from "../../components/recordlinks";
import { AppLink } from "../../design-system/applink";
import { Badge, Button } from "../../design-system/atoms";
import { PanelRow } from "../../design-system/panel";
import { activityStartsIn, activityTimeOfDay } from "../../format/activitywhen";
import { type Locale, useLocale, useT } from "../../i18n";
import { ENTITY } from "../../lib/entity";
import { isUnprepared } from "../../lib/meetingreadiness";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle, moveHref, rowHref } from "../../lib/worklistcopy";
import type { Worklist, WorklistItem } from "../worklist/worklist.queries";
import "./brief.css";

type MeetingRoom = components["schemas"]["WorklistMeetingRoom"];

// Calendar context is drawn from the same loaded agenda, with explicit partial states.
export const MEETING = "meeting";

/**
 * Today's meetings by start. A meeting known only by its day has no start, so
 * it follows the timed ones.
 */
export function byStart(meetings: WorklistItem[]): WorklistItem[] {
  const startOf = (item: WorklistItem) =>
    item.occurred_precision === "day" || !item.due_at
      ? Number.POSITIVE_INFINITY
      : Date.parse(item.due_at);
  return [...meetings].sort((a, b) => startOf(a) - startOf(b));
}

/** Whether a timed meeting has started by `at`. */
export function started(item: WorklistItem, at: number): boolean {
  return (
    item.occurred_precision !== "day" &&
    item.due_at !== undefined &&
    Date.parse(item.due_at) <= at
  );
}

/**
 * One meeting on the line. The next one also says how soon it starts and,
 * where the row names whose page the brief is read on, opens that brief.
 */
export function MeetingRow({
  item,
  onOpenMeeting,
  onPrepare,
  countdownFrom,
  started,
}: Readonly<{
  item: WorklistItem;
  onOpenMeeting?: (id: string) => void;
  onPrepare?: (id: string) => void;
  /** The clock to count down from; set only on the next meeting. */
  countdownFrom?: number;
  /** Under way or over, so whether it was prepared no longer matters. */
  started: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const isNext = countdownFrom !== undefined;
  const needsPrep = !started && isUnprepared(item);
  const startsIn =
    isNext && item.due_at
      ? activityStartsIn(
          { at: item.due_at, precision: item.occurred_precision },
          countdownFrom,
          locale,
        )
      : null;
  return (
    <PanelRow
      className={
        isNext ? "rail-schedule-row rail-schedule-next" : "rail-schedule-row"
      }
    >
      <span className="t-caption rail-schedule-when">
        {whenOf(item, locale, zone)}
      </span>
      <span className="rail-schedule-what">
        <MeetingTitle item={item} onOpenMeeting={onOpenMeeting} />
        <MeetingWho item={item} />
        {(startsIn || needsPrep) && (
          <span className="rail-schedule-meta">
            {startsIn && <span className="t-caption">{startsIn}</span>}
            {needsPrep && (
              <Badge tone="warning">{t("worklist.needsPrep")}</Badge>
            )}
          </span>
        )}
        {onPrepare && (
          <Button
            variant="ai"
            className="rail-schedule-prep"
            onClick={() => onPrepare(item.id)}
          >
            {t("worklist.verb.open_meeting_brief")}
          </Button>
        )}
      </span>
    </PanelRow>
  );
}

/**
 * Who a meeting is with: the account, the outside contacts, outside addresses
 * and how many more there are. Colleagues are left out, because every meeting
 * here has them and the reader is asking which customer it is.
 */
export function meetingGuests(item: WorklistItem) {
  const room: MeetingRoom | undefined = item.room ?? roomOfContact(item);
  return {
    company: item.contact?.employer,
    contacts: room?.participants ?? [],
    outside: (room?.other_participants ?? []).filter(
      (other) => other.kind !== "colleague",
    ),
    more: room?.participants_more ?? 0,
  };
}

/** The guests as the same linked chips a task card names its records with. */
function MeetingWho({ item }: Readonly<{ item: WorklistItem }>) {
  const { company, contacts, outside, more } = meetingGuests(item);
  if (!company && contacts.length === 0 && outside.length === 0 && more === 0) {
    return null;
  }
  return (
    <span className="rail-schedule-attendees">
      {company && (
        <RecordMarkChip
          id={company.company_id}
          name={company.company_name}
          kind="company"
          href={routeHash(ENTITY.company.route(company.company_id))}
        />
      )}
      {contacts.map((contact) => (
        <RecordMarkChip
          key={contact.contact_id}
          id={contact.contact_id}
          name={contact.full_name}
          href={routeHash(ENTITY.contact.route(contact.contact_id))}
        />
      ))}
      {(outside.length > 0 || more > 0) && (
        <span className="t-caption">
          <MeetingOthers others={outside} more={more} afterContacts={false} />
        </span>
      )}
    </span>
  );
}

/**
 * The room a row without one still names: the counterparty the lane chose,
 * where the reader may read them.
 */
function roomOfContact(item: WorklistItem): MeetingRoom | undefined {
  const label = item.contact?.label;
  if (!item.contact || !label) return undefined;
  return { participants: [{ contact_id: item.contact.id, full_name: label }] };
}

/** The row's own words, linked where the row names a record. */
export function MeetingTitle({
  item,
  onOpenMeeting,
}: Readonly<{ item: WorklistItem; onOpenMeeting?: (id: string) => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const title = itemTitle(item, t, locale);
  // A meeting row's title opens the meeting itself; its record is a click on.
  if (item.source === MEETING && onOpenMeeting) {
    return (
      <Button
        variant="link"
        align="start"
        className="btn-valuelabel"
        onClick={() => onOpenMeeting(item.id)}
      >
        {title}
      </Button>
    );
  }
  const href = rowHref(item) ?? (item.move ? moveHref(item) : undefined);
  return href ? (
    <AppLink className="entity-link t-body" href={href}>
      {title}
    </AppLink>
  ) : (
    <span className="t-body">{title}</span>
  );
}

/**
 * When a meeting starts, or nothing.
 *
 * The start is on `due_at`, the deadline a reader is racing
 * (attention/meeting.go). The lane sets no `occurred_at`, since a meeting on
 * today's schedule has not occurred yet. A row without a start, or with only
 * its day known, draws no time.
 */
function whenOf(item: WorklistItem, locale: Locale, zone: string): string {
  if (!item.due_at) return "";
  return (
    activityTimeOfDay(item.due_at, item.occurred_precision, locale, zone) ?? ""
  );
}

/** One source's rows, in the server's order. */
export function rowsFrom(
  day: Worklist | undefined,
  source: string,
): WorklistItem[] {
  return (day?.queue ?? []).filter((item) => item.source === source);
}
