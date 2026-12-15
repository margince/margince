// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../../design-system/atoms";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { labelFor } from "../../lib/labelfor";
import type { ScheduledSend, Status } from "./scheduledqueue";
import { isUndelivered } from "./scheduledsends.undelivered";

// What each status says, in the five-state vocabulary. `scheduled` is work
// still in flight, `sent` is the favourable outcome, `held` needs a human
// before it can go, and `cancelled` is a send that will never happen. Each has
// its own tone, so a send that landed and one a rep withdrew never look alike.
const STATUS_TONE: Record<Status, "info" | "success" | "warning" | undefined> =
  {
    scheduled: "info",
    released: "info",
    sent: "success",
    cancelled: undefined,
    held: "warning",
  };

const STATUS_LABEL: Record<Status, MessageKey> = {
  scheduled: "sched.status.scheduled",
  released: "sched.status.released",
  sent: "sched.status.sent",
  cancelled: "sched.status.cancelled",
  held: "sched.status.held",
};

/**
 * What became of a message that is no longer waiting. A parked delivery reads
 * "Not delivered" until the sender discards it, and "Not sent" after. One the
 * provider may have taken reads "Not confirmed" either way.
 */
export function StatusBadge({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  if (isUndelivered(send)) {
    return (
      <Badge job="status" tone="warning">
        {t("sched.status.notSentYet")}
      </Badge>
    );
  }
  if (send.delivery_status !== "parked") {
    return (
      <Badge job="status" tone={STATUS_TONE[send.status]}>
        {t(labelFor(STATUS_LABEL, send.status))}
      </Badge>
    );
  }
  const unconfirmed = deliveryUnconfirmed(send.delivery_reason_code);
  if (send.status === "cancelled") {
    return (
      <Badge job="status">
        {t(unconfirmed ? "sched.status.unconfirmed" : "sched.status.notSent")}
      </Badge>
    );
  }
  return (
    <Badge job="status" tone="warning">
      {t(unconfirmed ? "sched.status.unconfirmed" : "sched.status.parked")}
    </Badge>
  );
}
