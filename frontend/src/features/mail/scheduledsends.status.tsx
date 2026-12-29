// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { StatusBadge, type StatusKind } from "../../design-system/statusbadge";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deliveryUnconfirmed } from "../../lib/deliveryreason";
import { valueFor } from "../../lib/labelfor";
import type { ScheduledSend } from "./scheduledqueue";
import { isUndelivered } from "./scheduledsends.undelivered";

type Said = Readonly<{ kind: StatusKind; label: MessageKey; live?: true }>;

type DeliveryStatus = NonNullable<ScheduledSend["delivery_status"]>;

// Keyed by the contract's own type, so a state the contract adds fails the build here.
const STOPPED_LABEL: Record<DeliveryStatus, MessageKey | undefined> = {
  in_progress: undefined,
  sent: undefined,
  parked: undefined,
  sent_by_hand: "email.sentByHand",
  stopped_by_sender: "sched.status.stoppedBySender",
  privacy_stopped: "sched.status.privacyStopped",
};

/** The label of a stopped delivery, which did not fail as a parked one did. */
export function stoppedLabel(
  status: ScheduledSend["delivery_status"],
): MessageKey | undefined {
  return status ? valueFor(STOPPED_LABEL, status, undefined) : undefined;
}

/**
 * What a message's status says, or nothing for one that simply waits. Amber is
 * for what waits on the sender; red only for a delivery that broke.
 */
export function statusOf(send: ScheduledSend): Said | null {
  const stopped = stoppedLabel(send.delivery_status);
  if (stopped) return { kind: "neutral", label: stopped };
  if (isUndelivered(send)) {
    return { kind: "attention", label: "sched.status.notSentYet" };
  }
  if (send.delivery_status === "parked") {
    const unconfirmed = deliveryUnconfirmed(send.delivery_reason_code);
    if (send.status === "cancelled") {
      return {
        kind: "neutral",
        label: unconfirmed
          ? "sched.status.unconfirmed"
          : "sched.status.notSent",
      };
    }
    return unconfirmed
      ? { kind: "attention", label: "sched.status.unconfirmed" }
      : { kind: "failure", label: "sched.status.parked" };
  }
  switch (send.status) {
    case "held":
      return { kind: "attention", label: "sched.status.held" };
    case "released":
      return { kind: "neutral", label: "sched.status.released", live: true };
    case "sent":
      return { kind: "done", label: "sched.status.sent" };
    case "cancelled":
      return { kind: "neutral", label: "sched.status.cancelled" };
    default:
      return null;
  }
}

/** What became of a message that is no longer simply waiting. */
export function SendStatusBadge({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  const said = statusOf(send);
  if (!said) return null;
  return (
    <StatusBadge kind={said.kind} label={t(said.label)} live={said.live} />
  );
}
