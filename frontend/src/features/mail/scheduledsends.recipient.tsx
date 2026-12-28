// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ReadOnlyValue } from "../../design-system/readonlyvalue";
import { formatNumber } from "../../format/format";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { ScheduledSend } from "./scheduledqueue";

function contactWords(send: ScheduledSend, t: Translator): string | undefined {
  const contact = send.recipient_contacts?.find(
    ({ address }) => address === send.to[0],
  )?.contact;
  if (!contact) return undefined;
  return contact.company_name
    ? t("sched.recipientAt", {
        name: contact.name,
        company: contact.company_name,
      })
    : contact.name;
}

function lineOf(
  send: ScheduledSend,
  first: string | undefined,
  t: Translator,
  locale: Locale,
): string {
  // A channel reply names no address; it answers its conversation.
  if (send.channel_provider) return t("sched.channelReplyTo");
  // Required on the wire; said rather than drawn as a message to nobody.
  if (!first) return t("sched.recipientsUnknown");
  const more = send.to.length - 1;
  return more === 0
    ? first
    : t("sched.recipientsMore", { first, count: formatNumber(more, locale) });
}

export function addressedRecipientLine(
  send: ScheduledSend,
  t: Translator,
  locale: Locale,
): string {
  const [address] = send.to;
  const recipient = contactWords(send, t);
  return lineOf(
    send,
    recipient && address
      ? t("sched.recipientAddressed", { recipient, address })
      : address,
    t,
    locale,
  );
}

export function Recipient({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  const { locale } = useLocale();
  const contact = contactWords(send, t);
  return (
    <ReadOnlyValue
      tabStop={false}
      reason={contact && addressedRecipientLine(send, t, locale)}
    >
      {lineOf(send, contact ?? send.to[0], t, locale)}
    </ReadOnlyValue>
  );
}
