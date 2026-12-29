// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { useViewerZone } from "../../lib/viewerzone";
import "./scheduledsends.css";
import { ZoneAside } from "./scheduledmoment";
import {
  SCHEDULED_SCREEN,
  type ScheduledSend,
  useScheduledEntryOf,
} from "./scheduledqueue";
import { stoppedLabel } from "./scheduledsends.status";
import {
  isUndelivered,
  offersTryAgain,
  UndeliveredLine,
  UndeliveredVerbs,
} from "./scheduledsends.undelivered";

/**
 * Says which scheduled entry a message came from, so a sender comparing it
 * with a similar held message can tell the two apart. A parked delivery did
 * not leave, so its line says the message was not sent, unless the provider
 * may have taken it. A stopped delivery says it was stopped. A delivery still
 * trying says so, and offers the verbs the server allows. The read finds only
 * the sender's own entries, so a message anyone else reads draws nothing.
 */
export function ScheduledOrigin({
  activityId,
}: Readonly<{ activityId: string | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const entry = useScheduledEntryOf(activityId);
  if (!entry) return null;
  if (isUndelivered(entry)) {
    return (
      <div>
        <UndeliveredLine send={entry} />
        {offersTryAgain(entry) && (
          <div className="scheduledsends-verbs">
            <UndeliveredVerbs send={entry} subject={entry.subject} />
          </div>
        )}
      </div>
    );
  }
  // Nobody picked a time for a message sent anyway, so it came from no
  // scheduled entry. Only a delivery that gave up is still worth a line.
  if (entry.timed === false && entry.delivery_status !== "parked") return null;
  const line = (
    <p className="t-caption">
      {t(originKey(entry.delivery_status, entry.delivery_reason_code), {
        when: formatDateTime(entry.scheduled_at, locale, readerZone),
      })}
      <ZoneAside send={entry} readerZone={readerZone} />{" "}
      <AppLink href={`#/${SCHEDULED_SCREEN}`}>{t("sched.openQueue")}</AppLink>
    </p>
  );
  if (!offersTryAgain(entry)) return line;
  return (
    <div>
      {line}
      <div className="scheduledsends-verbs">
        <UndeliveredVerbs send={entry} subject={entry.subject} />
      </div>
    </div>
  );
}

function originKey(
  status: ScheduledSend["delivery_status"],
  reasonCode: ScheduledSend["delivery_reason_code"],
): MessageKey {
  if (stoppedLabel(status)) return "sched.stoppedFromEntry";
  if (status !== "parked") return "sched.fromEntry";
  return deliveryUnconfirmed(reasonCode)
    ? "sched.unconfirmedFromEntry"
    : "sched.notSentFromEntry";
}
