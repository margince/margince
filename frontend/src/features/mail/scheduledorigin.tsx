// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { momentLabel } from "./composeschedule";
import { messageZone } from "./scheduledmoment";
import {
  SCHEDULED_SCREEN,
  type ScheduledSend,
  useScheduledSends,
} from "./scheduledqueue";
import {
  isUndelivered,
  UndeliveredLine,
  UndeliveredVerbs,
} from "./scheduledsends.undelivered";

/**
 * Says which scheduled entry a message came from, so a sender comparing it
 * with a similar held message can tell the two apart. A parked delivery did
 * not leave, so its line says the message was not sent, unless the provider
 * may have taken it. A delivery still trying says so, and offers to try again
 * now or stop. The queue lists only the sender's own entries, so a
 * message anyone else reads draws nothing.
 */
export function ScheduledOrigin({
  activityId,
  zone,
}: Readonly<{ activityId: string | undefined; zone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const queue = useScheduledSends();
  const entry = Array.isArray(queue.data)
    ? queue.data.find((send) => activityId && send.activity_id === activityId)
    : undefined;
  if (!entry) return null;
  if (isUndelivered(entry)) {
    return (
      <div>
        <UndeliveredLine send={entry} className="t-caption" />
        <UndeliveredVerbs send={entry} subject={entry.subject} />
      </div>
    );
  }
  return (
    <p className="t-caption">
      {t(originKey(entry.delivery_status, entry.delivery_reason_code), {
        when: momentLabel(
          new Date(entry.scheduled_at),
          locale,
          messageZone(entry, zone),
        ),
      })}{" "}
      <AppLink href={`#/${SCHEDULED_SCREEN}`}>{t("sched.openQueue")}</AppLink>
    </p>
  );
}

function originKey(
  status: ScheduledSend["delivery_status"],
  reasonCode: ScheduledSend["delivery_reason_code"],
): MessageKey {
  if (status !== "parked") return "sched.fromEntry";
  return deliveryUnconfirmed(reasonCode)
    ? "sched.unconfirmedFromEntry"
    : "sched.notSentFromEntry";
}
