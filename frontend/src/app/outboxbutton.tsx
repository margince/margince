// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CalendarClock } from "lucide-react";
import { Badge, Button } from "../design-system/atoms";
import {
  queueCounts,
  SCHEDULED_SCREEN,
  type ScheduledSend,
  useScheduledSends,
} from "../features/mail/scheduledqueue";
import { formatBadgeCount } from "../format/badgecount";
import { calendarDay } from "../format/calendarday";
import {
  formatNumber,
  formatTimeOfDay,
  formatWeekdayTime,
} from "../format/format";
import { useNow } from "../format/now";
import { type Locale, useLocale, usePlural, useT } from "../i18n";
import { useFirstScreenSettled } from "../lib/journeymarks";
import { navigate } from "../lib/router";
import { useViewerZone } from "../lib/viewerzone";
import "./outboxbutton.css";

// The way back to a scheduled message from any page. The queue has no sidebar
// row, because one contact's unsent mail is not a destination of its own.
// So it sits beside the bell, as something waiting for the reader.
//
// It draws nothing until the queue answers, and nothing when the read fails.
// A clock that cannot say what it holds would be a second place to be wrong.

/** The outbox's count, read once the first screen's day is on screen. */
export function OutboxButton() {
  return useFirstScreenSettled() ? <Outbox /> : null;
}

/** The first waiting message's moment: its time today, else its weekday and time. */
function nextMoment(
  sends: readonly ScheduledSend[],
  now: number,
  zone: string,
  locale: Locale,
): string | undefined {
  const at = sends
    .filter((send) => send.status === "scheduled")
    .map((send) => send.scheduled_at)
    .sort((a, b) => Date.parse(a) - Date.parse(b))[0];
  if (!at) return undefined;
  const today =
    calendarDay(new Date(at), zone) === calendarDay(new Date(now), zone);
  return today
    ? formatTimeOfDay(at, locale, zone)
    : formatWeekdayTime(at, locale, zone);
}

function Outbox() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const queue = useScheduledSends();
  // A chrome control must not take the shell down. An answer that is not a
  // list, from a client and server on other versions, draws nothing.
  if (!Array.isArray(queue.data)) return null;
  const { upcoming: waiting, attention: held } = queueCounts(queue.data);
  const total = waiting + held;

  // The counts join the name, as the bell's do. `aria-label` replaces the
  // contents, so a figure left to the badge would never reach a screen reader.
  const when = nextMoment(queue.data, now, zone, locale);
  const counts = {
    waiting: formatNumber(waiting, locale),
    held: formatNumber(held, locale),
    count: formatNumber(waiting, locale),
  };
  const name =
    held > 0
      ? when
        ? t("outbox.nameHeldNext", { ...counts, when })
        : t("outbox.nameHeld", counts)
      : waiting > 0
        ? when
          ? plural("outbox.nameWaitingNext", waiting, { ...counts, when })
          : plural("outbox.nameWaiting", waiting, counts)
        : t("outbox.name");

  return (
    <div className="outbox">
      <Button
        variant="bare"
        iconOnly
        aria-label={name}
        title={name}
        onClick={() => navigate({ screen: SCHEDULED_SCREEN })}
      >
        <CalendarClock aria-hidden />
        {total > 0 && (
          <span className="outbox-count">
            {/* A held message will not send itself, so it changes the colour. */}
            <Badge variant="primary" tone={held > 0 ? "warning" : "accent"}>
              {formatBadgeCount(total, locale)}
            </Badge>
          </span>
        )}
      </Button>
    </div>
  );
}
