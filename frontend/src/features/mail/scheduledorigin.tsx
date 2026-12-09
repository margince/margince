// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { useLocale, useT } from "../../i18n";
import { momentLabel } from "./composeschedule";
import { messageZone } from "./scheduledmoment";
import { SCHEDULED_SCREEN, useScheduledSends } from "./scheduledqueue";

/**
 * Says which scheduled entry a message came from, so a sender comparing it
 * with a similar held message can tell the two apart. A parked delivery did
 * not leave, so its line says the message was not sent. The queue lists only
 * the sender's own entries, so a message anyone else reads draws nothing.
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
  return (
    <p className="t-caption">
      {t(
        entry.delivery_status === "parked"
          ? "sched.notSentFromEntry"
          : "sched.fromEntry",
        {
          when: momentLabel(
            new Date(entry.scheduled_at),
            locale,
            messageZone(entry, zone),
          ),
        },
      )}{" "}
      <AppLink href={`#/${SCHEDULED_SCREEN}`}>{t("sched.openQueue")}</AppLink>
    </p>
  );
}
